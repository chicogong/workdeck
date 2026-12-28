import AppKit
import SwiftUI

private struct BoardKpiCard: View {
  let title: String
  let value: Int
  let detail: String
  let accent: Color
  var liveDot: Bool = false
  let action: () -> Void
  @State private var hovering = false

  var body: some View {
    Button(action: action) {
      VStack(alignment: .leading, spacing: 5) {
        HStack(spacing: 6) {
          if liveDot {
            Circle()
              .fill(Color.green)
              .frame(width: 7, height: 7)
          }
          Text(title)
            .font(.caption.weight(.medium))
            .foregroundStyle(Color.secondary)
        }
        Text(String(value))
          .font(.system(size: 26, weight: .semibold, design: .rounded))
          .foregroundStyle(accent)
        Text(detail)
          .font(.caption2)
          .foregroundStyle(Color.secondary)
          .lineLimit(1)
      }
      .frame(maxWidth: .infinity, alignment: .leading)
      .padding(13)
      .background(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .fill(Color(nsColor: .controlBackgroundColor))
      )
      .overlay(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .strokeBorder(
            hovering ? adaptivePine.opacity(0.6) : Color.primary.opacity(0.08),
            lineWidth: 1
          )
      )
      .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
    }
    .buttonStyle(.plain)
    .onHover { hovering = $0 }
  }
}

private struct ProductProgressStat: Identifiable {
  let id: String
  let name: String
  let total: Int
  let done: Int
  let fresh: Int
  var open: Int { max(0, total - done) }
  var ratio: Double { total > 0 ? Double(done) / Double(total) : 0 }
  var percent: Int { Int((ratio * 100).rounded()) }
}

struct BoardOverview: View {
  @ObservedObject var model: WorkspaceModel
  @State private var sendBackRecordID: String? = nil
  @State private var sendBackNote = ""

  private var allWork: [WorkRecord] {
    model.records.filter { $0.isTodo || $0.isTask || $0.isIdea }
  }
  private var doingTasks: [WorkRecord] {
    model.records.filter {
      ($0.isTask && $0.state == "doing")
        || ($0.isTodo && $0.state == "todo" && !($0.owner ?? "").isEmpty)
    }
  }
  private var waitingTasks: [WorkRecord] {
    model.records
      .filter { $0.isTask && ($0.isUrgentDecision || ["verify", "review"].contains($0.state)) }
      .sorted { a, b in
        if a.isUrgentDecision != b.isUrgentDecision { return a.isUrgentDecision }
        return (a.priority ?? "P2") < (b.priority ?? "P2")
      }
  }
  private var pendingSuggestions: [WorkRecord] {
    model.records.filter {
      $0.isSuggestion && $0.state == "inbox" && ($0.suggestionState ?? "pending") == "pending"
    }
  }
  private var p01TodoCount: Int {
    model.openTodos.filter { ["P0", "P1"].contains($0.parsedMeta.priority ?? "") }.count
  }
  private var fresh24Count: Int {
    allWork.filter {
      !["done", "completed", "canceled"].contains($0.state) && workFreshLevel($0.created) > 0
    }.count
  }
  private var activeAgentCount: Int {
    model.agents.filter { !$0.active.isEmpty }.count
  }
  private var productStats: [ProductProgressStat] {
    let priorityTokens: Set<String> = ["P0", "P1", "P2", "P3", "P4"]
    let canonicalNames = Dictionary(
      model.products.map { ($0.name.lowercased(), $0.name) },
      uniquingKeysWith: { first, _ in first }
    )
    var map: [String: (display: String, total: Int, done: Int, fresh: Int)] = [:]
    for r in allWork where r.state != "canceled" {
      let raw = (r.parsedMeta.product ?? r.product ?? "").trimmingCharacters(in: .whitespaces)
      let normalized = (raw.isEmpty || priorityTokens.contains(raw.uppercased())) ? "未归类" : raw
      let key = normalized.lowercased()
      let preferredName = canonicalNames[key] ?? map[key]?.display ?? normalized
      var cur = map[key] ?? (preferredName, 0, 0, 0)
      cur.total += 1
      let isDone = ["done", "completed"].contains(r.state)
      if isDone { cur.done += 1 }
      if !isDone && workFreshLevel(r.created) > 0 { cur.fresh += 1 }
      map[key] = cur
    }
    return map.map { key, v in
      ProductProgressStat(id: key, name: v.display, total: v.total, done: v.done, fresh: v.fresh)
    }
    .sorted { a, b in
      if a.open != b.open { return a.open > b.open }
      return a.total > b.total
    }
    .prefix(8)
    .map { $0 }
  }

