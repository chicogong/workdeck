import AppKit
import SwiftUI

struct DetailColumn: View {
  @ObservedObject var model: WorkspaceModel
  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      if let route = model.route {
        HStack {
          Button {
            model.route = nil
          } label: {
            Label("返回", systemImage: "chevron.backward")
          }.buttonStyle(.borderless)
          Spacer()
        }.padding(.horizontal, 17).padding(.vertical, 8)
        Divider()
        EmbeddedPanel(model: model, route: route)
      } else if let key = model.selected {
        if model.area == .settings {
          if key == "guide" {
            UserGuideView(model: model)
          } else if key == "skills" {
            SkillDetail(model: model)
          } else if key == "memories" {
            MemoryDetail(model: model)
          } else {
            WorkspaceSettings(model: model)
          }
        } else if model.area == .history && key.hasPrefix("commit:") {
          let sha = String(key.dropFirst(7))
          let commit = model.syncHistory?.commits.first(where: { $0.sha == sha })
          SyncHistoryDetailView(model: model, commit: commit).id(key)
        } else if let r = model.record(for: key)
          ?? model.openNotices.first(where: { $0.id == key })
        {
          RecordDetail(model: model, r: r).id(key)
        } else if let p = model.products.first(where: { "product:" + $0.name == key }) {
          ProductDetail(model: model, p: p).id(key)
        } else if key.hasPrefix("guide:") {
          EmbeddedPanel(model: model, route: PanelRoute("guide", String(key.dropFirst(6))))
        } else if key.hasPrefix("repo:") {
          EmbeddedPanel(model: model, route: PanelRoute("repo", String(key.dropFirst(5))))
        } else if key.hasPrefix("legacy:"), let idx = Int(key.dropFirst(7)),
          model.catalog.legacy.indices.contains(idx)
        {
          let item = model.catalog.legacy[idx]
          DetailPage(label: item.state, title: item.title, icon: "list.bullet.rectangle") {
            DetailText(title: "下一步", value: item.next)
          }
        } else {
          empty
        }
      } else if model.area == .board {
        BoardOverview(model: model)
      } else if model.area == .history {
        SyncHistoryDetailView(model: model, commit: nil)
      } else if model.area == .agent {
        if model.agentName == "coordinator" {
          CoordinatorChatView(chat: model.coordinator, model: model)
        } else {
          AgentDetail(model: model, name: model.agentName).id(model.agentName)
        }
      } else {
        empty
      }
    }.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
      .background(Color(nsColor: .textBackgroundColor)).tint(adaptivePine)
  }
  var empty: some View {
    VStack(spacing: 12) {
      if !model.search.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
        Image(systemName: "magnifyingglass")
          .font(.system(size: 36, weight: .light))
          .foregroundStyle(.secondary)
        Text(model.L("没有匹配的事项", "No matching items"))
          .font(.title3.weight(.semibold))
        Button(model.L("清空搜索", "Clear Search")) {
          model.search = ""
          model.chooseFirst()
        }
        .buttonStyle(.bordered)
      } else if model.area == .tray && model.hasActiveTrayFilter {
        Image(systemName: "line.3.horizontal.decrease.circle")
          .font(.system(size: 38, weight: .light))
          .foregroundStyle(adaptivePine)
        Text(model.L("当前筛选下暂无可查看事项", "No items match current filters"))
          .font(.title3.weight(.semibold))
        if let prod = model.productFilterDisplayName {
          Text(
            model.L(
              "当前仅显示产品「\(prod)」在「\(model.stageTitle(model.workflowStage))」下的事项",
              "Showing \(model.stageTitle(model.workflowStage)) items filtered by \(prod)"
            )
          )
          .font(.callout)
          .foregroundStyle(.secondary)
          .multilineTextAlignment(.center)
          .padding(.horizontal, 28)
        }
        HStack(spacing: 8) {
          if model.hasProductFilter {
            Button(model.L("清除产品筛选", "Clear Product Filter")) {
              model.productFilter = nil
              model.chooseFirst()
            }
            .buttonStyle(.borderedProminent)
          }
          if model.hasActiveStageSubfilter {
            Button(model.L("重置筛选", "Reset Filters")) {
              model.resetAllTrayFilters()
            }
            .buttonStyle(.bordered)
          }
        }
      } else if model.area == .tray && model.hasAnyWorkspaceWork {
        Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 74, height: 74)
        Text(model.L("当前阶段暂无事项", "No items in this stage"))
          .font(.title3.weight(.semibold))
        Button(model.L("记下想法", "Capture Idea")) { model.captureFocus += 1 }
      } else if model.area == .tray {
        Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 74, height: 74)
        Text(model.L("工作台已清空", "Workspace is clear"))
          .font(.title3.weight(.semibold))
        Button(model.L("记下想法", "Capture Idea")) { model.captureFocus += 1 }
      } else {
        Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 74, height: 74)
        Text(model.L("选择一项查看", "Select an item to view"))
          .font(.title3.weight(.semibold))
      }
    }.frame(maxWidth: .infinity, maxHeight: .infinity)
  }
}
struct DetailPage<Content: View>: View {
  let label, title, icon: String
  @ViewBuilder var content: Content
  var body: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 18) {
        Label(label, systemImage: icon).font(.subheadline.weight(.medium)).foregroundStyle(
          adaptivePine)
        Text(title).font(.system(size: 26, weight: .semibold)).fixedSize(
          horizontal: false, vertical: true
        ).textSelection(.enabled).accessibilityAddTraits(.isHeader)
        content
      }.frame(maxWidth: .infinity, alignment: .leading).padding(24)
    }.frame(maxWidth: .infinity, maxHeight: .infinity)
  }
}
struct DetailText: View {
  let title: String
  let value: String?
  var attachmentsDir: URL? = nil
  var body: some View {
    if let value, !value.isEmpty {
      VStack(alignment: .leading, spacing: 6) {
        if !title.isEmpty { Text(title).font(.headline) }
        MarkdownView(text: normalizeEscapedNewlines(value), attachmentsDir: attachmentsDir).equatable()
      }
    }
  }
}
struct FlowRow: Layout {
  var spacing: CGFloat = 8
  func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
    let maxWidth = proposal.width ?? .infinity
    var x: CGFloat = 0
    var y: CGFloat = 0
    var rowHeight: CGFloat = 0
    var usedWidth: CGFloat = 0
    for subview in subviews {
      let size = subview.sizeThatFits(.unspecified)
      if x > 0 && x + size.width > maxWidth {
        x = 0
        y += rowHeight + spacing
        rowHeight = 0
      }
      usedWidth = max(usedWidth, x + size.width)
      rowHeight = max(rowHeight, size.height)
      x += size.width + spacing
    }
    return CGSize(width: min(maxWidth, usedWidth), height: y + rowHeight)
  }
  func placeSubviews(
    in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()
  ) {
    var x = bounds.minX
    var y = bounds.minY
    var rowHeight: CGFloat = 0
    for subview in subviews {
      let size = subview.sizeThatFits(.unspecified)
      if x > bounds.minX && x + size.width > bounds.maxX {
        x = bounds.minX
        y += rowHeight + spacing
        rowHeight = 0
      }
      let clamped = CGSize(width: min(size.width, bounds.width), height: size.height)
      subview.place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(clamped))
      rowHeight = max(rowHeight, size.height)
      x += size.width + spacing
    }
  }
}
private struct ExperienceBar: View {
  @ObservedObject var model: WorkspaceModel
  let actions: [ExperienceAction]
  var body: some View {
    if !actions.isEmpty {
      VStack(alignment: .leading, spacing: 6) {
        Text("一键体验入口").font(.caption.weight(.semibold)).foregroundStyle(.secondary)
        FlowRow(spacing: 8) {
          ForEach(actions) { action in
            Button {
              switch action.kind {
              case .externalURL(let url), .localPreview(let url, _):
                NSWorkspace.shared.open(url)
              case .guide(let path):
                model.panel("guide", path)
              case .finder(let url):
                NSWorkspace.shared.activateFileViewerSelecting([url])
              }
            } label: {
              Label(action.label, systemImage: action.symbol)
            }.buttonStyle(.bordered)
          }
        }
      }
    }
  }
}
struct WorkDeckDisclosure<Content: View>: View {
  let title: String
  var count: Int? = nil
  @Binding var isExpanded: Bool
  @ViewBuilder var content: () -> Content
  @State private var hovering = false

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      Button {
        withAnimation(.easeInOut(duration: 0.15)) { isExpanded.toggle() }
      } label: {
        HStack(spacing: 6) {
          Image(systemName: "chevron.right")
            .font(.system(size: 10.5, weight: .semibold))
            .foregroundStyle(Color.secondary)
            .rotationEffect(.degrees(isExpanded ? 90 : 0))
            .frame(width: 12)
          Text(title)
            .font(.subheadline.weight(.medium))
            .foregroundStyle(Color.primary)
          if let count, count > 0 {
            Text(String(count))
              .font(.caption2.weight(.semibold))
              .foregroundStyle(Color.secondary)
              .padding(.horizontal, 6)
              .padding(.vertical, 1)
              .background(Capsule().fill(Color.secondary.opacity(0.14)))
          }
          Spacer(minLength: 0)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
          RoundedRectangle(cornerRadius: 7, style: .continuous)
            .fill(hovering ? Color.primary.opacity(0.06) : Color.primary.opacity(0.03))
        )
        .contentShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
      }
      .buttonStyle(.plain)
      .onHover { hovering = $0 }
      .accessibilityValue(isExpanded ? "已展开" : "已收起")

