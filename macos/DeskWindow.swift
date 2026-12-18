import AppKit
import Combine
import SwiftUI

@MainActor final class DeskWindow: NSSplitViewController, NSToolbarDelegate, NSSearchFieldDelegate {
  let model: WorkspaceModel
  private let searchItem = NSSearchToolbarItem(itemIdentifier: .init("workdeck.search"))
  private var searchSync: AnyCancellable?
  private var polling: Task<Void, Never>?
  private var foregroundObserver: NSObjectProtocol?
  init(model: WorkspaceModel) {
    self.model = model
    super.init(nibName: nil, bundle: nil)
  }
  required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
  override func viewDidLoad() {
    super.viewDidLoad()
    splitView.isVertical = true
    splitView.dividerStyle = .thin
    let source = NSSplitViewItem(
      sidebarWithViewController: NSHostingController(rootView: SourceColumn(model: model)))
    source.minimumThickness = 188
    source.maximumThickness = 285
    source.preferredThicknessFraction = 0.18
    source.canCollapse = true
    let list = NSSplitViewItem(
      contentListWithViewController: NSHostingController(rootView: TrayColumn(model: model)))
    list.minimumThickness = 250
    list.maximumThickness = 620
    list.preferredThicknessFraction = 0.30
    list.canCollapse = false
    let detail = NSSplitViewItem(
      viewController: NSHostingController(rootView: DetailColumn(model: model)))
    detail.minimumThickness = 320
    addSplitViewItem(source)
    addSplitViewItem(list)
    addSplitViewItem(detail)
    if ProcessInfo.processInfo.environment["WORKDECK_HOME"] == nil {
      splitView.autosaveName = "WorkDeck.NativeColumns.v2"
    }
  }
  func attach(to window: NSWindow) {
    let frame = window.frame
    window.contentViewController = self
    let toolbar = NSToolbar(identifier: "WorkDeck.native")
    toolbar.delegate = self
    toolbar.displayMode = .iconOnly
    window.toolbarStyle = .unified
    window.toolbar = toolbar
    window.titleVisibility = .hidden
    window.setFrame(frame, display: true)
    searchSync = model.$search.removeDuplicates().sink { [weak self] text in
      if self?.searchItem.searchField.stringValue != text {
        self?.searchItem.searchField.stringValue = text
      }
    }
    searchItem.searchField.placeholderString = "搜索当前列表"
    searchItem.searchField.delegate = self
    searchItem.label = "搜索"
    searchItem.searchField.setAccessibilityLabel("搜索当前列表")
    foregroundObserver = NotificationCenter.default.addObserver(
      forName: NSApplication.didBecomeActiveNotification, object: nil, queue: .main
    ) { [weak self] _ in
      Task { @MainActor [weak self] in
        await self?.model.refresh()
        await self?.model.autoPullIfEnabled(reason: "foreground")
      }
    }
    polling = Task { [weak self] in
      guard let model = self?.model else { return }
      await model.load()
      await model.autoPullIfEnabled(reason: "startup")
      var backgroundTicks = 0
      var autoPullTicks = 0
      while !Task.isCancelled {
        try? await Task.sleep(nanoseconds: 2_000_000_000)
        guard !Task.isCancelled else { break }
        autoPullTicks += 1
        if NSApp?.isActive == true {
          backgroundTicks = 0
          await model.refresh()
        } else {
          backgroundTicks += 1
          if backgroundTicks >= 3 {
            backgroundTicks = 0
            await model.refresh()
          }
        }
        if autoPullTicks >= 30 {
          autoPullTicks = 0
          await model.autoPullIfEnabled(reason: "timer")
        }
      }
    }
  }
  func stop() {
    polling?.cancel()
    if let obs = foregroundObserver {
      NotificationCenter.default.removeObserver(obs)
      foregroundObserver = nil
    }
    model.coordinator.stop()
  }
  deinit {
    polling?.cancel()
    if let obs = foregroundObserver {
      NotificationCenter.default.removeObserver(obs)
    }
  }
  func toolbarAllowedItemIdentifiers(_ toolbar: NSToolbar) -> [NSToolbarItem.Identifier] {
    [
      .init("workdeck.sidebar"), .sidebarTrackingSeparator, .flexibleSpace,
      .init("workdeck.bot"),
      searchItem.itemIdentifier,
    ]
  }
  func toolbarDefaultItemIdentifiers(_ toolbar: NSToolbar) -> [NSToolbarItem.Identifier] {
    toolbarAllowedItemIdentifiers(toolbar)
  }
  func toolbar(
    _ toolbar: NSToolbar, itemForItemIdentifier id: NSToolbarItem.Identifier,
    willBeInsertedIntoToolbar flag: Bool
  ) -> NSToolbarItem? {
    if id == searchItem.itemIdentifier {
      searchItem.searchField.toolTip = "搜索当前列表中的待办、想法或任务 (⌘F)"
      return searchItem
    }
    if id == .init("workdeck.bot") {
      let item = NSToolbarItem(itemIdentifier: id)
      item.label = model.coordinator.botName
      item.toolTip = "打开或切回 \(model.coordinator.botName) 对话 (⌘J)"
      let button = NSButton(title: model.coordinator.botName, target: self, action: #selector(toggleBot))
      button.image = NSImage(systemSymbolName: "sparkles", accessibilityDescription: "主助手对话")
      button.imagePosition = .imageLeading
      button.bezelStyle = .texturedRounded
      button.font = .systemFont(ofSize: 12.5, weight: .medium)
      button.toolTip = "打开或切回 \(model.coordinator.botName) 对话 (⌘J)"
      button.setAccessibilityLabel("打开或切回 \(model.coordinator.botName) 对话")
      item.view = button
      return item
    }
    if id == .init("workdeck.sidebar") {
      let item = NSToolbarItem(itemIdentifier: id)
      item.label = "侧栏"
      item.toolTip = "折叠或展开左侧工作区栏"
      item.image = NSImage(systemSymbolName: "sidebar.left", accessibilityDescription: "折叠或展开左侧工作区栏")
      item.isBordered = true
      item.isNavigational = true
      item.target = self
      item.action = #selector(toggleSidebar(_:))
      return item
    }
    return nil
  }
  func controlTextDidChange(_ obj: Notification) {
    model.search = searchItem.searchField.stringValue
    model.chooseFirst()
  }
  @objc func toggleBot() { model.toggleCoordinatorChat() }
  @objc func findItems() { searchItem.beginSearchInteraction() }
  @objc func refreshWorkspace() {
    Task {
      await model.refresh()
      model.notify("工作区已刷新")
    }
  }
  @objc func newIdea() {
    searchItem.searchField.stringValue = ""
    model.navigate(.tray)
    model.captureTodo = false
    model.captureFocus += 1
  }
}
