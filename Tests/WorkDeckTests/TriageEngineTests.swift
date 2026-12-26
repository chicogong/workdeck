import Foundation
import XCTest

@testable import WorkDeck

@MainActor
final class TriageEngineTests: XCTestCase {
  func testParseChiefOfStaffProposalsAndFilterHallucinations() throws {
    let tmpDir = FileManager.default.temporaryDirectory.appendingPathComponent("triage-test-\(UUID().uuidString)")
    try FileManager.default.createDirectory(at: tmpDir, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: tmpDir) }

    let engine = TriageEngine(directory: tmpDir, root: tmpDir)
    let raw = """
      \u{001B}[32m> deepseek-v3.2\u{001B}[0m
      {"proposals":[
        {"kind":"focus_priority","title":"优先拍板发布","reason":"主线对外发布需亲自确认","target_ids":["TASK-1"],"suggested_product":"aimake-studio","suggested_priority":"P1"},
        {"kind":"risk_alert","title":"核心任务受阻超 24h","reason":"阻塞影响周版本交付","target_ids":["TASK-2","TASK-FAKE"],"suggested_product":"workdeck","suggested_priority":"P1"},
        {"kind":"delegate_review","title":"常规 UI 修复交 codex 代审","reason":"原执行者为 grok-bot，适合交叉复核","target_ids":["TASK-3"],"suggested_product":"workdeck","suggested_reviewer":"codex"},
        {"kind":"delegate_review","title":"无效审阅者容错","reason":"仅保留白名单 reviewer","target_ids":["TASK-4"],"suggested_reviewer":"unknown-agent"}
      ]}
      """

    let parsed = try engine.parseAndValidate(
      rawOutput: raw,
      allowedIDs: ["TASK-1", "TASK-2", "TASK-3", "TASK-4"],
      allowedProducts: ["aimake-studio", "workdeck"],
      productDisplayByLower: ["aimake-studio": "aimake-studio", "workdeck": "WorkDeck"],
      dismissedSignatures: []
    )

    XCTAssertEqual(parsed.count, 4)
    XCTAssertEqual(parsed[0].kind, .focusPriority)
    XCTAssertEqual(parsed[0].targetIDs, ["TASK-1"])
    XCTAssertEqual(parsed[1].kind, .riskAlert)
    XCTAssertEqual(parsed[1].targetIDs, ["TASK-2"])
    XCTAssertEqual(parsed[1].suggestedProduct, "WorkDeck")
    XCTAssertEqual(parsed[2].kind, .delegateReview)
    XCTAssertEqual(parsed[2].suggestedReviewer, "codex")
    XCTAssertNil(parsed[3].suggestedReviewer)
  }

  func testStripANSICodesRemovesEscapeSequences() {
    let dirty = "\u{001B}[91m\u{001B}[1mError: \u{001B}[0mModel unavailable"
    XCTAssertEqual(TriageEngine.stripANSICodes(dirty), "Error: Model unavailable")
  }

  func testExtractNDJSONErrorReadsNestedMessage() {
    let engine = TriageEngine(
      directory: FileManager.default.temporaryDirectory,
      root: FileManager.default.temporaryDirectory
    )
    let ndjson = #"{"type":"error","error":{"data":{"message":"Model unavailable: demo/test"}}}"#
    XCTAssertEqual(engine.extractNDJSONError(from: ndjson), "Model unavailable: demo/test")
  }

  func testConfigDefaultsWhenMissing() {
    let missing = FileManager.default.temporaryDirectory.appendingPathComponent("missing-\(UUID().uuidString)")
    let cfg = TriageConfig.load(from: missing)
    XCTAssertEqual(cfg.provider, "opencode")
    XCTAssertEqual(cfg.maxItems, 35)
    XCTAssertEqual(cfg.timeoutSec, 45)
    XCTAssertFalse(cfg.isDirectHTTP)
  }

  @MainActor
  func testRuntimeFilesNeverPolluteWorkspaceRoot() throws {
    let tmp = FileManager.default.temporaryDirectory.appendingPathComponent("wd-triage-hygiene-\(UUID().uuidString)", isDirectory: true)
    try FileManager.default.createDirectory(at: tmp, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: tmp) }

    let engine = TriageEngine(directory: tmp, root: tmp)
    let raw = #"{"proposals":[]}"#
    _ = try engine.parseAndValidate(
      rawOutput: raw,
      allowedIDs: [],
      allowedProducts: [],
      productDisplayByLower: [:],
      dismissedSignatures: []
    )

    let rootItems = try FileManager.default.contentsOfDirectory(atPath: tmp.path)
    let polluted = rootItems.filter { $0.hasPrefix("triage-") }
    XCTAssertTrue(polluted.isEmpty, "Workspace root should not contain triage-* files, found: \(polluted)")
    XCTAssertTrue(FileManager.default.fileExists(atPath: engine.debugRawURL.path))
    XCTAssertEqual(engine.cacheURL.deletingLastPathComponent().lastPathComponent, ".runtime")
  }
}