      if isExpanded {
        content()
          .padding(.horizontal, 10)
          .padding(.top, 8)
          .padding(.bottom, 6)
      }
    }
  }
}

struct RecordDetail: View {
  @ObservedObject var model: WorkspaceModel
  let r: WorkRecord
  @State private var showDeclineBox = false
  @State private var declineReason = ""
  @State private var showHistory = false
  private var attachmentsDir: URL { model.directory.appendingPathComponent("attachments") }
  var body: some View {
    let experience = (r.isTask || r.isTodo) ? model.experienceActions(for: r) : []
    let docShownInBar = r.doc.map { doc in
      let norm = doc.hasPrefix("./") ? String(doc.dropFirst(2)) : doc
      return experience.contains { $0.id == "guide:" + norm }
    } ?? false
    let metaItems = [
      r.reporter.map { "提报人: " + $0 },
      r.sourceChannel.map { "来源: " + $0 },
      r.reviewer.map { "审查: " + $0 },
      r.verifier.map { "验收: " + $0 },
    ].compactMap { $0 }
    let meta = r.parsedMeta
    let currentState = model.effectiveState(r)
    let doneBy = model.completedActor(for: r).map { "✓ " + $0 }
    DetailPage(
      label: [meta.priority, r.discoveryModeLabel, r.kindLabel, r.suggestionStateLabel, stateNames[currentState] ?? currentState, meta.product, doneBy ?? (r.owner ?? r.reportBy)]
        .compactMap { $0 }.joined(separator: "  ·  "),
      title: meta.title,
      icon: r.isNotice ? "bell.badge" : r.isSchedule ? "repeat.circle" : r.isSuggestion ? "sparkles" : r.isIdea ? "lightbulb" : r.isTodo ? "checklist" : "tray.full"
    ) {
      if !metaItems.isEmpty || (r.issueURL != nil && !r.issueURL!.isEmpty) {
        FlowRow(spacing: 10) {
          ForEach(metaItems, id: \.self) { item in
            Text(item).font(.caption).foregroundStyle(.secondary)
          }
          if let raw = r.issueURL, let url = URL(string: raw), url.scheme == "https",
            !experience.contains(where: { $0.id == "url:" + url.absoluteString })
          {
            Link("打开关联 Issue ↗", destination: url).font(.caption)
          }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(RoundedRectangle(cornerRadius: 7).fill(Color.secondary.opacity(0.08)))
      }
      let canEditRouting = (r.isIdea || r.isTodo || r.isTask) && !["done", "completed", "canceled", "organized"].contains(currentState)
      let routingAction = r.isIdea ? "inbox.update" : (r.isTodo ? "todo.update" : "update")
      if r.suggestedSummary != nil || (r.suggestReason != nil && !r.suggestReason!.isEmpty) || r.discoveryModeLabel != nil || canEditRouting {
        VStack(alignment: .leading, spacing: 6) {
          HStack(spacing: 8) {
            Text("路由与来源").font(.caption.weight(.semibold))
            if let modeLabel = r.discoveryModeLabel {
              Text(modeLabel)
                .font(.caption2.weight(.semibold))
                .foregroundStyle(r.isProactive ? adaptivePine : .secondary)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Capsule().fill((r.isProactive ? adaptivePine : Color.secondary).opacity(0.14)))
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
            }
            Text("建议分工仅供参考，不限制领取").font(.caption2).foregroundStyle(.secondary).lineLimit(1)
            Spacer(minLength: 4)
            if canEditRouting {
              Menu {
                ForEach(model.knownSuggestedAgents, id: \.self) { agent in
                  Button(agent) { model.act(routingAction, r, ["suggested_bot": agent]) }
                }
                if r.suggestedBot != nil && !r.suggestedBot!.isEmpty {
                  Divider()
                  Button("清除建议处理人") { model.act(routingAction, r, ["suggested_bot": ""]) }
                }
              } label: {
                Text(r.suggestedBot?.isEmpty == false ? "建议: \(r.suggestedBot!)" : "指定建议处理人")
                  .font(.caption2.weight(.medium))
                  .lineLimit(1)
                  .fixedSize(horizontal: true, vertical: false)
              }
              .menuStyle(.borderlessButton)
              .padding(.horizontal, 7)
              .padding(.vertical, 3)
              .background(Capsule().fill(Color.secondary.opacity(0.12)))
              .fixedSize(horizontal: true, vertical: false)
              .disabled(model.isInFlight(r.id))

              Menu {
                Button("✦ 主动发现 (proactive)") { model.act(routingAction, r, ["discovery_mode": "proactive"]) }
                Button("被动触发 (reactive)") { model.act(routingAction, r, ["discovery_mode": "reactive"]) }
                Button("用户提出 (user)") { model.act(routingAction, r, ["discovery_mode": "user"]) }
                if r.discoveryMode != nil && !r.discoveryMode!.isEmpty {
                  Divider()
                  Button("清除标记") { model.act(routingAction, r, ["discovery_mode": ""]) }
                }
              } label: {
                Text(r.discoveryModeLabel ?? "标记发现方式")
                  .font(.caption2.weight(.medium))
                  .lineLimit(1)
                  .fixedSize(horizontal: true, vertical: false)
              }
              .menuStyle(.borderlessButton)
              .padding(.horizontal, 7)
              .padding(.vertical, 3)
              .background(Capsule().fill(Color.secondary.opacity(0.12)))
              .fixedSize(horizontal: true, vertical: false)
              .disabled(model.isInFlight(r.id))
            }
          }
          if let summary = r.suggestedSummary {
            Text(summary).font(.callout)
          }
          if let reason = r.suggestReason, !reason.isEmpty {
            Text(reason).font(.caption).foregroundStyle(.secondary)
          }
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 8).fill(adaptivePine.opacity(0.07)))
        .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(adaptivePine.opacity(0.25), style: StrokeStyle(lineWidth: 1, dash: [4, 3])))
      }
      if let reason = r.decisionReason, !reason.isEmpty {
        DetailText(title: "决策说明", value: reason)
      }
      if r.isUrgentDecision {
        VStack(alignment: .leading, spacing: 8) {
          Label(
            r.needDecision == true ? "需要你拍板决策" : "任务当前已阻塞",
            systemImage: "exclamationmark.triangle.fill"
          )
          .font(.subheadline.weight(.semibold))
          .foregroundStyle(.red)
          Text(r.issues?.isEmpty == false ? r.issues! : "确认结论或协调资源后，点击下方按钮即可恢复执行。")
            .font(.callout)
            .foregroundStyle(.secondary)
          HStack {
            Button("拍板并开放领取") { model.act("ready", r) }.buttonStyle(.borderedProminent)
            Button("与 \(model.coordinator.botName) 讨论") {
              model.openChat("coordinator", record: r)
            }
          }.disabled(model.isInFlight(r.id))
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 9).fill(Color.red.opacity(0.08)))
        .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(Color.red.opacity(0.25)))
      }
      if let doc = r.doc, !doc.isEmpty, !docShownInBar {
        Button {
          model.panel("guide", doc)
        } label: {
          Label("阅读关联文档", systemImage: "doc.text")
        }.buttonStyle(.bordered)
      }
      if r.state == "verify" || r.state == "review" {
        let plan = r.state == "review"
        ExperienceBar(model: model, actions: experience)
        DetailText(title: plan ? "实施方案" : "交付结果", value: plan ? r.plan : r.report, attachmentsDir: attachmentsDir)
        HStack(spacing: 8) {
          Button(plan ? "批准方案" : "验收通过") { model.act(plan ? "approve" : "accept", r) }
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .help(plan ? "批准当前方案并开放执行" : "确认交付无误并标记为已验收")
          Button("退回修改") { model.panel("reopen", r.id) }
            .buttonStyle(.bordered)
            .help("退回给执行者并补充修改意见")
          if !plan && r.target == nil {
            Menu {
              Button("委派独立验收") { model.panel("delegate", r.id) }
            } label: {
              Image(systemName: "ellipsis")
            }
            .tint(Color.primary)
            .menuIndicator(.hidden)
            .fixedSize()
            .help("更多操作")
          }
        }.disabled(model.isInFlight(r.id))
        Divider()
        DetailText(title: "如何体验", value: r.steps, attachmentsDir: attachmentsDir)
        DetailText(title: "验证证据", value: r.evidence, attachmentsDir: attachmentsDir)
        DetailText(title: "待处理问题", value: r.issues, attachmentsDir: attachmentsDir)
      } else {
        if r.isTodo { ExperienceBar(model: model, actions: experience) }
        if r.body != r.title { DetailText(title: r.isTask ? "任务要求" : "", value: r.body, attachmentsDir: attachmentsDir) }
        if r.isIdea {
          if r.isSuggestion {
            VStack(alignment: .leading, spacing: 8) {
              HStack(spacing: 8) {
                Button("采纳为待办") { model.act("inbox.adopt", r, ["target": "todo"], selectResult: true) }
                  .buttonStyle(WorkDeckPrimaryButtonStyle())
                  .help("将这条建议转为个人待办")
                Button("采纳为任务") { model.act("inbox.adopt", r, ["target": "task"], selectResult: true) }
                  .buttonStyle(.bordered)
                  .help("将这条建议转为 Agent 任务")
                Button("不采纳") { showDeclineBox.toggle() }
                  .buttonStyle(.bordered)
                  .help("标记不采纳并保留原文记录")
                Menu("更多") {
                  Button("与 \(model.coordinator.botName) 对话") { model.openChat("coordinator", record: r) }
                  Button("整理为任务…") { model.panel("triage", r.id) }
                }
                .tint(Color.primary)
                .fixedSize()
                .help("更多流转操作")
              }.disabled(model.isInFlight(r.id))
              if showDeclineBox {
                VStack(alignment: .leading, spacing: 6) {
                  WorkDeckAutoGrowingTextField(
                    "填写不采纳原因（必填，原文将保留）",
                    text: $declineReason,
                    minLines: 2,
                    maxLines: 6
                  )
                  HStack {
                    Button("确认不采纳") {
                      let note = declineReason.trimmingCharacters(in: .whitespacesAndNewlines)
                      guard !note.isEmpty else { return }
                      model.act("inbox.decline", r, ["note": note])
                      declineReason = ""
                      showDeclineBox = false
                    }
                    .buttonStyle(WorkDeckPrimaryButtonStyle())
                    .disabled(declineReason.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || model.isInFlight(r.id))
                    Button("取消") {
                      showDeclineBox = false
                    }
                    .buttonStyle(.bordered)
                  }
                }
              }
            }
          } else {
            HStack(spacing: 8) {
              Button("列为待办") { model.act("inbox.todo", r, selectResult: true) }
                .buttonStyle(WorkDeckPrimaryButtonStyle())
                .help("转为待办并移入工作台「待办」列表")
              Menu("交给 Agent") {
                Button("直接转为任务") { model.act("inbox.adopt", r, ["target": "task"], selectResult: true) }
                Button("与 \(model.coordinator.botName) 对话") { model.openChat("coordinator", record: r) }
                Button("整理为任务…") { model.panel("triage", r.id) }
              }
              .tint(Color.primary)
              .fixedSize()
              .help("交给主助手讨论或整理成可执行任务")
            }.disabled(model.isInFlight(r.id))
          }
          if let conv = r.convertedTo, !conv.isEmpty {
            VStack(alignment: .leading, spacing: 6) {
              Text("已转化记录").font(.headline)
              ForEach(conv, id: \.self) { cid in
                if let target = model.record(for: cid) {
                  Button(target.title) { model.reveal(target) }.buttonStyle(.link)
                } else {
                  Text(cid).font(.caption).foregroundStyle(.secondary)
                }
              }
            }
          }
        } else if r.isTodo {
          if let sid = r.scheduleID, let sched = model.record(for: sid) {
            Button {
              model.reveal(sched)
            } label: {
              Label(model.L("↻ 查看所属周期模板", "↻ View Parent Schedule") + (r.periodKey.map { " · " + $0 } ?? ""), systemImage: "repeat.circle")
            }.buttonStyle(.bordered).controlSize(.small)
          }
          if r.state == "todo", model.openTodos.count > 1,
            let i = model.openTodos.firstIndex(where: { $0.id == r.id })
          {
            HStack(spacing: 8) {
              Button {
                model.moveTodo(r, by: -1)
              } label: {
                Label("上移", systemImage: "arrow.up")
              }
              .buttonStyle(.bordered)
              .controlSize(.small)
              .disabled(i == 0 || model.isInFlight(r.id))
              Button {
                model.moveTodo(r, by: 1)
              } label: {
                Label("下移", systemImage: "arrow.down")
              }
              .buttonStyle(.bordered)
              .controlSize(.small)
              .disabled(i + 1 >= model.openTodos.count || model.isInFlight(r.id))
            }
          }
        } else if r.isSchedule {
          let rt = model.scheduleRuntime(for: r)
          HStack(spacing: 8) {
            Text(rt.badge)
              .font(.caption.weight(.semibold))
              .padding(.horizontal, 8)
              .padding(.vertical, 3)
              .background(Capsule().fill(rt.open ? adaptivePine.opacity(0.16) : Color.secondary.opacity(0.14)))
              .foregroundStyle(rt.open ? adaptivePine : Color.secondary)
            if rt.open, let inst = rt.instance {
              Button(model.L("查看当前实例", "View Active Run")) { model.reveal(inst) }
                .buttonStyle(WorkDeckPrimaryButtonStyle())
            } else if r.state != "archived" {
              Button(model.L("立即运行一次", "Run Now")) { model.runSchedule(r) }
                .buttonStyle(WorkDeckPrimaryButtonStyle())
            }
            if r.state == "active" {
              Button(model.L("暂停", "Pause")) { model.act("schedule.set", r, ["state": "paused"]) }
              Button(model.L("编辑", "Edit")) { model.panel("schedule.edit", r.id) }
              Button(model.L("归档", "Archive")) { model.act("schedule.set", r, ["state": "archived"]) }
            } else if r.state == "paused" {
              Button(model.L("恢复启用", "Resume")) { model.act("schedule.set", r, ["state": "active"]) }
              Button(model.L("编辑", "Edit")) { model.panel("schedule.edit", r.id) }
            } else {
              Button(model.L("恢复启用", "Resume")) { model.act("schedule.set", r, ["state": "active"]) }
            }
          }.disabled(model.isInFlight(r.id))
          let schedInfo = [
            r.scheduleMode.map { model.L("模式: ", "Mode: ") + $0 },
            r.scheduleSpec.map { model.L("表达式: ", "Spec: ") + $0 },
            r.scheduleTarget.map { model.L("派生目标: ", "Target: ") + ($0 == "task" ? model.L("Agent 任务", "Agent Task") : model.L("个人待办", "TODO")) },
            rt.agent.map { model.L("当前执行 Agent: ", "Claimed Agent: ") + $0 },
            r.hostTag.map { model.L("执行设备: ", "Host: ") + $0 },
            r.nextRunAt.map { model.L("下次到期: ", "Next Run: ") + workFormatDateTime($0) },
          ].compactMap { $0 }
          if !schedInfo.isEmpty {
            FlowRow(spacing: 10) {
              ForEach(schedInfo, id: \.self) { item in
                Text(item).font(.caption).foregroundStyle(.secondary)
              }
            }
            .padding(.horizontal, 10).padding(.vertical, 6)
            .background(RoundedRectangle(cornerRadius: 7).fill(Color.secondary.opacity(0.08)))
          }
          let derived = model.records.filter { $0.scheduleID == r.id }.sorted { $0.created > $1.created }
          if !derived.isEmpty {
            VStack(alignment: .leading, spacing: 6) {
              Text(model.L("已派生实例", "Derived Runs")).font(.headline)
              ForEach(derived) { inst in
                Button {
                  model.reveal(inst)
                } label: {
                  let claim = inst.owner ?? inst.assignee
                  Text(inst.parsedMeta.title + " · " + inst.stateName + (claim != nil ? " · Agent: " + claim! : ""))
                }.buttonStyle(.link)
              }
            }
          }
        } else if r.isTask {
          if let sid = r.scheduleID, let sched = model.record(for: sid) {
            Button {
              model.reveal(sched)
            } label: {
              Label(model.L("↻ 查看所属周期模板", "↻ View Parent Schedule") + (r.periodKey.map { " · " + $0 } ?? ""), systemImage: "repeat.circle")
            }.buttonStyle(.bordered).controlSize(.small)
          }
          if r.isReadyToVerify {
            HStack(alignment: .center, spacing: 10) {
              VStack(alignment: .leading, spacing: 2) {
                Text(model.L("全部验收项已完成（\(r.checks?.count ?? 0)/\(r.checks?.count ?? 0)）", "All checks complete"))
                  .font(.subheadline.weight(.semibold))
                  .foregroundStyle(adaptivePine)
                Text(r.needsVerify
                  ? model.L("可直接提交交付并转入待验收（verify）。", "Ready to submit delivery and move to verify.")
                  : model.L("可直接提交交付并自动完结（done）。", "Ready to submit delivery and complete."))
                  .font(.caption)
                  .foregroundStyle(.secondary)
              }
              Spacer()
              Button(r.needsVerify
                ? model.L("一键转入验收", "Move to Verify")
                : model.L("一键提交并完成", "Submit & Complete")) { model.quickVerify(r) }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .disabled(model.isInFlight(r.id))
            }
            .padding(10)
            .background(
              RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(adaptivePine.opacity(0.08))
                .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).stroke(adaptivePine.opacity(0.25), lineWidth: 1))
            )
          }
          HStack {
            if ["backlog", "blocked"].contains(r.state), !r.isUrgentDecision {
              Button("开放领取") { model.act("ready", r) }.buttonStyle(.borderedProminent)
            }
            let chatTarget = r.owner ?? r.assignee ?? r.reportBy ?? "coordinator"
            if !r.isUrgentDecision || chatTarget != "coordinator" {
              Button(r.isUrgentDecision ? "与 \(chatTarget) 对话" : "与 Agent 对话") {
                model.openChat(chatTarget, record: r)
              }
            }
            Menu("派发编排") {
              Button("派发到 Orca Worktree") {
                Task {
                  do {
                    _ = try await model.api.request(
                      "agent.open",
                      ["actor": r.owner ?? r.assignee ?? "orca", "state": "orca", "id": r.id])
                    model.notify("已复制 Orca Worktree 派工指令")
                  } catch { model.notify(error.localizedDescription) }
                }
              }
              Button("在 T3 Code 新建线程") {
                Task {
                  do {
                    _ = try await model.api.request(
                      "agent.open",
                      ["actor": r.owner ?? r.assignee ?? "t3code", "state": "t3code", "id": r.id])
                    model.notify("已复制 T3 Code 任务上下文")
                  } catch { model.notify(error.localizedDescription) }
                }
              }
            }
            .tint(Color.primary)
            .fixedSize()
            if ["backlog", "ready"].contains(r.state) {
              Button("调整任务") { model.panel("edit", r.id) }
            }
            if r.state == "doing" {
              if r.isReadyToVerify {
                Button("一键转入验收") { model.quickVerify(r) }.buttonStyle(.borderedProminent)
              }
              Button("收回领取") { model.panel("reclaim", r.id) }
            }
            if r.state == "done" { Button("重新打开") { model.panel("reopen", r.id) } }
          }.disabled(model.isInFlight(r.id))
          ExperienceBar(model: model, actions: experience)
          DetailText(title: "实施方案", value: r.plan, attachmentsDir: attachmentsDir)
          DetailText(title: "交付结果", value: r.report, attachmentsDir: attachmentsDir)
          DetailText(title: "如何体验", value: r.steps, attachmentsDir: attachmentsDir)
          DetailText(title: "验证证据", value: r.evidence, attachmentsDir: attachmentsDir)
          DetailText(title: "待处理问题", value: r.issues, attachmentsDir: attachmentsDir)
        } else if r.isNotice {
          HStack(spacing: 8) {
            NoticeSeverityPill(notice: r)
            if r.state == "open" || r.state == "snoozed" {
              Button(model.L("转为待办", "Promote to TODO")) {
                model.promoteNotice(r, target: "todo")
              }
              .buttonStyle(WorkDeckPrimaryButtonStyle())
              Button(model.L("转为任务", "Promote to Task")) {
                model.promoteNotice(r, target: "task")
              }
              .buttonStyle(.bordered)
              if r.state == "open" {
                Button(model.L("静默 24h", "Snooze 24h")) {
                  model.snoozeNotice(r, duration: "24h")
                }
                .buttonStyle(.bordered)
              }
              Button(model.L("标记已解决", "Resolve")) {
                model.resolveNotice(r)
              }
              .buttonStyle(.bordered)
              Button(model.L("忽略", "Dismiss")) {
                model.dismissNotice(r)
              }
              .buttonStyle(.bordered)
            }
          }.disabled(model.isInFlight(r.id))
          let noticeInfo = [
            r.noticeKey.map { "Key: " + $0 },
            r.sourceKind.map { model.L("来源: ", "Source: ") + $0 },
            r.occurrences.map { model.L("累计触发: \($0) 次", "Occurrences: \($0)") },
            r.firstSeenAt.map { model.L("首次发现: ", "First seen: ") + String($0.prefix(19)).replacingOccurrences(of: "T", with: " ") },
            r.lastSeenAt.map { model.L("最近复现: ", "Last seen: ") + String($0.prefix(19)).replacingOccurrences(of: "T", with: " ") },
            r.snoozedUntil.flatMap { $0.isEmpty ? nil : model.L("静默至: ", "Snoozed until: ") + String($0.prefix(19)).replacingOccurrences(of: "T", with: " ") },
          ].compactMap { $0 }
          if !noticeInfo.isEmpty {
            FlowRow(spacing: 10) {
              ForEach(noticeInfo, id: \.self) { item in
                Text(item).font(.caption).foregroundStyle(.secondary)
              }
            }
            .padding(.horizontal, 10).padding(.vertical, 6)
            .background(RoundedRectangle(cornerRadius: 7).fill(Color.secondary.opacity(0.08)))
          }
          if let conv = r.convertedTo, !conv.isEmpty {
            VStack(alignment: .leading, spacing: 6) {
              Text(model.L("已升级记录", "Promoted Records")).font(.headline)
              ForEach(conv, id: \.self) { cid in
                if let target = model.record(for: cid) {
                  Button(target.title) { model.reveal(target) }.buttonStyle(.link)
                } else {
                  Text(cid).font(.caption).foregroundStyle(.secondary)
                }
              }
            }
          }
        }
      }
      if let link = r.url
        ?? (r.body.hasPrefix("https://") && !r.body.contains("\n") ? r.body : nil),
        let url = URL(string: link), url.scheme == "https",
        !(r.isTask && experience.contains { $0.id == "url:" + url.absoluteString })
      {
        Link("打开链接 ↗", destination: url)
      }
      if let url = URL(string: r.body), url.isFileURL, !r.body.contains("\n") {
        Button("在 Finder 中显示") { NSWorkspace.shared.activateFileViewerSelecting([url]) }
      }
      if let deps = r.dependsOn, !deps.isEmpty {
        VStack(alignment: .leading, spacing: 6) {
          Text("前置依赖").font(.headline)
          ForEach(deps, id: \.self) { depID in
            if let pre = model.record(for: depID) {
              Button {
                model.reveal(pre)
              } label: {
                Label(
                  "\(pre.title) · \(pre.stateName)",
                  systemImage: pre.state == "done" ? "checkmark.circle.fill" : "clock"
                )
                .foregroundStyle(pre.state == "done" ? Color.green : Color.orange)
              }.buttonStyle(.link)
            } else {
              Label("\(depID) · 前置缺失", systemImage: "exclamationmark.triangle.fill")
                .foregroundStyle(.red)
                .textSelection(.enabled)
            }
          }
        }
      }
      if let checks = r.checks, !checks.isEmpty {
        VStack(alignment: .leading, spacing: 7) {
          Text("验收清单").font(.headline)
          ForEach(checks.indices, id: \.self) { i in
            Label(checks[i].text, systemImage: checks[i].done ? "checkmark.circle.fill" : "circle")
              .textSelection(.enabled)
          }
        }
      }
      let linked = model.records.filter {
        (r.source ?? []).contains($0.id) || ($0.source ?? []).contains(r.id) || $0.id == r.target
          || $0.target == r.id
      }
      if !linked.isEmpty {
        VStack(alignment: .leading, spacing: 6) {
          Text("关联事项").font(.headline)
          ForEach(linked) { v in Button(v.title) { model.reveal(v) }.buttonStyle(.link) }
        }
      }
      if r.isTask || r.isIdea || r.isTodo || r.isNotice {
        let entries = Array((r.history ?? []).reversed())
        WorkDeckDisclosure(title: "流转时间线", count: entries.count, isExpanded: $showHistory) {
          RecordHistoryTimelineView(entries: entries)
        }
      }
    }
  }
}
struct ProductDetail: View {
  @ObservedObject var model: WorkspaceModel
  let p: ProductInfo
  @State private var showClosedLinked = false
  var body: some View {
    DetailPage(label: p.shape ?? "产品", title: p.name, icon: "square.stack.3d.up") {
      DetailText(title: "产品定位", value: p.summary)
      DetailText(title: "蓝图", value: p.blueprint)
      if let guide = p.guide {
        Button(guide.hasSuffix("README.md") ? "阅读产品说明" : "阅读产品蓝图") { model.panel("guide", guide) }
      }
      DetailText(title: "下一步", value: p.nextStep)
      DetailText(title: "组合快照" + (p.asOf.map { " · " + $0 } ?? ""), value: p.stage)
      DetailText(title: "快照中的下一步", value: p.gate)
      if !p.paths.isEmpty {
        VStack(alignment: .leading, spacing: 6) {
          Text("仓库目录").font(.headline)
          ForEach(p.paths, id: \.self) { path in
            if model.catalog.repos.contains(where: { $0.path == path }) {
              Button(path) { model.panel("repo", path) }.buttonStyle(.link)
            } else {
              Text(path).textSelection(.enabled)
            }
          }
        }
      }
      let names = Set(
        ([p.name] + p.paths.map { ($0 as NSString).lastPathComponent }).map { $0.lowercased() })
      let linked = model.records.filter {
        $0.isTask && names.contains(($0.product ?? "").lowercased())
      }
      if !linked.isEmpty {
        let activeLinked = linked.filter { !["done", "canceled"].contains($0.state) }
        let closedLinked = linked.filter { ["done", "canceled"].contains($0.state) }
        VStack(alignment: .leading, spacing: 6) {
          Text("关联工作").font(.headline)
          if !activeLinked.isEmpty {
            ForEach(activeLinked) { r in
              HStack(spacing: 6) {
                Text(stateNames[r.state] ?? r.state)
                  .font(.caption2)
                  .foregroundStyle(.secondary)
                  .padding(.horizontal, 5)
                  .padding(.vertical, 1)
                  .background(.quaternary, in: Capsule())
                Button(r.parsedMeta.title) { model.reveal(r) }.buttonStyle(.link)
              }
            }
          }
          if !closedLinked.isEmpty {
            WorkDeckDisclosure(
              title: "已完成 / 已取消",
              count: closedLinked.count,
              isExpanded: $showClosedLinked
            ) {
              VStack(alignment: .leading, spacing: 4) {
                ForEach(closedLinked) { r in
                  Button(r.parsedMeta.title) { model.reveal(r) }.buttonStyle(.link)
                }
              }
              .frame(maxWidth: .infinity, alignment: .leading)
            }
          }
        }
      }
      if let raw = p.url, let url = URL(string: raw), url.scheme == "https" {
        Link("打开产品链接 ↗", destination: url)
      }
      Button("编辑档案") { model.panel("editproduct", p.name) }
    }
  }
}
struct AgentDetail: View {
  @ObservedObject var model: WorkspaceModel
  let name: String
  @State private var note = ""
  @State private var host = ""
  @State private var showLegacyLaunch = false

