import Foundation
import XCTest

@testable import WorkDeck

final class CodexChatTests: XCTestCase {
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
  @MainActor static func run(live: Bool) async throws {
    let fm = FileManager.default
    let base = fm.temporaryDirectory.appendingPathComponent("workdeck-chat-" + UUID().uuidString)
    try fm.createDirectory(at: base, withIntermediateDirectories: true)
    defer { try? fm.removeItem(at: base) }
    let dir = base.appendingPathComponent(".workdeck")
    try fm.createDirectory(at: dir, withIntermediateDirectories: true)
    let originalPath = ProcessInfo.processInfo.environment["PATH"] ?? "/usr/bin:/bin"
    defer { if !live { setenv("PATH", originalPath, 1) } }
    if !live {
      let fixture = URL(fileURLWithPath: fm.currentDirectoryPath).appendingPathComponent(
        "scripts/fixtures/chat-server.py")
      try fm.createSymbolicLink(
        at: base.appendingPathComponent("codex"), withDestinationURL: fixture)
      setenv(
        "PATH", base.path + ":" + (ProcessInfo.processInfo.environment["PATH"] ?? "/usr/bin:/bin"),
        1)
    }
    let chat = CoordinatorChat(directory: dir, root: base)
    defer { chat.stop() }
    let nonce = "Harbor-" + String(UUID().uuidString.prefix(6))
    chat.draft =
      live
      ? "Protocol smoke test. Reply only with \(nonce). Remember that word for my next message. Do not use tools."
      : "first"
    await chat.send()
    if !live {
      try await wait(chat) { chat.busy && chat.lines.last?.text == "检查" }
      try await wait(chat) { chat.busy && chat.lines.last?.detail == "sample" }
      try await wait(chat) { chat.busy && chat.lines.last?.text == "rep" }
      try check(
        chat.lines.filter { $0.kind == .summary }.map(\.text) == ["检查资料"],
        "summary delta reconciliation")
      try check(
        chat.lines.filter { $0.kind == .command }.map(\.detail) == ["sample index"],
        "tool output reconciliation")
    }
    try await wait(chat) { !chat.busy }
    try check(
      chat.lines.contains { $0.user }
        && chat.lines.last?.text.contains(live ? nonce : "reply 1") == true,
      "first reply or user history missing")
    let marker = dir.appendingPathComponent("coordinator-thread")
    let id = try String(contentsOf: marker, encoding: .utf8).trimmingCharacters(
      in: .whitespacesAndNewlines)
    try check(
      chat.desktopURL?.absoluteString == "codex://threads/" + id, "handoff opens a different thread"
    )
    if live { print("Live WorkDeck test thread " + id) }
    if !live {
      let secondWindow = CoordinatorChat(directory: dir, root: base)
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
    var firstHistory = chat.lines.map { $0.text }
    chat.stop()
    let fixtureFile = dir.appendingPathComponent("fixture-history.json")
    if !live {
      var fixture =
        try JSONSerialization.jsonObject(with: Data(contentsOf: fixtureFile))
        as! [String: RPCObject]
      try check(
        fixture[id]?["cwd"] as? String == base.resolvingSymlinksInPath().path, "wrong project")
      try check(fixture[id]?["name"] as? String == "WorkDeck · first", "missing searchable title")
      // Simulate another client's completed turn while WorkDeck is disconnected.
      let outside = "Reply from the desktop client"
      var turns = fixture[id]!["turns"] as! [RPCObject]
      turns.append([
        "id": "desktop-turn", "status": "completed",
        "items": [["type": "agentMessage", "id": "desktop-reply", "text": outside]],
      ])
      fixture[id]?["turns"] = turns
      try JSONSerialization.data(withJSONObject: fixture).write(to: fixtureFile)
      firstHistory.append(outside)
    }
    let resumed = CoordinatorChat(directory: dir, root: base)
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
        && resumed.lines.last?.text.contains(live ? nonce : "reply 7") == true,
      "follow-up lost context")
    if !live {
      let other = base.appendingPathComponent("other")
      try fm.createDirectory(at: other, withIntermediateDirectories: false)
      for file in ["coordinator-thread", "fixture-history.json"] {
        try fm.copyItem(
          at: dir.appendingPathComponent(file), to: other.appendingPathComponent(file))
      }
      let foreign = CoordinatorChat(directory: other, root: other)
      await foreign.restore()
      try check(
        foreign.error.contains("其他工作区") && foreign.lines.isEmpty, "foreign transcript restored")
      foreign.stop()
      resumed.stop()
      var fixture =
        try JSONSerialization.jsonObject(with: Data(contentsOf: fixtureFile))
        as! [String: RPCObject]
      fixture[id]?.removeValue(forKey: "threadSource")
      try JSONSerialization.data(withJSONObject: fixture).write(to: fixtureFile)
      await resumed.restore()
      try check(
        resumed.error.contains("其他工作区") && resumed.desktopURL == nil, "unrelated root chat accepted"
      )
      fixture[id]?["cwd"] = dir.resolvingSymlinksInPath().path
      try JSONSerialization.data(withJSONObject: fixture).write(to: fixtureFile)
      await resumed.restore()
      try check(
        resumed.error.isEmpty && resumed.desktopURL?.lastPathComponent == id,
        "legacy chat not restored")
      await resumed.newChat()
      try check(resumed.error.isEmpty && resumed.lines.isEmpty, "new chat did not open")
    }
    print(
      live
        ? "PASS live Codex: real reply, process restart, restored history and contextual follow-up"
        : "PASS Codex fixture: streaming, grant/deny, interrupt, single writer, resume and new chat"
    )
  }
  func testProtocol() async throws { try await Self.run(live: false) }
  func testLiveCodex() async throws {
    try XCTSkipUnless(ProcessInfo.processInfo.environment["WORKDECK_TEST_LIVE_CODEX"] == "1")
    try await Self.run(live: true)
  }
}
