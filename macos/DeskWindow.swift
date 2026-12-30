import AppKit
import Combine
import SwiftUI

@MainActor final class DeskWindow: NSSplitViewController, NSToolbarDelegate, NSSearchFieldDelegate {
  let model: WorkspaceModel
  private let searchItem = NSSearchToolbarItem(itemIdentifier: .init("workdeck.search"))
  private var searchSync: AnyCancellable?
  private var searchDebounce: Task<Void, Never>?
  private var polling: Task<Void, Never>?
  private var foregroundObserver: NSObjectProtocol?
  private var windowResizeObserver: NSObjectProtocol?
  private weak var attachedWindow: NSWindow?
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
    attachedWindow = window
    window.contentViewController = self
    let toolbar = NSToolbar(identifier: "WorkDeck.native")
    toolbar.delegate = self
    toolbar.displayMode = .iconOnly
    window.toolbarStyle = .unified
    window.toolbar = toolbar
    window.titleVisibility = .hidden
    window.setFrame(frame, display: true)
    searchSync = model.$search.removeDuplicates().sink { [weak self] text in
      guard let self else { return }
      if self.searchItem.searchField.stringValue != text {
        self.searchItem.searchField.stringValue = text
      }
      if text.isEmpty, let win = self.attachedWindow {
        self.updateSearchFieldCollapse(for: win)
      }
    }
    searchItem.preferredWidthForSearchField = 176
    searchItem.resignsFirstResponderWithCancel = true
    searchItem.searchField.placeholderString = "搜索…"
    searchItem.searchField.delegate = self
    searchItem.label = "搜索"
    searchItem.searchField.setAccessibilityLabel("搜索当前列表")
    windowResizeObserver = NotificationCenter.default.addObserver(
      forName: NSWindow.didResizeNotification, object: window, queue: .main
    ) { [weak self] note in
      Task { @MainActor [weak self] in
        if let win = note.object as? NSWindow {
          self?.updateSearchFieldCollapse(for: win)
        }
      }
    }
    updateSearchFieldCollapse(for: window)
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
    searchDebounce?.cancel()
    if let obs = foregroundObserver {
      NotificationCenter.default.removeObserver(obs)
      foregroundObserver = nil
    }
    if let obs = windowResizeObserver {
      NotificationCenter.default.removeObserver(obs)
      windowResizeObserver = nil
    }
    model.coordinator.stop()
  }
  deinit {
    polling?.cancel()
    searchDebounce?.cancel()
    if let obs = foregroundObserver {
      NotificationCenter.default.removeObserver(obs)
    }
    if let obs = windowResizeObserver {
      NotificationCenter.default.removeObserver(obs)
    }
  }
  private func updateSearchFieldCollapse(for window: NSWindow) {
    guard window.frame.width < 960, model.search.isEmpty else { return }
    if window.firstResponder !== searchItem.searchField.currentEditor() {
      searchItem.endSearchInteraction()
    }
  }
  func toolbarAllowedItemIdentifiers(_ toolbar: NSToolbar) -> [NSToolbarItem.Identifier] {
    [
      .init("workdeck.sidebar"), .sidebarTrackingSeparator, .flexibleSpace,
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
      searchItem.searchField.toolTip = "搜索标题、ID、负责人或正文 (⌘F)"
      return searchItem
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
    searchDebounce?.cancel()
    let text = searchItem.searchField.stringValue
    if text.isEmpty {
      model.search = ""
      model.chooseFirst()
      return
    }
    searchDebounce = Task { @MainActor [weak self] in
      try? await Task.sleep(nanoseconds: 150_000_000)
      guard !Task.isCancelled, let self else { return }
      self.model.search = text
      self.model.chooseFirst()
    }
  }
  func controlTextDidEndEditing(_ obj: Notification) {
    if let win = attachedWindow {
      updateSearchFieldCollapse(for: win)
    }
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
