import AppKit
import SwiftUI
import UserNotifications

struct WorkspaceLocation: Decodable {
  let root, data: String
}

@MainActor final class Desktop: NSObject, NSApplicationDelegate, NSWindowDelegate, UNUserNotificationCenterDelegate {
  private static let windowAutosaveName = NSWindow.FrameAutosaveName("WorkDeck.TrayWindow.v1")
  private var window: NSWindow!
  private var desk: DeskWindow?
  private var startRequest = 0
  private var worker: Process?
  private var parentPipe: Pipe?
  private var pendingOpenURLs: [URL] = []

  private var shouldPersistWindowFrame: Bool {
    ProcessInfo.processInfo.environment["WORKDECK_HOME"] == nil
  }

  private func clampToVisibleScreen(_ frame: NSRect, minSize: NSSize) -> NSRect {
    let screens = NSScreen.screens
    let targetScreen =
      screens.first(where: { $0.visibleFrame.intersects(frame) })
      ?? NSScreen.main
      ?? screens.first
    guard let visible = targetScreen?.visibleFrame else { return frame }
    let width = min(max(frame.width, minSize.width), visible.width)
    let height = min(max(frame.height, minSize.height), visible.height)
    let maxX = max(visible.minX, visible.maxX - width)
    let maxY = max(visible.minY, visible.maxY - height)
    let x = min(max(frame.origin.x, visible.minX), maxX)
    let y = min(max(frame.origin.y, visible.minY), maxY)
    return NSRect(x: x, y: y, width: width, height: height)
  }

  private func saveWindowFrame() {
    guard shouldPersistWindowFrame, let window else { return }
    window.saveFrame(usingName: Self.windowAutosaveName)
  }

