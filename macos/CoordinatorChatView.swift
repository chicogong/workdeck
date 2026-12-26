import SwiftUI

private enum TriageDeskTab: String, CaseIterable, Identifiable {
  case desk = "巡检"
  case chat = "对话"
  var id: String { rawValue }
}

struct CoordinatorChatView: View {
  @ObservedObject var chat: CoordinatorChat
  @ObservedObject var model: WorkspaceModel
  @State private var activeTab: TriageDeskTab = .desk
  @State private var followsTail = true
  @State private var renaming = false
  @State private var nameDraft = ""
  @State private var localDraft = ""
  @FocusState private var composerFocused: Bool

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
        composerBar
      }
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
        Text(chat.botName)
          .font(.headline)
          .lineLimit(1)
      }
      Picker("", selection: $activeTab) {
        Text(model.L("巡检", "Briefing")).tag(TriageDeskTab.desk)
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
            Text(model.L("卡点雷达", "Blocked Radar"))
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

        // Compact footer pointing to raw inbox list & chat
        HStack(spacing: 8) {
          Image(systemName: "tray")
            .font(.caption)
            .foregroundStyle(.secondary)
          Text(
            inboxIdeas.isEmpty
              ? model.L("待整理想法已清空，有需要可切到对话让 \(chat.botName) 代劳。", "Inbox is clear.")
              : model.L(
                "左侧另有 \(inboxIdeas.count) 条想法备忘，需要细聊或派活时随时切到对话。",
                "\(inboxIdeas.count) inbox ideas in the sidebar — switch to Chat anytime."
              )
          )
          .font(.caption)
          .foregroundStyle(.secondary)
          Spacer(minLength: 4)
          Button(model.L("切到对话 ›", "Open Chat ›")) {
            activeTab = .chat
          }
          .buttonStyle(.link)
          .font(.caption)
        }
        .padding(.horizontal, 11)
        .padding(.vertical, 9)
        .background(
          RoundedRectangle(cornerRadius: 8, style: .continuous)
            .fill(Color.primary.opacity(0.035))
        )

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
            .buttonStyle(SubtleActionButtonStyle(.tinted(adaptivePine)))
          Button("标记已解决") { model.resolveNotice(r) }
            .buttonStyle(SubtleActionButtonStyle(.neutral))
        } else if r.state == "verify" {
          Button("验收通过") { model.act("accept", r) }
            .buttonStyle(SubtleActionButtonStyle(.tinted(adaptivePine)))
        } else if r.state == "review" {
          Button("批准方案") { model.act("approve", r) }
            .buttonStyle(SubtleActionButtonStyle(.tinted(adaptivePine)))
        } else if r.isUrgentDecision {
          Button("拍板开放") { model.act("ready", r) }
            .buttonStyle(SubtleActionButtonStyle(.tinted(adaptivePine)))
        }
        Button("查看详情") { model.reveal(r) }
          .buttonStyle(SubtleActionButtonStyle(.neutral))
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

  private var canSendComposer: Bool {
    !chat.busy && !localDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
  }

  private var composerBar: some View {
    VStack(alignment: .leading, spacing: 8) {
      if localDraft.isEmpty && !chat.busy {
        FlowRow(spacing: 6) {
          quickPromptChip("总结本周关键进展", prompt: "请用 3 句话总结当前工作区近 7 天的核心进展与下一步重点。")
          quickPromptChip("哪些 P1 还卡着？", prompt: "请列出目前所有 P0/P1 未完成的任务和待办，并标出卡点。")
          quickPromptChip("聚类整理想法", prompt: "请扫描待整理想法（inbox），按产品聚类给出合并或归档建议。")
        }
        .transition(.opacity)
      }

      VStack(alignment: .leading, spacing: 0) {
        TextField("向 \(chat.botName) 发消息…", text: $localDraft, axis: .vertical)
          .textFieldStyle(.plain)
          .font(.system(size: 13.5))
          .lineLimit(1...8)
          .fixedSize(horizontal: false, vertical: true)
          .focused($composerFocused)
          .onSubmit { send() }
          .accessibilityLabel("给 \(chat.botName) 发消息")
          .padding(.horizontal, 14)
          .padding(.top, 11)
          .padding(.bottom, 6)

        HStack(spacing: 8) {
          if chat.busy {
            ProgressView().controlSize(.small)
            Text(chat.status.isEmpty ? "正在思考…" : chat.status)
              .font(.caption)
              .foregroundStyle(.secondary)
              .lineLimit(1)
          } else {
            Text("⏎ 发送 · ⌥⏎ 换行")
              .font(.system(size: 11))
              .foregroundStyle(.tertiary)
          }
          Spacer()
          if chat.busy {
            Button {
              Task { await chat.interrupt() }
            } label: {
              Image(systemName: "stop.fill")
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(Color.primary)
                .frame(width: 28, height: 28)
                .background(Circle().fill(Color.primary.opacity(0.10)))
                .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .disabled(chat.turnID == nil)
            .help("停止回复")
            .accessibilityLabel("停止回复")
          } else {
            Button(action: send) {
              Image(systemName: "arrow.up")
                .font(.system(size: 12.5, weight: .bold))
                .foregroundStyle(canSendComposer ? Color.white : Color.secondary.opacity(0.5))
                .frame(width: 28, height: 28)
                .background(
                  Circle().fill(canSendComposer ? adaptivePine : Color.primary.opacity(0.08))
                )
                .shadow(
                  color: canSendComposer ? adaptivePine.opacity(0.28) : Color.clear,
                  radius: 3,
                  y: 1
                )
                .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .disabled(!canSendComposer)
            .help("发送消息给 \(chat.botName)")
            .accessibilityLabel("发送")
          }
        }
        .padding(.horizontal, 10)
        .padding(.top, 2)
        .padding(.bottom, 8)
      }
      .background(
        RoundedRectangle(cornerRadius: 16, style: .continuous)
          .fill(Color(nsColor: .textBackgroundColor))
          .shadow(
            color: Color.black.opacity(composerFocused ? 0.09 : 0.045),
            radius: composerFocused ? 10 : 6,
            y: 2
          )
      )
      .overlay(
        RoundedRectangle(cornerRadius: 16, style: .continuous)
          .strokeBorder(
            composerFocused ? adaptivePine.opacity(0.65) : Color.primary.opacity(0.12),
            lineWidth: composerFocused ? 1.5 : 1
          )
      )
      .contentShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
      .onTapGesture { composerFocused = true }
      .animation(.easeOut(duration: 0.14), value: localDraft)
    }
    .padding(.horizontal, 16)
    .padding(.top, 8)
    .padding(.bottom, 14)
  }

  private func quickPromptChip(_ label: String, prompt: String) -> some View {
    Button(label) {
      sendPrompt(prompt)
    }
    .buttonStyle(.plain)
    .font(.system(size: 11.5))
    .padding(.horizontal, 10)
    .padding(.vertical, 4)
    .background(
      Capsule()
        .fill(Color(nsColor: .controlBackgroundColor))
    )
    .overlay(
      Capsule()
        .strokeBorder(Color.primary.opacity(0.08), lineWidth: 0.75)
    )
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
    DispatchQueue.main.async {
      localDraft = ""
    }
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
    var firstLine = line.text
      .split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: true)
      .first
      .map(String.init) ?? ""
    if line.kind == .command {
      firstLine = firstLine.replacingOccurrences(
        of: #""[^"]*workdeck-cli"\s+(?:--dir\s+"[^"]+"\s+)?(?:--catalog-root\s+"[^"]+"\s+)?"#,
        with: "workdeck ",
        options: .regularExpression
      )
    }
    let clipped = firstLine.count > 52 ? String(firstLine.prefix(52)) + "…" : firstLine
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
          if line.kind == .answer {
            MarkdownView(text: displayText)
              .equatable()
              .frame(maxWidth: .infinity, alignment: .leading)
          } else {
            Text(displayText)
              .font(.body)
              .textSelection(.enabled)
              .frame(maxWidth: .infinity, alignment: .leading)
          }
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


private struct SubtleActionButtonStyle: ButtonStyle {
  enum Variant {
    case tinted(Color)
    case neutral
    case ghost
  }

  let variant: Variant

  init(_ variant: Variant) {
    self.variant = variant
  }

  func makeBody(configuration: Configuration) -> some View {
    SubtleButtonBody(configuration: configuration, variant: variant)
  }

  private struct SubtleButtonBody: View {
    @Environment(\.isEnabled) private var isEnabled
    let configuration: Configuration
    let variant: Variant

    var body: some View {
      let pressed = configuration.isPressed
      switch variant {
      case .tinted(let color):
        configuration.label
          .font(.caption.weight(.medium))
          .foregroundStyle(color)
          .padding(.horizontal, 10)
          .padding(.vertical, 4.5)
          .background(
            Capsule().fill(color.opacity(pressed ? 0.20 : 0.11))
          )
          .overlay(
            Capsule().strokeBorder(color.opacity(0.24), lineWidth: 0.75)
          )
          .opacity(isEnabled ? 1 : 0.45)
      case .neutral:
        configuration.label
          .font(.caption.weight(.medium))
          .foregroundStyle(Color.primary.opacity(0.85))
          .padding(.horizontal, 10)
          .padding(.vertical, 4.5)
          .background(
            Capsule().fill(Color.primary.opacity(pressed ? 0.11 : 0.055))
          )
          .overlay(
            Capsule().strokeBorder(Color.primary.opacity(0.10), lineWidth: 0.75)
          )
          .opacity(isEnabled ? 1 : 0.45)
      case .ghost:
        configuration.label
          .font(.caption)
          .foregroundStyle(Color.secondary.opacity(pressed ? 0.5 : 0.85))
          .padding(.horizontal, 6)
          .padding(.vertical, 4.5)
          .opacity(isEnabled ? 1 : 0.45)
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
        Text(model.L("AI 参谋简报", "AI Briefing"))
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
            Text(model.L("分析中…", "Analyzing…"))
              .font(.caption)
              .foregroundStyle(.secondary)
            Button(model.L("取消", "Cancel")) {
              triage.cancel()
            }
            .buttonStyle(SubtleActionButtonStyle(.neutral))
          }
        } else {
          Button {
            triage.run(records: model.records, products: model.products, force: true)
          } label: {
            Label(
              triage.proposals.isEmpty
                ? model.L("生成简报", "Generate Briefing")
                : model.L("刷新简报", "Refresh"),
              systemImage: "sparkles"
            )
          }
          .buttonStyle(SubtleActionButtonStyle(.neutral))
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
              "点击「生成简报」，用 \(triage.lastProviderLabel) 提炼今日重点关注、暴露隐蔽风险，并将常规交付分流给其他 Agent 交叉代审。",
              "Click Generate Briefing to surface top priorities, hidden risks, and cross-agent review delegations."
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
      case .focusPriority: return adaptivePine
      case .riskAlert: return .red
      case .delegateReview: return Color.accentColor
      case .archiveOrDrop: return .secondary
      case .promoteToTask: return adaptivePine
      case .unblockHint: return .orange
      }
    }()
    let recordByID = Dictionary(model.records.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
    let firstRecord = proposal.targetIDs.compactMap { recordByID[$0] }.first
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
              Text(title)
                .font(.caption2)
                .lineLimit(1)
                .truncationMode(.tail)
                .frame(maxWidth: 210, alignment: .leading)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Capsule().fill(Color.primary.opacity(0.06)))
            }
            .buttonStyle(.plain)
          }
        }
      }

      HStack(spacing: 8) {
        switch proposal.kind {
        case .focusPriority:
          if let rec = firstRecord {
            Button(model.L("查看详情", "Inspect")) {
              model.reveal(rec)
            }
            .buttonStyle(SubtleActionButtonStyle(.tinted(adaptivePine)))
          }
          Button(model.L("追问进度", "Ask Bot")) {
            let ids = proposal.targetIDs.joined(separator: ", ")
            onSendToChat("请简要汇报以下重点任务的当前进展、关键风险与下一步（\(ids)）：\(proposal.title)")
          }
          .buttonStyle(SubtleActionButtonStyle(.neutral))

        case .riskAlert:
          Button(model.L("去对话处理", "Discuss")) {
            let ids = proposal.targetIDs.joined(separator: ", ")
            onSendToChat("请帮我分析并处理以下风险预警（\(ids)）：\(proposal.title)。风险说明：\(proposal.reason)")
          }
          .buttonStyle(SubtleActionButtonStyle(.tinted(.orange)))
          if let rec = firstRecord {
            Button(model.L("查看详情", "Inspect")) {
              model.reveal(rec)
            }
            .buttonStyle(SubtleActionButtonStyle(.neutral))
          }

        case .delegateReview:
          let reviewerLabel = proposal.suggestedReviewer.map { "交 \($0) 代审" } ?? "交 Agent 代审"
          Button {
            Task {
              if let msg = await triage.apply(proposal, using: model) {
                model.notify(msg)
              }
            }
          } label: {
            if applying {
              ProgressView().controlSize(.small)
            } else {
              Text(reviewerLabel)
            }
          }
          .buttonStyle(SubtleActionButtonStyle(.tinted(.accentColor)))
          .disabled(triage.isApplyingID != nil)
          if let rec = firstRecord {
            Button(model.L("自己看", "Review Myself")) {
              model.reveal(rec)
            }
            .buttonStyle(SubtleActionButtonStyle(.neutral))
          }

        case .unblockHint:
          Button(proposal.kind.primaryButtonTitle) {
            let ids = proposal.targetIDs.joined(separator: ", ")
            onSendToChat("请帮我分析并推进以下受阻任务（\(ids)）：\(proposal.title)。参考建议：\(proposal.reason)")
          }
          .buttonStyle(SubtleActionButtonStyle(.tinted(.orange)))

        case .archiveOrDrop, .promoteToTask:
          Button {
            Task {
              if let msg = await triage.apply(proposal, using: model) {
                model.notify(msg)
              }
            }
          } label: {
            if applying {
              ProgressView().controlSize(.small)
            } else {
              Text(proposal.kind.primaryButtonTitle)
            }
          }
          .buttonStyle(SubtleActionButtonStyle(.tinted(badgeColor)))
          .disabled(triage.isApplyingID != nil)
        }

        Spacer()

        Button(model.L("忽略", "Dismiss")) {
          triage.dismiss(proposal)
        }
        .buttonStyle(SubtleActionButtonStyle(.ghost))
        .disabled(applying)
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
