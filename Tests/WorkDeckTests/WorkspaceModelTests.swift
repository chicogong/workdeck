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
}
