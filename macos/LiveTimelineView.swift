import SwiftUI

enum WorkTimelineKind: String, Equatable {
  case taskDone
  case taskVerify
  case taskReopen
  case todoDone
  case commit

  var isDelivery: Bool {
    switch self {
    case .taskDone, .taskVerify, .taskReopen, .todoDone: return true
    case .commit: return false
    }
  }

  func label(isEnglish: Bool) -> String {
    switch self {
    case .taskDone: return isEnglish ? "Delivered" : "已交付"
    case .taskVerify: return isEnglish ? "Pending Verify" : "待验收"
    case .taskReopen: return isEnglish ? "Reopened" : "退回修改"
    case .todoDone: return isEnglish ? "TODO Done" : "待办完成"
    case .commit: return isEnglish ? "Commit" : "提交"
    }
  }

  var symbol: String {
    switch self {
    case .taskDone: return "checkmark.circle.fill"
    case .taskVerify: return "hourglass.circle.fill"
    case .taskReopen: return "arrow.uturn.backward.circle.fill"
    case .todoDone: return "checkmark.square.fill"
    case .commit: return "arrow.triangle.branch"
    }
  }

  var tint: Color {
    switch self {
    case .taskDone: return adaptivePine
    case .taskVerify: return .orange
    case .taskReopen: return .red
    case .todoDone: return Color(red: 0.08, green: 0.54, blue: 0.52)
    case .commit: return .secondary
    }
  }
}

enum WorkTimelineFilter: String, CaseIterable, Identifiable {
  case all
  case deliveries
  case commits
  case proactive

  var id: String { rawValue }

  func label(isEnglish: Bool) -> String {
    switch self {
    case .all: return isEnglish ? "All" : "全部"
    case .deliveries: return isEnglish ? "Deliveries" : "交付与完成"
    case .commits: return isEnglish ? "Commits" : "Git 提交"
    case .proactive: return isEnglish ? "✦ Proactive" : "✦ 主动发现"
    }
  }
}

struct WorkTimelineItem: Identifiable, Equatable {
  let id: String
  let timestamp: String
  let date: Date
  let actor: String
  let kind: WorkTimelineKind
  let title: String
  let subtitle: String?
  let product: String?
  let recordID: String?
  let commitSHA: String?
  let isProactive: Bool
  let isPending: Bool
}

enum WorkTimelineBuilder {
  static func proactiveStats(records: [WorkRecord]) -> (total: Int, closed: Int) {
    let proactive = records.filter { $0.isProactive }
    let closed = proactive.filter { ["done", "completed", "organized"].contains($0.state) }.count
    return (proactive.count, closed)
  }

  static func deliverySummary(records: [WorkRecord]) -> (completed: Int, pendingVerify: Int) {
    let completed = records.filter { ($0.isTask && $0.state == "done") || ($0.isTodo && $0.state == "completed") }.count
    let pendingVerify = records.filter { $0.isTask && $0.state == "verify" }.count
    return (completed, pendingVerify)
  }

