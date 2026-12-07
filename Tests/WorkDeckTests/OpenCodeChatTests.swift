import Foundation
import XCTest

@testable import WorkDeck

@MainActor final class OpenCodeChatTests: XCTestCase {
  func wait(_ chat: CoordinatorChat, for condition: () -> Bool) async throws {
    let deadline = Date().addingTimeInterval(35)
    while !condition() {
      if !chat.error.isEmpty { throw ChatFailure(chat.error) }
      if Date() > deadline {
        throw ChatFailure(
          "Timed out: " + chat.status + " rows="
            + String(describing: chat.lines.map { ($0.kind.rawValue, $0.text.prefix(45)) }))
      }
      try await Task.sleep(nanoseconds: 20_000_000)
    }
  }

  func testInstalledOpenCode() async throws {
    guard let executable = ProcessInfo.processInfo.environment["WORKDECK_TEST_OPENCODE"] else {
      throw XCTSkip("Set WORKDECK_TEST_OPENCODE to an installed OpenCode executable.")
    }
    let fm = FileManager.default
    let temp = fm.temporaryDirectory.appendingPathComponent("workdeck-acp-" + UUID().uuidString)
    let root = temp.appendingPathComponent("workspace")
    let data = root.appendingPathComponent(".workdeck")
    let bin = temp.appendingPathComponent("bin")
    try fm.createDirectory(at: data, withIntermediateDirectories: true)
    try fm.createDirectory(at: bin, withIntermediateDirectories: true)
    defer { try? fm.removeItem(at: temp) }
    let script = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
      .deletingLastPathComponent()
      .deletingLastPathComponent().appendingPathComponent("scripts/fixtures/opencode-model.py")
    let server = Process()
    let ready = Pipe()
    server.executableURL = URL(fileURLWithPath: "/usr/bin/python3")
    server.arguments = [
      script.path, root.path, bin.appendingPathComponent("opencode").path,
      temp.appendingPathComponent("account").path, executable,
    ]
    server.standardOutput = ready
    try server.run()
    defer {
      if server.isRunning {
        server.terminate()
        server.waitUntilExit()
      }
    }
    XCTAssertFalse(ready.fileHandleForReading.availableData.isEmpty)
    XCTAssertTrue(fm.isExecutableFile(atPath: executable))
    let oldPath = ProcessInfo.processInfo.environment["PATH"] ?? ""
    setenv("PATH", bin.path + ":" + oldPath, 1)
    defer { setenv("PATH", oldPath, 1) }
    let chat = CoordinatorChat(directory: data, root: root)
    defer { chat.stop() }
    await chat.selectProvider(.openCode)
    chat.draft = "REMEMBER_seashell"
    let turn = Task { await chat.send() }
    try await wait(chat) { chat.lines.contains { $0.kind == .answer && $0.text == "hel" } }
    try await wait(chat) { !chat.busy }
    await turn.value
    XCTAssertEqual(chat.lines.last?.text, "hello from fixture")
    XCTAssertNil(chat.desktopURL)
    chat.draft = "CHECK_PERMISSION"
    let permission = Task { await chat.send() }
    try await wait(chat) { !chat.approvals.isEmpty }
    let approval = try XCTUnwrap(chat.approvals.first)
    let deny = try XCTUnwrap(approval.choices.first { $0.kind == "reject_once" })
    // The ACP prompt stays pending through a human decision. Exceed the Codex control timeout.
    try await Task.sleep(nanoseconds: 46_000_000_000)
    XCTAssertTrue(chat.busy)
    XCTAssertEqual(chat.approvals.first?.id, approval.id)
    chat.choose(approval, option: deny.id)
    try await wait(chat) { !chat.busy }
    await permission.value
    let sideEffect = root.appendingPathComponent("approved-fixture.txt")
    XCTAssertFalse(fm.fileExists(atPath: sideEffect.path))
    chat.draft = "ALLOW_FIXTURE"
    let allowed = Task { await chat.send() }
    try await wait(chat) { !chat.approvals.isEmpty }
    let allowRequest = try XCTUnwrap(chat.approvals.first)
    let once = try XCTUnwrap(allowRequest.choices.first { $0.kind == "allow_once" })
    chat.choose(allowRequest, option: once.id)
    try await wait(chat) { !chat.busy }
    await allowed.value
    XCTAssertEqual(try String(contentsOf: sideEffect, encoding: .utf8), "visible\n")
    chat.draft = "STOP_EARLY"
    let interrupted = Task { await chat.send() }
    try await wait(chat) { chat.lines.last?.text == "hel" }
    let start = Date()
    await chat.interrupt()
    try await wait(chat) { !chat.busy }
    XCTAssertLessThan(Date().timeIntervalSince(start), 10)
    await interrupted.value
    XCTAssertFalse(chat.busy)
    XCTAssertTrue(chat.error.isEmpty, chat.error)
    chat.stop()
    let restored = CoordinatorChat(directory: data, root: root)
    defer { restored.stop() }
    XCTAssertEqual(restored.provider, .openCode)
    await restored.restore()
    XCTAssertTrue(restored.error.isEmpty, restored.error)
    XCTAssertTrue(restored.lines.contains { $0.user && $0.text.contains("REMEMBER_seashell") })
    restored.draft = "RECALL_WORD"
    await restored.send()
    XCTAssertEqual(restored.lines.last?.text, "seashell", restored.error)
    restored.draft = "OpenCode draft"
    await restored.selectProvider(.codex)
    XCTAssertEqual(restored.draft, "")
    restored.draft = "Codex draft"
    XCTAssertTrue(restored.lines.isEmpty)
    await restored.selectProvider(.openCode)
    XCTAssertEqual(restored.lines.last?.text, "seashell", restored.error)
    XCTAssertEqual(restored.draft, "OpenCode draft")
    await restored.selectProvider(.codex)
    XCTAssertEqual(restored.draft, "Codex draft")

    let other = temp.appendingPathComponent("other")
    let otherData = other.appendingPathComponent(".workdeck")
    try fm.createDirectory(at: otherData, withIntermediateDirectories: true)
    for name in ["coordinator-opencode-thread", "coordinator-provider"] {
      try fm.copyItem(
        at: data.appendingPathComponent(name), to: otherData.appendingPathComponent(name))
    }
    let foreign = CoordinatorChat(directory: otherData, root: other)
    await foreign.selectProvider(.openCode)
    XCTAssertTrue(foreign.error.contains("在此工作区找不到"), foreign.error)
    XCTAssertTrue(foreign.lines.isEmpty)
    foreign.stop()

    await restored.newChat()
    await restored.selectProvider(.openCode)
    XCTAssertEqual(restored.lines.last?.text, "seashell", restored.error)
    await restored.newChat()
    XCTAssertTrue(restored.lines.isEmpty)
    XCTAssertFalse(
      fm.fileExists(atPath: data.appendingPathComponent("coordinator-opencode-thread").path))
  }
}
