import AppKit
import SwiftUI

private let adaptivePine = Color(
  nsColor: NSColor(name: nil) { appearance in
    appearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
      ? .systemMint : NSColor(red: 0.07, green: 0.38, blue: 0.30, alpha: 1)
  })
private struct SidebarLabel: View {
  let title, symbol: String
  var detail: String? = nil
  var body: some View {
    HStack(alignment: .top, spacing: 7) {
      Image(systemName: symbol).resizable().scaledToFit().frame(width: 16, height: 16)
        .frame(width: 20, height: 20).accessibilityHidden(true)
      VStack(alignment: .leading, spacing: 2) {
        Text(title).lineLimit(1).frame(minHeight: 20)
        if let detail {
          Text(detail).font(.caption).foregroundStyle(.secondary).lineLimit(1)
        }
      }
    }
  }
}

struct SourceColumn: View {
  @ObservedObject var model: WorkspaceModel
  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack(spacing: 9) {
        Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 38, height: 38)
        Text("WorkDeck").font(.system(size: 18, weight: .semibold, design: .rounded)).lineLimit(1)
          .minimumScaleFactor(0.85)
      }.padding(.horizontal, 14).padding(.vertical, 18)
      List(
        selection: Binding<String?>(
          get: {
            if model.area == .agent { return "agent:" + model.agentName }
            return model.area.rawValue
          },
          set: { value in
            guard let value else { return }
            if let area = DeskArea(rawValue: value) {
              model.navigate(area)
            } else if value.hasPrefix("agent:") {
              model.showAgent(String(value.dropFirst(6)))
            }
          })
      ) {
        Section("工作区") {
          ForEach(DeskArea.workspaceAreas, id: \.rawValue) { area in
            SidebarLabel(
              title: area.rawValue,
              symbol: area == .tray
                ? "tray.full" : area == .products ? "square.stack.3d.up" : "folder"
            )
            .badge(area == .tray ? model.pendingAttentionCount : 0)
            .tag(area.rawValue)
          }
        }
        Section("协作") {
          SidebarLabel(
            title: model.coordinator.botName, symbol: "bubble.left.and.bubble.right"
          ).tag("agent:coordinator")
          ForEach(model.agents.filter { $0.id != "coordinator" }) { agent in
            let recent = agent.active.first?.title ?? agent.recent.first?.0.title
            SidebarLabel(
              title: agent.id, symbol: "person.crop.circle",
              detail: recent.map { (agent.active.isEmpty ? "最近 · " : "执行中 · ") + $0 }
            )
            .tag("agent:" + agent.id)
          }
        }
      }.listStyle(.sidebar).scrollContentBackground(.hidden)
      Divider()
      if model.syncAvailable {
        Button {
          model.syncAuto()
        } label: {
          SidebarLabel(
            title: model.syncing ? "正在同步…" : "同步工作区",
            symbol: "arrow.triangle.2.circlepath")
        }.buttonStyle(.plain).disabled(model.syncing).accessibilityLabel("同步工作区").frame(
          maxWidth: .infinity, alignment: .leading
        ).padding(.horizontal, 16).padding(.top, 10).padding(.bottom, 4)
      }
      Button {
        NSWorkspace.shared.open(model.api.endpoint)
      } label: {
        SidebarLabel(title: "在浏览器中打开", symbol: "globe")
      }.buttonStyle(.plain).accessibilityLabel("在浏览器中打开").frame(
        maxWidth: .infinity, alignment: .leading
      ).padding(.horizontal, 16).padding(.top, model.syncAvailable ? 4 : 10).padding(.bottom, 4)
      Button {
        model.navigate(.settings)
      } label: {
        SidebarLabel(title: "工作区设置", symbol: "gearshape")
      }.buttonStyle(.plain).accessibilityLabel("工作区设置").frame(
        maxWidth: .infinity, alignment: .leading
      ).padding(.horizontal, 16).padding(.top, 4).padding(.bottom, 10)
    }.tint(adaptivePine)
  }
}
struct TrayColumn: View {
  @ObservedObject var model: WorkspaceModel
  @FocusState private var capturing: Bool
  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack {
        Text(
          model.area == .agent
            ? (model.agentName == "coordinator" ? model.coordinator.botName : model.agentName)
            : model.area.rawValue
        ).font(.system(size: 23, weight: .semibold)).accessibilityAddTraits(
          .isHeader)
        Spacer()
        if model.area == .agent {
          Button {
            model.select(nil)
          } label: {
            Image(systemName: "bubble.left.and.bubble.right")
          }
          .buttonStyle(.borderless).help("Agent 对话").accessibilityLabel("Agent 对话")
        } else if model.area != .settings {
          Menu {
            switch model.area {
            case .agent, .settings: EmptyView()
            case .tray:
              Button("新建 Agent 任务") { model.panel("newtask") }
              Toggle("显示已处理", isOn: $model.showCompleted)
            case .products: Button("新建产品档案") { model.panel("newproduct") }
            case .library:
              Button("登记资源") { model.panel("newresource") }
              Toggle("显示仓库和历史事项", isOn: $model.includeRepos)
            }
          } label: {
            Image(systemName: "ellipsis.circle")
          }.menuStyle(.borderlessButton).fixedSize().help("列表选项").accessibilityLabel("列表选项")
        }
      }.padding(.horizontal, 15).padding(.top, 14).padding(.bottom, 13)
      if model.area == .tray {
        HStack(spacing: 6) {
          Menu {
            Button("想法") {
              model.captureTodo = false
              capturing = true
            }
            Button("个人待办") {
              model.captureTodo = true
              capturing = true
            }
          } label: {
            Image(systemName: model.captureTodo ? "checklist" : "lightbulb")
          }.menuStyle(.borderlessButton).fixedSize().help("记录类型").accessibilityLabel("记录类型")
          TextField(model.captureTodo ? "添加个人待办" : "记下想法…", text: $model.draft)
            .textFieldStyle(.plain).focused($capturing).onSubmit { model.capture() }
            .accessibilityLabel("快速记录")
          Button {
            model.capture()
          } label: {
            Image(systemName: "arrow.up.circle.fill")
          }.buttonStyle(.plain)
            .foregroundStyle(model.draft.isEmpty ? Color.secondary : adaptivePine)
            .disabled(
              model.busy || model.draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            )
            .accessibilityLabel("记下").help("记下")
        }.padding(10).background(
          RoundedRectangle(cornerRadius: 8).fill(Color(nsColor: .textBackgroundColor))
        )
        .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(Color.secondary.opacity(0.24)))
        .padding(.horizontal, 12).padding(.bottom, 7)
        ScrollView(.horizontal, showsIndicators: false) {
          HStack(spacing: 5) {
            ForEach(WorkflowStage.allCases) { stage in
              let active = model.workflowStage == stage
              let count = model.stageCount(stage)
              let isAlert = stage == .confirm && count > 0
              Button {
                withAnimation(.easeInOut(duration: 0.14)) {
                  model.workflowStage = stage
                  model.chooseFirst()
                }
              } label: {
                HStack(spacing: 4) {
                  Text(stage.rawValue)
                  if stage != .all {
                    Text(String(count))
                      .font(.system(size: 10, weight: .semibold))
                      .padding(.horizontal, 4)
                      .padding(.vertical, 1)
                      .background(
                        Capsule().fill(
                          active
                            ? Color.white.opacity(0.24)
                            : isAlert ? Color.orange.opacity(0.22) : Color.secondary.opacity(0.14)
                        )
                      )
                  }
                }
                .font(.caption.weight(active ? .semibold : .medium))
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(
                  Capsule().fill(
                    active
                      ? adaptivePine
                      : isAlert ? Color.orange.opacity(0.12) : Color.secondary.opacity(0.08)
                  )
                )
                .foregroundStyle(active ? Color.white : isAlert ? Color.orange : Color.primary)
              }
              .buttonStyle(.plain)
            }
          }
          .padding(.horizontal, 12)
          .padding(.bottom, 8)
        }
      }
      Divider()
      if model.area == .agent && model.rows().isEmpty {
        VStack(spacing: 8) {
          Image(systemName: "tray").font(.title2)
          Text(model.search.isEmpty ? "暂无相关事项" : "没有匹配的事项")
        }.foregroundStyle(.secondary).frame(maxWidth: .infinity, maxHeight: .infinity)
      } else {
        TrayTable(model: model)
      }
      if model.area == .tray {
        Divider()
        HStack {
          Text("执行中 " + String(model.records.filter { $0.state == "doing" }.count))
          Spacer()
          Text("近 7 天交付 " + String(model.recentDeliveryCount))
        }.font(.caption).foregroundStyle(.secondary).padding(.horizontal, 14).padding(.vertical, 7)
      }
      if !model.message.isEmpty {
        Divider()
        Text(model.message).font(.caption).foregroundStyle(.secondary).padding(9).textSelection(
          .enabled
        ).accessibilityLabel(model.message)
      }
    }.background(Color(nsColor: .controlBackgroundColor)).tint(adaptivePine)
      .onChange(of: model.captureFocus) { _ in capturing = true }
      .onChange(of: model.showCompleted) { _ in model.chooseFirst() }.onChange(
        of: model.includeRepos
      ) { _ in model.chooseFirst() }
  }
}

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
        EmbeddedPanel(model: model, route: route).id(route)
      } else if let key = model.selected {
        if model.area == .settings {
          if key == "skills" { SkillDetail(model: model) } else { WorkspaceSettings(model: model) }
        } else if let r = model.records.first(where: { $0.id == key }) {
          RecordDetail(model: model, r: r).id(key)
        } else if let p = model.products.first(where: { "product:" + $0.name == key }) {
          ProductDetail(model: model, p: p).id(key)
        } else if key.hasPrefix("guide:") {
          EmbeddedPanel(model: model, route: PanelRoute("guide", String(key.dropFirst(6)))).id(key)
        } else if key.hasPrefix("repo:") {
          EmbeddedPanel(model: model, route: PanelRoute("repo", String(key.dropFirst(5)))).id(key)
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
      Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 74, height: 74)
      Text(model.search.isEmpty ? (model.area == .tray ? "工作托盘已清空" : "选择一项查看") : "没有匹配的事项").font(
        .title3.weight(.semibold))
      if model.area == .tray && model.search.isEmpty { Button("记下想法") { model.captureFocus += 1 } }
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
  var body: some View {
    if let value, !value.isEmpty {
      VStack(alignment: .leading, spacing: 6) {
        if !title.isEmpty { Text(title).font(.headline) }
        MarkdownView(text: value)
      }
    }
  }
}
private struct FlowRow: Layout {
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
struct RecordDetail: View {
  @ObservedObject var model: WorkspaceModel
  let r: WorkRecord
  var body: some View {
    let experience = r.isTask ? extractExperienceActions(for: r, workspaceRoot: model.root) : []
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
    DetailPage(
      label: [r.priority, r.kindLabel, r.stateName, r.product, r.owner ?? r.reportBy]
        .compactMap { $0 }.joined(separator: "  ·  "),
      title: r.title,
      icon: r.isIdea ? "lightbulb" : r.isTodo ? "checklist" : "tray.full"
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
          }.disabled(model.busy)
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
        DetailText(title: plan ? "实施方案" : "交付结果", value: plan ? r.plan : r.report)
        HStack {
          Button(plan ? "批准方案" : "验收通过") { model.act(plan ? "approve" : "accept", r) }.buttonStyle(
            .borderedProminent)
          Button("退回修改") { model.panel("reopen", r.id) }
          if !plan && r.target == nil {
            Menu {
              Button("委派独立验收") { model.panel("delegate", r.id) }
            } label: {
              Image(systemName: "ellipsis")
            }.fixedSize().help("更多操作")
          }
        }.disabled(model.busy)
        Divider()
        DetailText(title: "如何体验", value: r.steps)
        DetailText(title: "验证证据", value: r.evidence)
        DetailText(title: "待处理问题", value: r.issues)
      } else {
        if r.body != r.title { DetailText(title: r.isTask ? "任务要求" : "", value: r.body) }
        if r.isIdea {
          HStack {
            Button("列为待办") { model.act("inbox.todo", r, selectResult: true) }.buttonStyle(
              .borderedProminent)
            Menu("交给 Agent") {
              Button("与主 Agent 对话") { model.openChat("coordinator", record: r) }
              Button("整理为任务…") { model.panel("triage", r.id) }
            }.fixedSize()
          }.disabled(model.busy)
        } else if r.isTodo {
          if r.state == "todo", model.openTodos.count > 1,
            let i = model.openTodos.firstIndex(where: { $0.id == r.id })
          {
            Menu("调整顺序") {
              Button("上移") { model.moveTodo(r, by: -1) }
                .disabled(i == 0)
              Button("下移") { model.moveTodo(r, by: 1) }.disabled(i + 1 >= model.openTodos.count)
            }.fixedSize().disabled(model.busy)
          }
        } else if r.isTask {
          HStack {
            if ["backlog", "blocked"].contains(r.state) {
              Button("开放领取") { model.act("ready", r) }.buttonStyle(.borderedProminent)
            }
            Button("与 Agent 对话") {
              model.openChat(r.owner ?? r.assignee ?? r.reportBy ?? "coordinator", record: r)
            }
            if ["backlog", "ready"].contains(r.state) {
              Button("调整任务") { model.panel("edit", r.id) }
            }
            if r.state == "doing" { Button("收回领取") { model.panel("reclaim", r.id) } }
            if r.state == "done" { Button("重新打开") { model.panel("reopen", r.id) } }
          }.disabled(model.busy)
          ExperienceBar(model: model, actions: experience)
          DetailText(title: "实施方案", value: r.plan)
          DetailText(title: "交付结果", value: r.report)
          DetailText(title: "如何体验", value: r.steps)
          DetailText(title: "验证证据", value: r.evidence)
          DetailText(title: "待处理问题", value: r.issues)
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
            if let pre = model.records.first(where: { $0.id == depID }) {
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
      if r.isTask || r.isIdea {
        DisclosureGroup("记录") {
          VStack(alignment: .leading, spacing: 6) {
            ForEach(Array((r.history ?? []).reversed().enumerated()), id: \.offset) { _, e in
              Text(
                [e.actor, eventNames[e.action] ?? e.action, String(e.at.prefix(10))].joined(
                  separator: " · ")
              ).font(.caption).foregroundStyle(.secondary)
              if let note = e.note, !note.isEmpty {
                Text(note).font(.callout).textSelection(.enabled)
              }
            }
          }.frame(maxWidth: .infinity, alignment: .leading).padding(.top, 5)
        }
      }
    }
  }
}
struct ProductDetail: View {
  @ObservedObject var model: WorkspaceModel
  let p: ProductInfo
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
        VStack(alignment: .leading) {
          Text("关联工作").font(.headline)
          ForEach(linked) { r in Button(r.title) { model.reveal(r) }.buttonStyle(.link) }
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
  private var linked: Bool {
    model.records.contains { $0.state == "agent" && $0.title == name && $0.url != nil }
  }
  var body: some View {
    DetailPage(
      label: "协作", title: name == "coordinator" ? "主 Agent" : name,
      icon: "bubble.left.and.bubble.right"
    ) {
      TextField("讨论什么？", text: $note, axis: .vertical).lineLimit(2...5).textFieldStyle(
        .roundedBorder)
      HStack {
        Picker("宿主", selection: $host) {
          if linked { Text("已关联对话").tag("linked") }
          Text("Codex").tag("codex")
          Text("Claude").tag("claude")
          Text("Gemini").tag("gemini")
          Text("ChatGPT").tag("chatgpt")
        }.labelsHidden().fixedSize()
        Button("打开对话") {
          Task {
            do {
              let data = try await model.api.request(
                "agent.open", ["actor": name, "state": host, "note": note])
              let r = try JSONDecoder().decode([String: Bool].self, from: data)
              model.notify(r["copied"] == true ? "已复制上下文，请在对话中粘贴" : "已打开对话")
            } catch { model.notify(error.localizedDescription) }
          }
        }.buttonStyle(.borderedProminent)
      }
      Button("关联已有对话") { model.panel("bindagent", name) }.buttonStyle(.link)
      Divider()
      let actor = model.records.first { $0.state == "agent" && $0.title == name }
      let active = model.agents.first { $0.id == name }?.active ?? []
      DetailText(
        title: "任务状态",
        value: active.isEmpty ? "当前未领取任务" : active.map(\.title).joined(separator: "\n"))
      DetailText(
        title: "上次检查任务池",
        value: actor?.lastPoll.flatMap(workDate)?.formatted(date: .abbreviated, time: .standard)
          ?? "尚无检查记录")
      Button("复制定时任务指令") {
        Task {
          do {
            let instructions = try await model.api.get(
              String.self, "agent.pollPrompt", ["actor": name])
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(instructions, forType: .string)
            model.notify("已复制，可粘贴到工具的定时任务")
          } catch { model.notify(error.localizedDescription) }
        }
      }
    }.onAppear {
      host =
        linked
        ? "linked"
        : name.lowercased().contains("claude")
          ? "claude" : name.lowercased().contains("gemini") ? "gemini" : "codex"
    }
  }
}
struct WorkspaceSettings: View {
  @ObservedObject var model: WorkspaceModel
  @State private var scanning = false
  @State private var scanResult = ""
  var body: some View {
    DetailPage(label: "工作区设置", title: "目录位置", icon: "folder") {
      DetailText(title: "工作区根目录", value: model.root.path)
      HStack {
        Button("更换目录…", action: model.chooseRoot)
        Button("在 Finder 中打开") { NSWorkspace.shared.open(model.root) }
      }
      Divider()
      DetailText(title: "任务与想法", value: model.directory.path)
      HStack {
        Button("打开数据目录") { NSWorkspace.shared.open(model.directory) }
        if model.syncAvailable {
          Button(model.syncing ? "正在同步…" : "立即同步工作区") { model.syncAuto() }
            .disabled(model.syncing)
        }
      }
      if !model.syncAvailable {
        Text("提示：将 .workdeck 初始化为独立 Git 仓库后，侧栏将自动显示「同步工作区」按钮。")
          .font(.caption).foregroundStyle(.secondary)
      }
      Divider()
      VStack(alignment: .leading, spacing: 6) {
        Text("双节奏提醒").font(.headline)
        Toggle("任务阻塞、需拍板或待方案评审时发送即时 macOS 通知", isOn: $model.notifyEnabled)
        Text("常规待验收交付会静默累计在 Dock 图标角标与工作托盘徽章中，方便你随时批量验收，不打断思路。")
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
  var body: some View {
    DetailPage(label: "工作区设置", title: "Skill 与工作流程", icon: "puzzlepiece.extension") {
      DetailText(title: "从想法到验收", value: "主 Agent 整理需求，执行者领取并交付，由你验收。")
      Button("阅读工作流程") { model.panel("guide", "WorkDeck/workflow.md") }
      Divider()
      ForEach(model.skills) { s in
        VStack(alignment: .leading, spacing: 5) {
          Text(s.name == "workspace-coordinator" ? "主 Agent · 协调员" : "执行者").font(.headline)
          Text(s.name).font(.caption.monospaced()).textSelection(.enabled)
          Button("阅读随包 Skill") { model.panel("guide", "WorkDeck/skills/" + s.name + "/SKILL.md") }
          Text(s.scope.isEmpty ? "未安装" : "已安装 · " + s.scope + (s.matches ? "" : " · 版本不同"))
            .foregroundStyle(.secondary)
          if let path = s.path { Text(path).font(.caption).textSelection(.enabled) }
          if s.scope.isEmpty {
            Button("安装到当前工作区") {
              Task {
                do {
                  model.skills = try await model.api.get(
                    [SkillInfo].self, "skills.install", ["title": s.name])
                  model.notify("已安装到当前工作区")
                } catch { model.notify(error.localizedDescription) }
              }
            }
          }
        }
      }

    }.task {
      do { model.skills = try await model.api.get([SkillInfo].self, "skills.status") } catch {
        model.notify(error.localizedDescription)
      }
    }
  }
}