  static func build(
    records: [WorkRecord],
    commits: [SyncHistoryCommit],
    filter: WorkTimelineFilter = .all,
    actorFilter: String? = nil,
    limit: Int = 60
  ) -> [WorkTimelineItem] {
    var items: [WorkTimelineItem] = []

    for r in records {
      let meta = r.parsedMeta
      if r.isTask && (r.state == "done" || r.state == "verify") {
        let hist = r.history ?? []
        let latestDoneEvent = hist.reversed().first { ["accept", "report", "done"].contains($0.action) }
        let ts = latestDoneEvent?.at ?? r.updated
        let actor =
          nonEmpty(r.reportBy)
          ?? nonEmpty(latestDoneEvent?.actor)
          ?? nonEmpty(r.owner)
          ?? nonEmpty(r.reporter)
          ?? "agent"
        let kind: WorkTimelineKind = r.state == "done" ? .taskDone : .taskVerify
        items.append(
          WorkTimelineItem(
            id: "rec:\(r.id):\(r.state)",
            timestamp: ts,
            date: workDate(ts) ?? .distantPast,
            actor: actor,
            kind: kind,
            title: meta.title,
            subtitle: r.id,
            product: meta.product,
            recordID: r.id,
            commitSHA: nil,
            isProactive: r.isProactive,
            isPending: r.state == "verify"
          )
        )
      } else if r.isTask, let last = (r.history ?? []).last, last.action == "reopen" {
        items.append(
          WorkTimelineItem(
            id: "rec:\(r.id):reopen",
            timestamp: last.at,
            date: workDate(last.at) ?? .distantPast,
            actor: nonEmpty(last.actor) ?? "owner",
            kind: .taskReopen,
            title: meta.title,
            subtitle: nonEmpty(last.note) ?? r.id,
            product: meta.product,
            recordID: r.id,
            commitSHA: nil,
            isProactive: r.isProactive,
            isPending: true
          )
        )
      } else if r.isTodo && r.state == "completed" {
        let hist = r.history ?? []
        let doneEvt = hist.reversed().first { $0.action == "todo.set" }
        let ts = doneEvt?.at ?? r.updated
        let actor = nonEmpty(doneEvt?.actor) ?? nonEmpty(r.owner) ?? nonEmpty(r.reporter) ?? "human"
        items.append(
          WorkTimelineItem(
            id: "rec:\(r.id):completed",
            timestamp: ts,
            date: workDate(ts) ?? .distantPast,
            actor: actor,
            kind: .todoDone,
            title: meta.title,
            subtitle: r.id,
            product: meta.product,
            recordID: r.id,
            commitSHA: nil,
            isProactive: r.isProactive,
            isPending: false
          )
        )
      }
    }

    for c in commits {
      let ts = c.committedAt
      items.append(
        WorkTimelineItem(
          id: "commit:\(c.sha)",
          timestamp: ts,
          date: workDate(ts) ?? .distantPast,
          actor: nonEmpty(c.actor) ?? "human",
          kind: .commit,
          title: c.displayTitle,
          subtitle: c.shortSHA + (c.pushed ? "" : " · 仅本地"),
          product: nonEmpty(c.product),
          recordID: c.recordIDs?.first,
          commitSHA: c.sha,
          isProactive: false,
          isPending: !c.pushed
        )
      )
    }

    let trimmedActor = actorFilter?.trimmingCharacters(in: .whitespacesAndNewlines)
    let filtered = items.filter { item in
      switch filter {
      case .all: break
      case .deliveries:
        if !item.kind.isDelivery { return false }
      case .commits:
        if item.kind != .commit { return false }
      case .proactive:
        if !item.isProactive { return false }
      }
      if let af = trimmedActor, !af.isEmpty {
        if item.actor.caseInsensitiveCompare(af) != .orderedSame { return false }
      }
      return true
    }

    let sorted = filtered.sorted { a, b in
      if a.date != b.date { return a.date > b.date }
      return a.id < b.id
    }
    return Array(sorted.prefix(max(1, limit)))
  }

  private static func nonEmpty(_ s: String?) -> String? {
    guard let v = s?.trimmingCharacters(in: .whitespacesAndNewlines), !v.isEmpty else { return nil }
    return v
  }
}

private let timelineClockFormatter: DateFormatter = {
  let f = DateFormatter()
  f.locale = Locale(identifier: "en_US_POSIX")
  f.dateFormat = "HH:mm"
  return f
}()

private func timelineClock(_ iso: String) -> String {
  guard let d = workDate(iso) else { return "" }
  return timelineClockFormatter.string(from: d)
}

struct LiveTimelineSectionView: View {
  @ObservedObject var model: WorkspaceModel
  let commits: [SyncHistoryCommit]
  @State private var filter: WorkTimelineFilter = .all
  @State private var selectedActor: String? = nil