  private var linked: Bool {
    model.records.contains { $0.state == "agent" && $0.title == name && $0.url != nil }
  }

  private var agentInfo: AgentInfo? {
    model.agents.first { $0.id == name }
  }

  private var activeRecords: [WorkRecord] {
    agentInfo?.active ?? []
  }

  private var verifyRecords: [WorkRecord] {
    model.records.filter { rec in
      rec.state == "verify" && (rec.assignee == name || rec.reportBy == name)
    }
  }

  private var doneRecords: [WorkRecord] {
    model.records.filter { rec in
      rec.state == "done" && (rec.assignee == name || rec.reportBy == name)
    }
  }

  private var topProductsLabel: String {
    var counts: [String: Int] = [:]
    for rec in activeRecords + verifyRecords + doneRecords {
      if let p = rec.product, !p.isEmpty {
        counts[p, default: 0] += 1
      }
    }
    let sorted = counts.sorted { a, b in
      a.value != b.value ? a.value > b.value : a.key < b.key
    }
    let top = sorted.prefix(2).map(\.key)
    return top.isEmpty ? model.L("跨仓通用", "General") : top.joined(separator: " · ")
  }

  private func shiftPrompt(mode: String) -> String {
    switch mode {
    case "quick":
      return "请作为 \(name) 执行 /workdeck-shift quick：从 ~/Github/.workdeck 的 ready 队列认领并端到端完成 1–3 个低风险可验证小任务（隔离 worktree、跑单测、更新 check/report），完成后给我简洁汇总。"
    case "analyze":
      return "请作为 \(name) 执行 /workdeck-shift analyze（只读模式，不改代码）：梳理 ~/Github/.workdeck 中阻塞或需我拍板的事项并给出选项与建议，盘点待验收与超 24h 停滞任务，并给出项目战略建议。"
    default:
      return "请作为 \(name) 执行 /workdeck-shift：1) 认领并端到端完成 1–3 个低风险可验证 ready 任务并更新状态；2) 挑出疑难/阻塞或需我拍板的任务给选项与建议；3) 盘点待验收与超 24h 停滞任务；4) 给出下一阶段项目与战略建议。"
    }
  }

