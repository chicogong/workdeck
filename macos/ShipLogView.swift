import SwiftUI

enum ShipLogWindow: String, CaseIterable, Identifiable {
  case today
  case week
  case month

  var id: String { rawValue }

  func label(_ en: Bool) -> String {
    switch self {
    case .today: return en ? "Today" : "今天"
    case .week: return en ? "7d" : "近 7 天"
    case .month: return en ? "30d" : "近 30 天"
    }
  }

  func cutoffDate(from now: Date = Date(), calendar: Calendar = .current) -> Date {
    let cal = calendar
    let startOfToday = cal.startOfDay(for: now)
    switch self {
    case .today: return startOfToday
    case .week: return cal.date(byAdding: .day, value: -6, to: startOfToday) ?? startOfToday
    case .month: return cal.date(byAdding: .day, value: -29, to: startOfToday) ?? startOfToday
    }
  }
}

enum ShipOutcomeKind: String, Equatable {
  case shipped
  case pendingVerify
  case progressed

  var sortOrder: Int {
    switch self {
    case .pendingVerify: return 0
    case .shipped: return 1
    case .progressed: return 2
    }
  }

  func badgeLabel(_ en: Bool) -> String {
    switch self {
    case .shipped: return en ? "Shipped" : "已交付"
    case .pendingVerify: return en ? "Verify" : "待验收"
    case .progressed: return en ? "In Progress" : "推进中"
    }
  }

  var symbol: String {
    switch self {
    case .shipped: return "checkmark.circle.fill"
    case .pendingVerify: return "tray.and.arrow.down.fill"
    case .progressed: return "play.circle.fill"
    }
  }

  var tint: Color {
    switch self {
    case .shipped: return adaptivePine
    case .pendingVerify: return Color.orange
    case .progressed: return Color.blue
    }
  }
}

struct ShipLogEntry: Identifiable, Equatable {
  var id: String { record.id }
  let record: WorkRecord
  let kind: ShipOutcomeKind
  let actor: String
  let product: String
  let summaryLine: String
  let timestamp: Date
  let checksDone: Int
  let checksTotal: Int
  let hasEvidence: Bool
}

struct ActorCommonalityStat: Identifiable, Equatable {
  var id: String { actor }
  let actor: String
  let deliveredCount: Int
  let verifyCount: Int
  let activeCount: Int
  let reopenCount: Int
  let topProducts: [String]
  let specialtyTag: String

  var firstPassRate: Int? {
    let total = deliveredCount + reopenCount
    guard total > 0 else { return nil }
    return Int((Double(deliveredCount) / Double(total) * 100).rounded())
  }
}

enum ShipLogEngine {
  private static let systemActors: Set<String> = ["", "workdeck", "scheduler", "launchd"]

  static func cleanOneLine(_ raw: String?, limit: Int = 96) -> String {
    guard let raw, !raw.isEmpty else { return "" }
    let normalized = raw.replacingOccurrences(of: "\r\n", with: "\n")
    for line in normalized.split(separator: "\n", omittingEmptySubsequences: true) {
      let trimmed = line
        .trimmingCharacters(in: .whitespacesAndNewlines)
        .trimmingCharacters(in: CharacterSet(charactersIn: "#-*•> "))
        .trimmingCharacters(in: .whitespacesAndNewlines)
      if trimmed.isEmpty { continue }
      if trimmed.count <= limit { return trimmed }
      return String(trimmed.prefix(limit - 1)) + "…"
    }
    return ""
  }

  static func resolveActor(for r: WorkRecord) -> String {
    if let ev = (r.history ?? []).reversed().first(where: { !systemActors.contains($0.actor.lowercased()) }) {
      return ev.actor
    }
    for candidate in [r.owner, r.reportBy, r.assignee, r.reporter] {
      if let c = candidate?.trimmingCharacters(in: .whitespacesAndNewlines),
         !c.isEmpty, !systemActors.contains(c.lowercased())
      {
        return c
      }
    }
    return "human"
  }