  private var isEnglish: Bool { model.L("zh", "en") == "en" }

  private func buildGrouped(_ items: [WorkTimelineItem]) -> [(label: String, items: [WorkTimelineItem])] {
    let cal = Calendar.current
    var today: [WorkTimelineItem] = []
    var yesterday: [WorkTimelineItem] = []
    var earlier: [WorkTimelineItem] = []
    for item in items {
      if cal.isDateInToday(item.date) {
        today.append(item)
      } else if cal.isDateInYesterday(item.date) {
        yesterday.append(item)
      } else {
        earlier.append(item)
      }
    }
    var out: [(String, [WorkTimelineItem])] = []
    if !today.isEmpty { out.append((model.L("今天", "Today"), today)) }
    if !yesterday.isEmpty { out.append((model.L("昨天", "Yesterday"), yesterday)) }
    if !earlier.isEmpty { out.append((model.L("更早", "Earlier"), earlier)) }
    return out
  }

  var body: some View {
    let baseItems = WorkTimelineBuilder.build(
      records: model.records,
      commits: commits,
      filter: .all,
      actorFilter: nil,
      limit: 120
    )
    let actorCounts = baseItems.reduce(into: [String: Int]()) { counts, item in
      counts[item.actor, default: 0] += 1
    }
    let availableActors = actorCounts.sorted { a, b in
      if a.value != b.value { return a.value > b.value }
      return a.key < b.key
    }.prefix(8).map(\.key)
    let items: [WorkTimelineItem] = {
      if filter == .all && selectedActor == nil {
        return Array(baseItems.prefix(50))
      }
      return WorkTimelineBuilder.build(
        records: model.records,
        commits: commits,
        filter: filter,
        actorFilter: selectedActor,
        limit: 50
      )
    }()
    let grouped = buildGrouped(items)
    VStack(alignment: .leading, spacing: 10) {
      HStack(spacing: 6) {
        ForEach(WorkTimelineFilter.allCases) { f in
          let active = filter == f
          Button {
            filter = f
          } label: {
            Text(f.label(isEnglish: isEnglish))
              .font(.caption2.weight(active ? .semibold : .medium))
              .lineLimit(1)
              .foregroundStyle(active ? Color.white : Color.primary)
              .padding(.horizontal, 9)
              .padding(.vertical, 4)
              .background(Capsule().fill(active ? adaptivePine : Color.secondary.opacity(0.11)))
              .fixedSize(horizontal: true, vertical: false)
          }
          .buttonStyle(.plain)
        }
        Spacer(minLength: 4)
        Text("\(items.count) " + model.L("条动态", "events"))
          .font(.caption2.monospacedDigit())
          .foregroundStyle(Color.secondary)
          .lineLimit(1)
          .fixedSize(horizontal: true, vertical: false)
      }

      if !availableActors.isEmpty {
        ScrollView(.horizontal, showsIndicators: false) {
          HStack(spacing: 6) {
            Button {
              selectedActor = nil
            } label: {
              Text(model.L("全部协作者", "All Actors"))
                .font(.caption2.weight(selectedActor == nil ? .semibold : .regular))
                .lineLimit(1)
                .foregroundStyle(selectedActor == nil ? adaptivePine : Color.secondary)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Capsule().fill(selectedActor == nil ? adaptivePine.opacity(0.14) : Color.secondary.opacity(0.08)))
                .fixedSize(horizontal: true, vertical: false)
            }
            .buttonStyle(.plain)

            ForEach(availableActors, id: \.self) { actor in
              let active = selectedActor == actor
              Button {
                selectedActor = active ? nil : actor
              } label: {
                HStack(spacing: 4) {
                  ActorAvatarView(actor: actor, size: 14)
                  Text(actor)
                    .font(.caption2.weight(active ? .semibold : .regular))
                    .lineLimit(1)
                }
                .foregroundStyle(active ? Color.white : Color.primary)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Capsule().fill(active ? ActorBrand.resolve(actor).accentColor(for: actor) : Color.secondary.opacity(0.08)))
                .fixedSize(horizontal: true, vertical: false)
              }
              .buttonStyle(.plain)
            }
          }
        }
      }

