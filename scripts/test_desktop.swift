// Run from the project on a Mac with Accessibility access for the test host.
import AppKit
import ApplicationServices

struct Failure: LocalizedError {
  let errorDescription: String?
  init(_ reason: String) { errorDescription = reason }
}
func attr(_ el: AXUIElement, _ key: String) -> CFTypeRef? {
  var v: CFTypeRef?
  return AXUIElementCopyAttributeValue(el, key as CFString, &v) == .success ? v : nil
}
func elements(
  _ el: AXUIElement, role: String, label: String = "", limit: Int = .max, depth: Int = 0
) -> [AXUIElement] {
  guard depth < 24, limit > 0 else { return [] }
  var found: [AXUIElement] = []
  if attr(el, "AXRole") as? String == role,
    label.isEmpty
      || ["AXDescription", "AXTitle", "AXValue"].contains(where: {
        (attr(el, $0) as? String)?.contains(label) == true
      })
  {
    found.append(el)
  }
  if found.count == limit { return found }
  for child in attr(el, "AXChildren") as? [AXUIElement] ?? [] {
    found += elements(child, role: role, label: label, limit: limit - found.count, depth: depth + 1)
    if found.count == limit { break }
  }
  return found
}
func frame(_ el: AXUIElement) throws -> CGRect {
  guard let axPos = attr(el, "AXPosition"), let axSize = attr(el, "AXSize") else {
    throw Failure("控件没有位置")
  }
  var pt = CGPoint.zero
  var size = CGSize.zero
  guard AXValueGetValue(axPos as! AXValue, .cgPoint, &pt),
    AXValueGetValue(axSize as! AXValue, .cgSize, &size)
  else { throw Failure("无法取得控件坐标") }
  return CGRect(origin: pt, size: size)
}
func mouse(_ type: CGEventType, _ point: CGPoint) {
  let e = CGEvent(
    mouseEventSource: nil, mouseType: type, mouseCursorPosition: point, mouseButton: .left)
  e?.post(tap: .cghidEventTap)
}
func drag(_ from: CGPoint, _ to: CGPoint) {
  mouse(.mouseMoved, from)
  Thread.sleep(forTimeInterval: 0.08)
  mouse(.leftMouseDown, from)
  Thread.sleep(forTimeInterval: 0.18)
  for i in 1...25 {
    let t = CGFloat(i) / 25
    mouse(
      .leftMouseDragged, CGPoint(x: from.x + (to.x - from.x) * t, y: from.y + (to.y - from.y) * t))
    Thread.sleep(forTimeInterval: 0.026)
  }
  Thread.sleep(forTimeInterval: 0.20)
  mouse(.leftMouseUp, to)
}
extension CGRect {
  var middle: CGPoint { CGPoint(x: midX, y: midY) }
}
// A separate AppKit process supplies real pasteboard drags without opening Finder
// or interacting with the user's files, clipboard, or other application windows.
final class ExternalSource: NSView, NSDraggingSource {
  let payload: NSPasteboardWriting
  init(frame: NSRect, payload: NSPasteboardWriting) {
    self.payload = payload
    super.init(frame: frame)
    wantsLayer = true
    layer?.backgroundColor = NSColor.systemTeal.cgColor
  }
  required init?(coder: NSCoder) { fatalError() }
  override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
  override func mouseDown(with event: NSEvent) {
    guard let move = window?.nextEvent(matching: [.leftMouseDragged, .leftMouseUp]),
      move.type == .leftMouseDragged
    else { return }
    let drag = NSDraggingItem(pasteboardWriter: payload)
    drag.setDraggingFrame(
      bounds, contents: NSImage(systemSymbolName: "doc", accessibilityDescription: nil)!)
    beginDraggingSession(with: [drag], event: move, source: self)
  }
  func draggingSession(
    _ session: NSDraggingSession, sourceOperationMaskFor context: NSDraggingContext
  ) -> NSDragOperation { .copy }
}
func runSource() {
  let args = CommandLine.arguments
  let app = NSApplication.shared
  app.setActivationPolicy(.accessory)
  let x = Double(args[2])!
  let y = Double(args[3])!
  let h = CGFloat(32)
  let rect = NSRect(x: x, y: NSScreen.screens[0].frame.maxY - y - h, width: 144, height: h)
  let w = NSPanel(
    contentRect: rect, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered,
    defer: false)
  w.level = .floating
  w.hidesOnDeactivate = false
  let items: [NSPasteboardWriting] = [
    "外部拖入的一句话" as NSString, NSURL(string: "https://example.com/workdeck-review")!,
    NSURL(fileURLWithPath: args[4]),
  ]
  for (i, v) in items.enumerated() {
    w.contentView?.addSubview(
      ExternalSource(frame: NSRect(x: i * 48, y: 0, width: 47, height: 32), payload: v))
  }
  w.orderFrontRegardless()
  w.display()
  FileHandle.standardOutput.write(Data("ready\n".utf8))
  withExtendedLifetime(w) { app.run() }
}