  private func copyShiftPrompt(mode: String, toast: String) {
    NSPasteboard.general.clearContents()
    NSPasteboard.general.setString(shiftPrompt(mode: mode), forType: .string)
    model.notify(toast)
  }

  var body: some View {
    let actor = model.records.first { $0.state == "agent" && $0.title == name }
    let staleCount = agentInfo?.staleActive.count ?? 0
    let statusText: String = {
      if !activeRecords.isEmpty {
        return staleCount > 0
          ? model.L("执行中 \(activeRecords.count) 项（含 \(staleCount) 项超24h）", "\(activeRecords.count) active (\(staleCount) stale)")
          : model.L("执行中 \(activeRecords.count) 项", "\(activeRecords.count) active")
      }
      return model.L("空闲待命", "Idle")
    }()
    let statusColor: Color = !activeRecords.isEmpty ? (staleCount > 0 ? .orange : .purple) : .secondary

    DetailPage(
      label: model.L("执行台账", "Execution Ledger"),
      title: name == "coordinator" ? model.coordinator.botName : name,
      icon: "person.2.badge.gearshape"
    ) {
      // 1. Identity & live status header
      HStack(spacing: 12) {
        ActorAvatarView(actor: name, size: 34)
        VStack(alignment: .leading, spacing: 3) {
          HStack(spacing: 8) {
            Text(statusText)
              .font(.caption.weight(.semibold))
              .foregroundStyle(statusColor)
              .padding(.horizontal, 8)
              .padding(.vertical, 3)
              .background(Capsule().fill(statusColor.opacity(0.12)))
            if let last = actor?.lastPoll.flatMap(workDate) {
              Text(model.L("上次巡检 ", "Last poll ") + last.formatted(date: .abbreviated, time: .shortened))
                .font(.caption)
                .foregroundStyle(Color.secondary)
            }
          }
          Text(model.L("只读记录该执行者的任务进度、交付产出与值班派活入口。", "Tracks active tasks, deliveries, and on-demand shift dispatch for this agent."))
            .font(.caption)
            .foregroundStyle(Color.secondary)
        }
        Spacer()
      }

      // 2. KPI summary strip
      LazyVGrid(columns: [GridItem(.adaptive(minimum: 120), spacing: 10)], spacing: 10) {
        agentKPI(title: model.L("正在执行", "Active"), value: "\(activeRecords.count)", tint: activeRecords.isEmpty ? .secondary : .purple)
        agentKPI(title: model.L("待验收", "Pending Verify"), value: "\(verifyRecords.count)", tint: verifyRecords.isEmpty ? .secondary : .orange)
        agentKPI(title: model.L("已交付", "Delivered"), value: "\(doneRecords.count)", tint: adaptivePine)
        agentKPI(title: model.L("主攻产品", "Top Focus"), value: topProductsLabel, tint: .primary, smallValue: true)
      }

      // 3. On-demand /workdeck-shift dispatch box
      VStack(alignment: .leading, spacing: 10) {
        HStack {
          Label(model.L("按需值班派活（/workdeck-shift）", "On-Demand Shift Dispatch"), systemImage: "bolt.badge.clock")
            .font(.headline)
          Spacer()
        }
        Text(model.L("当该平台有空闲额度时，一键复制分层值班指令贴进对话即可自动认领快活、挑出拍板项并做战略盘点。", "When this agent has spare quota, copy a stratified shift prompt to claim quick wins, surface decisions, and audit backlog."))
          .font(.caption)
          .foregroundStyle(Color.secondary)

        HStack(spacing: 8) {
          Button {
            copyShiftPrompt(mode: "mixed", toast: model.L("已复制 \(name) 全量值班指令（/workdeck-shift）", "Copied /workdeck-shift prompt for \(name)"))
          } label: {
            Label(model.L("复制值班指令", "Copy /workdeck-shift"), systemImage: "doc.on.doc")
          }
          .buttonStyle(WorkDeckPrimaryButtonStyle())

          Button(model.L("只做快活", "Quick Only")) {
            copyShiftPrompt(mode: "quick", toast: model.L("已复制 quick 模式指令", "Copied quick-mode prompt"))
          }
          .buttonStyle(.bordered)
          .controlSize(.small)

          Button(model.L("只做分析拍板", "Analyze Only")) {
            copyShiftPrompt(mode: "analyze", toast: model.L("已复制 analyze 只读分析指令", "Copied analyze-mode prompt"))
          }
          .buttonStyle(.bordered)
          .controlSize(.small)

          Spacer()

          Button(model.L("定时巡检指令", "Poll Prompt")) {
            Task {
              do {
                let instructions = try await model.api.get(
                  String.self, "agent.pollPrompt", ["actor": name])
                NSPasteboard.general.clearContents()
                NSPasteboard.general.setString(instructions, forType: .string)
                model.notify(model.L("已复制定时任务巡检指令", "Copied scheduled poll prompt"))
              } catch { model.notify(error.localizedDescription) }
            }
          }
          .buttonStyle(.borderless)
          .font(.caption)
          .foregroundStyle(Color.secondary)
        }
      }
      .padding(12)
      .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(adaptivePine.opacity(0.06)))
      .overlay(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .strokeBorder(adaptivePine.opacity(0.18), lineWidth: 1)
      )

      // 4. Clickable active tasks
      VStack(alignment: .leading, spacing: 8) {
        Text(model.L("正在执行", "Active Tasks"))
          .font(.headline)
        if activeRecords.isEmpty {
          Text(model.L("当前未领取进行中任务", "No active tasks claimed"))
            .font(.subheadline)
            .foregroundStyle(Color.secondary)
        } else {
          ForEach(activeRecords) { rec in
            agentTaskRow(rec)
          }
        }
      }

      // 5. Recent deliveries / pending verify
      let recentShipped = Array((verifyRecords + doneRecords).prefix(6))
      if !recentShipped.isEmpty {
        VStack(alignment: .leading, spacing: 8) {
          Text(model.L("待验收与最近交付", "Pending Verify & Recent Deliveries"))
            .font(.headline)
          ForEach(recentShipped) { rec in
            agentTaskRow(rec)
          }
        }
      }

      Divider()

      // 6. Optional legacy external-host launch (collapsed by default)
      WorkDeckDisclosure(
        title: model.L("高级：外部宿主窗口跳转（可选）", "Advanced: External Host Launch (Optional)"),
        isExpanded: $showLegacyLaunch
      ) {
        VStack(alignment: .leading, spacing: 8) {
          WorkDeckAutoGrowingTextField(
            "讨论什么？",
            text: $note,
            minLines: 2,
            maxLines: 6
          )
          HStack {
            Picker("宿主", selection: $host) {
              if linked { Text("已关联对话").tag("linked") }
              Text("Cursor").tag("cursor")
              Text("Codex").tag("codex")
              Text("Orca Worktree").tag("orca")
              Text("T3 Code").tag("t3code")
              Text("Claude").tag("claude")
              Text("Gemini").tag("gemini")
              Text("ChatGPT").tag("chatgpt")
            }
            .labelsHidden()
            .fixedSize()
            Button("打开对话") {
              Task {
                do {
                  let r = try await model.api.get(
                    AgentOpenResult.self, "agent.open", ["actor": name, "state": host, "note": note])
                  let label = agentHostLabel(r.host ?? host)
                  model.notify(
                    r.copied == true
                      ? "已打开 \(label)（上下文已同步复制到剪贴板）"
                      : "已打开 \(label) 对话")
                } catch { model.notify(error.localizedDescription) }
              }
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            Button("关联已有对话") { model.panel("bindagent", name) }
              .buttonStyle(.link)
              .font(.caption)
          }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
      }
    }.onAppear {
      host = inferredAgentHost(for: name, linked: linked)
    }
  }

  private func agentKPI(title: String, value: String, tint: Color, smallValue: Bool = false) -> some View {
    VStack(alignment: .leading, spacing: 4) {
      Text(title)
        .font(.caption)
        .foregroundStyle(Color.secondary)
      Text(value)
        .font(smallValue ? .subheadline.weight(.semibold) : .title3.weight(.semibold).monospacedDigit())
        .foregroundStyle(tint)
        .lineLimit(1)
    }
    .frame(maxWidth: .infinity, alignment: .leading)
    .padding(10)
    .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Color.primary.opacity(0.035)))
  }

  private func agentTaskRow(_ rec: WorkRecord) -> some View {
    Button {
      model.select(rec.id)
    } label: {
      HStack(spacing: 8) {
        Image(systemName: rec.state == "done" ? "checkmark.circle.fill" : (rec.state == "verify" ? "eye.circle.fill" : "play.circle.fill"))
          .foregroundStyle(rec.state == "done" ? adaptivePine : (rec.state == "verify" ? Color.orange : Color.purple))
          .font(.system(size: 13))
        let meta = rec.parsedMeta
        VStack(alignment: .leading, spacing: 2) {
          Text(meta.title)
            .font(.subheadline.weight(.medium))
            .foregroundStyle(Color.primary)
            .lineLimit(1)
          HStack(spacing: 6) {
            if let p = meta.product, !p.isEmpty {
              Text(p).font(.caption2).foregroundStyle(adaptivePine)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
            }
            if let pri = meta.priority, !pri.isEmpty {
              Text(pri).font(.caption2.weight(.semibold)).foregroundStyle(Color.secondary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
            }
            if rec.isStaleDoing {
              Text(model.L("超24h未更新", "Stale >24h")).font(.caption2).foregroundStyle(Color.orange)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
            }
          }
        }
        Spacer()
        Image(systemName: "chevron.right")
          .font(.caption2)
          .foregroundStyle(Color.secondary.opacity(0.6))
      }
      .padding(.horizontal, 10)
      .padding(.vertical, 8)
      .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Color.primary.opacity(0.03)))
      .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    }
    .buttonStyle(.plain)
  }
}