  @ViewBuilder
  private var exampleBanner: some View {
    if model.hasExampleRecords {
      HStack(spacing: 12) {
        VStack(alignment: .leading, spacing: 2) {
          Text("当前包含演示示例（星云笔记）")
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(adaptivePine)
          Text("熟悉大盘、进度条与验收流程后可随时清空，绝不会影响你的真实记录。")
            .font(.caption)
            .foregroundStyle(Color.secondary)
        }
        Spacer()
        Button("一键清空示例") { model.clearExamples() }
          .buttonStyle(.bordered)
          .disabled(model.busy)
      }
      .padding(12)
      .background(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .fill(adaptivePine.opacity(0.08))
      )
      .overlay(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .strokeBorder(adaptivePine.opacity(0.28), lineWidth: 1)
      )
    } else if allWork.isEmpty {
      HStack(spacing: 12) {
        VStack(alignment: .leading, spacing: 2) {
          Text("当前工作区为空")
            .font(.subheadline.weight(.semibold))
          Text("可以先载入一组「星云笔记」演示示例，立刻体验大盘、Agent 进度与验收卡片，随时一键清空。")
            .font(.caption)
            .foregroundStyle(Color.secondary)
        }
        Spacer()
        Button("载入演示示例") { model.seedExamples() }
          .buttonStyle(.borderedProminent)
          .disabled(model.busy)
      }
      .padding(12)
      .background(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .fill(Color(nsColor: .controlBackgroundColor))
      )
      .overlay(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .strokeBorder(Color.primary.opacity(0.1), lineWidth: 1)
      )
    }
  }

  @ViewBuilder
  private var kpiCards: some View {
    let urgentCount = waitingTasks.count
    BoardKpiCard(
      title: model.L("运行中", "Running"),
      value: doingTasks.count,
      detail: activeAgentCount > 0 ? model.L("\(activeAgentCount) 个 Agent 正在推进", "\(activeAgentCount) active agent(s)") : model.L("当前无进行中任务", "No active tasks"),
      accent: doingTasks.isEmpty ? Color.primary : adaptivePine,
      liveDot: !doingTasks.isEmpty
    ) { model.jumpToStage(.active) }

    BoardKpiCard(
      title: model.L("待我拍板 / 验收", "Needs Review"),
      value: urgentCount,
      detail: urgentCount > 0
        ? (pendingSuggestions.isEmpty
          ? model.L("\(urgentCount) 项任务待确认", "\(urgentCount) task(s) pending")
          : model.L("\(urgentCount) 项任务 · 另有 \(pendingSuggestions.count) 条建议", "\(urgentCount) tasks · \(pendingSuggestions.count) ideas"))
        : model.L("全部已清空", "All clear"),
      accent: urgentCount > 0 ? Color.orange : Color.green
    ) { model.jumpToStage(.confirm) }

    BoardKpiCard(
      title: model.L("活跃待办", "Open TODOs"),
      value: model.openTodos.count,
      detail: model.L("其中 P0/P1 重点 \(p01TodoCount) 项", "\(p01TodoCount) P0/P1 priority"),
      accent: Color.primary
    ) { model.jumpToStage(.todo) }

    BoardKpiCard(
      title: model.L("24h 新接入", "New (24h)"),
      value: fresh24Count,
      detail: fresh24Count > 0 ? model.L("刚由 Agent 或本机写入", "Recently added") : model.L("近 24 小时暂无新增", "No new items"),
      accent: fresh24Count > 0 ? adaptivePine : Color.primary
    ) { model.jumpToStage(.inbox) }
  }

  private var kpiGrid: some View {
    let fourCols = Array(repeating: GridItem(.flexible(), spacing: 10), count: 4)
    let twoCols = Array(repeating: GridItem(.flexible(), spacing: 10), count: 2)
    return ViewThatFits(in: .horizontal) {
      LazyVGrid(columns: fourCols, spacing: 10) { kpiCards }
        .frame(minWidth: 560)
      LazyVGrid(columns: twoCols, spacing: 10) { kpiCards }
    }
  }