func run() throws {
  guard AXIsProcessTrusted() else { throw Failure("测试宿主需要辅助功能权限") }
  let fm = FileManager.default
  let appPath =
    ProcessInfo.processInfo.environment["WORKDECK_TEST_APP"] ?? fm.currentDirectoryPath
    + "/build/WorkDeck.app"
  let mac = URL(fileURLWithPath: appPath).appendingPathComponent("Contents/MacOS")
  let temp = fm.temporaryDirectory.appendingPathComponent("workdeck-native-" + UUID().uuidString)
  try fm.createDirectory(at: temp, withIntermediateDirectories: true)
  defer { try? fm.removeItem(at: temp) }
  let env = ProcessInfo.processInfo.environment.merging([
    "WORKDECK_HOME": temp.path, "WORKDECK_CATALOG": temp.path,
  ]) { _, b in b }
  @discardableResult func cli(_ args: String...) throws -> Any {
    let p = Process()
    let pipe = Pipe()
    p.executableURL = mac.appendingPathComponent("workdeck-cli")
    p.arguments = args
    p.environment = env
    p.standardOutput = pipe
    try p.run()
    let data = pipe.fileHandleForReading.readDataToEndOfFile()
    p.waitUntilExit()
    guard p.terminationStatus == 0 else { throw Failure("CLI 失败 \(args.first ?? "")") }
    return (try? JSONSerialization.jsonObject(with: data)) ?? NSNull()
  }
  try cli("init")
  try cli("todo.add", "--body", "查看交付入口")
  try cli("todo.add", "--body", "核对产品范围")
  let t =
    try cli("add", "--title", "交付待验收", "--body", "检查窗口", "--criterion", "窗口可读") as! [String: Any]
  let id = t["id"] as! String
  try cli("ready", id, "--actor", "human")
  try cli("claim", id, "--actor", "tester")
  try cli("check", id, "--actor", "tester", "--index", "1")
  try cli(
    "report", id, "--actor", "tester", "--note", "已交付", "--evidence", "窗口记录", "--steps", "检查结果")
  try cli("poll", "--actor", "tester")
  let fixture = URL(fileURLWithPath: fm.currentDirectoryPath).appendingPathComponent(
    "scripts/fixtures/chat-server.py")
  try fm.createSymbolicLink(at: temp.appendingPathComponent("codex"), withDestinationURL: fixture)
  let model = Process()
  if let realAgent = env["WORKDECK_TEST_OPENCODE"] {
    let ready = Pipe()
    model.executableURL = URL(fileURLWithPath: "/usr/bin/python3")
    model.arguments = [
      fixture.deletingLastPathComponent().appendingPathComponent("opencode-model.py").path,
      temp.path, temp.appendingPathComponent("opencode").path,
      temp.appendingPathComponent("account").path, realAgent,
    ]
    model.standardOutput = ready
    try model.run()
    guard !ready.fileHandleForReading.availableData.isEmpty else { throw Failure("测试模型未启动") }
  }
  defer {
    if model.isRunning {
      model.terminate()
      model.waitUntilExit()
    }
  }
  let app = Process()
  app.executableURL = mac.appendingPathComponent("WorkDeck")
  app.environment = env.merging([
    "WORKDECK_TEST_DELTA_DELAY": "1.5", "PATH": temp.path + ":" + (env["PATH"] ?? "/usr/bin:/bin"),
  ]) {
    _, new in new
  }
  try app.run()
  defer {
    if app.isRunning {
      app.terminate()
      app.waitUntilExit()
    }
  }
  let ax = AXUIElementCreateApplication(app.processIdentifier)
  let originalCursor = CGEvent(source: nil)?.location
  defer { if let point = originalCursor { CGWarpMouseCursorPosition(point) } }
  func wait(_ role: String, _ label: String = "", index: Int = 0, alternative: String? = nil) throws
    -> AXUIElement
  {
    let end = Date().addingTimeInterval(25)
    repeat {
      for w in attr(ax, "AXWindows") as? [AXUIElement] ?? [] {
        let hits = [role, alternative].compactMap { $0 }.flatMap {
          elements(w, role: $0, label: label, limit: index + 1)
        }
        if hits.indices.contains(index) { return hits[index] }
      }
      Thread.sleep(forTimeInterval: 0.10)
    } while Date() < end && app.isRunning
    let controls = (attr(ax, "AXWindows") as? [AXUIElement] ?? []).flatMap { window in
      (elements(window, role: "AXButton") + elements(window, role: "AXStaticText")).compactMap {
        attr($0, "AXTitle") as? String ?? attr($0, "AXValue") as? String ?? attr(
          $0, "AXDescription") as? String
      }
    }
    let windows = (attr(ax, "AXWindows") as? [AXUIElement] ?? []).count
    let info = app.isRunning ? "running, windows=\(windows)" : "terminated \(app.terminationStatus)"
    throw Failure(
      "未找到 \(role) \(label) (\(info)) · " + controls.suffix(20).joined(separator: " / "))
  }
  func until(_ name: String, _ verify: () throws -> Bool) throws {
    let end = Date().addingTimeInterval(5)
    repeat {
      if try verify() { return }
      Thread.sleep(forTimeInterval: 0.13)
    } while Date() < end
    throw Failure(name)
  }
  func click(_ el: AXUIElement) throws {
    // The external drag source or a web editor can still own the key window.
    if NSWorkspace.shared.frontmostApplication?.processIdentifier != app.processIdentifier {
      _ = NSRunningApplication(processIdentifier: app.processIdentifier)?.activate(options: [
        .activateAllWindows
      ])
      try until("测试窗口未激活") {
        NSWorkspace.shared.frontmostApplication?.processIdentifier == app.processIdentifier
      }
    }
    let p = try frame(el).middle
    mouse(.mouseMoved, p)
    mouse(.leftMouseDown, p)
    mouse(.leftMouseUp, p)
  }
  func press(_ text: String) throws {
    guard
      AXUIElementPerformAction(try wait("AXButton", text), kAXPressAction as CFString) == .success
    else { throw Failure(text) }
  }
  func selectCoordinator() throws {
    let outline = try wait("AXOutline")
    guard
      let row = elements(outline, role: "AXRow").first(where: {
        !elements($0, role: "AXStaticText", label: "主 Agent", limit: 1).isEmpty
      })
    else { throw Failure("侧栏缺少主 Agent") }
    let result = AXUIElementSetAttributeValue(
      outline, kAXSelectedRowsAttribute as CFString, [row] as CFArray)
    if result != .success { try click(row) }
    _ = try wait("AXButton", "发送")
  }
  func records() throws -> [[String: Any]] {
    let b = try cli("brief") as! [String: Any]
    return b["records"] as! [[String: Any]]
  }
  func checkChat() throws {
    func sendMessage(_ text: String) throws {
      _ = try wait("AXButton", "发送")
      let entry =
        try wait("AXTextArea", "给主 Agent 发消息", alternative: "AXTextField")
      _ = AXUIElementSetAttributeValue(entry, kAXFocusedAttribute as CFString, kCFBooleanTrue)
      guard
        AXUIElementSetAttributeValue(entry, kAXValueAttribute as CFString, text as CFString)
          == .success
      else { throw Failure("聊天框无法输入") }
      let send = try wait("AXButton", "发送")
      try until("发送按钮未启用") { attr(send, "AXEnabled") as? Bool == true }
      try press("发送")
    }
    try sendMessage("first")
    let partial = try wait("AXStaticText", "rep")
    guard attr(partial, "AXValue") as? String == "rep" else {
      throw Failure("正文尚未完成时未看到流式增量")
    }
    _ = try wait("AXStaticText", "reply 1")
    _ = try wait("AXStaticText", "检查资料")
    _ = try wait("AXStaticText", "workdeck catalog")
    _ = try wait("AXButton", "在 Codex 打开")
    try sendMessage("command")
    try press("允许一次")
    _ = try wait("AXStaticText", "accept")
    try sendMessage("file")
    try press("拒绝")
    _ = try wait("AXStaticText", "decline")

    func chooseProvider(_ name: String) throws {
      let picker = try wait("AXPopUpButton", "对话工具")
      guard AXUIElementPerformAction(picker, kAXPressAction as CFString) == .success else {
        throw Failure("无法打开对话工具菜单")
      }
      try until("菜单缺少 " + name) {
        let item =
          elements(picker, role: "AXMenuItem", label: name, limit: 1).first
          ?? elements(ax, role: "AXMenuItem", label: name, limit: 1).first
        guard let item else { return false }
        return AXUIElementPerformAction(item, kAXPressAction as CFString) == .success
      }
    }
    try chooseProvider("OpenCode")
    _ = try wait("AXStaticText", "OpenCode 使用本机")
    if model.isRunning {
      try sendMessage("REMEMBER_seashell")
      _ = try wait("AXStaticText", "hello from fixture")
      try sendMessage("CHECK_PERMISSION")
      try press("取消请求")
      _ = try wait("AXButton", "发送")
      guard !fm.fileExists(atPath: temp.appendingPathComponent("approved-fixture.txt").path) else {
        throw Failure("取消后仍执行了工具")
      }
    }
    try chooseProvider("Codex")
    _ = try wait("AXButton", "在 Codex 打开")
    _ = try wait("AXStaticText", "decline")
  }
  _ = try wait("AXTable", "工作清单")
  _ = NSRunningApplication(processIdentifier: app.processIdentifier)?.activate(options: [
    .activateAllWindows
  ])
  try until("测试窗口未激活") {
    NSWorkspace.shared.frontmostApplication?.processIdentifier == app.processIdentifier
  }
  Thread.sleep(forTimeInterval: 0.4)
  if CommandLine.arguments.contains("--chat-only") {
    try selectCoordinator()
    try checkChat()
    print("PASS · 原生主 Agent 窗口发送、连续对话、批准和拒绝。")
    return
  }
  if let window = (attr(ax, "AXWindows") as? [AXUIElement])?.first {
    let rect = try frame(window)
    let grip = CGPoint(x: rect.minX + rect.width * 0.4, y: rect.minY + 18)
    drag(grip, CGPoint(x: grip.x + 25, y: grip.y + 15))
    try until("系统标题栏未移动窗口") { abs(try frame(window).minX - rect.minX) > 12 }
  }
  let input = try wait("AXTextField", "快速记录")
  _ = AXUIElementSetAttributeValue(input, kAXFocusedAttribute as CFString, kCFBooleanTrue)
  let sample = "测试一条可拖动的想法"
  guard
    AXUIElementSetAttributeValue(input, kAXValueAttribute as CFString, sample as CFString)
      == .success
  else { throw Failure("快速记录无法输入") }
  try press("记下")
  let idea = try wait("AXCell", sample)
  let ideaID = try records().first { $0["state"] as? String == "inbox" }?["id"] as? String
  guard let ideaID else { throw Failure("CLI 未读到原文") }
  try drag(frame(idea).middle, frame(wait("AXCell", "个人待办")).middle)
  try until("拖入待办后没有来源链接") { try records().contains { ($0["source"] as? [String]) == [ideaID] } }
  let a = try frame(wait("AXCell", "查看交付入口"))
  let b = try frame(wait("AXCell", "核对产品范围"))
  drag(a.middle, CGPoint(x: b.midX, y: b.minY + 3))
  try until("拖动顺序没有写入 Markdown") {
    let list = try records().filter { $0["state"] as? String == "todo" }
    let a = list.first { $0["title"] as? String == "查看交付入口" }?["order"] as? Int
    let b = list.first { $0["title"] as? String == "核对产品范围" }?["order"] as? Int
    return a != nil && b != nil && a! < b!
  }
  let check = try wait("AXCheckBox", "查看交付入口")
  guard AXUIElementPerformAction(check, kAXPressAction as CFString) == .success else {
    throw Failure("个人待办复选框不可操作")
  }
  try until("勾选后完成状态未写入") {
    try records().contains {
      $0["title"] as? String == "查看交付入口" && $0["state"] as? String == "completed"
    }
  }
  let divider = try wait("AXSplitter", index: 1)
  let center = try frame(divider).middle
  drag(center, CGPoint(x: center.x + 44, y: center.y))
  try until("分隔线未移动") { abs(try frame(divider).midX - center.x) > 15 }
  let table = try frame(wait("AXTable", "工作清单"))
  let sourcePoint = CGPoint(x: table.maxX + 28, y: table.minY + 60)
  let file = temp.appendingPathComponent("参考.md")
  let original = Data("fixture".utf8)
  try original.write(to: file)
  let helper = Process()
  let ready = Pipe()
  helper.executableURL = URL(fileURLWithPath: "/usr/bin/swift")
  helper.arguments = [
    #filePath, "--drag-source", String(Double(sourcePoint.x)), String(Double(sourcePoint.y)),
    file.path,
  ]
  helper.standardOutput = ready
  try helper.run()
  defer {
    if helper.isRunning {
      helper.terminate()
      helper.waitUntilExit()
    }
  }
  guard !ready.fileHandleForReading.availableData.isEmpty else { throw Failure("外部拖入夹具未启动") }
  let expected = ["外部拖入的一句话", "https://example.com/workdeck-review", file.absoluteString]
  for (index, body) in expected.enumerated() {
    drag(CGPoint(x: sourcePoint.x + CGFloat(index * 48 + 20), y: sourcePoint.y + 15), table.middle)
    try until("外部拖入没有记录 " + body) { try records().contains { $0["body"] as? String == body } }
  }
  guard try Data(contentsOf: file) == original else { throw Failure("原始文件发生变化") }
  helper.terminate()
  helper.waitUntilExit()
  let decision = try wait("AXCell", "交付待验收")
  try click(decision)
  try press("验收通过")
  try until("验收未写入") { try (cli("show", id) as? [String: Any])?["state"] as? String == "done" }
  let sidebar = try wait("AXOutline")
  guard let products = elements(sidebar, role: "AXStaticText", label: "产品").first else {
    throw Failure("缺少产品入口")
  }
  try click(products)
  try press("阅读产品蓝图")
  _ = try wait("AXHeading", "面向谁")
  try press("返回")
  try press("编辑档案")
  let step = try wait("AXTextField", "下一步")
  _ = AXUIElementSetAttributeValue(step, kAXFocusedAttribute as CFString, kCFBooleanTrue)
  guard
    AXUIElementSetAttributeValue(step, kAXValueAttribute as CFString, "实际测试编辑器回写" as CFString)
      == .success
  else { throw Failure("无法编辑产品下一步") }
  try press("保存")
  try until("产品修改未回读") { try records().contains { $0["nextStep"] as? String == "实际测试编辑器回写" } }
  _ = try wait("AXStaticText", "实际测试编辑器回写")
  try selectCoordinator()
  try checkChat()
  let workList = try wait("AXTable", "工作清单")
  guard elements(workList, role: "AXCell", label: "产品目录").isEmpty else {
    throw Failure("选择主 Agent 后仍显示产品目录")
  }
  _ = try wait("AXCell", "待整理想法")
  try click(wait("AXStaticText", "tester"))
  _ = try wait("AXButton", "复制定时任务指令")
  _ = try wait("AXCell", "交付待验收")
  try click(wait("AXCell", "交付待验收"))
  _ = try wait("AXButton", "重新打开")
  try press("Agent 对话")
  _ = try wait("AXStaticText", "上次检查任务池")
  guard let window = (attr(ax, "AXWindows") as? [AXUIElement])?.first,
    elements(window, role: "AXStaticText", label: "尚无检查记录").isEmpty
  else { throw Failure("执行者检查时间未显示") }
  try press("工作区设置")
  _ = try wait("AXStaticText", temp.path)
  try press("重新扫描工作区")
  _ = try wait("AXStaticText", "已更新资料库")
  try click(wait("AXCell", "Skill 与工作流程"))
  _ = try wait("AXStaticText", "未安装")
  try press("阅读工作流程")
  _ = try wait("AXHeading", "从想法到验收")
  try press("返回")
  try press("阅读随包 Skill")
  _ = try wait("AXHeading", "workspace-coordinator")
  try press("返回")
  try click(products)
  _ = try wait("AXCell", "产品目录")
  print("PASS · 原生输入回读、想法拖成待办、待办排序、分栏与外部拖入、验收、同页蓝图、主 Agent 对话和审批。")
}
if CommandLine.arguments.dropFirst().first == "--drag-source" {
  runSource()
  exit(0)
}
do { try run() } catch {
  FileHandle.standardError.write(Data((error.localizedDescription + "\n").utf8))
  exit(1)
}
