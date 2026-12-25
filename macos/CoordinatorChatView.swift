import SwiftUI

private enum TriageDeskTab: String, CaseIterable, Identifiable {
  case desk = "整理台"
  case chat = "对话"
  var id: String { rawValue }
}

private struct TriageIdeaCluster: Identifiable {
  let id: String
  let product: String
  let records: [WorkRecord]
}

struct CoordinatorChatView: View {
  @ObservedObject var chat: CoordinatorChat
  @ObservedObject var model: WorkspaceModel
  @State private var activeTab: TriageDeskTab = .desk
  @State private var followsTail = true
  @State private var renaming = false
  @State private var nameDraft = ""
  @State private var localDraft = ""
  @State private var skippedClusterIDs: Set<String> = []

  private var radarItems: [WorkRecord] {
    let urgent = model.records.filter {
      $0.isTask && ($0.isUrgentDecision || ["verify", "review"].contains($0.state) || $0.isStaleDoing)
    }
    .sorted { a, b in
      let ra = radarRank(a)
      let rb = radarRank(b)
      if ra != rb { return ra < rb }
      return (a.priority ?? "P2") < (b.priority ?? "P2")
    }
    return Array((model.openNotices + urgent).prefix(6))
  }

  private var inboxIdeas: [WorkRecord] {
    model.records
      .filter { $0.state == "inbox" }
      .sorted { $0.updated > $1.updated }
  }