      if items.isEmpty {
        let hasFilter = filter != .all || selectedActor != nil
        VStack(spacing: 6) {
          Text(
            hasFilter
              ? model.L("当前筛选下暂无时间线事件", "No timeline events match this filter")
              : model.L("暂无时间线事件", "No timeline events yet")
          )
            .font(.subheadline)
            .foregroundStyle(Color.secondary)
          if hasFilter {
            Button(model.L("重置筛选", "Reset Filters")) {
              filter = .all
              selectedActor = nil
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
          }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 24)
      } else {
        LazyVStack(alignment: .leading, spacing: 14) {
          ForEach(grouped, id: \.label) { group in
            LazyVStack(alignment: .leading, spacing: 0) {
              HStack(spacing: 6) {
                Text(group.label)
                  .font(.caption.weight(.semibold))
                  .foregroundStyle(Color.secondary)
                Text("\(group.items.count)")
                  .font(.caption2.monospacedDigit())
                  .foregroundStyle(Color.secondary.opacity(0.75))
              }
              .padding(.bottom, 6)

              ForEach(Array(group.items.enumerated()), id: \.element.id) { idx, item in
                timelineRow(item, isLast: idx == group.items.count - 1)
              }
            }
          }
        }
      }
    }
  }

  private func timelineRow(_ item: WorkTimelineItem, isLast: Bool) -> some View {
    let brandColor = ActorBrand.resolve(item.actor).accentColor(for: item.actor)
    return HStack(alignment: .top, spacing: 10) {
      Text(timelineClock(item.timestamp))
        .font(.caption2.monospacedDigit())
        .foregroundStyle(Color.secondary)
        .frame(width: 36, alignment: .trailing)
        .padding(.top, 5)

      VStack(spacing: 0) {
        ZStack {
          if item.isPending {
            Circle()
              .stroke(brandColor.opacity(0.85), style: StrokeStyle(lineWidth: 1.5, dash: [3, 2]))
              .frame(width: 26, height: 26)
          } else {
            Circle()
              .stroke(brandColor.opacity(0.35), lineWidth: 1.5)
              .frame(width: 26, height: 26)
          }
          ActorAvatarView(actor: item.actor, size: 20)
        }
        if !isLast {
          Rectangle()
            .fill(brandColor.opacity(0.22))
            .frame(width: 2)
            .frame(maxHeight: .infinity)
            .padding(.vertical, 2)
        }
      }
      .frame(width: 26)

      Button {
        if let sha = item.commitSHA {
          model.select(sha)
        } else if let rid = item.recordID, let rec = model.records.first(where: { $0.id == rid }) {
          model.openRecord(rec)
        }
      } label: {
        VStack(alignment: .leading, spacing: 4) {
          HStack(spacing: 6) {
            HStack(spacing: 3) {
              Image(systemName: item.kind.symbol)
                .font(.system(size: 10, weight: .semibold))
              Text(item.kind.label(isEnglish: isEnglish))
                .font(.caption2.weight(.semibold))
                .lineLimit(1)
            }
            .foregroundStyle(item.kind.tint)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(Capsule().fill(item.kind.tint.opacity(0.12)))
            .fixedSize(horizontal: true, vertical: false)

            ActorBadgePill(actor: item.actor, compact: true)

            if item.isProactive {
              Text(model.L("✦ 主动发现", "✦ Proactive"))
                .font(.caption2.weight(.semibold))
                .foregroundStyle(adaptivePine)
                .lineLimit(1)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Capsule().fill(adaptivePine.opacity(0.12)))
                .fixedSize(horizontal: true, vertical: false)
            }

            if let prod = item.product, !prod.isEmpty {
              Text(prod)
                .font(.caption2)
                .foregroundStyle(Color.secondary)
                .lineLimit(1)
                .padding(.horizontal, 5)
                .padding(.vertical, 1.5)
                .background(RoundedRectangle(cornerRadius: 4).fill(Color.secondary.opacity(0.1)))
                .fixedSize(horizontal: true, vertical: false)
            }

            Spacer(minLength: 4)
            let rel = workRelativeTime(item.timestamp)
            if !rel.isEmpty {
              Text(rel)
                .font(.caption2)
                .foregroundStyle(Color.secondary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
            }
          }

          Text(item.title)
            .font(.subheadline.weight(.medium))
            .foregroundStyle(Color.primary)
            .lineLimit(2)
            .multilineTextAlignment(.leading)

          if let sub = item.subtitle, !sub.isEmpty {
            Text(sub)
              .font(.caption2.monospaced())
              .foregroundStyle(Color.secondary)
              .lineLimit(1)
          }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
          RoundedRectangle(cornerRadius: 9, style: .continuous)
            .fill(Color.primary.opacity(0.025))
        )
        .overlay(
          RoundedRectangle(cornerRadius: 9, style: .continuous)
            .strokeBorder(Color.primary.opacity(0.06), lineWidth: 1)
        )
      }
      .buttonStyle(.plain)
      .padding(.bottom, isLast ? 0 : 8)
    }
  }
}

