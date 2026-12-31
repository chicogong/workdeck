import Foundation
import XCTest

@testable import WorkDeck

final class WorkspaceModelTests: XCTestCase {
  func testDeliveryNeedsOwnerAndApprovedPlan() throws {
    func fixture(owner: String, approved: Bool) throws -> WorkRecord {
      let json = """
        {"id":"TASK-test","title":"Task","state":"doing","body":"Body","created":"now","updated":"now",
        "revision":3,"owner":"\(owner)","review":true,"approved":\(approved),"checks":[{"text":"Check","done":true}]}
        """
      return try JSONDecoder().decode(WorkRecord.self, from: Data(json.utf8))
    }
    XCTAssertTrue(try fixture(owner: "human", approved: true).canReportAsHuman)
    XCTAssertFalse(try fixture(owner: "runner", approved: true).canReportAsHuman)
    XCTAssertFalse(try fixture(owner: "human", approved: false).isReadyToVerify)
  }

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

  func testSyncSnapshotDistinguishesBehindAndOffline() throws {
    let raw = Data(#"{"dirty":1,"behind":2,"has_upstream":true,"check_failed":true,"last_checked":"2026-01-01T00:00:00Z"}"#.utf8)
    let snapshot = try JSONDecoder().decode(SyncSnapshot.self, from: raw)
    XCTAssertEqual(snapshot.behind, 2)
    XCTAssertEqual(snapshot.dirty, 1)
    XCTAssertEqual(snapshot.checkFailed, true)
    XCTAssertNotNil(snapshot.lastChecked)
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

  func testInferredAgentHostMatchesCanonicalHosts() {
    XCTAssertEqual(inferredAgentHost(for: "cursor", linked: false), "cursor")
    XCTAssertEqual(inferredAgentHost(for: "Cursor-Worker", linked: false), "cursor")
    XCTAssertEqual(inferredAgentHost(for: "claude-code", linked: false), "claude")
    XCTAssertEqual(inferredAgentHost(for: "gemini", linked: false), "gemini")
    XCTAssertEqual(inferredAgentHost(for: "chatgpt", linked: false), "chatgpt")
    XCTAssertEqual(inferredAgentHost(for: "orca", linked: false), "orca")
    XCTAssertEqual(inferredAgentHost(for: "t3-code", linked: false), "t3code")
    XCTAssertEqual(inferredAgentHost(for: "coordinator", linked: false), "codex")
    XCTAssertEqual(inferredAgentHost(for: "cursor", linked: true), "linked")
  }

  func testAgentOpenResultDecodesMixedPayload() throws {
    let json = """
      {"opened": true, "copied": true, "host": "orca", "command": "orca new", "prompt": "hi", "resumed": true, "session_ref": "cursor:ag-42"}
      """.data(using: .utf8)!
    let res = try JSONDecoder().decode(AgentOpenResult.self, from: json)
    XCTAssertEqual(res.opened, true)
    XCTAssertEqual(res.copied, true)
    XCTAssertEqual(res.host, "orca")
    XCTAssertEqual(res.resumed, true)
    XCTAssertEqual(res.sessionRef, "cursor:ag-42")
  }

  func testWorkRecordDecodesSessionRef() throws {
    let json = """
      {
        "id": "TASK-sess001",
        "title": "Resume cursor session",
        "state": "doing",
        "body": "Work in progress",
        "created": "2026-12-17T01:00:00Z",
        "updated": "2026-12-17T01:00:00Z",
        "revision": 2,
        "owner": "cursor",
        "session_ref": "cursor:ag-42"
      }
      """.data(using: .utf8)!

    let record = try JSONDecoder().decode(WorkRecord.self, from: json)
    XCTAssertEqual(record.sessionRef, "cursor:ag-42")
  }

  func testChatProviderRegistryParsesCustomAndOfficialRegistrySchemas() throws {
    let customJSON = """
      [
        {
          "id": "kimi-code",
          "name": "Kimi Code",
          "aliases": ["kimi"],
          "executable": "kimi-acp",
          "arguments": ["--stdio"]
        }
      ]
      """.data(using: .utf8)!

    let custom = ChatProviderRegistry.parseRegistryData(customJSON)
    XCTAssertEqual(custom.count, 1)
    XCTAssertEqual(custom.first?.arguments, ["--stdio"])
    guard !custom.isEmpty else { return }
    XCTAssertEqual(custom[0].id, "kimi-code")
    XCTAssertEqual(custom[0].rawValue, "Kimi Code")
    XCTAssertEqual(custom[0].candidates.first?.executable, "kimi-acp")
    XCTAssertEqual(ChatProviderRegistry.resolve("kimi", from: custom)?.id, "kimi-code")

    let officialJSON = """
      {
        "version": "1",
        "agents": [
          {
            "id": "qwen-code",
            "name": "Qwen Code",
            "distribution": {
              "npx": {
                "package": "@qwen-code/qwen-code-acp",
                "args": ["--acp"]
              }
            }
          }
        ]
      }
      """.data(using: .utf8)!

    let official = ChatProviderRegistry.parseRegistryData(officialJSON)
    XCTAssertEqual(official.count, 1)
    guard !official.isEmpty else { return }
    XCTAssertEqual(official[0].id, "qwen-code")
    XCTAssertEqual(official[0].candidates.first?.executable, "npx")
    XCTAssertEqual(official[0].candidates.first?.arguments, ["-y", "@qwen-code/qwen-code-acp", "--acp"])

    XCTAssertEqual(ChatProviderRegistry.resolve("cursor", from: ChatProvider.allCases)?.id, "cursor")
    XCTAssertEqual(ChatProviderRegistry.resolve("codex", from: ChatProvider.allCases)?.id, "codex")
  }

  func testWorkRecordDecodesVerifyTrueFalseAndOmitted() throws {
    let payload = """
      [
        {
          "id": "TASK-0000000000000001",
          "title": "Verify true",
          "body": "body",
          "state": "ready",
          "created": "2026-12-22T08:00:00Z",
          "updated": "2026-12-22T08:00:00Z",
          "revision": 1,
          "verify": true
        },
        {
          "id": "TASK-0000000000000002",
          "title": "Verify false",
          "body": "body",
          "state": "ready",
          "created": "2026-12-22T08:00:00Z",
          "updated": "2026-12-22T08:00:00Z",
          "revision": 1,
          "verify": false
        },
        {
          "id": "TASK-0000000000000003",
          "title": "Verify omitted",
          "body": "body",
          "state": "ready",
          "created": "2026-12-22T08:00:00Z",
          "updated": "2026-12-22T08:00:00Z",
          "revision": 1
        }
      ]
      """.data(using: .utf8)!

    let records = try JSONDecoder().decode([WorkRecord].self, from: payload)
    XCTAssertEqual(records.count, 3)
    XCTAssertEqual(records[0].verify, true)
    XCTAssertTrue(records[0].needsVerify)
    XCTAssertEqual(records[1].verify, false)
    XCTAssertFalse(records[1].needsVerify)
    XCTAssertNil(records[2].verify)
    XCTAssertFalse(records[2].needsVerify)
  }

  func testParsedMetaStripsDuplicatePrefixesAcrossRecordTypes() throws {
    let payload = """
      [
        {
          "id": "TODO-0000000000000001",
          "title": "[P2][workdeck-sync] Phase 2：第二台 Mac 双向同步",
          "body": "body",
          "state": "todo",
          "product": "workdeck",
          "priority": "P2",
          "created": "2026-12-26T08:00:00Z",
          "updated": "2026-12-26T08:00:00Z",
          "revision": 1
        },
        {
          "id": "SCHED-0000000000000001",
          "title": "[P1][aimake-studio] 每周 Seller 闭环发布与数据复盘",
          "body": "body",
          "state": "active",
          "product": "aimake-studio",
          "priority": "P1",
          "created": "2026-12-26T08:00:00Z",
          "updated": "2026-12-26T08:00:00Z",
          "revision": 1
        },
        {
          "id": "TASK-0000000000000009",
          "title": "[P0][aimake-studio] 录制 2x 截图",
          "body": "body",
          "state": "ready",
          "product": "aimake-studio",
          "priority": "P0",
          "created": "2026-12-26T08:00:00Z",
          "updated": "2026-12-26T08:00:00Z",
          "revision": 1
        }
      ]
      """.data(using: .utf8)!

    let records = try JSONDecoder().decode([WorkRecord].self, from: payload)
    XCTAssertEqual(records[0].parsedMeta.title, "Phase 2：第二台 Mac 双向同步")
    XCTAssertEqual(records[0].parsedMeta.product, "workdeck")
    XCTAssertEqual(records[0].parsedMeta.priority, "P2")

    XCTAssertEqual(records[1].parsedMeta.title, "每周 Seller 闭环发布与数据复盘")
    XCTAssertEqual(records[1].parsedMeta.product, "aimake-studio")
    XCTAssertEqual(records[1].parsedMeta.priority, "P1")

    XCTAssertEqual(records[2].parsedMeta.title, "录制 2x 截图")
    XCTAssertEqual(records[2].parsedMeta.product, "aimake-studio")
    XCTAssertEqual(records[2].parsedMeta.priority, "P0")
  }

  func testWorkFormatDateTimeFormatsISO8601Cleanly() {
    let formatted = workFormatDateTime("2027-01-01T18:00:00+08:00")
    XCTAssertEqual(formatted.count, 16)
    XCTAssertFalse(formatted.contains("T"))
    XCTAssertEqual(workFormatDateTime("invalid-date"), "invalid-date")
  }

  func testDiscoveryModeDecodingAndProactiveHelpers() throws {
    let payload = """
      [
        {
          "id": "IDEA-0000000000000001",
          "title": "巡检发现未清理分支",
          "body": "建议定期清理旧分支",
          "state": "inbox",
          "product": "workdeck",
          "priority": "P1",
          "suggested_bot": "grok-bot",
          "discovery_mode": "proactive",
          "created": "2026-12-26T08:00:00Z",
          "updated": "2026-12-26T08:00:00Z",
          "revision": 1
        },
        {
          "id": "IDEA-0000000000000002",
          "title": "常规用户想法",
          "body": "普通记录",
          "state": "inbox",
          "product": "aimake-studio",
          "priority": "P2",
          "suggested_bot": "claude",
          "discovery_mode": "user",
          "created": "2026-12-26T07:00:00Z",
          "updated": "2026-12-26T07:00:00Z",
          "revision": 1
        }
      ]
      """.data(using: .utf8)!

    let records = try JSONDecoder().decode([WorkRecord].self, from: payload)
    XCTAssertTrue(records[0].isProactive)
    XCTAssertEqual(records[0].discoveryModeLabel, "✦ 主动发现")
    XCTAssertEqual(records[0].suggestedBot, "grok-bot")
    XCTAssertFalse(records[1].isProactive)
    XCTAssertEqual(records[1].discoveryModeLabel, "用户提出")
  }

  func testIsValidLowerSlugEdgeCases() {
    XCTAssertTrue(isValidLowerSlug("workdeck"))
    XCTAssertTrue(isValidLowerSlug("aimake-studio"))
    XCTAssertTrue(isValidLowerSlug("v1.9_2"))
    XCTAssertFalse(isValidLowerSlug(""))
    XCTAssertFalse(isValidLowerSlug("-leading"))
    XCTAssertFalse(isValidLowerSlug("UpperCase"))
    XCTAssertFalse(isValidLowerSlug("has space"))
    XCTAssertFalse(isValidLowerSlug(String(repeating: "a", count: 25)))
  }

  func testNormalizeEscapedNewlinesPreservesCodeAndPaths() {
    let raw = #"第一行\n1. 列表一\r\n2. 列表二\n`printf("a\nb")`\n```bash\necho "x\ny"\n```\n保留双斜杠 \\n 测试"#
    let normalized = normalizeEscapedNewlines(raw)
    XCTAssertTrue(normalized.contains("第一行\n1. 列表一\n2. 列表二"))
    XCTAssertTrue(normalized.contains(#"`printf("a\nb")`"#))
    XCTAssertTrue(normalized.contains(#"```bash\necho "x\ny"\n```"#))
    XCTAssertTrue(normalized.contains(#"保留双斜杠 \\n 测试"#))
    XCTAssertEqual(normalizeEscapedNewlines("普通文本无需替换"), "普通文本无需替换")
  }

  @MainActor
  func testDerivedCachesAndLaunchdFiltering() throws {
    let payload = """
      [
        {
          "id": "TASK-0000000000000010",
          "title": "[P1][workdeck] 进行中任务",
          "body": "正文",
          "state": "doing",
          "owner": "gemini",
          "created": "2026-12-27T08:00:00Z",
          "updated": "2026-12-27T09:00:00Z",
          "revision": 1,
          "history": [
            {"at": "2026-12-27T08:30:00Z", "actor": "launchd", "action": "schedule.run"},
            {"at": "2026-12-27T09:00:00Z", "actor": "gemini", "action": "claim"}
          ]
        },
        {
          "id": "TODO-0000000000000011",
          "title": "[P0][workdeck] Agent 认领的待办",
          "body": "正文",
          "state": "todo",
          "owner": "grok-bot",
          "created": "2026-12-27T07:00:00Z",
          "updated": "2026-12-27T08:00:00Z",
          "revision": 1
        },
        {
          "id": "TASK-0000000000000012",
          "title": "[P1][workdeck] 待验收任务",
          "body": "正文",
          "state": "verify",
          "owner": "grok-bot",
          "created": "2026-12-27T06:00:00Z",
          "updated": "2026-12-27T07:00:00Z",
          "revision": 1
        },
        {
          "id": "SCHED-0000000000000013",
          "title": "[P2][workdeck] 周期巡检",
          "body": "正文",
          "state": "active",
          "active_instance_id": "TASK-0000000000000010",
          "created": "2026-12-27T05:00:00Z",
          "updated": "2026-12-27T05:00:00Z",
          "revision": 1
        }
      ]
      """.data(using: .utf8)!

    let records = try JSONDecoder().decode([WorkRecord].self, from: payload)
    let model = WorkspaceModel(
      endpoint: URL(fileURLWithPath: "/tmp/workdeck-test"),
      location: WorkspaceLocation(root: "/tmp", data: "/tmp"),
      chooseRoot: {}
    )
    model.replaceRecordsForTesting(records)

    XCTAssertEqual(model.activeRunningCount, 2)
    XCTAssertEqual(model.pendingAttentionCount, 1)
    XCTAssertEqual(model.runningScheduleCount, 1)
    XCTAssertEqual(model.stageCount(.todo), 1)
    XCTAssertEqual(model.stageCount(.active), 1)
    XCTAssertEqual(model.stageCount(.confirm), 1)
    XCTAssertEqual(model.openTodos.count, 1)
    XCTAssertFalse(model.agents.contains(where: { $0.id.lowercased() == "launchd" }))
    XCTAssertTrue(model.agents.contains(where: { $0.id == "gemini" }))
    XCTAssertTrue(model.agents.contains(where: { $0.id == "grok-bot" }))
    XCTAssertEqual(
      model.cachedShipLogEntries(window: .month).count,
      ShipLogEngine.buildEntries(records: records, window: .month).count
    )
  }

  @MainActor
  func testRowsVersionBoardSnapshotAndRecordLookup() throws {
    let payload = """
      [
        {
          "id": "TODO-20261227-001",
          "kind": "todo",
          "title": "[P0][workdeck] Fix click latency",
          "state": "todo",
          "body": "",
          "created": "2026-12-27T05:00:00Z",
          "updated": "2026-12-27T05:00:00Z",
          "revision": 1
        },
        {
          "id": "TASK-verify-001",
          "kind": "task",
          "title": "[P1][workdeck] Verify perf",
          "state": "verify",
          "body": "",
          "owner": "gemini",
          "priority": "P1",
          "product": "workdeck",
          "created": "2026-12-27T05:00:00Z",
          "updated": "2026-12-27T05:00:00Z",
          "revision": 1
        }
      ]
      """.data(using: .utf8)!

    let records = try JSONDecoder().decode([WorkRecord].self, from: payload)
    let model = WorkspaceModel(
      endpoint: URL(fileURLWithPath: "/tmp/workdeck-test"),
      location: WorkspaceLocation(root: "/tmp", data: "/tmp"),
      chooseRoot: {}
    )
    model.replaceRecordsForTesting(records)

    XCTAssertEqual(model.record(for: "TASK-verify-001")?.title, "[P1][workdeck] Verify perf")
    XCTAssertNil(model.record(for: "NON-EXISTENT"))

    let snap = model.cachedBoardSnapshot()
    XCTAssertTrue(snap.hasAnyWork)
    XCTAssertEqual(snap.waitingTasks.count, 1)
    XCTAssertEqual(snap.p01TodoCount, 1)
    XCTAssertEqual(snap.productStats.first?.name, "workdeck")

    model.navigate(.tray)
    _ = model.rows()
    let v1 = model.rowsVersion
    _ = model.rows()
    XCTAssertEqual(model.rowsVersion, v1)
    model.jumpToStage(.confirm)
    _ = model.rows()
    XCTAssertGreaterThan(model.rowsVersion, v1)
  }

  @MainActor
  func testBoardSnapshotExpiresAfterFreshnessBoundaryWithoutRecordChanges() throws {
    let formatter = ISO8601DateFormatter()
    formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
    // Created just under 24h ago: fresh now, but crosses the 24h boundary about 3 seconds later.
    let createdISO = formatter.string(from: Date().addingTimeInterval(-(24 * 3600) + 3))
    let payload = """
      [
        {
          "id": "TODO-fresh-boundary-001",
          "kind": "todo",
          "title": "[P1][workdeck] Fresh boundary",
          "state": "todo",
          "body": "",
          "product": "workdeck",
          "created": "\(createdISO)",
          "updated": "\(createdISO)",
          "revision": 1
        }
      ]
      """.data(using: .utf8)!
    let records = try JSONDecoder().decode([WorkRecord].self, from: payload)
    let model = WorkspaceModel(
      endpoint: URL(fileURLWithPath: "/tmp/workdeck-test"),
      location: WorkspaceLocation(root: "/tmp", data: "/tmp"),
      chooseRoot: {}
    )
    model.replaceRecordsForTesting(records)

    let first = model.cachedBoardSnapshot()
    XCTAssertEqual(first.fresh24Count, 1)
    XCTAssertEqual(first.productStats.first?.fresh, 1)
    XCTAssertEqual(model.cachedBoardSnapshot().fresh24Count, 1)

    Thread.sleep(forTimeInterval: 4)

    let expired = model.cachedBoardSnapshot()
    XCTAssertEqual(expired.fresh24Count, 0)
    XCTAssertEqual(expired.productStats.first?.fresh, 0)
  }

  @MainActor
  func testSavedPanelCallbackRejectsResultAfterCoordinatorReuse() {
    let panelA = PanelRoute("todo.edit", "TODO-A")
    let panelB = PanelRoute("todo.edit", "TODO-B")
    typealias Coordinator = EmbeddedPanel.Coordinator

    XCTAssertTrue(
      Coordinator.shouldApplySavedPanelResult(
        active: true, originatingRoute: panelA, coordinatorRoute: panelA, modelRoute: panelA))
    // Panel A saved, then the coordinator was reused for panel B while refresh() was pending.
    XCTAssertFalse(
      Coordinator.shouldApplySavedPanelResult(
        active: true, originatingRoute: panelA, coordinatorRoute: panelB, modelRoute: panelB))
    XCTAssertFalse(
      Coordinator.shouldApplySavedPanelResult(
        active: true, originatingRoute: panelA, coordinatorRoute: panelA, modelRoute: panelB))
    XCTAssertFalse(
      Coordinator.shouldApplySavedPanelResult(
        active: true, originatingRoute: panelA, coordinatorRoute: panelA, modelRoute: nil))
    XCTAssertFalse(
      Coordinator.shouldApplySavedPanelResult(
        active: false, originatingRoute: panelA, coordinatorRoute: panelA, modelRoute: panelA))
  }


  @MainActor
  func testSearchMatchesRecordIDAndBodyAcrossAreas() throws {
    let payload = """
      [
        {
          "id": "TASK-cff6d1eec30204a6",
          "kind": "task",
          "title": "Aimake Studio V3 全界面次级交互打磨",
          "state": "doing",
          "body": "包含千级素材渲染优化细节",
          "owner": "gemini",
          "priority": "P2",
          "product": "aimake-studio",
          "created": "2026-12-28T02:08:50Z",
          "updated": "2026-12-28T03:01:45Z",
          "revision": 7
        },
        {
          "id": "TODO-20261228-001",
          "kind": "todo",
          "title": "普通待办事项",
          "state": "todo",
          "body": "常规检查",
          "created": "2026-12-28T02:00:00Z",
          "updated": "2026-12-28T02:00:00Z",
          "revision": 1
        }
      ]
      """.data(using: .utf8)!

    let records = try JSONDecoder().decode([WorkRecord].self, from: payload)
    let model = WorkspaceModel(
      endpoint: URL(fileURLWithPath: "/tmp/workdeck-test"),
      location: WorkspaceLocation(root: "/tmp", data: "/tmp"),
      chooseRoot: {}
    )
    model.replaceRecordsForTesting(records)

    model.navigate(.board)
    model.search = "  TASK-cff6d1eec30204a6  "
    let boardRows = model.rows().filter { !$0.section }
    XCTAssertEqual(boardRows.map(\.id), ["TASK-cff6d1eec30204a6"])
    model.chooseFirst()
    XCTAssertEqual(model.selected, "TASK-cff6d1eec30204a6")

    model.navigate(.products)
    model.search = "TASK-cff6d1eec30204a6"
    let fallbackRows = model.rows().filter { !$0.section }
    XCTAssertEqual(fallbackRows.map(\.id), ["TASK-cff6d1eec30204a6"])

    model.navigate(.tray)
    model.search = "千级素材渲染"
    let bodyRows = model.rows().filter { !$0.section }
    XCTAssertEqual(bodyRows.map(\.id), ["TASK-cff6d1eec30204a6"])
  }
}