  static func resolveProduct(for r: WorkRecord) -> String {
    let raw = (r.parsedMeta.product ?? r.product ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
    if raw.isEmpty || ["P0", "P1", "P2", "P3", "P4"].contains(raw.uppercased()) {
      return "未归类"
    }
    return raw
  }

  static func buildEntries(
    records: [WorkRecord],
    window: ShipLogWindow,
    now: Date = Date(),
    calendar: Calendar = .current
  ) -> [ShipLogEntry] {
    let cutoff = window.cutoffDate(from: now, calendar: calendar)
    var out: [ShipLogEntry] = []

    for r in records where r.isTask || r.isTodo {
      guard r.state != "canceled" else { continue }
      let ts = workDate(r.updated) ?? workDate(r.created) ?? .distantPast
      let recentEvents = (r.history ?? []).filter { (workDate($0.at) ?? .distantPast) >= cutoff }
      let inWindow = ts >= cutoff || !recentEvents.isEmpty
      guard inWindow else { continue }

      let kind: ShipOutcomeKind?
      if r.state == "done" || r.state == "completed" {
        kind = .shipped
      } else if r.isTask && (r.state == "verify" || r.state == "review") {
        kind = .pendingVerify
      } else if (r.isTask && r.state == "doing") || (r.isTodo && r.state == "todo" && !(r.owner ?? "").isEmpty) {
        kind = .progressed
      } else {
        kind = nil
      }
      guard let kind else { continue }

      let latestTs = recentEvents.compactMap { workDate($0.at) }.max() ?? ts
      let lastNote = recentEvents.reversed().compactMap { cleanOneLine($0.note) }.first(where: { !$0.isEmpty })
      let reportLine = cleanOneLine(r.report)
      let bodyLine = cleanOneLine(r.body)
      let summary = !reportLine.isEmpty ? reportLine : (!(lastNote ?? "").isEmpty ? lastNote! : bodyLine)

      let checks = r.checks ?? []
      let checksDone = checks.filter(\.done).count
      let hasEvidence = !(r.evidence ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty

      out.append(
        ShipLogEntry(
          record: r,
          kind: kind,
          actor: resolveActor(for: r),
          product: resolveProduct(for: r),
          summaryLine: summary,
          timestamp: latestTs,
          checksDone: checksDone,
          checksTotal: checks.count,
          hasEvidence: hasEvidence
        )
      )
    }

    return out.sorted { a, b in
      if a.kind.sortOrder != b.kind.sortOrder { return a.kind.sortOrder < b.kind.sortOrder }
      if a.timestamp != b.timestamp { return a.timestamp > b.timestamp }
      return a.record.id < b.record.id
    }
  }

  static func buildActorStats(
    records: [WorkRecord],
    window: ShipLogWindow,
    now: Date = Date(),
    calendar: Calendar = .current
  ) -> [ActorCommonalityStat] {
    let cutoff = window.cutoffDate(from: now, calendar: calendar)
    struct Acc {
      var delivered = 0
      var verify = 0
      var active = 0
      var reopen = 0
      var ideas = 0
      var products: [String: Int] = [:]
    }
    var map: [String: Acc] = [:]

    for r in records where r.isTask || r.isTodo || r.isIdea {
      let ts = workDate(r.updated) ?? workDate(r.created) ?? .distantPast
      let recentEvents = (r.history ?? []).filter { (workDate($0.at) ?? .distantPast) >= cutoff }
      guard ts >= cutoff || !recentEvents.isEmpty else { continue }

      let actor = resolveActor(for: r)
      guard !systemActors.contains(actor.lowercased()) else { continue }
      var acc = map[actor] ?? Acc()

      let prod = resolveProduct(for: r)
      if prod != "未归类" {
        acc.products[prod, default: 0] += 1
      }

      if r.isIdea {
        acc.ideas += 1
      } else if r.state == "done" || r.state == "completed" {
        acc.delivered += 1
      } else if r.isTask && (r.state == "verify" || r.state == "review") {
        acc.verify += 1
      } else if r.isTask && r.state == "doing" {
        acc.active += 1
      }

      acc.reopen += recentEvents.filter { $0.action == "reopen" }.count
      map[actor] = acc
    }

    return map.compactMap { actor, acc -> ActorCommonalityStat? in
      let total = acc.delivered + acc.verify + acc.active + acc.ideas
      guard total > 0 else { return nil }
      let topProducts = acc.products
        .sorted { a, b in a.value != b.value ? a.value > b.value : a.key < b.key }
        .prefix(3)
        .map(\.key)

      let specialty: String
      if acc.delivered >= 3 && acc.delivered >= acc.ideas {
        specialty = "主力交付"
      } else if acc.verify > 0 && acc.delivered == 0 {
        specialty = "待验收收口"
      } else if acc.ideas > acc.delivered + acc.active {
        specialty = "巡检与提案"
      } else if acc.active > 0 {
        specialty = "持续推进中"
      } else {
        specialty = "协作交付"
      }

      return ActorCommonalityStat(
        actor: actor,
        deliveredCount: acc.delivered,
        verifyCount: acc.verify,
        activeCount: acc.active,
        reopenCount: acc.reopen,
        topProducts: topProducts,
        specialtyTag: specialty
      )
    }
    .sorted { a, b in
      let sa = a.deliveredCount * 3 + a.verifyCount * 2 + a.activeCount
      let sb = b.deliveredCount * 3 + b.verifyCount * 2 + b.activeCount
      if sa != sb { return sa > sb }
      return a.actor < b.actor
    }
  }
}

struct ShipLogSection: View {
  @ObservedObject var model: WorkspaceModel
  @State private var window: ShipLogWindow = .today
  @State private var selectedProduct: String? = nil
  @State private var showAllEntries = false
  @State private var sendBackRecordID: String? = nil
  @State private var sendBackNote = ""

  private var isEN: Bool { model.language == .en }

  private struct ShipLogSummary {
    var shippedCount = 0
    var verifyCount = 0
    var doingCount = 0
    var productCounts: [String: Int] = [:]
    var contributorActors: [String] = []
  }

  private func summarize(_ entries: [ShipLogEntry]) -> ShipLogSummary {
    var summary = ShipLogSummary()
    var seenActors = Set<String>()
    for e in entries {
      switch e.kind {
      case .shipped: summary.shippedCount += 1
      case .pendingVerify: summary.verifyCount += 1
      case .progressed: summary.doingCount += 1
      }
      if e.product != "未归类" {
        summary.productCounts[e.product, default: 0] += 1
      }
      if seenActors.insert(e.actor).inserted {
        summary.contributorActors.append(e.actor)
      }
    }
    return summary
  }


  var body: some View {
    let entries = model.cachedShipLogEntries(window: window)
    let actorStats = model.cachedShipLogActorStats(window: window)
    let baseSummary = summarize(entries)
    let productCounts = baseSummary.productCounts
    let distinctProducts = productCounts
      .sorted { $0.value != $1.value ? $0.value > $1.value : $0.key < $1.key }
      .map(\.key)
    let filteredEntries = selectedProduct.map { prod in
      entries.filter { $0.product == prod }
    } ?? entries
    let displaySummary = selectedProduct == nil ? baseSummary : summarize(filteredEntries)
    let shippedCount = displaySummary.shippedCount
    let verifyCount = displaySummary.verifyCount
    let doingCount = displaySummary.doingCount
    let contributorActors = displaySummary.contributorActors

    VStack(alignment: .leading, spacing: 12) {
      HStack(alignment: .center, spacing: 10) {
        VStack(alignment: .leading, spacing: 2) {
          HStack(spacing: 8) {
            Text(model.L("迭代与交付日志", "Ship Log"))
              .font(.headline)
            if !contributorActors.isEmpty {
              ActorAvatarStack(actors: contributorActors, maxVisible: 5, size: 20)
            }
          }
          Text(
            model.L(
              "按交付结果聚合 · 已交付 \(shippedCount) · 待验收 \(verifyCount) · 推进中 \(doingCount)",
              "Outcome-grouped · \(shippedCount) shipped · \(verifyCount) to verify · \(doingCount) active"
            )
          )
          .font(.caption)
          .foregroundStyle(Color.secondary)
        }
        Spacer()
        Picker("", selection: $window) {
          ForEach(ShipLogWindow.allCases) { w in
            Text(w.label(isEN)).tag(w)
          }
        }
        .pickerStyle(.segmented)
        .labelsHidden()
        .frame(width: 196)
        .onChange(of: window) { _ in
          selectedProduct = nil
          showAllEntries = false
        }
      }

      if distinctProducts.count >= 2 {
        ScrollView(.horizontal, showsIndicators: false) {
          HStack(spacing: 6) {
            productFilterChip(title: model.L("全部 (\(entries.count))", "All (\(entries.count))"), active: selectedProduct == nil) {
              selectedProduct = nil
            }
            ForEach(distinctProducts, id: \.self) { prod in
              let count = productCounts[prod] ?? 0
              productFilterChip(title: "\(prod) (\(count))", active: selectedProduct == prod) {
                selectedProduct = selectedProduct == prod ? nil : prod
              }
            }
          }
        }
      }

      if filteredEntries.isEmpty {
        HStack(spacing: 8) {
          Image(systemName: selectedProduct == nil ? "sparkles" : "line.3.horizontal.decrease.circle")
            .foregroundStyle(Color.secondary)
          if let prod = selectedProduct {
            Text(
              model.L(
                "当前产品（\(prod)）在该时间窗口内暂无记录。",
                "No entries for \(prod) in this time window."
              )
            )
            .font(.callout)
            .foregroundStyle(Color.secondary)
            Spacer(minLength: 4)
            Button(model.L("查看全部产品", "Show All Products")) {
              selectedProduct = nil
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
          } else {
            Text(
              model.L(
                "当前时间窗口内暂无交付或推进记录，可切换到「近 7 天」查看完整迭代轨迹。",
                "No shipped or active outcomes in this window. Switch to 7d to inspect recent iterations."
              )
            )
            .font(.callout)
            .foregroundStyle(Color.secondary)
          }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
          RoundedRectangle(cornerRadius: 10, style: .continuous)
            .fill(Color(nsColor: .controlBackgroundColor))
        )
      } else {
        let visible = showAllEntries ? filteredEntries : Array(filteredEntries.prefix(6))
        LazyVStack(spacing: 7) {
          ForEach(visible) { entry in
            shipEntryRow(entry)
          }
        }
        if filteredEntries.count > 6 {
          Button(showAllEntries ? model.L("收起部分记录", "Show fewer") : model.L("展开全部 \(filteredEntries.count) 条交付记录", "Show all \(filteredEntries.count) entries")) {
            showAllEntries.toggle()
          }
          .buttonStyle(.link)
          .font(.caption)
        }
      }

      if !actorStats.isEmpty {
        actorCommonalitySection(actorStats)
      }
    }
  }

  private func productFilterChip(title: String, active: Bool, action: @escaping () -> Void) -> some View {
    Button(action: action) {
      Text(title)
        .font(.caption.weight(.medium))
        .foregroundStyle(active ? Color.white : Color.primary)
        .padding(.horizontal, 9)
        .padding(.vertical, 4)
        .background(
          Capsule(style: .continuous)
            .fill(active ? adaptivePine : Color(nsColor: .controlBackgroundColor))
        )
        .overlay(
          Capsule(style: .continuous)
            .strokeBorder(active ? adaptivePine : Color.primary.opacity(0.10), lineWidth: 0.8)
        )
    }
    .buttonStyle(.plain)
  }

  private func shipEntryRow(_ entry: ShipLogEntry) -> some View {
    let r = entry.record
    let isSendingBack = sendBackRecordID == r.id

    return VStack(alignment: .leading, spacing: 7) {
      HStack(alignment: .top, spacing: 10) {
        ActorAvatarView(actor: entry.actor, size: 24, showLiveDot: entry.kind == .progressed)
          .padding(.top, 2)

        VStack(alignment: .leading, spacing: 3) {
          HStack(spacing: 6) {
            Label(entry.kind.badgeLabel(isEN), systemImage: entry.kind.symbol)
              .font(.caption2.weight(.semibold))
              .foregroundStyle(entry.kind.tint)
              .lineLimit(1)
              .padding(.horizontal, 6)
              .padding(.vertical, 2)
              .background(Capsule().fill(entry.kind.tint.opacity(0.12)))
              .fixedSize(horizontal: true, vertical: false)

            if entry.product != "未归类" {
              Text(entry.product)
                .font(.caption2.weight(.medium))
                .foregroundStyle(Color.secondary)
                .lineLimit(1)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Capsule().fill(Color.primary.opacity(0.06)))
                .fixedSize(horizontal: true, vertical: false)
            }

            Text(r.parsedMeta.title)
              .font(.subheadline.weight(.medium))
              .foregroundStyle(Color.primary)
              .lineLimit(1)
              .truncationMode(.tail)

            Spacer(minLength: 4)

            Text(workRelativeTime(r.updated))
              .font(.caption2)
              .foregroundStyle(Color.secondary)
              .lineLimit(1)
              .fixedSize(horizontal: true, vertical: false)
          }

          if !entry.summaryLine.isEmpty {
            Text(entry.summaryLine)
              .font(.caption)
              .foregroundStyle(Color.secondary)
              .lineLimit(2)
          }

          HStack(spacing: 8) {
            Text("@\(entry.actor)")
              .font(.caption2.weight(.medium))
              .foregroundStyle(Color.secondary)

            if entry.checksTotal > 0 {
              Label("\(entry.checksDone)/\(entry.checksTotal)", systemImage: "checklist")
                .font(.caption2)
                .foregroundStyle(entry.checksDone == entry.checksTotal ? adaptivePine : Color.secondary)
            }

            if entry.hasEvidence {
              Label(model.L("有验证证据", "Evidence"), systemImage: "checkmark.shield")
                .font(.caption2)
                .foregroundStyle(adaptivePine)
            }

            Spacer()

            if entry.kind == .pendingVerify && r.state == "verify" {
              Button(model.L("验收", "Accept")) {
                model.act("accept", r)
              }
              .buttonStyle(.borderedProminent)
              .tint(adaptivePine)
              .controlSize(.mini)
              .disabled(model.isInFlight(r.id))

              Button(model.L("退回", "Send back")) {
                if isSendingBack {
                  sendBackRecordID = nil
                  sendBackNote = ""
                } else {
                  sendBackRecordID = r.id
                  sendBackNote = ""
                }
              }
              .buttonStyle(.bordered)
              .controlSize(.mini)
              .disabled(model.isInFlight(r.id))
            }

            Button {
              model.copyDeepLink(for: r)
            } label: {
              Image(systemName: "link")
                .font(.caption2)
                .foregroundStyle(Color.secondary)
            }
            .buttonStyle(.plain)
            .help(model.L("复制 workdeck:// 直达链接", "Copy workdeck:// deep link"))

            Button {
              model.reveal(r)
            } label: {
              Image(systemName: "chevron.right")
                .font(.caption2)
                .foregroundStyle(Color.secondary)
            }
            .buttonStyle(.plain)
            .help(model.L("打开详情", "Open detail"))
          }
        }
      }

      if isSendingBack {
        HStack(spacing: 6) {
          TextField(model.L("输入退回原因（回车提交）…", "Reason to send back…"), text: $sendBackNote)
            .textFieldStyle(.roundedBorder)
            .font(.caption)
            .onSubmit { submitSendBack(r) }
          Button(model.L("确认退回", "Send")) { submitSendBack(r) }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .disabled(sendBackNote.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || model.isInFlight(r.id))
          Button(model.L("取消", "Cancel")) {
            sendBackRecordID = nil
            sendBackNote = ""
          }
          .buttonStyle(.plain)
          .font(.caption)
          .foregroundStyle(Color.secondary)
        }
        .padding(.leading, 34)
      }
    }
    .padding(.horizontal, 11)
    .padding(.vertical, 9)
    .background(
      RoundedRectangle(cornerRadius: 9, style: .continuous)
        .fill(Color(nsColor: .controlBackgroundColor))
    )
    .overlay(
      RoundedRectangle(cornerRadius: 9, style: .continuous)
        .strokeBorder(Color.primary.opacity(0.07), lineWidth: 0.8)
    )
    .contentShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
    .onTapGesture {
      model.reveal(r)
    }
  }

  private func submitSendBack(_ r: WorkRecord) {
    let reason = sendBackNote.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !reason.isEmpty else { return }
    model.act("reopen", r, ["note": reason])
    sendBackRecordID = nil
    sendBackNote = ""
  }

  private func actorCommonalitySection(_ actorStats: [ActorCommonalityStat]) -> some View {
    let cols = [GridItem(.flexible(), spacing: 8), GridItem(.flexible(), spacing: 8)]
    return VStack(alignment: .leading, spacing: 8) {
      HStack {
        Text(model.L("协作者产出与共性（\(window.label(false))）", "Contributor Patterns (\(window.label(true)))"))
          .font(.subheadline.weight(.semibold))
        Spacer()
        Text(model.L("\(actorStats.count) 位活跃协作者", "\(actorStats.count) active"))
          .font(.caption2)
          .foregroundStyle(Color.secondary)
      }
      LazyVGrid(columns: cols, spacing: 8) {
        ForEach(Array(actorStats.prefix(6))) { stat in
          Button {
            if stat.actor != "human" {
              model.showAgent(stat.actor)
            }
          } label: {
            HStack(alignment: .center, spacing: 9) {
              ActorAvatarView(actor: stat.actor, size: 26, showLiveDot: stat.activeCount > 0)
              VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                  Text(stat.actor)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(Color.primary)
                    .lineLimit(1)
                  Text(stat.specialtyTag)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(adaptivePine)
                    .lineLimit(1)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 1)
                    .background(Capsule().fill(adaptivePine.opacity(0.11)))
                    .fixedSize(horizontal: true, vertical: false)
                }
                Text(
                  [
                    stat.deliveredCount > 0 ? "交付 \(stat.deliveredCount)" : nil,
                    stat.verifyCount > 0 ? "待验 \(stat.verifyCount)" : nil,
                    stat.activeCount > 0 ? "进行中 \(stat.activeCount)" : nil,
                    stat.firstPassRate.map { "一次通过 \($0)%" },
                  ]
                  .compactMap { $0 }
                  .joined(separator: " · ")
                )
                .font(.caption2)
                .foregroundStyle(Color.secondary)
                .lineLimit(1)
                if !stat.topProducts.isEmpty {
                  Text(stat.topProducts.joined(separator: " · "))
                    .font(.system(size: 10))
                    .foregroundStyle(Color.secondary.opacity(0.85))
                    .lineLimit(1)
                }
              }
              Spacer(minLength: 0)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .background(
              RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(Color(nsColor: .controlBackgroundColor))
            )
            .overlay(
              RoundedRectangle(cornerRadius: 8, style: .continuous)
                .strokeBorder(Color.primary.opacity(0.07), lineWidth: 0.8)
            )
            .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
          }
          .buttonStyle(.plain)
        }
      }
    }
    .padding(.top, 4)
  }
}
