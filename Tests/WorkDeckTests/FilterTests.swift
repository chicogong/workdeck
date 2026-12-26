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
}
