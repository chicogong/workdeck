import Foundation
import XCTest

@testable import WorkDeck

final class WorkspaceModelTests: XCTestCase {
  func testWorkRecordDecodesSupersededBy() throws {
    let json = """
      {
        "id": "TASK-old001",
        "title": "Legacy task",
        "state": "canceled",
        "body": "Replaced by a newer task",
        "created": "2026-12-15T10:00:00Z",
        "updated": "2026-12-15T11:00:00Z",
        "revision": 2,
        "superseded_by": "TASK-new002",
        "history": [
          {
            "at": "2026-12-15T11:00:00Z",
            "actor": "gemini",
            "action": "supersede",
            "note": "superseded by TASK-new002"
          }
        ]
      }
      """.data(using: .utf8)!

    let record = try JSONDecoder().decode(WorkRecord.self, from: json)
    XCTAssertEqual(record.id, "TASK-old001")
    XCTAssertEqual(record.state, "canceled")
    XCTAssertEqual(record.supersededBy, "TASK-new002")
    XCTAssertEqual(record.history?.first?.action, "supersede")
    XCTAssertEqual(eventNames["supersede"], "替代")
  }

  func testWorkRecordDecodesWithoutSupersededBy() throws {
    let json = """
      {
        "id": "TASK-active001",
        "title": "Active task",
        "state": "ready",
        "body": "Still active",
        "created": "2026-12-15T10:00:00Z",
        "updated": "2026-12-15T10:00:00Z",
        "revision": 1
      }
      """.data(using: .utf8)!

    let record = try JSONDecoder().decode(WorkRecord.self, from: json)
    XCTAssertNil(record.supersededBy)
  }

  func testSyncAutoPullResultDecodesAllStatuses() throws {
    let pulledJSON = """
      {"status": "pulled", "pulled": true, "dirty": 0, "message": "已自动拉取远端最新提交"}
      """.data(using: .utf8)!
    let pulled = try JSONDecoder().decode(SyncAutoPullResult.self, from: pulledJSON)
    XCTAssertEqual(pulled.status, "pulled")
    XCTAssertTrue(pulled.pulled)
    XCTAssertEqual(pulled.dirty, 0)

    let dirtyJSON = """
      {"status": "skipped_dirty", "pulled": false, "dirty": 2, "message": "工作区有未提交改动，已跳过自动拉取"}
      """.data(using: .utf8)!
    let dirty = try JSONDecoder().decode(SyncAutoPullResult.self, from: dirtyJSON)
    XCTAssertEqual(dirty.status, "skipped_dirty")
    XCTAssertFalse(dirty.pulled)
    XCTAssertEqual(dirty.dirty, 2)

    let divergedJSON = """
      {"status": "skipped_diverged", "pulled": false, "dirty": 0, "message": "本地与远端提交分叉，无法快进拉取"}
      """.data(using: .utf8)!
    let diverged = try JSONDecoder().decode(SyncAutoPullResult.self, from: divergedJSON)
    XCTAssertEqual(diverged.status, "skipped_diverged")
    XCTAssertFalse(diverged.pulled)
  }
}