struct WorkspaceSettings: View {
  @ObservedObject var model: WorkspaceModel
  @State private var scanning = false
  @State private var scanResult = ""
  var body: some View {
    DetailPage(label: model.L("工作区设置", "Settings"), title: model.L("偏好与目录设置", "Preferences & Workspace"), icon: "gearshape") {
      VStack(alignment: .leading, spacing: 8) {
        Text(model.L("界面语言 / Language", "Language / 界面语言")).font(.headline)
        Picker("", selection: $model.language) {
          ForEach(AppLanguage.allCases) { lang in
            Text(lang.displayName).tag(lang)
          }
        }
        .pickerStyle(.segmented)
        .labelsHidden()
        .frame(maxWidth: 240)
        Text(model.L("切换后即时生效并自动保存，不影响工作区原始记录内容。", "Applies immediately and persists locally without modifying workspace records."))
          .font(.caption).foregroundStyle(.secondary)
      }
      Divider()
      DetailText(title: model.L("工作区根目录", "Workspace Root"), value: model.root.path)
      HStack {
        Button("更换目录…", action: model.chooseRoot)
        Button("在 Finder 中打开") { NSWorkspace.shared.open(model.root) }
      }
      Divider()
      DetailText(title: "任务与想法", value: model.directory.path)
      HStack(spacing: 8) {
        Button("打开数据目录") { NSWorkspace.shared.open(model.directory) }
          .buttonStyle(.bordered)
          .help("在 Finder 中打开 .workdeck 数据目录")
        if model.syncAvailable {
          Button(model.syncing ? "正在同步…" : "立即同步工作区") { model.syncAuto() }
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .disabled(model.syncing)
            .help(model.syncHelpText)
        } else {
          Button(model.syncing ? "正在开启…" : "原地开启同步") { model.initSync() }
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .disabled(model.syncing)
            .help("在当前目录补齐 Git 同步结构与校验钩子，不影响已有记录")
        }
      }
      VStack(alignment: .leading, spacing: 6) {
        Text("同步仓库").font(.headline)
        if !model.syncRemoteURL.isEmpty {
          HStack(spacing: 6) {
            Text(model.syncRemoteURL)
              .font(.callout.monospaced())
              .foregroundStyle(Color.primary)
              .textSelection(.enabled)
            if !model.syncBranch.isEmpty {
              Text(model.syncBranch)
                .font(.caption2.weight(.semibold))
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Capsule().fill(adaptivePine.opacity(0.14)))
                .foregroundStyle(adaptivePine)
            }
          }
          HStack(spacing: 8) {
            if let raw = model.syncWebURL.isEmpty ? nil : model.syncWebURL, let url = URL(string: raw) {
              Link("在浏览器中打开仓库 ↗", destination: url)
                .help("打开远端同步仓库页面")
            }
            Button("复制仓库地址") {
              NSPasteboard.general.clearContents()
              NSPasteboard.general.setString(model.syncRemoteURL, forType: .string)
              model.notify("已复制同步仓库地址")
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .help("复制当前绑定的 Git 远端地址")
          }
        } else {
          Text(model.syncAvailable
            ? "当前工作区已开启本地 Git，但尚未绑定远端仓库。可基于官方模板建仓，或复制指令让 AI 帮你配好。"
            : "如需多台电脑或多人协作，可先开启本地同步，再绑定一个私有 Git 仓库（不会影响任何已有记录）。")
            .font(.caption)
            .foregroundStyle(Color.secondary)
          HStack(spacing: 8) {
            if let url = URL(string: "https://github.com/chicogong/workdeck-workspace-template") {
              Link("打开官方工作区模板 ↗", destination: url)
                .help("查看并复用官方工作区模板仓库")
            }
            Button("复制 AI 绑定仓库指令") { model.copySyncBindPrompt() }
              .buttonStyle(.bordered)
              .controlSize(.small)
              .help("复制指令给 AI，自动完成仓库绑定与首次推送")
          }
        }
        Toggle(model.L("自动拉取远端更新（Auto Pull）", "Auto-pull remote updates"), isOn: $model.autoPullEnabled)
          .padding(.top, 6)
        Text(model.L(
          "默认关闭。开启后在启动、切回前台及定时检查远端；仅在工作区干净且可快进（ff-only）时自动拉取，绝不自动提交或推送。",
          "Off by default. Checks remote on launch, foreground, and periodically; pulls only when clean and fast-forwardable, never auto-commits or pushes."
        ))
        .font(.caption)
        .foregroundStyle(Color.secondary)
        if !model.autoPullNotice.isEmpty {
          Label(model.autoPullNotice, systemImage: "exclamationmark.triangle.fill")
            .font(.caption)
            .foregroundStyle(.orange)
        }
        Toggle(
          model.L("里程碑自动结构化提交（本地 3s 防抖 + 远端节流推送）", "Auto-commit milestones (3s local debounce + throttled push)"),
          isOn: $model.autoCommitMilestonesEnabled
        )
        .padding(.top, 6)
        Text(model.L(
          "验收、提交交付、退回或完成待办后 3 秒内自动生成独立语义 commit（本地完成、0 token、不触发 GitHub 限流）；常规编辑静默 90 秒后合并提交；配置远端后 60 秒节流批量推送。",
          "Creates an atomic semantic local commit 3s after accept/report/reopen/complete (0 tokens, no rate-limit risk), batches routine edits after 90s idle, and pushes to remote on a 60s throttle."
        ))
        .font(.caption)
        .foregroundStyle(Color.secondary)
      }
      .padding(.top, 4)
      Divider()
      VStack(alignment: .leading, spacing: 8) {
        Text("AI 接入与演示示例").font(.headline)
        HStack {
          Button("复制 AI 接入指令") { model.copyAIOnboardingPrompt() }
          if model.hasExampleRecords {
            Button("一键清空演示示例") { model.clearExamples() }
              .disabled(model.busy)
          } else {
            Button("载入演示示例") { model.seedExamples() }
              .disabled(model.busy)
          }
        }
        Text("复制接入指令给你的 AI 助手，即可自动配置 MCP/Skill 与同步；示例数据可随时一键清空，不影响真实记录。")
          .font(.caption).foregroundStyle(.secondary)
      }
      Divider()
      VStack(alignment: .leading, spacing: 6) {
        Text("macOS 原生通知（双节奏提醒）").font(.headline)
        Toggle("任务阻塞、需拍板、待方案评审或新告警时发送原生应用通知", isOn: $model.notifyEnabled)
        Toggle("Agent 提交待验收交付（verify）时也发送原生应用通知", isOn: $model.notifyOnVerify)
          .disabled(!model.notifyEnabled)
        HStack(spacing: 10) {
          Button("发送测试原生通知") { model.sendTestNativeNotification() }
          Button("打开系统通知设置") {
            if let url = URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension") {
              NSWorkspace.shared.open(url)
            }
          }
        }
        if !model.notificationAuthStatus.isEmpty {
          Text(model.notificationAuthStatus).font(.caption).foregroundStyle(.secondary)
        }
        Text("所有本地桌面提醒均由 WorkDeck.app 原生投递（带 WorkDeck 图标且点击直达任务）；无需再启用旧版 osascript 脚本通道。")
          .font(.caption).foregroundStyle(.secondary)
      }
      Divider()
      DetailText(
        title: "资料库",
        value: "已登记 \(model.catalog.repos.count) 个仓库、\(model.catalog.resources.count) 份资料")
      Button(scanning ? "正在扫描…" : "重新扫描工作区") {
        Task {
          scanning = true
          defer { scanning = false }
          do {
            _ = try await model.api.request("catalog.scan")
            model.catalog = try await model.api.get(DirectoryInfo.self, "catalog")
            scanResult = "已更新资料库"
          } catch { scanResult = error.localizedDescription }
        }
      }.disabled(scanning)
      if !scanResult.isEmpty { Text(scanResult).font(.callout).foregroundStyle(.secondary) }
    }
  }
}
struct SkillDetail: View {
  @ObservedObject var model: WorkspaceModel
  private func skillTitle(_ name: String) -> String {
    switch name {
    case "workspace-coordinator": return "\(model.coordinator.botName) · 协调员"
    case "workspace-worker": return "执行者"
    case "workspace-memory": return "记忆工作台"
    case "workspace-onboarding": return "工作区接入向导"
    default: return name
    }
  }
  private func runSkillAction(_ action: String, fields: [String: Any], message: String) {
    Task {
      do {
        model.skills = try await model.api.get([SkillInfo].self, action, fields)
        model.notify(message)
      } catch { model.notify(error.localizedDescription) }
    }
  }
  var body: some View {
    DetailPage(label: "工作区设置", title: "Skill 与工作流程", icon: "puzzlepiece.extension") {
      DetailText(title: "从想法到验收", value: "\(model.coordinator.botName) 整理需求，执行者领取并交付，记忆工作台管理跨工具上下文。")
      Button("阅读工作流程") { model.panel("guide", "WorkDeck/workflow.md") }
      Divider()
      ForEach(model.skills) { s in
        VStack(alignment: .leading, spacing: 6) {
          Text(skillTitle(s.name)).font(.headline)
          Text(s.name).font(.caption.monospaced()).textSelection(.enabled)
          Text(s.scope.isEmpty ? "未安装" : "已安装 · " + s.scope + (s.matches ? "" : " · 版本不同"))
            .foregroundStyle(.secondary)
          if let path = s.path { Text(path).font(.caption).textSelection(.enabled) }
          FlowRow(spacing: 8) {
            Button("阅读随包 Skill") { model.panel("guide", "WorkDeck/skills/" + s.name + "/SKILL.md") }
            if s.scope.isEmpty {
              Button("安装到工作区根目录") {
                runSkillAction("skills.install", fields: ["title": s.name, "state": "root"], message: "已安装到工作区根目录")
              }.buttonStyle(.borderedProminent)
              Button("安装到数据目录") {
                runSkillAction("skills.install", fields: ["title": s.name, "state": "data"], message: "已安装到数据目录")
              }
            } else {
              if !s.matches && s.canUninstall == true {
                let updateState = s.scope == "工作区根目录" ? "root:update" : "data:update"
                Button("更新到最新版") {
                  runSkillAction("skills.install", fields: ["title": s.name, "state": updateState], message: "已更新到最新版")
                }.buttonStyle(.borderedProminent)
              }
              if s.canUninstall == true {
                Button("卸载", role: .destructive) {
                  runSkillAction("skills.uninstall", fields: ["title": s.name], message: "已卸载 " + s.name)
                }
              }
            }
          }
        }
        Divider()
      }

    }.task {
      do { model.skills = try await model.api.get([SkillInfo].self, "skills.status") } catch {
        model.notify(error.localizedDescription)
      }
    }
  }
}