struct RecordHistoryTimelineView: View {
  let entries: [WorkEvent]

  private func actionTint(_ action: String) -> Color {
    switch action {
    case "accept", "approve", "done": return adaptivePine
    case "report", "verify": return .orange
    case "reopen", "block", "decline": return .red
    case "claim", "todo.claim", "ready": return Color(red: 0.22, green: 0.44, blue: 0.96)
    default: return .secondary
    }
  }

  var body: some View {
    if entries.isEmpty {
      Text("暂无流转记录").font(.caption).foregroundStyle(.secondary)
    } else {
      VStack(alignment: .leading, spacing: 0) {
        ForEach(Array(entries.enumerated()), id: \.offset) { idx, e in
          let isLast = idx == entries.count - 1
          let tint = actionTint(e.action)
          HStack(alignment: .top, spacing: 10) {
            VStack(spacing: 0) {
              ActorAvatarView(actor: e.actor, size: 20)
              if !isLast {
                Rectangle()
                  .fill(Color.secondary.opacity(0.22))
                  .frame(width: 1.5)
                  .frame(maxHeight: .infinity)
                  .padding(.vertical, 3)
              }
            }
            .frame(width: 20)

            VStack(alignment: .leading, spacing: 4) {
              HStack(spacing: 6) {
                ActorBadgePill(actor: e.actor, compact: true)
                Text(eventNames[e.action] ?? e.action)
                  .font(.caption2.weight(.semibold))
                  .foregroundStyle(tint)
                  .lineLimit(1)
                  .padding(.horizontal, 6)
                  .padding(.vertical, 2)
                  .background(Capsule().fill(tint.opacity(0.12)))
                  .fixedSize(horizontal: true, vertical: false)
                Spacer(minLength: 4)
                Text(workFormatDateTime(e.at))
                  .font(.caption2.monospacedDigit())
                  .foregroundStyle(Color.secondary)
                  .lineLimit(1)
                  .fixedSize(horizontal: true, vertical: false)
              }
              if let note = e.note, !note.isEmpty {
                Text(note)
                  .font(.callout)
                  .foregroundStyle(Color.primary.opacity(0.9))
                  .textSelection(.enabled)
              }
            }
            .padding(.bottom, isLast ? 2 : 12)
          }
        }
      }
      .padding(.top, 4)
    }
  }
}
