import AppKit
import Foundation
import Testing
@testable import WorkDeck

@Suite("Exact Product & Done Filters (v1.9.0)")
struct FilterTests {
  private func decodeRecord(_ json: String) throws -> WorkRecord {
    try JSONDecoder().decode(WorkRecord.self, from: Data(json.utf8))
  }

  @Test("matchesProduct filters strictly by product field without body/title false positives")
  func testExactProductFilter() throws {
    let r1 = try decodeRecord(#"""
    {"id":"TASK-1","title":"Build feature","body":"body","state":"todo","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1,"product":"workdeck"}
    """#)
    let r2 = try decodeRecord(#"""
    {"id":"TASK-2","title":"Mention workdeck in another product","body":"body","state":"todo","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1,"product":"aimake-studio"}
    """#)
    let r3 = try decodeRecord(#"""
    {"id":"TASK-3","title":"No product set","body":"body","state":"todo","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1}
    """#)

    #expect(WorkspaceModel.matchesProduct(r1, filter: "workdeck") == true)
    #expect(WorkspaceModel.matchesProduct(r1, filter: "WorkDeck") == true)
    #expect(WorkspaceModel.matchesProduct(r2, filter: "workdeck") == false)
    #expect(WorkspaceModel.matchesProduct(r3, filter: "workdeck") == false)
    #expect(WorkspaceModel.matchesProduct(r3, filter: "__unassigned__") == true)
    #expect(WorkspaceModel.matchesProduct(r1, filter: "__unassigned__") == false)
  }

  @Test("filterDoneRecords filters completed tasks and todos by type, actor, and product")
  func testDoneFilters() throws {
    let t1 = try decodeRecord(#"""
    {"id":"TASK-10","title":"Ship v1.8","body":"body","state":"done","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T11:00:00Z","revision":2,"product":"workdeck","owner":"grok-bot","history":[{"at":"2026-12-26T11:00:00Z","actor":"grok-bot","action":"accept"}]}
    """#)
    let td1 = try decodeRecord(#"""
    {"id":"TODO-10","title":"Write notes","body":"body","state":"completed","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:30:00Z","revision":2,"product":"aimake-studio","history":[{"at":"2026-12-26T10:30:00Z","actor":"human","action":"complete"}]}
    """#)
    let all = [t1, td1]

    #expect(WorkspaceModel.filterDoneRecords(all, productFilter: nil, typeFilter: nil, actorFilter: nil).count == 2)
    #expect(WorkspaceModel.filterDoneRecords(all, productFilter: nil, typeFilter: "task", actorFilter: nil).map(\.id) == ["TASK-10"])
    #expect(WorkspaceModel.filterDoneRecords(all, productFilter: nil, typeFilter: "todo", actorFilter: nil).map(\.id) == ["TODO-10"])
    #expect(WorkspaceModel.filterDoneRecords(all, productFilter: nil, typeFilter: nil, actorFilter: "grok-bot").map(\.id) == ["TASK-10"])
    #expect(WorkspaceModel.filterDoneRecords(all, productFilter: "workdeck", typeFilter: nil, actorFilter: nil).map(\.id) == ["TASK-10"])
  }

  @MainActor
  @Test("stageCount, footer counts, and inbox facets follow productFilter while global badges stay global")
  func testProductFilterCountLinkageAndReset() throws {
    let model = WorkspaceModel(
      endpoint: URL(fileURLWithPath: "/tmp"),
      location: WorkspaceLocation(root: "/tmp", data: "/tmp/.workdeck"),
      chooseRoot: {}
    )
    let rTodoWD = try decodeRecord(#"""
    {"id":"TODO-1","title":"WD todo","body":"","state":"todo","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1,"product":"workdeck","owner":"codex"}
    """#)
    let rTodoUnassigned = try decodeRecord(#"""
    {"id":"TODO-2","title":"Unassigned todo","body":"","state":"todo","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1}
    """#)
    let rDoingWD = try decodeRecord(#"""
    {"id":"TASK-1","title":"WD active","body":"","state":"doing","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1,"product":"workdeck","owner":"codex"}
    """#)
    let rVerifyWD = try decodeRecord(#"""
    {"id":"TASK-2","title":"WD verify","body":"","state":"verify","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1,"product":"workdeck"}
    """#)
    let rInboxWD = try decodeRecord(#"""
    {"id":"IDEA-1","title":"WD proactive idea","body":"","state":"inbox","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1,"product":"workdeck","discovery_mode":"proactive","suggested_bot":"gemini","priority":"P1"}
    """#)
    let rInboxUnassigned = try decodeRecord(#"""
    {"id":"IDEA-2","title":"Unassigned idea","body":"","state":"inbox","created":"2026-12-26T10:00:00Z","updated":"2026-12-26T10:00:00Z","revision":1,"suggested_bot":"claude","priority":"P2"}
    """#)
    model.replaceRecordsForTesting([rTodoWD, rTodoUnassigned, rDoingWD, rVerifyWD, rInboxWD, rInboxUnassigned])

    // Global baseline (no productFilter)
    #expect(model.hasProductFilter == false)
    #expect(model.hasActiveTrayFilter == false)
    #expect(model.hasAnyWorkspaceWork == true)
    #expect(model.stageCount(.todo) == 2)
    #expect(model.stageCount(.active) == 1)
    #expect(model.stageCount(.confirm) == 1)
    #expect(model.stageCount(.inbox) == 2)
    #expect(model.filteredOpenTodoCount == 2)
    #expect(model.filteredActiveRunningCount == 2)
    #expect(model.filteredInboxProactiveCount == 1)

    // Filter to unassigned: active & confirm become 0, global badges stay unchanged
    model.inboxProductFilter = "workdeck"
    model.filterByProduct("未归类")
    #expect(model.productFilter == "__unassigned__")
    #expect(model.inboxProductFilter == nil)
    #expect(model.hasProductFilter == true)
    #expect(model.hasActiveTrayFilter == true)
    #expect(model.stageCount(.todo) == 1)
    #expect(model.stageCount(.active) == 0)
    #expect(model.stageCount(.confirm) == 0)
    #expect(model.stageCount(.inbox) == 1)
    #expect(model.filteredOpenTodoCount == 1)
    #expect(model.filteredActiveRunningCount == 0)
    #expect(model.filteredInboxProactiveCount == 0)
    #expect(model.inboxSuggestedAgents == ["claude"])
    #expect(model.inboxPriorities == ["P2"])
    // Global badges remain global
    #expect(model.pendingAttentionCount == 1)
    #expect(model.activeRunningCount == 2)

    // Filter to workdeck
    model.filterByProduct("workdeck")
    #expect(model.stageCount(.todo) == 1)
    #expect(model.stageCount(.active) == 1)
    #expect(model.stageCount(.confirm) == 1)
    #expect(model.stageCount(.inbox) == 1)
    #expect(model.filteredOpenTodoCount == 1)
    #expect(model.filteredActiveRunningCount == 2)
    #expect(model.filteredInboxProactiveCount == 1)
    #expect(model.inboxSuggestedAgents == ["gemini"])
    #expect(model.inboxPriorities == ["P1"])

    // Reset clears all tray filters
    model.inboxProactiveOnly = true
    model.resetAllTrayFilters()
    #expect(model.hasProductFilter == false)
    #expect(model.hasActiveTrayFilter == false)
    #expect(model.inboxProactiveOnly == false)
    #expect(model.stageCount(.active) == 1)
  }

  @MainActor
  @Test("Empty tray keeps TrayTable drop types and pasteboard capture payload intact")
  func testEmptyTrayPreservesDragCapture() throws {
    let model = WorkspaceModel(
      endpoint: URL(fileURLWithPath: "/tmp"),
      location: WorkspaceLocation(root: "/tmp", data: "/tmp/.workdeck"),
      chooseRoot: {}
    )
    model.area = .tray
    model.workflowStage = .active
    model.replaceRecordsForTesting([])

    // Empty tray has no non-section rows (overlay shows) while TrayTable remains mounted
    #expect(model.rows().contains(where: { !$0.section }) == false)
    #expect(TrayTable.draggedTypes.contains(.fileURL))
    #expect(TrayTable.draggedTypes.contains(.URL))
    #expect(TrayTable.draggedTypes.contains(.string))
    #expect(TrayTable.draggedTypes.contains(TrayTable.Coordinator.localType))

    // File URL capture payload
    let pbFile = NSPasteboard.withUniqueName()
    let fileURL = URL(fileURLWithPath: "/tmp/design-spec.md")
    pbFile.writeObjects([fileURL as NSURL])
    let filePayload = TrayTable.Coordinator.capturePayload(from: pbFile)
    #expect(filePayload?.body == fileURL.absoluteString)
    #expect(filePayload?.title == "design-spec.md")

    // Plain text capture payload
    let pbText = NSPasteboard.withUniqueName()
    pbText.setString("Capture dropped note", forType: .string)
    let textPayload = TrayTable.Coordinator.capturePayload(from: pbText)
    #expect(textPayload?.body == "Capture dropped note")
    #expect(textPayload?.title == nil)

    // Whitespace-only string is rejected
    let pbBlank = NSPasteboard.withUniqueName()
    pbBlank.setString("   \n\t  ", forType: .string)
    #expect(TrayTable.Coordinator.capturePayload(from: pbBlank) == nil)
  }
}