  private var humanQueueSection: some View {
    let items = Array(waitingTasks.prefix(6))
    return VStack(alignment: .leading, spacing: 8) {
      HStack(spacing: 8) {
        Text(model.L("待我最后一步验收 / 拍板", "Pending Decisions & Reviews")).font(.headline)
        Spacer()
        if !waitingTasks.isEmpty {
          Text(model.L("\(waitingTasks.count) 项待处理", "\(waitingTasks.count) pending"))
            .font(.caption)
            .foregroundStyle(Color.secondary)
        }
        Button(model.L("去助手巡检 ›", "Open Assistant ›")) {
          model.showAgent("coordinator")
        }
        .buttonStyle(.link)
        .font(.caption)
      }
      if items.isEmpty {
        HStack(spacing: 6) {
          Image(systemName: "checkmark.circle.fill").foregroundStyle(adaptivePine)
          Text(model.L("暂无需要人工拍板或验收的事项，安心观测即可", "No pending decisions or reviews."))
            .font(.callout)
            .foregroundStyle(adaptivePine)
        }
        .padding(11)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
          RoundedRectangle(cornerRadius: 8, style: .continuous)
            .fill(adaptivePine.opacity(0.08))
        )
      } else {
        VStack(spacing: 6) {
          ForEach(items) { r in
            let badgeColor: Color = r.isUrgentDecision ? .red : .orange
            let isVerify = model.effectiveState(r) == "verify"
            let isSendingBack = sendBackRecordID == r.id
            VStack(alignment: .leading, spacing: 6) {
              HStack(spacing: 8) {
                Button {
                  model.reveal(r)
                } label: {
                  HStack(spacing: 8) {
                    Text(r.stateName)
                      .font(.caption2.weight(.semibold))
                      .padding(.horizontal, 6)
                      .padding(.vertical, 2)
                      .background(Capsule().fill(badgeColor.opacity(0.14)))
                      .foregroundStyle(badgeColor)
                      .fixedSize(horizontal: true, vertical: false)
                    VStack(alignment: .leading, spacing: 2) {
                      Text(r.parsedMeta.title)
                        .font(.subheadline.weight(.medium))
                        .foregroundStyle(Color.primary)
                        .lineLimit(1)
                      Text(
                        [r.parsedMeta.product, r.owner ?? r.assignee, workRelativeTime(r.updated)]
                          .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
                      )
                      .font(.caption)
                      .foregroundStyle(Color.secondary)
                      .lineLimit(1)
                    }
                    Spacer(minLength: 4)
                  }
                  .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if let p = r.parsedMeta.priority {
                  Text(p)
                    .font(.caption2.weight(.semibold))
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Capsule().fill(Color.orange.opacity(0.16)))
                    .foregroundStyle(Color.orange)
                    .fixedSize(horizontal: true, vertical: false)
                }

                if isVerify {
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
                  model.reveal(r)
                } label: {
                  Image(systemName: "chevron.right")
                    .font(.caption2)
                    .foregroundStyle(Color.secondary)
                }
                .buttonStyle(.plain)
              }

              if isSendingBack {
                HStack(spacing: 6) {
                  TextField(model.L("输入退回原因（回车提交）…", "Reason to send back…"), text: $sendBackNote)
                    .textFieldStyle(.roundedBorder)
                    .font(.caption)
                    .onSubmit {
                      let reason = sendBackNote.trimmingCharacters(in: .whitespacesAndNewlines)
                      guard !reason.isEmpty else { return }
                      model.act("reopen", r, ["note": reason])
                      sendBackRecordID = nil
                      sendBackNote = ""
                    }
                  Button(model.L("确认退回", "Send")) {
                    let reason = sendBackNote.trimmingCharacters(in: .whitespacesAndNewlines)
                    guard !reason.isEmpty else { return }
                    model.act("reopen", r, ["note": reason])
                    sendBackRecordID = nil
                    sendBackNote = ""
                  }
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
              }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .background(
              RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(Color(nsColor: .controlBackgroundColor))
            )
          }
        }
      }
      if !pendingSuggestions.isEmpty {
        HStack(spacing: 6) {
          Image(systemName: "lightbulb")
            .font(.caption2)
            .foregroundStyle(Color.secondary)
          Text(model.L("另有 \(pendingSuggestions.count) 条待确认建议，可在「助手」或「工作台」按需处理。", "\(pendingSuggestions.count) pending idea suggestion(s) in Assistant or Tray."))
            .font(.caption)
            .foregroundStyle(Color.secondary)
        }
        .padding(.top, 2)
      }
    }
  }

  private var agentPulseSection: some View {
    let workers = Array(
      model.agents
        .filter { $0.id != "coordinator" }
        .sorted { a, b in
          if a.active.isEmpty != b.active.isEmpty { return !a.active.isEmpty }
          return a.id < b.id
        }
        .prefix(6)
    )
    let cols = [GridItem(.flexible(), spacing: 8), GridItem(.flexible(), spacing: 8)]
    return VStack(alignment: .leading, spacing: 8) {
      HStack {
        Text(model.L("Agent 运行态", "Agent Activity")).font(.headline)
        Spacer()
        Text(model.L("\(activeAgentCount) 运行中 · \(workers.count) 活跃成员", "\(activeAgentCount) running · \(workers.count) shown"))
          .font(.caption)
          .foregroundStyle(Color.secondary)
      }
      if workers.isEmpty {
        Text(model.L("暂无活跃 Agent 记录，点左下角「复制 AI 接入指令」即可接入 Cursor / Codex / Claude Code。", "No agents registered yet."))
          .font(.caption)
          .foregroundStyle(Color.secondary)
      } else {
        LazyVGrid(columns: cols, spacing: 6) {
          ForEach(workers) { a in
            let busy = !a.active.isEmpty
            let desc: String = {
              if let first = a.active.first { return model.L("正在执行 · ", "Running · ") + first.parsedMeta.title }
              if let last = a.recent.first {
                let act = eventNames[last.1.action] ?? last.1.action
                let rel = workRelativeTime(last.1.at)
                return [act, last.0.parsedMeta.title, rel].filter { !$0.isEmpty }.joined(separator: " · ")
              }
              return model.L("待命中", "Idle")
            }()
            Button {
              model.showAgent(a.id)
            } label: {
              HStack(spacing: 8) {
                ActorAvatarView(actor: a.id, size: 22, showLiveDot: busy)

                VStack(alignment: .leading, spacing: 2) {
                  Text(a.id)
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(Color.primary)
                    .lineLimit(1)
                  Text(desc)
                    .font(.caption)
                    .foregroundStyle(Color.secondary)
                    .lineLimit(1)
                }
                Spacer(minLength: 4)
                Image(systemName: "chevron.right")
                  .font(.caption2)
                  .foregroundStyle(Color.secondary)
              }
              .padding(.horizontal, 10)
              .padding(.vertical, 7)
              .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                  .fill(Color(nsColor: .controlBackgroundColor))
              )
              .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
            .buttonStyle(.plain)
          }
        }
      }
    }
  }

  private var productProgressSection: some View {
    VStack(alignment: .leading, spacing: 10) {
      HStack {
        Text("各产品进度").font(.headline)
        Spacer()
        Text("点击可筛选对应工作")
          .font(.caption2)
          .foregroundStyle(Color.secondary)
      }
      if productStats.isEmpty {
        Text("暂无产品进度数据")
          .font(.caption)
          .foregroundStyle(Color.secondary)
      } else {
        VStack(spacing: 8) {
          ForEach(productStats) { stat in
            Button {
              model.filterByProduct(stat.name)
            } label: {
              VStack(alignment: .leading, spacing: 5) {
                HStack(spacing: 6) {
                  Text(stat.name)
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(Color.primary)
                  if stat.fresh > 0 {
                    Text("+\(stat.fresh)新")
                      .font(.caption2.weight(.semibold))
                      .padding(.horizontal, 5)
                      .padding(.vertical, 1)
                      .background(Capsule().fill(adaptivePine.opacity(0.14)))
                      .foregroundStyle(adaptivePine)
                  }
                  Spacer()
                  Text("待推进 \(stat.open) · 已完成 \(stat.done)/\(stat.total) (\(stat.percent)%)")
                    .font(.caption)
                    .foregroundStyle(Color.secondary)
                }
                ProgressView(value: stat.ratio, total: 1.0)
                  .tint(adaptivePine)
              }
              .padding(.horizontal, 10)
              .padding(.vertical, 7)
              .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                  .fill(Color(nsColor: .controlBackgroundColor).opacity(0.65))
              )
              .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
            .buttonStyle(.plain)
          }
        }
      }
    }
  }

  private var recurringSchedulesSection: some View {
    let active = model.records.filter { $0.isSchedule && $0.state == "active" }
    let running = active.filter { model.scheduleRuntime(for: $0).open }
    return VStack(alignment: .leading, spacing: 8) {
      HStack {
        Text(model.L("周期性任务", "Recurring Schedules")).font(.headline)
        Spacer()
        Text(model.L("\(running.count) 项运行中 · \(active.count) 项启用", "\(running.count) running · \(active.count) active"))
          .font(.caption)
          .foregroundStyle(Color.secondary)
        Button(model.L("管理周期 ›", "Manage ›")) { model.navigate(.schedules) }
          .buttonStyle(.link)
          .font(.caption)
      }
      if active.isEmpty {
        Text(model.L("暂无启用中的周期任务，可在「周期任务」页新建固定或顺延计划。", "No active schedules yet."))
          .font(.caption)
          .foregroundStyle(Color.secondary)
      } else {
        VStack(spacing: 6) {
          ForEach(Array(active.prefix(5))) { r in
            let rt = model.scheduleRuntime(for: r)
            Button {
              model.reveal(r)
            } label: {
              HStack(spacing: 8) {
                Circle()
                  .fill(rt.open ? Color.green : Color.secondary.opacity(0.4))
                  .frame(width: 7, height: 7)
                Text(rt.badge)
                  .font(.caption2.weight(.semibold))
                  .padding(.horizontal, 6)
                  .padding(.vertical, 2)
                  .background(Capsule().fill(rt.open ? adaptivePine.opacity(0.14) : Color.secondary.opacity(0.12)))
                  .foregroundStyle(rt.open ? adaptivePine : Color.secondary)
                Text(r.parsedMeta.title)
                  .font(.subheadline.weight(.medium))
                  .foregroundStyle(Color.primary)
                  .lineLimit(1)
                Spacer()
                Text(r.scheduleSpec ?? "")
                  .font(.caption)
                  .foregroundStyle(Color.secondary)
                Image(systemName: "chevron.right")
                  .font(.caption2)
                  .foregroundStyle(Color.secondary)
              }
              .padding(.horizontal, 10)
              .padding(.vertical, 7)
              .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                  .fill(Color(nsColor: .controlBackgroundColor))
              )
              .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
            .buttonStyle(.plain)
          }
        }
      }
    }
  }
  var body: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 18) {
        HStack(alignment: .top, spacing: 12) {
          VStack(alignment: .leading, spacing: 4) {
            Label(model.L("全局观测大盘", "Mission Board"), systemImage: "gauge.with.dots.needle.67percent")
              .font(.subheadline.weight(.medium))
              .foregroundStyle(adaptivePine)
            Text(model.L("全局大盘", "Mission Board"))
              .font(.system(size: 26, weight: .semibold))
            Text(model.L("只读观测视图 · 聚焦最新接入、运行进度与最后一公里验收", "Read-only overview · recent intake, live runs & final verification"))
              .font(.caption)
              .foregroundStyle(Color.secondary)
          }
          Spacer()
          VStack(alignment: .trailing, spacing: 8) {
            Text("近 7 天完成 \(model.recentDeliveryCount)")
              .font(.caption.weight(.medium))
              .foregroundStyle(Color.secondary)
            HStack(spacing: 8) {
              Button {
                model.openGuide()
              } label: {
                Label("使用指南", systemImage: "book.closed")
              }
              .buttonStyle(.bordered)
              .controlSize(.small)
              if model.hasExampleRecords {
                Button {
                  model.clearExamples()
                } label: {
                  Label("清空示例", systemImage: "trash")
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .disabled(model.busy)
              } else {
                Button {
                  model.seedExamples()
                } label: {
                  Label("体验示例", systemImage: "sparkles")
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .disabled(model.busy)
              }
            }
          }
        }

        NoticeBannerStrip(model: model)
        exampleBanner
        kpiGrid
        humanQueueSection
        Divider()
        ShipLogSection(model: model)
        Divider()
        agentPulseSection
        Divider()
        recurringSchedulesSection
        Divider()
        productProgressSection
      }
      .frame(maxWidth: .infinity, alignment: .leading)
      .padding(24)
    }
    .frame(maxWidth: .infinity, maxHeight: .infinity)
  }
}