  func applicationDidFinishLaunching(_ notification: Notification) {
    if Bundle.main.bundleIdentifier != nil {
      let center = UNUserNotificationCenter.current()
      center.delegate = self
      center.requestAuthorization(options: [.alert, .sound, .badge]) { _, _ in }
    }
    window = NSWindow(
      contentRect: NSRect(x: 0, y: 0, width: 1150, height: 765),
      styleMask: [.titled, .closable, .miniaturizable, .resizable],
      backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.title = "WorkDeck"
    window.minSize = NSSize(width: 780, height: 490)
    window.contentView = NSView()
    window.delegate = self
    if shouldPersistWindowFrame {
      if window.setFrameUsingName(Self.windowAutosaveName) {
        window.setFrame(clampToVisibleScreen(window.frame, minSize: window.minSize), display: false)
      } else {
        window.center()
      }
      window.setFrameAutosaveName(Self.windowAutosaveName)
    } else {
      window.center()
    }
    window.makeKeyAndOrderFront(nil)
    makeMenus()
    NSApp.activate(ignoringOtherApps: true)
    do {
      let env = ProcessInfo.processInfo.environment
      let support = FileManager.default.urls(
        for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent(
          "WorkDeck")
      let old = UserDefaults.standard.string(forKey: "workspace")
      if env["WORKDECK_HOME"] == nil, env["WORKDECK_CATALOG"] == nil,
        !FileManager.default.fileExists(atPath: support.appendingPathComponent("root.json").path),
        let old, old != support.appendingPathComponent("Workspace").path
      {
        try openRoot(URL(fileURLWithPath: old))
      } else {
        start(try location(["workspace.paths"]))
      }
    } catch { errorMessage(error.localizedDescription) }
  }

  private func makeMenus() {
    let bar = NSMenu()
    func menu(_ name: String) -> NSMenu {
      let item = NSMenuItem()
      bar.addItem(item)
      let result = NSMenu(title: name)
      item.submenu = result
      return result
    }
    let app = menu("WorkDeck")
    app.addItem(withTitle: "工作区设置…", action: #selector(settings), keyEquivalent: ",").target = self
    app.addItem(
      withTitle: "退出 WorkDeck", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
    let file = menu("文件")
    file.addItem(withTitle: "打开工作区…", action: #selector(chooseWorkspace), keyEquivalent: "o")
      .target = self
    file.addItem(withTitle: "在浏览器中打开", action: #selector(openInBrowser), keyEquivalent: "b")
      .target = self
    file.addItem(withTitle: "在 Finder 中显示工作区", action: #selector(reveal), keyEquivalent: "")
      .target = self
    file.addItem(withTitle: "导出工作区备份…", action: #selector(exportBackup), keyEquivalent: "").target =
      self
    file.addItem(withTitle: "恢复备份到新工作区…", action: #selector(restoreBackup), keyEquivalent: "")
      .target = self
    file.addItem(
      withTitle: "关闭窗口", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
    file.addItem(withTitle: "添加 Agent…", action: #selector(addAgent), keyEquivalent: "").target =
      self
    let edit = menu("编辑")
    file.addItem(withTitle: "记下想法", action: #selector(newIdea), keyEquivalent: "n").target = self
    edit.addItem(withTitle: "快速搜索", action: #selector(findItems), keyEquivalent: "k").target = self
    edit.addItem(withTitle: "查找", action: #selector(findItems), keyEquivalent: "f").target = self
    for (label, action, key) in [
      ("撤销", "undo:", "z"), ("剪切", "cut:", "x"), ("复制", "copy:", "c"), ("粘贴", "paste:", "v"),
      ("全选", "selectAll:", "a"), ("开始听写…", "startDictation:", ""),
    ] {
      edit.addItem(withTitle: label, action: NSSelectorFromString(action), keyEquivalent: key)
    }
    let view = menu("显示")
    view.addItem(withTitle: "与主助手对话", action: #selector(toggleBot), keyEquivalent: "j").target = self
    view.addItem(withTitle: "立即刷新", action: #selector(refreshWorkspace), keyEquivalent: "r").target = self
    let toggle = view.addItem(
      withTitle: "显示或隐藏侧栏", action: #selector(toggleSource), keyEquivalent: "s")
    toggle.keyEquivalentModifierMask = [.control, .command]
    toggle.target = self
    let windows = menu("窗口")
    windows.addItem(
      withTitle: "最小化", action: #selector(NSWindow.performMiniaturize(_:)), keyEquivalent: "m")
    windows.addItem(withTitle: "缩放", action: #selector(NSWindow.performZoom(_:)), keyEquivalent: "")
    NSApp.windowsMenu = windows
    NSApp.mainMenu = bar
  }

  @objc private func chooseWorkspace() {
    let panel = NSOpenPanel()
    panel.canChooseDirectories = true
    panel.canChooseFiles = false
    panel.canCreateDirectories = true
    panel.prompt = "打开工作区"
    panel.directoryURL = desk?.model.root
    if panel.runModal() == .OK, let url = panel.url {
      do { try openRoot(url) } catch { errorMessage(error.localizedDescription) }
    }
  }
  private func openRoot(_ url: URL) throws {
    start(try location(["workspace.use", "--path", url.path]))
  }
  @objc private func settings() { desk?.model.navigate(.settings) }
  @objc private func addAgent() { desk?.model.panel("registeragent") }
  @objc private func toggleSource() { desk?.toggleSidebar(nil) }
  @objc private func toggleBot() { desk?.toggleBot() }
  @objc private func refreshWorkspace() { desk?.refreshWorkspace() }
  @objc private func newIdea() { desk?.newIdea() }
  @objc private func findItems() { desk?.findItems() }
  @objc private func openInBrowser() {
    if let endpoint = desk?.model.api.endpoint { NSWorkspace.shared.open(endpoint) }
  }
  @objc private func reveal() {
    if let root = desk?.model.root { NSWorkspace.shared.open(root) }
  }

  private func location(_ args: [String]) throws -> WorkspaceLocation {
    try JSONDecoder().decode(WorkspaceLocation.self, from: runCLI(args))
  }
  @discardableResult private func runCLI(_ args: [String]) throws -> Data {
    guard let cli = Bundle.main.url(forAuxiliaryExecutable: "workdeck-cli") else {
      throw NSError(domain: "WorkDeck", code: 1, userInfo: [NSLocalizedDescriptionKey: "找不到内置 CLI"])
    }
    let p = Process()
    let errorPipe = Pipe()
    p.executableURL = cli
    p.arguments = args
    p.standardOutput = errorPipe
    p.standardError = errorPipe
    try p.run()
    let diagnostic = errorPipe.fileHandleForReading.readDataToEndOfFile()
    p.waitUntilExit()
    if p.terminationStatus != 0 {
      throw NSError(
        domain: "WorkDeck", code: Int(p.terminationStatus),
        userInfo: [NSLocalizedDescriptionKey: String(decoding: diagnostic, as: UTF8.self)])
    }
    return diagnostic
  }

  @objc private func exportBackup() {
    guard let workspace = desk?.model.directory else { return }
    let panel = NSSavePanel()
    panel.nameFieldStringValue =
      "WorkDeck-" + ISO8601DateFormatter().string(from: Date()).prefix(10) + ".zip"
    if panel.runModal() == .OK, let dest = panel.url {
      do {
        try runCLI(["--dir", workspace.path, "export", "--path", dest.path])
        NSWorkspace.shared.activateFileViewerSelecting([dest])
      } catch { errorMessage(error.localizedDescription) }
    }
  }

  @objc private func restoreBackup() {
    let source = NSOpenPanel()
    source.prompt = "选择备份"
    guard source.runModal() == .OK, let zip = source.url else { return }
    let target = NSOpenPanel()
    target.prompt = "恢复到空目录"
    target.canChooseFiles = false
    target.canChooseDirectories = true
    target.canCreateDirectories = true
    guard target.runModal() == .OK, let dest = target.url else { return }
    do {
      try runCLI(["--dir", dest.path, "init"])
      try runCLI(["--dir", dest.path, "import", "--path", zip.path])
      try openRoot(dest)
    } catch { errorMessage(error.localizedDescription) }
  }

  private func start(_ location: WorkspaceLocation) {
    startRequest += 1
    let request = startRequest
    guard let cli = Bundle.main.url(forAuxiliaryExecutable: "workdeck-cli") else {
      errorMessage("找不到内置 CLI，请重新构建 WorkDeck。")
      return
    }
    let child = Process()
    child.executableURL = cli
    child.arguments = [
      "serve", "--parent", "--dir", location.data, "--catalog-root", location.root,
    ]
    var env = ProcessInfo.processInfo.environment
    env["PATH"] = (env["PATH"] ?? "/usr/bin:/bin") + ":/opt/homebrew/bin:/usr/local/bin"
    child.environment = env
    let out = Pipe()
    let input = Pipe()
    let err = Pipe()
    child.standardOutput = out
    child.standardInput = input
    child.standardError = err
    do { try child.run() } catch {
      errorMessage(error.localizedDescription)
      return
    }
    DispatchQueue.global().async {
      let bytes = out.fileHandleForReading.availableData
      let address = String(decoding: bytes, as: UTF8.self).trimmingCharacters(
        in: .whitespacesAndNewlines)
      guard let endpoint = URL(string: address), endpoint.host == "127.0.0.1", endpoint.port != nil,
        endpoint.scheme == "http", endpoint.fragment != nil
      else {
        let diagnostic = String(
          decoding: err.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
        DispatchQueue.main.async {
          self.errorMessage(diagnostic.isEmpty ? "工作区服务未启动。" : diagnostic)
        }
        return
      }
      DispatchQueue.main.async {
        guard request == self.startRequest else {
          try? input.fileHandleForWriting.close()
          return
        }
        self.stop()
        if env["WORKDECK_HOME"] == nil, env["WORKDECK_CATALOG"] == nil {
          UserDefaults.standard.removeObject(forKey: "workspace")
        }
        self.worker = child
        self.parentPipe = input
        let desk = DeskWindow(
          model: WorkspaceModel(
            endpoint: endpoint, location: location, chooseRoot: self.chooseWorkspace))
        self.desk = desk
        desk.attach(to: self.window)
        if !self.pendingOpenURLs.isEmpty {
          let queued = self.pendingOpenURLs
          self.pendingOpenURLs.removeAll()
          Task { @MainActor in
            for url in queued {
              desk.model.handleDeepLink(url)
            }
          }
        }
      }
    }
  }

  private func errorMessage(_ text: String) {
    let alert = NSAlert()
    alert.messageText = "无法打开工作区"
    alert.informativeText = text
    alert.runModal()
  }
  private func stop() {
    NSApp?.dockTile.badgeLabel = nil
    desk?.stop()
    try? parentPipe?.fileHandleForWriting.close()
    parentPipe = nil
    if worker?.isRunning == true { worker?.terminate() }
    worker = nil
  }
  nonisolated func userNotificationCenter(
    _ center: UNUserNotificationCenter,
    didReceive response: UNNotificationResponse,
    withCompletionHandler completionHandler: @escaping () -> Void
  ) {
    let recordID = response.notification.request.content.userInfo["recordID"] as? String
    Task { @MainActor [weak self] in
      guard let self else { return }
      NSApp.activate(ignoringOtherApps: true)
      self.window?.makeKeyAndOrderFront(nil)
      if let recordID, let r = self.desk?.model.records.first(where: { $0.id == recordID }) {
        self.desk?.model.reveal(r)
      }
    }
    completionHandler()
  }

  nonisolated func userNotificationCenter(
    _ center: UNUserNotificationCenter,
    willPresent notification: UNNotification,
    withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
  ) {
    completionHandler([.banner, .sound])
  }

  func application(_ application: NSApplication, open urls: [URL]) {
    NSApp.activate(ignoringOtherApps: true)
    window?.makeKeyAndOrderFront(nil)
    guard let desk else {
      pendingOpenURLs.append(contentsOf: urls)
      return
    }
    for url in urls {
      desk.model.handleDeepLink(url)
    }
  }

  func windowDidResize(_ notification: Notification) { saveWindowFrame() }
  func windowDidMove(_ notification: Notification) { saveWindowFrame() }
  func windowWillClose(_ notification: Notification) { saveWindowFrame() }
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
  func applicationWillTerminate(_ notification: Notification) {
    saveWindowFrame()
    stop()
  }

}

@main enum WorkDeckApplication {
  @MainActor static func main() {
    if CommandLine.arguments.dropFirst().contains("serve") { exit(64) }
    let app = NSApplication.shared
    let desktop = Desktop()
    app.setActivationPolicy(.regular)
    app.delegate = desktop
    withExtendedLifetime(desktop) { app.run() }
  }
}
