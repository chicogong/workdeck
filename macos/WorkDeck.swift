import AppKit
import WebKit

final class Desktop: NSObject, NSApplicationDelegate, WKNavigationDelegate, WKUIDelegate {
    private var window: NSWindow!
    private var web: WKWebView!
    private var worker: Process?
    private var parentPipe: Pipe?
    private var origin: URL?
    private var workspace: URL?

    func applicationDidFinishLaunching(_ notification: Notification) {
        let configuration = WKWebViewConfiguration()
        configuration.websiteDataStore = .nonPersistent()
        web = WKWebView(frame: .zero, configuration: configuration)
        web.navigationDelegate = self
        web.uiDelegate = self
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1150, height: 765),
                          styleMask: [.titled, .closable, .miniaturizable, .resizable],
                          backing: .buffered, defer: false)
        window.title = "WorkDeck"
        window.minSize = NSSize(width: 730, height: 500)
        window.contentView = web
        window.center()
        window.setFrameAutosaveName("WorkDeck.Main")
        window.makeKeyAndOrderFront(nil)
        makeMenus()
        NSApp.activate(ignoringOtherApps: true)
        let configured = ProcessInfo.processInfo.environment["WORKDECK_HOME"]
            ?? UserDefaults.standard.string(forKey: "workspace")
        let initial = configured.map { URL(fileURLWithPath: $0) }
            ?? FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
                .appendingPathComponent("WorkDeck/Workspace")
        start(initial)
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
        app.addItem(withTitle: "退出 WorkDeck", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        let file = menu("文件")
        file.addItem(withTitle: "打开工作区…", action: #selector(chooseWorkspace), keyEquivalent: "o").target = self
        file.addItem(withTitle: "在 Finder 中显示工作区", action: #selector(reveal), keyEquivalent: "").target = self
        file.addItem(withTitle: "导出工作区备份…", action: #selector(exportBackup), keyEquivalent: "").target = self
        file.addItem(withTitle: "恢复备份到新工作区…", action: #selector(restoreBackup), keyEquivalent: "").target = self
        file.addItem(withTitle: "关闭窗口", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        let edit = menu("编辑")
        for (label, action, key) in [("撤销","undo:","z"),("剪切","cut:","x"),("复制","copy:","c"),("粘贴","paste:","v"),("全选","selectAll:","a"),("开始听写…","startDictation:","")] {
            edit.addItem(withTitle: label, action: NSSelectorFromString(action), keyEquivalent: key)
        }
        NSApp.mainMenu = bar
    }

    @objc private func chooseWorkspace() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.canCreateDirectories = true
        panel.prompt = "打开工作区"
        if panel.runModal() == .OK, let url = panel.url { start(url) }
    }
    @objc private func reveal() {
        if let workspace { NSWorkspace.shared.open(workspace) }
    }

    private func runCLI(_ args: [String]) throws {
        guard let cli = Bundle.main.url(forAuxiliaryExecutable: "workdeck-cli") else {
            throw NSError(domain: "WorkDeck", code: 1, userInfo: [NSLocalizedDescriptionKey: "找不到内置 CLI"])
        }
        let p = Process(), errorPipe = Pipe()
        p.executableURL = cli
        p.arguments = args
        p.standardOutput = FileHandle.nullDevice
        p.standardError = errorPipe
        try p.run()
        let diagnostic = errorPipe.fileHandleForReading.readDataToEndOfFile()
        p.waitUntilExit()
        if p.terminationStatus != 0 {
            throw NSError(domain: "WorkDeck", code: Int(p.terminationStatus),
                          userInfo: [NSLocalizedDescriptionKey: String(decoding: diagnostic, as: UTF8.self)])
        }
    }

    @objc private func exportBackup() {
        guard let workspace else { return }
        let panel = NSSavePanel()
        panel.nameFieldStringValue = "WorkDeck-" + ISO8601DateFormatter().string(from: Date()).prefix(10) + ".zip"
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
            start(dest)
        } catch { errorMessage(error.localizedDescription) }
    }

    private func start(_ url: URL) {
        guard let cli = Bundle.main.url(forAuxiliaryExecutable: "workdeck-cli") else {
            errorMessage("找不到内置 CLI，请重新构建 WorkDeck。"); return
        }
        let child = Process()
        child.executableURL = cli
        child.arguments = ["serve", "--parent", "--dir", url.path]
        var env = ProcessInfo.processInfo.environment
        env["PATH"] = (env["PATH"] ?? "/usr/bin:/bin") + ":/opt/homebrew/bin:/usr/local/bin"
        child.environment = env
        let out = Pipe(), input = Pipe(), err = Pipe()
        child.standardOutput = out
        child.standardInput = input
        child.standardError = err
        do { try child.run() } catch { errorMessage(error.localizedDescription); return }
        DispatchQueue.global().async {
            let bytes = out.fileHandleForReading.availableData
            let address = String(decoding: bytes, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
            guard let endpoint = URL(string: address), endpoint.host == "127.0.0.1", endpoint.port != nil,
                  endpoint.scheme == "http", endpoint.fragment != nil else {
                let diagnostic = String(decoding: err.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
                DispatchQueue.main.async { self.errorMessage(diagnostic.isEmpty ? "工作区服务未启动。" : diagnostic) }
                return
            }
            DispatchQueue.main.async {
                self.stop()
                self.worker = child
                self.parentPipe = input
                self.workspace = url
                self.origin = endpoint
                if ProcessInfo.processInfo.environment["WORKDECK_HOME"] == nil {
                    UserDefaults.standard.set(url.path, forKey: "workspace")
                }
                self.web.load(URLRequest(url: endpoint))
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
        try? parentPipe?.fileHandleForWriting.close()
        parentPipe = nil
        if worker?.isRunning == true { worker?.terminate() }
        worker = nil
    }
    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
    func applicationWillTerminate(_ notification: Notification) { stop() }

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let url = action.request.url else { decisionHandler(.cancel); return }
        if url.scheme == origin?.scheme && url.host == origin?.host && url.port == origin?.port {
            decisionHandler(.allow)
        } else {
            if action.navigationType == .linkActivated && url.scheme == "https" { NSWorkspace.shared.open(url) }
            decisionHandler(.cancel)
        }
    }
    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                 for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if action.navigationType == .linkActivated, let url = action.request.url, url.scheme == "https" {
            NSWorkspace.shared.open(url)
        }
        return nil
    }
}

// Fail closed if a malformed bundle ever routes a CLI request back to the app.
if CommandLine.arguments.dropFirst().contains("serve") { exit(64) }
let app = NSApplication.shared
let desktop = Desktop()
app.setActivationPolicy(.regular)
app.delegate = desktop
app.run()