struct UserGuideView: View {
  @ObservedObject var model: WorkspaceModel

  var body: some View {
    DetailPage(label: "一页纸上手", title: "WorkDeck 使用指南", icon: "book.closed") {
      VStack(alignment: .leading, spacing: 8) {
        Text("1. 只需要记住两个概念").font(.headline)
        Text("WorkDeck（工具）：装在你电脑上的协作控制台，用来随时记下待办、观测 AI 进度与验收交付，本身不存私人数据。")
          .font(.callout)
        Text("工作区（文件夹）：存放你所有待办、想法和任务记录的目录。一个人配 AI 或多人配 AI 都用同一套工作区；需要跨机或协作时，把它绑到一个 Git 仓库即可同步。")
          .font(.callout)
      }

      Divider()

      VStack(alignment: .leading, spacing: 6) {
        Text("2. 日常 4 步用法").font(.headline)
        Text("① 随时随地记：在「工作台」随手记，或直接指挥任意 AI（手机助手、对话机器人、终端 Agent）远程写入工作区；").font(.callout)
        Text("② AI 与定时任务领取：让指定 AI 助手（Cursor / Claude Code / Codex / Gemini / OpenCode）或定时任务自动领取、执行并回写证据；").font(.callout)
        Text("③ 看大盘与助手巡检：平时看「大盘」掌握全局，点进「助手」用 0ms 卡点雷达 + AI 参谋简报快速聚焦重点与风险；").font(.callout)
        Text("④ 自己验收或交 Agent 代审：关键发布亲自拍板验收，低风险常规交付可在助手中一键派给其他 Agent 交叉代审，或交给 Computer Use Agent 实机体验打磨。").font(.callout)
      }

      Divider()

      VStack(alignment: .leading, spacing: 8) {
        Text("3. 零命令行接入你的 AI").font(.headline)
        Text("不用记任何终端命令。点击下方按钮复制接入指令，粘贴到你常用的 AI 对话框里，AI 会自动帮你检查环境、配好 MCP/Skill 与同步。")
          .font(.callout)
          .foregroundStyle(Color.secondary)
        HStack(spacing: 10) {
          Button("一键复制 AI 接入指令") { model.copyAIOnboardingPrompt() }
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .help("复制后粘贴到 AI 对话框即可自动完成工作区接入")
          if let url = URL(string: "https://github.com/chicogong/workdeck-workspace-template") {
            Link("查看工作区模板 ↗", destination: url)
              .help("打开官方工作区模板仓库页面")
          }
        }
      }

      Divider()

      VStack(alignment: .leading, spacing: 8) {
        Text("4. 演示示例数据（星云笔记）").font(.headline)
        Text(
          model.hasExampleRecords
            ? "当前工作区包含「星云笔记」演示示例，熟悉大盘与验收流程后可随时一键清空，绝不会影响你的真实记录。"
            : "如果你想体验带进度条、运行中 Agent 与待验收卡片的完整大盘，可以随时载入「星云笔记」演示示例，之后一键清空，绝不影响真实数据。"
        )
        .font(.callout)
        .foregroundStyle(Color.secondary)
        HStack(spacing: 10) {
          if model.hasExampleRecords {
            Button("一键清空演示示例") { model.clearExamples() }
              .buttonStyle(.bordered)
              .disabled(model.busy)
          } else {
            Button("载入演示示例（星云笔记）") { model.seedExamples() }
              .buttonStyle(.bordered)
              .disabled(model.busy)
          }
          Button("返回全局大盘") { model.navigate(.board) }
            .buttonStyle(.link)
        }
      }
    }
  }
}