  private var ideaClusters: [TriageIdeaCluster] {
    let priorityTokens: Set<String> = ["P0", "P1", "P2", "P3", "P4"]
    var grouped: [String: (display: String, items: [WorkRecord])] = [:]
    for r in inboxIdeas {
      let raw = (r.parsedMeta.product ?? r.product ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
      guard !raw.isEmpty, !priorityTokens.contains(raw.uppercased()) else { continue }
      let key = raw.lowercased()
      var entry = grouped[key] ?? (raw, [])
      entry.items.append(r)
      grouped[key] = entry
    }
    return grouped
      .compactMap { key, val -> TriageIdeaCluster? in
        guard val.items.count >= 2 else { return nil }
        return TriageIdeaCluster(id: "cluster:" + key, product: val.display, records: val.items)
      }
      .sorted { a, b in
        if a.records.count != b.records.count { return a.records.count > b.records.count }
        return a.product < b.product
      }
  }

  private var visibleClusters: [TriageIdeaCluster] {
    ideaClusters.filter { !skippedClusterIDs.contains($0.id) }
  }

  private var unclusteredIdeas: [WorkRecord] {
    let clusteredIDs = Set(ideaClusters.flatMap { $0.records.map(\.id) })
    return Array(inboxIdeas.filter { !clusteredIDs.contains($0.id) }.prefix(4))
  }

  private func cleanDisplayTitle(_ raw: String) -> String {
    var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    for _ in 0..<2 {
      let open: Character? = s.first == "[" ? "[" : (s.first == "【" ? "【" : nil)
      let close: Character? = open == "[" ? "]" : (open == "【" ? "】" : nil)
      guard let close, let idx = s.firstIndex(of: close), idx > s.startIndex else { break }
      let rest = String(s[s.index(after: idx)...]).trimmingCharacters(in: .whitespaces)
      guard !rest.isEmpty else { break }
      s = rest
    }
    return s
  }

  private func radarRank(_ r: WorkRecord) -> Int {
    if r.isNotice { return 0 }
    if r.isUrgentDecision { return 1 }
    if r.state == "verify" || r.state == "review" { return 2 }
    return 3
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      headerBar
      if renaming {
        HStack(spacing: 8) {
          TextField("输入助手名称（默认 WorkDeck Bot）", text: $nameDraft)
            .textFieldStyle(.roundedBorder)
            .onSubmit { applyRename() }
          Button("保存", action: applyRename).buttonStyle(.borderedProminent)
          Button("取消") { renaming = false }
        }
        .padding(.horizontal, 16)
        .padding(.bottom, 10)
      }
      Divider()

      if activeTab == .desk {
        triageDeskBody
      } else {
        chatTranscriptBody
      }

      if let a = chat.approvals.first {
        approvalBanner(a)
      }
      if !chat.error.isEmpty {
        Text(chat.error)
          .foregroundStyle(.red)
          .font(.callout)
          .textSelection(.enabled)
          .padding(.horizontal, 14)
          .padding(.vertical, 6)
      }
      Divider()
      composerBar
    }
    .onAppear {
      if !chat.draft.isEmpty {
        localDraft = chat.draft
        activeTab = .chat
      }
      if activeTab == .chat {
        Task { await chat.restore() }
      }
    }
    .onChange(of: activeTab) { tab in
      if tab == .chat {
        Task { await chat.restore() }
      }
    }
    .onChange(of: chat.draft) { next in
      if !chat.busy && !next.isEmpty && next != localDraft {
        localDraft = next
        activeTab = .chat
      }
    }
    .onReceive(
      NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)
    ) { _ in
      if activeTab == .chat {
        Task { await chat.restore() }
      }
    }
  }

  private var headerBar: some View {
    HStack(spacing: 10) {
      HStack(spacing: 6) {
        Image(systemName: "sparkles")
          .font(.system(size: 13, weight: .semibold))
          .foregroundStyle(adaptivePine)
        Text(model.L("工作区值班整理台", "Triage Desk"))
          .font(.headline)
          .lineLimit(1)
      }
      Picker("", selection: $activeTab) {
        Text(model.L("整理台", "Desk")).tag(TriageDeskTab.desk)
        Text(
          chat.lines.isEmpty
            ? model.L("对话", "Chat")
            : model.L("对话 (\(chat.lines.count))", "Chat (\(chat.lines.count))")
        )
        .tag(TriageDeskTab.chat)
      }
      .pickerStyle(.segmented)
      .labelsHidden()
      .frame(maxWidth: 170)

      Spacer(minLength: 4)

      Picker(
        "对话工具",
        selection: Binding(
          get: { chat.provider },
          set: { next in
            Task { await chat.selectProvider(next) }
          })
      ) {
        ForEach(chat.availableProviders, id: \.self) { item in
          let installed = ChatProviderRegistry.isInstalled(item)
          Text(installed ? item.rawValue : "\(item.rawValue)（未安装）").tag(item)
        }
      }
      .pickerStyle(.menu)
      .labelsHidden()
      .accessibilityLabel("对话工具")
      .fixedSize()
      .disabled(chat.busy)

      if let url = chat.desktopURL {
        Button("在 Codex 打开") {
          if NSWorkspace.shared.open(url) { chat.stop() } else { model.notify("无法打开 Codex 桌面端") }
        }
        .disabled(chat.busy)
      }

      Menu {
        Button("新对话") { Task { await chat.newChat() } }.disabled(chat.busy)
        Button("自定义助手名称…") {
          nameDraft = chat.botName
          renaming = true
        }
        Divider()
        Button("添加执行者…") { model.panel("registeragent") }
        Menu("在其他宿主打开") {
          ForEach(["cursor", "claude", "chatgpt", "gemini"], id: \.self) { host in
            Button(agentHostLabel(host)) { external(host) }
          }
          if model.records.contains(where: {
            $0.state == "agent" && $0.title == "coordinator" && $0.url != nil
          }) {
            Button("已关联对话") { external("linked") }
          }
          Button("关联已有对话…") { model.panel("bindagent", "coordinator") }
        }
      } label: {
        Image(systemName: "ellipsis.circle")
          .font(.system(size: 15))
          .foregroundStyle(Color.secondary)
      }
      .menuStyle(.borderlessButton)
      .menuIndicator(.hidden)
      .fixedSize()
      .accessibilityLabel("对话选项")
    }
    .padding(.horizontal, 16)
    .padding(.vertical, 12)
  }

  private var triageDeskBody: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 18) {
        // Layer 1: Deterministic Local Radar
        VStack(alignment: .leading, spacing: 8) {
          HStack(spacing: 8) {
            Text(model.L("值班卡点雷达", "On-Duty Radar"))
              .font(.subheadline.weight(.semibold))
            Text(model.L("本地扫描 · 0ms", "Local · 0ms"))
              .font(.caption2.weight(.medium))
              .padding(.horizontal, 6)
              .padding(.vertical, 2)
              .background(Capsule().fill(adaptivePine.opacity(0.12)))
              .foregroundStyle(adaptivePine)
            Spacer()
            if !radarItems.isEmpty {
              Text(model.L("\(radarItems.count) 项待处理", "\(radarItems.count) items"))
                .font(.caption)
                .foregroundStyle(.secondary)
            }
          }

          if radarItems.isEmpty {
            HStack(spacing: 7) {
              Image(systemName: "checkmark.circle.fill")
                .foregroundStyle(adaptivePine)
              Text(model.L("当前无阻塞、待验收或异常告警，工作区运转正常。", "No blockers, pending reviews, or alerts."))
                .font(.callout)
                .foregroundStyle(adaptivePine)
            }
            .padding(11)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
              RoundedRectangle(cornerRadius: 9, style: .continuous)
                .fill(adaptivePine.opacity(0.08))
            )
          } else {
            VStack(spacing: 8) {
              ForEach(radarItems) { item in
                radarCard(item)
              }
            }
          }
        }

        // Layer 1.5: Async Pure-BYOA AI Triage Proposals (OpenCode-first, 0ms cache)
        TriageProposalsSection(
          triage: model.triage,
          model: model,
          onSendToChat: { prompt in
            sendPrompt(prompt)
          }
        )

        // Layer 2: Structured Triage Proposals
        VStack(alignment: .leading, spacing: 8) {
          HStack(spacing: 8) {
            Text(model.L("智能收口提案", "Triage Proposals"))
              .font(.subheadline.weight(.semibold))
            Text(model.L("共 \(inboxIdeas.count) 条待整理", "\(inboxIdeas.count) in inbox"))
              .font(.caption2.weight(.medium))
              .padding(.horizontal, 6)
              .padding(.vertical, 2)
              .background(Capsule().fill(Color.secondary.opacity(0.12)))
              .foregroundStyle(.secondary)
            Spacer()
            if !skippedClusterIDs.isEmpty {
              Button(model.L("恢复已跳过 (\(skippedClusterIDs.count))", "Restore skipped")) {
                skippedClusterIDs.removeAll()
              }
              .buttonStyle(.link)
              .font(.caption)
            }
          }

          if visibleClusters.isEmpty && unclusteredIdeas.isEmpty {
            HStack(spacing: 7) {
              Image(systemName: "tray")
                .foregroundStyle(.secondary)
              Text(model.L("待整理池已清空，随时可在底部向 \(chat.botName) 追问。", "Inbox is clear. Ask \(chat.botName) below anytime."))
                .font(.callout)
                .foregroundStyle(.secondary)
            }
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
              RoundedRectangle(cornerRadius: 9, style: .continuous)
                .fill(Color(nsColor: .controlBackgroundColor))
            )
          } else {
            VStack(spacing: 10) {
              ForEach(visibleClusters) { cluster in
                clusterProposalCard(cluster)
              }
              if !unclusteredIdeas.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                  Text(model.L("单条快速收口", "Quick Single-Item Triage"))
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .padding(.top, visibleClusters.isEmpty ? 0 : 4)
                  ForEach(unclusteredIdeas) { idea in
                    singleIdeaCard(idea)
                  }
                }
              }
            }
          }
        }

        // Layer 3: Recent Q&A preview if any
        if let lastAnswer = chat.lines.last(where: { $0.kind == .answer && !$0.text.isEmpty }) {
          VStack(alignment: .leading, spacing: 6) {
            HStack {
              Text(model.L("最近一条回复", "Latest Reply"))
                .font(.subheadline.weight(.semibold))
              Spacer()
              Button(model.L("查看完整对话 ›", "Open Chat ›")) {
                activeTab = .chat
              }
              .buttonStyle(.link)
              .font(.caption)
            }
            Text(lastAnswer.text)
              .font(.callout)
              .foregroundStyle(.secondary)
              .lineLimit(3)
              .padding(10)
              .frame(maxWidth: .infinity, alignment: .leading)
              .background(
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                  .fill(Color(nsColor: .controlBackgroundColor))
              )
          }
        }
      }
      .padding(16)
    }
    .frame(maxWidth: .infinity, maxHeight: .infinity)
  }

  private func radarCard(_ r: WorkRecord) -> some View {
    let badgeText: String = {
      if r.isNotice { return r.severityLabel }
      if r.isUrgentDecision { return r.needDecision == true ? "需拍板" : "受阻" }
      if r.state == "verify" { return "待验收" }
      if r.state == "review" { return "待审方案" }
      return "超24h"
    }()
    let badgeColor: Color =
      (r.isUrgentDecision || (r.isNotice && r.normalizedSeverity == "critical"))
      ? .red : .orange
    let meta = r.parsedMeta
    return VStack(alignment: .leading, spacing: 8) {
      HStack(alignment: .top, spacing: 8) {
        Text(badgeText)
          .font(.caption2.weight(.semibold))
          .padding(.horizontal, 6)
          .padding(.vertical, 2)
          .background(Capsule().fill(badgeColor.opacity(0.15)))
          .foregroundStyle(badgeColor)
        VStack(alignment: .leading, spacing: 2) {
          Text(meta.title)
            .font(.subheadline.weight(.semibold))
            .lineLimit(2)
          let detail = [meta.priority, meta.product, r.owner ?? r.assignee, workRelativeTime(r.updated)]
            .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
          if !detail.isEmpty {
            Text(detail)
              .font(.caption)
              .foregroundStyle(.secondary)
              .lineLimit(1)
          }
        }
        Spacer(minLength: 4)
      }
      HStack(spacing: 8) {
        if r.isNotice {
          Button("转待办") { model.promoteNotice(r, target: "todo") }
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .controlSize(.small)
          Button("标记已解决") { model.resolveNotice(r) }
            .buttonStyle(.bordered)
            .controlSize(.small)
        } else if r.state == "verify" {
          Button("验收通过") { model.act("accept", r) }
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .controlSize(.small)
        } else if r.state == "review" {
          Button("批准方案") { model.act("approve", r) }
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .controlSize(.small)
        } else if r.isUrgentDecision {
          Button("拍板开放") { model.act("ready", r) }
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .controlSize(.small)
        }
        Button("查看详情") { model.reveal(r) }
          .buttonStyle(.bordered)
          .controlSize(.small)
        Spacer()
      }
      .disabled(model.isInFlight(r.id))
    }
    .padding(11)
    .background(
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .fill(Color(nsColor: .controlBackgroundColor))
    )
    .overlay(
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
    )
  }

  private func clusterProposalCard(_ cluster: TriageIdeaCluster) -> some View {
    VStack(alignment: .leading, spacing: 9) {
      HStack(spacing: 6) {
        Label("聚类收口提案", systemImage: "sparkles")
          .font(.caption.weight(.semibold))
          .foregroundStyle(adaptivePine)
        Text(cluster.product)
          .font(.caption2.monospaced().weight(.medium))
          .padding(.horizontal, 6)
          .padding(.vertical, 2)
          .background(Capsule().fill(adaptivePine.opacity(0.12)))
          .foregroundStyle(adaptivePine)
        Spacer()
        Text("\(cluster.records.count) 条相关想法")
          .font(.caption)
          .foregroundStyle(.secondary)
      }

      Text("合并 \(cluster.records.count) 条「\(cluster.product)」待整理想法 → 1 条结构化调研/执行任务")
        .font(.subheadline.weight(.semibold))

      FlowRow(spacing: 5) {
        ForEach(Array(cluster.records.prefix(5))) { rec in
          Text(cleanDisplayTitle(rec.parsedMeta.title))
            .font(.caption2)
            .lineLimit(1)
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(
              RoundedRectangle(cornerRadius: 6, style: .continuous)
                .fill(Color.primary.opacity(0.05))
            )
            .foregroundStyle(.secondary)
        }
        if cluster.records.count > 5 {
          Text("+\(cluster.records.count - 5) 条")
            .font(.caption2.weight(.medium))
            .padding(.horizontal, 6)
            .padding(.vertical, 3)
            .foregroundStyle(.secondary)
        }
      }

      HStack(spacing: 8) {
        Button("让 Bot 一键收口") {
          let listText = cluster.records
            .map { "- \($0.id): \($0.parsedMeta.title)" }
            .joined(separator: "\n")
          let prompt = """
            请帮我把以下 \(cluster.records.count) 条属于 \(cluster.product) 的待整理想法聚类收口，先给出合并为 1 条任务（或少量任务）的清晰方案，并列出要归档的原 IDEA ID：
            \(listText)
            """
          sendPrompt(prompt)
        }
        .buttonStyle(WorkDeckPrimaryButtonStyle())
        .controlSize(.small)
        .disabled(chat.busy)

        if let first = cluster.records.first {
          Button("查看首条") { model.reveal(first) }
            .buttonStyle(.bordered)
            .controlSize(.small)
        }
        Spacer()
        Button("跳过") {
          withAnimation(.easeInOut(duration: 0.16)) {
            skippedClusterIDs.insert(cluster.id)
          }
        }
        .buttonStyle(.plain)
        .font(.caption)
        .foregroundStyle(.secondary)
      }
    }
    .padding(12)
    .background(
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .fill(Color(nsColor: .controlBackgroundColor))
    )
    .overlay(
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .strokeBorder(adaptivePine.opacity(0.28), lineWidth: 1)
    )
  }

  private func singleIdeaCard(_ r: WorkRecord) -> some View {
    let meta = r.parsedMeta
    return HStack(spacing: 10) {
      VStack(alignment: .leading, spacing: 2) {
        Text(cleanDisplayTitle(meta.title))
          .font(.callout.weight(.medium))
          .lineLimit(1)
        let sub = [meta.product, meta.priority, workRelativeTime(r.created)]
          .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
        if !sub.isEmpty {
          Text(sub)
            .font(.caption2)
            .foregroundStyle(.secondary)
            .lineLimit(1)
        }
      }
      Spacer(minLength: 4)
      Button("列为待办") { model.act("inbox.todo", r) }
        .buttonStyle(.bordered)
        .controlSize(.small)
        .disabled(model.isInFlight(r.id))
      Button("查看") { model.reveal(r) }
        .buttonStyle(.plain)
        .font(.caption)
        .foregroundStyle(adaptivePine)
    }
    .padding(.horizontal, 10)
    .padding(.vertical, 8)
    .background(
      RoundedRectangle(cornerRadius: 8, style: .continuous)
        .fill(Color(nsColor: .controlBackgroundColor))
    )
    .overlay(
      RoundedRectangle(cornerRadius: 8, style: .continuous)
        .strokeBorder(Color.primary.opacity(0.06), lineWidth: 1)
    )
  }

  private enum ChatDisplayBlock: Identifiable {
    case message(ChatLine)
    case toolGroup(id: String, lines: [ChatLine])
    var id: String {
      switch self {
      case .message(let l): return "msg:" + l.id
      case .toolGroup(let id, _): return id
      }
    }
  }

  private var groupedChatBlocks: [ChatDisplayBlock] {
    var blocks: [ChatDisplayBlock] = []
    var toolBuffer: [ChatLine] = []
    func flushTools() {
      guard !toolBuffer.isEmpty else { return }
      let groupID = "tools:" + (toolBuffer.first?.id ?? UUID().uuidString)
      blocks.append(.toolGroup(id: groupID, lines: toolBuffer))
      toolBuffer.removeAll(keepingCapacity: true)
    }
    for line in chat.lines {
      if line.kind == .user || line.kind == .answer {
        flushTools()
        blocks.append(.message(line))
      } else {
        toolBuffer.append(line)
      }
    }
    flushTools()
    return blocks
  }

  private var chatTranscriptBody: some View {
    ScrollViewReader { proxy in
      GeometryReader { viewport in
        ScrollView {
          LazyVStack(alignment: .leading, spacing: 12) {
            if chat.lines.isEmpty {
              Text(chat.provider.emptyHint)
                .foregroundStyle(.secondary)
            }
            ForEach(groupedChatBlocks) { block in
              switch block {
              case .message(let line):
                ChatEntry(line: line, botName: chat.botName)
              case .toolGroup(let id, let lines):
                ToolGroupEntry(lines: lines).id(id)
              }
            }
            Color.clear.frame(height: 1).id("bottom")
          }
          .padding(16)
          .background {
            GeometryReader { content in
              Color.clear.preference(
                key: TranscriptBottom.self,
                value: content.frame(in: .named("transcript")).maxY)
            }
          }
        }
        .coordinateSpace(name: "transcript")
        .onPreferenceChange(TranscriptBottom.self) { bottom in
          let atBottom = bottom <= viewport.size.height + 24
          if followsTail != atBottom { followsTail = atBottom }
        }
        .onChange(of: chat.lines.count) { _ in
          if followsTail || chat.lines.last?.user == true {
            proxy.scrollTo("bottom", anchor: .bottom)
          }
        }
        .onChange(
          of: (chat.lines.last?.text.utf8.count ?? 0)
            + (chat.lines.last?.detail.utf8.count ?? 0)
        ) { _ in
          if followsTail { proxy.scrollTo("bottom", anchor: .bottom) }
        }
        .overlay(alignment: .bottomTrailing) {
          if !followsTail && !chat.lines.isEmpty {
            Button {
              followsTail = true
              proxy.scrollTo("bottom", anchor: .bottom)
            } label: {
              Image(systemName: "arrow.down.circle.fill")
            }
            .buttonStyle(.borderless)
            .help("回到最新消息")
            .accessibilityLabel("回到最新消息")
            .padding(8)
          }
        }
      }
    }
  }

  private func approvalBanner(_ a: ChatApproval) -> some View {
    VStack(alignment: .leading, spacing: 6) {
      Text(a.title).font(.headline)
      ScrollView {
        Text(a.detail).font(.callout.monospaced()).textSelection(.enabled).frame(
          maxWidth: .infinity, alignment: .leading)
      }.frame(maxHeight: 120)
      if chat.provider.isACP {
        ViewThatFits(in: .horizontal) {
          HStack { permissionChoices(a) }
          VStack(alignment: .leading) { permissionChoices(a) }
        }
      } else {
        HStack {
          Button(a.permissions == nil ? "允许一次" : "允许本轮") { chat.decide(a, allow: true) }
          Button("拒绝") { chat.decide(a, allow: false) }
        }
      }
    }
    .padding(12)
    .background(Color(nsColor: .controlBackgroundColor))
  }

  private var composerBar: some View {
    VStack(alignment: .leading, spacing: 8) {
      FlowRow(spacing: 6) {
        quickPromptChip("总结本周关键进展", prompt: "请用 3 句话总结当前工作区近 7 天的核心进展与下一步重点。")
        quickPromptChip("哪些 P1 还卡着？", prompt: "请列出目前所有 P0/P1 未完成的任务和待办，并标出卡点。")
        quickPromptChip("聚类整理想法", prompt: "请扫描待整理想法（inbox），按产品聚类给出合并或归档建议。")
      }
      TextField("向 \(chat.botName) 追问工作区状态…", text: $localDraft, axis: .vertical)
        .lineLimit(1...5)
        .textFieldStyle(.roundedBorder)
        .accessibilityLabel("给 \(chat.botName) 发消息")
        .onSubmit { send() }
      HStack {
        if chat.busy {
          ProgressView().controlSize(.small)
          Text(chat.status).font(.caption).foregroundStyle(.secondary)
        }
        Spacer()
        if chat.busy {
          Button("停止回复") { Task { await chat.interrupt() } }.disabled(chat.turnID == nil)
        } else {
          Button("发送", action: send)
            .buttonStyle(WorkDeckPrimaryButtonStyle())
            .disabled(localDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            .help("发送消息给 \(chat.botName)")
        }
      }
    }
    .padding(12)
  }

  private func quickPromptChip(_ label: String, prompt: String) -> some View {
    Button(label) {
      sendPrompt(prompt)
    }
    .buttonStyle(.plain)
    .font(.caption)
    .padding(.horizontal, 8)
    .padding(.vertical, 3)
    .background(Capsule().fill(Color.primary.opacity(0.055)))
    .foregroundStyle(.secondary)
    .disabled(chat.busy)
  }

  @ViewBuilder private func permissionChoices(_ a: ChatApproval) -> some View {
    ForEach(a.choices) { choice in Button(choice.title) { chat.choose(a, option: choice.id) } }
    Button("取消请求") { chat.choose(a, option: nil) }
  }

  private func applyRename() {
    chat.saveBotName(nameDraft)
    renaming = false
  }

  private func sendPrompt(_ text: String) {
    guard !chat.busy else { return }
    activeTab = .chat
    chat.draft = text
    localDraft = ""
    Task { await chat.send() }
  }

  private func send() {
    let trimmed = localDraft.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty, !chat.busy else { return }
    sendPrompt(trimmed)
  }

  private func external(_ host: String) {
    let note = localDraft.isEmpty ? chat.draft : localDraft
    Task {
      do {
        let result = try await model.api.get(
          AgentOpenResult.self, "agent.open",
          ["actor": "coordinator", "state": host, "note": note])
        let label = agentHostLabel(result.host ?? host)
        model.notify(
          result.copied == true
            ? "已打开 \(label)（上下文已同步复制到剪贴板）"
            : "已打开 \(label) 对话")
      } catch { model.notify(error.localizedDescription) }
    }
  }
}

