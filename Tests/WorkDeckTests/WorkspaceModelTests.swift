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

  func testWorkRecordDecodesNoticeAndBriefOpenNotices() throws {
    let json = """
      {
        "snapshot": "snap-1",
        "records": [
          {
            "id": "NOTICE-0123456789abcdef",
            "title": "blog.aimake.cc HTTP 502",
            "state": "open",
            "body": "Edge timeout",
            "created": "2026-12-16T10:00:00Z",
            "updated": "2026-12-16T10:05:00Z",
            "revision": 2,
            "product": "blog",
            "notice_key": "site:blog.aimake.cc",
            "severity": "critical",
            "source_kind": "probe",
            "occurrences": 3,
            "failure_threshold": 2,
            "first_seen_at": "2026-12-16T10:00:00Z",
            "last_seen_at": "2026-12-16T10:05:00Z",
            "notified_at": "2026-12-16T10:05:00Z"
          }
        ],
        "open_notices": [
          {
            "id": "NOTICE-0123456789abcdef",
            "title": "blog.aimake.cc HTTP 502",
            "state": "open",
            "body": "Edge timeout",
            "created": "2026-12-16T10:00:00Z",
            "updated": "2026-12-16T10:05:00Z",
            "revision": 2,
            "notice_key": "site:blog.aimake.cc",
            "severity": "critical",
            "occurrences": 3
          }
        ]
      }
      """.data(using: .utf8)!

    let brief = try JSONDecoder().decode(Brief.self, from: json)
    XCTAssertEqual(brief.openNotices?.count, 1)
    let notice = try XCTUnwrap(brief.records?.first)
    XCTAssertTrue(notice.isNotice)
    XCTAssertEqual(notice.noticeKey, "site:blog.aimake.cc")
    XCTAssertEqual(notice.severity, "critical")
    XCTAssertEqual(notice.sourceKind, "probe")
    XCTAssertEqual(notice.occurrences, 3)
    XCTAssertEqual(notice.failureThreshold, 2)
    XCTAssertEqual(notice.stateName, "待处理")
    XCTAssertEqual(eventNames["notice.promote"], "升级为待办")
  }

  func testSortedOpenNoticesOrdersBySeverityThenUpdatedThenID() throws {
    let json = """
      [
        {
          "id": "NOTICE-info0001",
          "title": "Info signal",
          "state": "open",
          "body": "",
          "created": "2026-12-16T10:00:00Z",
          "updated": "2026-12-16T12:00:00Z",
          "revision": 1,
          "severity": "info"
        },
        {
          "id": "NOTICE-warn0001",
          "title": "Warn signal",
          "state": "open",
          "body": "",
          "created": "2026-12-16T10:00:00Z",
          "updated": "2026-12-16T11:00:00Z",
          "revision": 1,
          "severity": "warning"
        },
        {
          "id": "NOTICE-crit0001",
          "title": "Critical older",
          "state": "open",
          "body": "",
          "created": "2026-12-16T09:00:00Z",
          "updated": "2026-12-16T10:00:00Z",
          "revision": 1,
          "severity": "critical"
        },
        {
          "id": "NOTICE-crit0002",
          "title": "Critical newer",
          "state": "open",
          "body": "",
          "created": "2026-12-16T09:30:00Z",
          "updated": "2026-12-16T10:30:00Z",
          "revision": 1,
          "severity": "critical"
        }
      ]
      """.data(using: .utf8)!

    let notices = try JSONDecoder().decode([WorkRecord].self, from: json)
    let sorted = sortedOpenNotices(notices)
    XCTAssertEqual(
      sorted.map(\.id),
      ["NOTICE-crit0002", "NOTICE-crit0001", "NOTICE-warn0001", "NOTICE-info0001"]
    )
    XCTAssertEqual(sorted[0].severityLabel, "CRITICAL")
    XCTAssertEqual(sorted[2].normalizedSeverity, "warn")
    XCTAssertEqual(sorted[2].severityLabel, "WARN")
    XCTAssertEqual(sorted[3].severityLabel, "INFO")
  }
}
