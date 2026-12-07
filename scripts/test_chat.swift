import Darwin
// Compile alongside CodexConnection.swift and CoordinatorChat.swift.
// With --live, only two synthetic messages are sent through the installed Codex CLI.
import Foundation

@main struct ChatCheck {
  @MainActor static func wait(_ chat: CoordinatorChat, until condition: () -> Bool) async throws {
    let deadline = Date().addingTimeInterval(120)
    while !condition() {
      if !chat.error.isEmpty { throw ChatFailure(chat.error) }
      if Date() > deadline { throw ChatFailure("timeout: " + chat.status) }
      try await Task.sleep(nanoseconds: 20_000_000)
    }
    if !chat.error.isEmpty { throw ChatFailure(chat.error) }
  }
  static func check(_ value: Bool, _ reason: String) throws {
    if !value { throw ChatFailure(reason) }
  }
  @MainActor static func run() async throws {
    let live = CommandLine.arguments.contains("--live")
    let fm = FileManager.default
    let base = fm.temporaryDirectory.appendingPathComponent("workdeck-chat-" + UUID().uuidString)
    try fm.createDirectory(at: base, withIntermediateDirectories: true)
    defer { try? fm.removeItem(at: base) }
    let dir = base.appendingPathComponent("data")
    try fm.createDirectory(at: dir, withIntermediateDirectories: true)
    if !live {
      let fixture = URL(fileURLWithPath: fm.currentDirectoryPath).appendingPathComponent(
        "scripts/fixtures/chat-server.py")
      try fm.createSymbolicLink(
        at: base.appendingPathComponent("codex"), withDestinationURL: fixture)
      setenv(
        "PATH", base.path + ":" + (ProcessInfo.processInfo.environment["PATH"] ?? "/usr/bin:/bin"),
        1)
    }
    let chat = CoordinatorChat(directory: dir)
    defer { chat.stop() }
    let nonce = "Harbor-" + String(UUID().uuidString.prefix(6))
    chat.draft =
      live
      ? "Protocol smoke test. Reply only with \(nonce). Remember that word for my next message. Do not use tools."
      : "first"
    await chat.send()
    if !live { try await wait(chat) { chat.busy && chat.lines.last?.text == "rep" } }
    try await wait(chat) { !chat.busy }
    try check(
      chat.lines.contains { $0.user }
        && chat.lines.last?.text.contains(live ? nonce : "reply 1") == true,
      "first reply or user history missing")
    if !live {
      let secondWindow = CoordinatorChat(directory: dir)
      await secondWindow.restore()
      try check(secondWindow.error.contains("另一个工作台"), "duplicate writer allowed")
      secondWindow.stop()
      for action in ["command", "file", "permissions"] {
        chat.draft = action
        await chat.send()
        try await wait(chat) { !chat.approvals.isEmpty }
        chat.decide(chat.approvals[0], allow: action == "command")
        try await wait(chat) { !chat.busy }
        try check(
          chat.lines.last?.text
            == (action == "command" ? "accept" : action == "file" ? "decline" : "declined"),
          "approval mismatch")
      }
      chat.draft = "interrupt"
      await chat.send()
      try await wait(chat) { chat.turnID != nil }
      await chat.interrupt()
      try await wait(chat) { !chat.busy }
    }
    let firstHistory = chat.lines.map { $0.text }
    chat.stop()
    let resumed = CoordinatorChat(directory: dir)
    defer { resumed.stop() }
    await resumed.restore()
    try check(resumed.error.isEmpty, "resume: " + resumed.error)
    try check(resumed.lines.map { $0.text } == firstHistory, "restored transcript differs")
    resumed.draft =
      live
      ? "What word did I ask you to remember? Reply only with the word. Do not use tools." : "next"
    await resumed.send()
    try await wait(resumed) { !resumed.busy }
    try check(
      resumed.lines.count > firstHistory.count
        && resumed.lines.last?.text.contains(live ? nonce : "reply 6") == true,
      "follow-up lost context")
    if !live {
      let other = base.appendingPathComponent("other")
      try fm.createDirectory(at: other, withIntermediateDirectories: false)
      for file in ["coordinator-thread", "fixture-history.json"] {
        try fm.copyItem(at: dir.appendingPathComponent(file), to: other.appendingPathComponent(file))
      }
      let foreign = CoordinatorChat(directory: other)
      await foreign.restore()
      try check(foreign.error.contains("其他工作区") && foreign.lines.isEmpty, "foreign transcript restored")
      foreign.stop()
      await resumed.newChat()
      try check(resumed.error.isEmpty && resumed.lines.isEmpty, "new chat did not open")
    }
    print(
      live
        ? "PASS live Codex: real reply, process restart, restored history and contextual follow-up"
        : "PASS Codex fixture: streaming, grant/deny, interrupt, single writer, resume and new chat"
    )
  }
  static func main() async {
    do { try await run() } catch {
      fputs("FAIL: " + error.localizedDescription + "\n", stderr)
      exit(1)
    }
  }
}
