import AppKit
import Foundation

enum WorkDeckDeepLink: Equatable {
  case record(id: String, preferVerify: Bool)
  case agent(name: String)
  case product(name: String)
  case board

  static func parse(_ url: URL) -> WorkDeckDeepLink? {
    guard url.scheme?.lowercased() == "workdeck" else { return nil }
    var segments: [String] = []
    if let host = url.host, !host.isEmpty {
      segments.append(host)
    }
    for comp in url.pathComponents where comp != "/" && !comp.isEmpty {
      segments.append(comp)
    }
    guard let first = segments.first?.lowercased() else { return .board }
    let arg = segments.dropFirst().joined(separator: "/")
      .removingPercentEncoding?
      .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""

    switch first {
    case "record", "task", "todo", "idea", "item":
      guard !arg.isEmpty else { return nil }
      return .record(id: arg, preferVerify: false)
    case "verify", "review":
      guard !arg.isEmpty else { return nil }
      return .record(id: arg, preferVerify: true)
    case "agent":
      guard !arg.isEmpty else { return nil }
      return .agent(name: arg)
    case "product":
      guard !arg.isEmpty else { return nil }
      return .product(name: arg)
    case "board", "ship-log", "shiplog", "home":
      return .board
    default:
      // Direct ID shorthand: workdeck://TASK-xxxx
      if first.hasPrefix("task-") || first.hasPrefix("todo-") || first.hasPrefix("idea-")
        || first.hasPrefix("sched-") || first.hasPrefix("notice-")
      {
        return .record(id: segments[0], preferVerify: false)
      }
      return nil
    }
  }

  static func linkString(for record: WorkRecord) -> String {
    if record.state == "verify" || record.state == "review" {
      return "workdeck://verify/\(record.id)"
    }
    return "workdeck://record/\(record.id)"
  }
}

@MainActor extension WorkspaceModel {
  func copyDeepLink(for record: WorkRecord) {
    let link = WorkDeckDeepLink.linkString(for: record)
    NSPasteboard.general.clearContents()
    NSPasteboard.general.setString(link, forType: .string)
    notify(L("已复制直达链接：\(link)", "Copied link: \(link)"))
  }

  func handleDeepLink(_ url: URL) {
    guard let target = WorkDeckDeepLink.parse(url) else {
      notify(L("无法识别的 WorkDeck 链接：\(url.absoluteString)", "Unrecognized WorkDeck link: \(url.absoluteString)"))
      return
    }
    switch target {
    case .board:
      navigate(.board)
    case .agent(let name):
      showAgent(name)
    case .product(let name):
      filterByProduct(name)
    case .record(let id, let preferVerify):
      if let found = records.first(where: { $0.id.caseInsensitiveCompare(id) == .orderedSame }) {
        revealDeepLinkedRecord(found, preferVerify: preferVerify)
      } else {
        Task {
          await refresh()
          if let found = records.first(where: { $0.id.caseInsensitiveCompare(id) == .orderedSame }) {
            revealDeepLinkedRecord(found, preferVerify: preferVerify)
          } else {
            notify(L("未在当前工作区找到记录：\(id)", "Record not found in workspace: \(id)"))
          }
        }
      }
    }
  }

  private func revealDeepLinkedRecord(_ record: WorkRecord, preferVerify: Bool) {
    reveal(record)
    if preferVerify && WorkflowStage.confirm.matches(record) {
      workflowStage = .confirm
      selected = record.id
    }
  }
}
