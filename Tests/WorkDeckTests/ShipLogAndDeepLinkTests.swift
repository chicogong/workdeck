import Foundation
import XCTest

@testable import WorkDeck

final class ShipLogAndDeepLinkTests: XCTestCase {
  private func decodeRecord(_ dict: [String: Any]) throws -> WorkRecord {
    let data = try JSONSerialization.data(withJSONObject: dict)
    return try JSONDecoder().decode(WorkRecord.self, from: data)
  }

  func testDeepLinkParsing() {
    XCTAssertEqual(
      WorkDeckDeepLink.parse(URL(string: "workdeck://record/TASK-1234abcd5678ef90")!),
      .record(id: "TASK-1234abcd5678ef90", preferVerify: false)
    )
    XCTAssertEqual(
      WorkDeckDeepLink.parse(URL(string: "workdeck://verify/TASK-1234abcd5678ef90")!),
      .record(id: "TASK-1234abcd5678ef90", preferVerify: true)
    )
    XCTAssertEqual(
      WorkDeckDeepLink.parse(URL(string: "workdeck://agent/grok-bot")!),
      .agent(name: "grok-bot")
    )
    XCTAssertEqual(
      WorkDeckDeepLink.parse(URL(string: "workdeck://product/workdeck")!),
      .product(name: "workdeck")
    )
    XCTAssertEqual(
      WorkDeckDeepLink.parse(URL(string: "workdeck://board")!),
      .board
    )
    XCTAssertEqual(
      WorkDeckDeepLink.parse(URL(string: "workdeck://TASK-1234abcd5678ef90")!),
      .record(id: "TASK-1234abcd5678ef90", preferVerify: false)
    )
    XCTAssertNil(WorkDeckDeepLink.parse(URL(string: "https://github.com/chicogong/workdeck")!))
  }

  func testActorBrandResolution() {
    XCTAssertEqual(ActorBrand.resolve("grok-bot"), .grok)
    XCTAssertEqual(ActorBrand.resolve("grok-build"), .grok)
    XCTAssertEqual(ActorBrand.resolve("gemini"), .gemini)
    XCTAssertEqual(ActorBrand.resolve("agy"), .antigravity)
    XCTAssertEqual(ActorBrand.resolve("antigravity"), .antigravity)
    XCTAssertEqual(ActorBrand.resolve("codex-dev"), .codex)
    XCTAssertEqual(ActorBrand.resolve("codex-qa"), .codex)
    XCTAssertEqual(ActorBrand.resolve("claude-code"), .claude)
    XCTAssertEqual(ActorBrand.resolve("cursor"), .cursor)
    XCTAssertEqual(ActorBrand.resolve("opencode"), .opencode)
    XCTAssertEqual(ActorBrand.resolve("human"), .human)
    XCTAssertEqual(ActorBrand.resolve("launchd"), .system)
    XCTAssertEqual(ActorBrand.resolve("xiaozhi"), .custom)
    XCTAssertEqual(ActorBrand.monogram(for: "xiaozhi"), "XI")
    XCTAssertEqual(ActorBrand.monogram(for: "grok-bot"), "GB")
    ActorAvatarRegistry.humanGitHubHandle = "chicogong"
    XCTAssertNotNil(ActorAvatarRegistry.githubAvatarURL(for: "human"))
    XCTAssertNotNil(ActorAvatarRegistry.githubAvatarURL(for: "chicogong"))
    XCTAssertNil(ActorAvatarRegistry.githubAvatarURL(for: "gemini"))
  }

  func testShipLogWindowAndActorCommonalityStats() throws {
    let now = ISO8601DateFormatter().date(from: "2026-12-25T16:00:00Z")!
    var utcCalendar = Calendar(identifier: .gregorian)
    utcCalendar.timeZone = TimeZone(secondsFromGMT: 0)!
    let rVerify = try decodeRecord([
      "id": "TASK-aaaa111122223333",
      "title": "修复侧边栏徽章",
      "state": "verify",
      "body": "修复侧边栏显示",
      "created": "2026-12-25T10:00:00Z",
      "updated": "2026-12-25T15:00:00Z",
      "revision": 2,
      "product": "workdeck",
      "report": "已完成徽章矢量渲染并附验证",
      "evidence": "swift test pass",
      "checks": [["text": "编译通过", "done": true]],
      "history": [
        ["at": "2026-12-25T15:00:00Z", "actor": "grok-bot", "action": "report", "note": "提交交付"]
      ],
    ])
    let rShipped = try decodeRecord([
      "id": "TASK-bbbb444455556666",
      "title": "升级结构化自动提交",
      "state": "done",
      "body": "升级 commit 协议",
      "created": "2026-12-25T09:00:00Z",
      "updated": "2026-12-25T14:00:00Z",
      "revision": 4,
      "product": "workdeck",
      "report": "已落地 0-token Git Trailers 与直达链接",
      "evidence": "go test pass",
      "checks": [["text": "单测全绿", "done": true]],
      "history": [
        ["at": "2026-12-25T12:00:00Z", "actor": "human", "action": "reopen", "note": "补充单测"],
        ["at": "2026-12-25T14:00:00Z", "actor": "gemini", "action": "accept", "note": "验收通过"],
      ],
    ])
    let rOld = try decodeRecord([
      "id": "TODO-cccc777788889999",
      "title": "两周前的旧待办",
      "state": "completed",
      "body": "旧事项",
      "created": "2026-12-01T08:00:00Z",
      "updated": "2026-12-01T09:00:00Z",
      "revision": 2,
      "product": "aimake-studio",
      "history": [
        ["at": "2026-12-01T09:00:00Z", "actor": "codex", "action": "complete", "note": "完成"]
      ],
    ])

    let todayEntries = ShipLogEngine.buildEntries(records: [rVerify, rShipped, rOld], window: .today, now: now, calendar: utcCalendar)
    XCTAssertEqual(todayEntries.count, 2)
    XCTAssertEqual(todayEntries[0].id, rVerify.id) // verify sorts before shipped
    XCTAssertEqual(todayEntries[0].kind, .pendingVerify)
    XCTAssertEqual(todayEntries[1].id, rShipped.id)
    XCTAssertEqual(todayEntries[1].kind, .shipped)
    XCTAssertTrue(todayEntries[1].hasEvidence)

    let monthEntries = ShipLogEngine.buildEntries(records: [rVerify, rShipped, rOld], window: .month, now: now, calendar: utcCalendar)
    XCTAssertEqual(monthEntries.count, 3)

    let stats = ShipLogEngine.buildActorStats(records: [rVerify, rShipped, rOld], window: .today, now: now, calendar: utcCalendar)
    let geminiStat = stats.first(where: { $0.actor == "gemini" })
    XCTAssertNotNil(geminiStat)
    XCTAssertEqual(geminiStat?.deliveredCount, 1)
    XCTAssertEqual(geminiStat?.reopenCount, 1)
    XCTAssertEqual(geminiStat?.firstPassRate, 50)
    XCTAssertEqual(geminiStat?.topProducts, ["workdeck"])
  }
}
