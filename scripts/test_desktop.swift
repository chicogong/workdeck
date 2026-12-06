// Run from the repository root on a Mac with Accessibility enabled for the test host.
import AppKit
import ApplicationServices

struct Failure: LocalizedError {
    let errorDescription: String?
    init(_ text: String) { errorDescription = text }
}
func attribute(_ element: AXUIElement, _ key: String) -> CFTypeRef? {
    var value: CFTypeRef?
    return AXUIElementCopyAttributeValue(element, key as CFString, &value) == .success ? value : nil
}
func find(_ element: AXUIElement, role: String, label: String, depth: Int = 0) -> AXUIElement? {
    guard depth < 24 else { return nil }
    let name = ["AXTitle","AXValue","AXDescription"].compactMap { attribute(element,$0) as? String }.joined(separator: " ")
    if attribute(element,"AXRole") as? String == role && (label.isEmpty || name.contains(label)) { return element }
    for child in attribute(element,"AXChildren") as? [AXUIElement] ?? [] {
        if let match = find(child,role: role,label: label,depth: depth + 1) { return match }
    }
    return nil
}
func run() throws {
    guard AXIsProcessTrusted() else { throw Failure("需要测试宿主的辅助功能权限") }
    let fm = FileManager.default
    let appPath = ProcessInfo.processInfo.environment["WORKDECK_TEST_APP"] ?? fm.currentDirectoryPath + "/build/WorkDeck.app"
    let bundle = URL(fileURLWithPath:appPath).appendingPathComponent("Contents/MacOS")
    let temp = fm.temporaryDirectory.appendingPathComponent("workdeck-desktop-"+UUID().uuidString)
    try fm.createDirectory(at: temp,withIntermediateDirectories: true)
    defer { try? fm.removeItem(at: temp) }
    let p = Process()
    p.executableURL = bundle.appendingPathComponent("WorkDeck")
    p.environment = ProcessInfo.processInfo.environment.merging(["WORKDECK_HOME":temp.path,"WORKDECK_CATALOG":temp.path]) { _,new in new }
    try p.run()
    defer { if p.isRunning { p.terminate(); p.waitUntilExit() } }
    let ax = AXUIElementCreateApplication(p.processIdentifier)
    func wait(_ role: String,_ text: String = "") throws -> AXUIElement {
        let end = Date().addingTimeInterval(12)
        repeat {
            for w in attribute(ax,"AXWindows") as? [AXUIElement] ?? [] {
                if let result = find(w,role:role,label:text) { return result }
            }
            Thread.sleep(forTimeInterval: 0.15)
        } while Date() < end && p.isRunning
        throw Failure("未找到界面元素 \(role) \(text)")
    }
    func press(_ text: String) throws {
        guard AXUIElementPerformAction(try wait("AXButton",text),kAXPressAction as CFString) == .success else {throw Failure("无法点击 \(text)")}
    }
    _ = try wait("AXHeading","工作台")
    let input = try wait("AXTextArea")
    let sample = "从真实 Mac 窗口保存的测试想法"
    _ = AXUIElementSetAttributeValue(input,kAXFocusedAttribute as CFString,kCFBooleanTrue)
    guard AXUIElementSetAttributeValue(input,kAXValueAttribute as CFString,sample as CFString) == .success else {throw Failure("无法填写原始想法")}
    try press("记下")
    _ = try wait("AXButton",sample)
    let reader = Process(), pipe = Pipe()
    reader.executableURL = bundle.appendingPathComponent("workdeck-cli")
    reader.arguments = ["--dir",temp.path,"inbox","list"]
    reader.standardOutput = pipe
    try reader.run()
    let data = pipe.fileHandleForReading.readDataToEndOfFile()
    reader.waitUntilExit()
    let records = try JSONSerialization.jsonObject(with:data) as? [[String:Any]]
    guard reader.terminationStatus == 0, records?.first?["body"] as? String == sample else {throw Failure("内置 CLI 无法回读窗口保存的原文")}
    print("PASS · 打包应用启动、WebKit 窗口写入、内置 CLI 回读。")
}
do { try run() } catch { FileHandle.standardError.write(Data((error.localizedDescription+"\n").utf8)); exit(1) }