private struct MemoryPreviewTextView: NSViewRepresentable {
  let text: String
  func makeNSView(context: Context) -> NSScrollView {
    let scroll = NSScrollView()
    scroll.hasVerticalScroller = true
    scroll.hasHorizontalScroller = false
    scroll.autohidesScrollers = true
    scroll.drawsBackground = false
    let tv = NSTextView()
    tv.isEditable = false
    tv.isSelectable = true
    tv.drawsBackground = false
    tv.font = NSFont.monospacedSystemFont(ofSize: NSFont.smallSystemFontSize, weight: .regular)
    tv.textColor = .labelColor
    tv.textContainerInset = NSSize(width: 6, height: 6)
    tv.isHorizontallyResizable = false
    tv.isVerticallyResizable = true
    tv.autoresizingMask = [.width]
    tv.textContainer?.widthTracksTextView = true
    tv.textContainer?.containerSize = NSSize(width: 0, height: CGFloat.greatestFiniteMagnitude)
    scroll.documentView = tv
    return scroll
  }
  func updateNSView(_ scroll: NSScrollView, context: Context) {
    guard let tv = scroll.documentView as? NSTextView else { return }
    if tv.string != text {
      tv.string = text
      tv.scrollToBeginningOfDocument(nil)
    }
  }
}

