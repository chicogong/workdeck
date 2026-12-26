import XCTest
@testable import WorkDeck

final class TimelineTests: XCTestCase {
  func testTimelineMergesRecordsAndCommitsWithFilters() throws {
    let recordsJSON = """
      [
        {
          "id": "TASK-0000000000000010",
          "title": "[P1][workdeck] 完成主动发现路由",
          "body": "body",
          "state": "done",
          "product": "workdeck",
          "priority": "P1",
          "reportBy": "grok-bot",
          "discovery_mode": "proactive",
          "created": "2026-12-26T08:00:00Z",
          "updated": "2026-12-26T10:00:00Z",
          "revision": 3,
          "history": [
            {"at": "2026-12-26T09:50:00Z", "actor": "grok-bot", "action": "report"},
            {"at": "2026-12-26T10:00:00Z", "actor": "gemini", "action": "accept"}
          ]
        },
        {
          "id": "TODO-0000000000000020",
          "title": "核对发布日志",
          "body": "body",
          "state": "completed",
          "product": "workdeck",
          "priority": "P2",
          "owner": "human",
          "created": "2026-12-26T07:00:00Z",
          "updated": "2026-12-26T09:00:00Z",
          "revision": 2
        }
      ]
      """.data(using: .utf8)!
    let commitsJSON = """
      [
        {
          "sha": "1aebb8c1dd873f246cb2e674bc04c8db02d11314",
          "short_sha": "1aebb8c",
          "subject": "feat: workdeck v1.7.0",
          "display_title": "feat: workdeck v1.7.0",
          "author_name": "Chico Gong",
          "author_email": "151002707+chicogong@users.noreply.github.com",
          "committed_at": "2026-12-26T11:00:00Z",
          "actor": "gemini",
          "product": "workdeck",
          "pushed": false,
          "structured": true
        }
      ]
      """.data(using: .utf8)!

    let records = try JSONDecoder().decode([WorkRecord].self, from: recordsJSON)
    let commits = try JSONDecoder().decode([SyncHistoryCommit].self, from: commitsJSON)

    let all = WorkTimelineBuilder.build(records: records, commits: commits, filter: .all)
    XCTAssertEqual(all.count, 3)
    XCTAssertEqual(all[0].kind, .commit)
    XCTAssertTrue(all[0].isPending)
    XCTAssertEqual(all[1].kind, .taskDone)
    XCTAssertEqual(all[1].actor, "grok-bot")
    XCTAssertTrue(all[1].isProactive)
    XCTAssertEqual(all[2].kind, .todoDone)

    let proactiveOnly = WorkTimelineBuilder.build(records: records, commits: commits, filter: .proactive)
    XCTAssertEqual(proactiveOnly.count, 1)
    XCTAssertEqual(proactiveOnly[0].recordID, "TASK-0000000000000010")

    let byGrok = WorkTimelineBuilder.build(records: records, commits: commits, filter: .all, actorFilter: "grok-bot")
    XCTAssertEqual(byGrok.count, 1)
    XCTAssertEqual(byGrok[0].recordID, "TASK-0000000000000010")

    let stats = WorkTimelineBuilder.proactiveStats(records: records)
    XCTAssertEqual(stats.total, 1)
    XCTAssertEqual(stats.closed, 1)
  }
}