private struct TranscriptBottom: PreferenceKey {
  static let defaultValue: CGFloat = 0
  static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) { value = nextValue() }
}

private struct ChatEntry: View {
  let line: ChatLine
  let botName: String
  @State private var expanded = false

  private var isCollapsibleToolLine: Bool {
    switch line.kind {
    case .command, .tool, .files, .plan, .summary: return true
    case .user, .answer: return false
    }
  }

  private var symbol: String {
    switch line.kind {
    case .summary: return "sparkles"
    case .command: return "terminal"
    case .tool: return "wrench"
    case .files: return "doc.on.doc"
    case .plan: return "checklist"
    case .user, .answer: return "bubble.left"
    }
  }

  private var label: String {
    if line.kind == .answer { return botName }
    if line.kind == .summary && line.text.isEmpty { return "思考" }
    return line.kind.rawValue
  }

  private var capsuleSummary: String {
    let firstLine = line.text
      .split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: true)
      .first
      .map(String.init) ?? ""
    let clipped = firstLine.count > 44 ? String(firstLine.prefix(44)) + "…" : firstLine
    let parts = [label, line.state.isEmpty ? nil : line.state, clipped.isEmpty ? nil : clipped]
      .compactMap { $0 }
    return parts.joined(separator: " · ")
  }

  var body: some View {
    if isCollapsibleToolLine {
      VStack(alignment: .leading, spacing: 6) {
        Button {
          withAnimation(.easeInOut(duration: 0.14)) { expanded.toggle() }
        } label: {
          HStack(spacing: 6) {
            Image(systemName: symbol)
              .font(.system(size: 10.5))
            Text(capsuleSummary)
              .font(.caption)
              .lineLimit(1)
            Image(systemName: expanded ? "chevron.down" : "chevron.right")
              .font(.system(size: 9.5, weight: .semibold))
          }
          .foregroundStyle(.secondary)
          .padding(.horizontal, 9)
          .padding(.vertical, 4)
          .background(
            Capsule().fill(Color.primary.opacity(0.05))
          )
          .overlay(
            Capsule().strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
          )
        }
        .buttonStyle(.plain)

        if expanded {
          VStack(alignment: .leading, spacing: 6) {
            if !line.text.isEmpty {
              Text(line.text)
                .font(line.kind == .command ? .caption.monospaced() : .callout)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            if !line.detail.isEmpty {
              Text(line.detail)
                .font(.caption.monospaced())
                .foregroundStyle(.secondary)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
          }
          .padding(9)
          .background(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
              .fill(Color(nsColor: .controlBackgroundColor))
          )
        }
      }
    } else {
      VStack(alignment: .leading, spacing: 4) {
        HStack(spacing: 5) {
          Text(label)
          if !line.state.isEmpty { Text(line.state).fontWeight(.regular) }
        }
        .font(.caption.weight(.semibold))
        .foregroundStyle(.secondary)
        let displayText: String = {
          if line.user, let range = line.text.range(of: "\n[workdeck://workspace/coordinator]") {
            return String(line.text[..<range.lowerBound]).trimmingCharacters(in: .whitespacesAndNewlines)
          }
          return line.text
        }()
        if !displayText.isEmpty {
          Text(displayText)
            .font(.body)
            .textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
      }
      .padding(line.user ? 10 : 0)
      .background(
        line.user ? adaptivePine.opacity(0.09) : Color.clear,
        in: RoundedRectangle(cornerRadius: 8, style: .continuous)
      )
    }
  }
}

private struct ToolGroupEntry: View {
  let lines: [ChatLine]
  @State private var expanded = false

  private var summaryTitle: String {
    let cmdCount = lines.filter { $0.kind == .command || $0.kind == .tool }.count
    let thinkCount = lines.filter { $0.kind == .summary }.count
    if cmdCount > 0 && thinkCount > 0 {
      return "已执行 \(cmdCount) 步工具调用 · \(thinkCount) 段思考"
    } else if cmdCount > 0 {
      return "已执行 \(cmdCount) 步工具调用"
    }
    return "思考过程（\(lines.count) 段）"
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 6) {
      Button {
        withAnimation(.easeInOut(duration: 0.14)) { expanded.toggle() }
      } label: {
        HStack(spacing: 6) {
          Image(systemName: "gearshape.2")
            .font(.system(size: 11))
          Text(summaryTitle)
            .font(.caption.weight(.medium))
          Image(systemName: expanded ? "chevron.down" : "chevron.right")
            .font(.system(size: 9.5, weight: .semibold))
        }
        .foregroundStyle(.secondary)
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(Capsule().fill(Color.primary.opacity(0.055)))
        .overlay(Capsule().strokeBorder(Color.primary.opacity(0.08), lineWidth: 1))
      }
      .buttonStyle(.plain)

      if expanded {
        VStack(alignment: .leading, spacing: 6) {
          ForEach(lines) { line in
            ChatEntry(line: line, botName: "")
          }
        }
        .padding(.leading, 8)
      }
    }
  }
}


private struct TriageProposalsSection: View {
  @ObservedObject var triage: TriageEngine
  @ObservedObject var model: WorkspaceModel
  let onSendToChat: (String) -> Void

  private var relativeTimeText: String? {
    guard let date = triage.lastGeneratedAt else { return nil }
    let formatter = RelativeDateTimeFormatter()
    formatter.locale = Locale(identifier: "zh_CN")
    formatter.unitsStyle = .short
    return formatter.localizedString(for: date, relativeTo: Date())
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 8) {
      HStack(spacing: 8) {
        Text(model.L("AI 深度整理", "AI Triage"))
          .font(.subheadline.weight(.semibold))
        Text(triage.lastProviderLabel)
          .font(.caption2.weight(.medium))
          .padding(.horizontal, 6)
          .padding(.vertical, 2)
          .background(Capsule().fill(Color.accentColor.opacity(0.12)))
          .foregroundStyle(Color.accentColor)
        if triage.isStale && !triage.isRunning && !triage.proposals.isEmpty {
          Text(model.L("有新变动", "Updated"))
            .font(.caption2.weight(.medium))
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(Capsule().fill(Color.orange.opacity(0.14)))
            .foregroundStyle(Color.orange)
        }
        Spacer(minLength: 4)
        if let rel = relativeTimeText, !triage.isRunning {
          Text(rel)
            .font(.caption2)
            .foregroundStyle(.secondary)
        }
        if triage.isRunning {
          HStack(spacing: 6) {
            ProgressView()
              .controlSize(.small)
            Text(model.L("整理中…", "Running…"))
              .font(.caption)
              .foregroundStyle(.secondary)
            Button(model.L("取消", "Cancel")) {
              triage.cancel()
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
          }
        } else {
          Button {
            triage.run(records: model.records, products: model.products, force: true)
          } label: {
            Label(
              triage.proposals.isEmpty
                ? model.L("AI 整理", "Run AI Triage")
                : model.L("重新整理", "Refresh"),
              systemImage: "sparkles"
            )
          }
          .buttonStyle(.bordered)
          .controlSize(.small)
        }
      }

      if !triage.error.isEmpty {
        HStack(spacing: 8) {
          Image(systemName: "exclamationmark.triangle.fill")
            .foregroundStyle(.orange)
            .font(.caption)
          Text(triage.error)
            .font(.caption)
            .foregroundStyle(.secondary)
            .lineLimit(2)
          Spacer()
          Button(model.L("重试", "Retry")) {
            triage.run(records: model.records, products: model.products, force: true)
          }
          .buttonStyle(.link)
          .font(.caption)
        }
        .padding(9)
        .background(
          RoundedRectangle(cornerRadius: 8, style: .continuous)
            .fill(Color.orange.opacity(0.08))
        )
      }

      if triage.proposals.isEmpty && !triage.isRunning && triage.error.isEmpty {
        HStack(spacing: 7) {
          Image(systemName: "wand.and.stars")
            .foregroundStyle(.secondary)
            .font(.callout)
          Text(
            model.L(
              "按需点击「AI 整理」，后台用 \(triage.lastProviderLabel) 识别重复清理、碎待办聚合派单与阻塞建议（不污染对话记录）。",
              "Click Run AI Triage to detect duplicates, bundle ideas into tasks, and surface unblock hints without polluting chat."
            )
          )
          .font(.caption)
          .foregroundStyle(.secondary)
          .fixedSize(horizontal: false, vertical: true)
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
          RoundedRectangle(cornerRadius: 9, style: .continuous)
            .fill(Color(nsColor: .controlBackgroundColor))
        )
      } else if !triage.proposals.isEmpty {
        VStack(spacing: 8) {
          ForEach(triage.proposals) { proposal in
            proposalCard(proposal)
          }
        }
      }
    }
    .onAppear {
      triage.syncWithRecords(model.records)
    }
    .onChange(of: model.recordsVersion) { _ in
      triage.syncWithRecords(model.records)
    }
  }

  private func proposalCard(_ proposal: TriageProposal) -> some View {
    let badgeColor: Color = {
      switch proposal.kind {
      case .archiveOrDrop: return .secondary
      case .promoteToTask: return adaptivePine
      case .unblockHint: return .orange
      }
    }()
    let recordByID = Dictionary(uniqueKeysWithValues: model.records.map { ($0.id, $0) })
    let applying = triage.isApplyingID == proposal.id

    return VStack(alignment: .leading, spacing: 8) {
      HStack(alignment: .top, spacing: 8) {
        Text(proposal.kind.badgeTitle)
          .font(.caption2.weight(.semibold))
          .padding(.horizontal, 6)
          .padding(.vertical, 2)
          .background(Capsule().fill(badgeColor.opacity(0.14)))
          .foregroundStyle(badgeColor)
        VStack(alignment: .leading, spacing: 2) {
          Text(proposal.title)
            .font(.subheadline.weight(.semibold))
            .lineLimit(2)
          Text(proposal.reason)
            .font(.caption)
            .foregroundStyle(.secondary)
            .lineLimit(2)
        }
        Spacer(minLength: 4)
        if let prod = proposal.suggestedProduct {
          Text(prod)
            .font(.caption2.monospaced())
            .foregroundStyle(.secondary)
        }
      }

      ScrollView(.horizontal, showsIndicators: false) {
        HStack(spacing: 6) {
          ForEach(proposal.targetIDs, id: \.self) { tid in
            let title = recordByID[tid]?.parsedMeta.title ?? tid
            Button {
              if let rec = recordByID[tid] { model.reveal(rec) }
            } label: {
              Text(String(title.prefix(24)))
                .font(.caption2)
                .lineLimit(1)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Capsule().fill(Color.primary.opacity(0.06)))
            }
            .buttonStyle(.plain)
          }
        }
      }

      HStack(spacing: 8) {
        Button {
          if proposal.kind == .unblockHint {
            let ids = proposal.targetIDs.joined(separator: ", ")
            onSendToChat("请帮我分析并推进以下受阻任务（\(ids)）：\(proposal.title)。参考建议：\(proposal.reason)")
          } else {
            Task {
              if let msg = await triage.apply(proposal, using: model) {
                model.notify(msg)
              }
            }
          }
        } label: {
          if applying {
            ProgressView().controlSize(.small)
          } else {
            Text(proposal.kind.primaryButtonTitle)
          }
        }
        .buttonStyle(WorkDeckPrimaryButtonStyle())
        .controlSize(.small)
        .disabled(triage.isApplyingID != nil)

        Button(model.L("忽略", "Dismiss")) {
          triage.dismiss(proposal)
        }
        .buttonStyle(.bordered)
        .controlSize(.small)
        .disabled(applying)

        Spacer()
      }
    }
    .padding(11)
    .background(
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .fill(Color(nsColor: .controlBackgroundColor))
    )
    .overlay(
      RoundedRectangle(cornerRadius: 10, style: .continuous)
        .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
    )
  }
}