struct MemoryDetail: View {
  @ObservedObject var model: WorkspaceModel
  @State private var links: [MemoryLinkInfo] = []
  @State private var inboxCount = 0
  @State private var domainFilter = "all"
  @State private var selectedIDs: Set<String> = []
  @State private var previewTitle = ""
  @State private var previewBody = ""
  @State private var previewPath = ""
  @State private var previewLoading = false
  @State private var previewSerial = 0
  @State private var previewTask: Task<Void, Never>?
  @State private var showAddForm = false
  @State private var newTitle = ""
  @State private var newDomain = "global"
  @State private var newMode = "on_demand"
  @State private var newPath = ""
  @State private var newURL = ""
  @State private var newSummary = ""

  private let domains = ["all", "global", "open-source", "personal", "work"]
  private let modes = ["always", "on_demand", "manual", "off"]

  private var visibleLinks: [MemoryLinkInfo] {
    links.filter { domainFilter == "all" || $0.domain == domainFilter }
  }

  private func reload() async {
    do {
      let res = try await model.api.get(MemoryListResponse.self, "memory.list")
      links = res.links
      inboxCount = res.inboxCount
    } catch {
      model.notify(error.localizedDescription)
    }
  }

  private func loadPreview(title: String, action: String, fields: [String: Any] = [:]) {
    previewTask?.cancel()
    previewSerial += 1
    let serial = previewSerial
    previewTitle = title
    previewLoading = true
    previewPath = ""
    previewTask = Task {
      do {
        if action == "memory.inbox" {
          let res = try await model.api.get(MemoryInboxResponse.self, action, fields)
          guard !Task.isCancelled, serial == previewSerial else { return }
          previewBody = res.body.isEmpty ? "暂存箱为空" : res.body
          previewLoading = false
        } else {
          let res = try await model.api.get(MemoryShowResponse.self, action, fields)
          guard !Task.isCancelled, serial == previewSerial else { return }
          previewPath = res.link.resolvedPath ?? ""
          previewBody = res.body.isEmpty ? "（无内容）" : res.body
          previewLoading = false
        }
      } catch {
        guard !Task.isCancelled, serial == previewSerial else { return }
        previewLoading = false
        previewBody = "读取失败：\(error.localizedDescription)"
        model.notify(error.localizedDescription)
      }
    }
  }

  var body: some View {
    DetailPage(label: "工作区设置", title: "记忆工作台", icon: "brain.head.profile") {
      DetailText(title: "指针式上下文管理", value: "仅登记原文件路径与作用域，绝不修改用户原件；AI 候选经验统一写入暂存箱 _inbox.md。")
      FlowRow(spacing: 8) {
        Button(showAddForm ? "收起添加表单" : "＋ 添加链接") { showAddForm.toggle() }
          .buttonStyle(.borderedProminent)
        Button("复制选中上下文") {
          Task {
            do {
              let ids = selectedIDs.sorted().joined(separator: ",")
              let target = domainFilter == "all" ? "" : domainFilter
              let res = try await model.api.get(
                MemoryAssembleResponse.self, "memory.assemble", ["target": target, "query": ids])
              guard !res.text.isEmpty else {
                model.notify("没有可装配的记忆内容（请先勾选链接或将模式设为 always）")
                return
              }
              NSPasteboard.general.clearContents()
              NSPasteboard.general.setString(res.text, forType: .string)
              model.notify("已复制 \(res.count) 条记忆上下文，可直接粘贴给任意 AI")
            } catch { model.notify(error.localizedDescription) }
          }
        }.buttonStyle(.bordered)
        Button("查看暂存箱 (\(inboxCount))") {
          loadPreview(title: "候选记忆暂存箱 (_inbox.md)", action: "memory.inbox")
        }.buttonStyle(.bordered)
        Button("刷新") { Task { await reload() } }.buttonStyle(.borderless)
      }

      if showAddForm {
        VStack(alignment: .leading, spacing: 8) {
          Text("登记新记忆指针").font(.headline)
          TextField("标题（如：项目架构约定）", text: $newTitle).textFieldStyle(.roundedBorder)
          HStack {
            Picker("作用域", selection: $newDomain) {
              ForEach(["global", "open-source", "personal", "work"], id: \.self) { Text($0).tag($0) }
            }.fixedSize()
            Picker("注入模式", selection: $newMode) {
              ForEach(modes, id: \.self) { Text($0).tag($0) }
            }.fixedSize()
          }
          TextField("本地路径（如 $WORKSPACE_ROOT/AGENTS.md 或 ~/...）", text: $newPath).textFieldStyle(.roundedBorder)
          TextField("或外部链接（https://...）", text: $newURL).textFieldStyle(.roundedBorder)
          WorkDeckAutoGrowingTextField("摘要说明（或 inline 内容）", text: $newSummary, minLines: 2, maxLines: 6)
          HStack {
            Button("保存链接") {
              Task {
                do {
                  let res = try await model.api.get(
                    MemoryListResponse.self, "memory.add",
                    [
                      "title": newTitle,
                      "target": newDomain,
                      "state": newMode,
                      "path": newPath,
                      "source_url": newURL,
                      "body": newSummary,
                    ])
                  links = res.links
                  inboxCount = res.inboxCount
                  newTitle = ""
                  newPath = ""
                  newURL = ""
                  newSummary = ""
                  showAddForm = false
                  model.notify("已添加记忆链接")
                } catch { model.notify(error.localizedDescription) }
              }
            }.buttonStyle(.borderedProminent).disabled(newTitle.trimmingCharacters(in: .whitespaces).isEmpty)
            Button("取消") { showAddForm = false }
          }
        }
        .padding(12)
        .background(RoundedRectangle(cornerRadius: 8).fill(Color.secondary.opacity(0.08)))
      }

      Picker("作用域筛选", selection: $domainFilter) {
        ForEach(domains, id: \.self) { d in
          Text(d == "all" ? "全部域" : d).tag(d)
        }
      }.pickerStyle(.segmented).labelsHidden()

      if previewLoading || !previewBody.isEmpty {
        VStack(alignment: .leading, spacing: 6) {
          HStack(spacing: 8) {
            Text(previewTitle.isEmpty ? "内容预览" : previewTitle).font(.headline)
            if previewLoading {
              ProgressView().controlSize(.small)
            }
            Spacer()
            if !previewPath.isEmpty {
              Button("在 Finder 显示") {
                NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: previewPath)])
              }.buttonStyle(.borderless).controlSize(.small)
            }
            Button("收起预览") {
              previewTask?.cancel()
              previewSerial += 1
              previewLoading = false
              previewTitle = ""
              previewBody = ""
              previewPath = ""
            }.buttonStyle(.borderless).controlSize(.small)
          }
          MemoryPreviewTextView(text: previewLoading && previewBody.isEmpty ? "正在读取…" : previewBody)
            .frame(height: 260)
            .padding(6)
            .background(RoundedRectangle(cornerRadius: 8).fill(Color.secondary.opacity(0.08)))
        }
      }

      Divider()

      if visibleLinks.isEmpty {
        Text("当前作用域下暂无记忆链接").foregroundStyle(.secondary)
      } else {
        ForEach(visibleLinks) { item in
          VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
              Button {
                if selectedIDs.contains(item.id) {
                  selectedIDs.remove(item.id)
                } else {
                  selectedIDs.insert(item.id)
                }
              } label: {
                Image(systemName: selectedIDs.contains(item.id) ? "checkmark.square.fill" : "square")
              }.buttonStyle(.plain)
              Text(item.title).font(.headline)
              Text(item.domain)
                .font(.caption2.weight(.semibold))
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Capsule().fill(Color.secondary.opacity(0.14)))
              if !item.exists {
                Text("文件缺失").font(.caption2).foregroundStyle(.red)
              }
              Spacer()
              Menu(item.injectMode) {
                ForEach(modes, id: \.self) { mode in
                  Button(mode) {
                    Task {
                      do {
                        let res = try await model.api.get(
                          MemoryListResponse.self, "memory.set", ["id": item.id, "state": mode])
                        links = res.links
                        model.notify("已将 \(item.id) 切换为 \(mode)")
                      } catch { model.notify(error.localizedDescription) }
                    }
                  }
                }
              }.fixedSize()
            }
            if let loc = item.path ?? item.url, !loc.isEmpty {
              Text(loc).font(.caption.monospaced()).foregroundStyle(.secondary).textSelection(.enabled)
            }
            if let summary = item.summary, !summary.isEmpty {
              Text(summary).font(.callout).foregroundStyle(.secondary)
            }
            HStack(spacing: 8) {
              Button("预览内容") {
                loadPreview(title: "\(item.title) (\(item.domain))", action: "memory.show", fields: ["id": item.id])
              }.buttonStyle(.bordered).controlSize(.small)
              Button("移除", role: .destructive) {
                Task {
                  do {
                    let res = try await model.api.get(MemoryListResponse.self, "memory.remove", ["id": item.id])
                    selectedIDs.remove(item.id)
                    links = res.links
                    model.notify("已移除指针 \(item.id)（原文件不受影响）")
                  } catch { model.notify(error.localizedDescription) }
                }
              }.buttonStyle(.borderless).controlSize(.small)
            }
          }
          Divider()
        }
      }
    }.task {
      await reload()
    }.onChange(of: model.memoriesStamp) { _ in
      Task { await reload() }
    }.onDisappear {
      previewTask?.cancel()
    }
  }
}
