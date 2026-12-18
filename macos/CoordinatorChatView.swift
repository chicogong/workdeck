import SwiftUI

struct CoordinatorChatView: View {
  @ObservedObject var chat: CoordinatorChat
  let model: WorkspaceModel
  @State private var followsTail = true
  @State private var renaming = false
  @State private var nameDraft = ""
  @State private var localDraft = ""
  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack(spacing: 8) {
        Text(chat.botName).font(.headline).lineLimit(1)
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
        }.pickerStyle(.menu).labelsHidden().accessibilityLabel("对话工具").fixedSize().disabled(
          chat.busy)
        Spacer()
        if let url = chat.desktopURL {
          Button("在 Codex 打开") {
            if NSWorkspace.shared.open(url) { chat.stop() } else { model.notify("无法打开 Codex 桌面端") }
          }.disabled(chat.busy)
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
        }.menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize().accessibilityLabel("对话选项")
      }.padding(16)
      if renaming {
        HStack(spacing: 8) {
          TextField("输入助手名称（默认 WorkDeck Bot）", text: $nameDraft)
            .textFieldStyle(.roundedBorder)
            .onSubmit { applyRename() }
          Button("保存", action: applyRename).buttonStyle(.borderedProminent)
          Button("取消") { renaming = false }
        }.padding(.horizontal, 16).padding(.bottom, 10)
      }
      Divider()
      ScrollViewReader { proxy in
        GeometryReader { viewport in
          ScrollView {
            LazyVStack(alignment: .leading, spacing: 14) {
              if chat.lines.isEmpty {
                Text(chat.provider.emptyHint).foregroundStyle(.secondary)
              }
              ForEach(chat.lines) { line in
                ChatEntry(line: line, botName: chat.botName)
              }
              Color.clear.frame(height: 1).id("bottom")
            }.padding(16).background {
              GeometryReader { content in
                Color.clear.preference(
                  key: TranscriptBottom.self,
                  value: content.frame(in: .named("transcript")).maxY)
              }
            }
          }.coordinateSpace(name: "transcript")
            .onPreferenceChange(TranscriptBottom.self) { bottom in
              let atBottom = bottom <= viewport.size.height + 24
              if followsTail != atBottom { followsTail = atBottom }
            }.onChange(of: chat.lines.count) { _ in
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
                }.buttonStyle(.borderless).help("回到最新消息").accessibilityLabel("回到最新消息").padding(8)
              }
            }
        }
      }
      if let a = chat.approvals.first {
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
        }.padding(12).background(Color(nsColor: .controlBackgroundColor))
      }
      if !chat.error.isEmpty {
        Text(chat.error).foregroundStyle(.red).font(.callout).textSelection(.enabled).padding(
          .horizontal, 14)
      }
      Divider()
      VStack(alignment: .leading, spacing: 8) {
        TextField("给 \(chat.botName) 发消息…", text: $localDraft, axis: .vertical).lineLimit(1...5)
          .textFieldStyle(.roundedBorder).accessibilityLabel("给 \(chat.botName) 发消息")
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
            Button("发送", action: send).buttonStyle(WorkDeckPrimaryButtonStyle())
              .disabled(localDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
              .help("发送消息给 \(chat.botName)")
          }
        }
      }.padding(12)
    }.task { await chat.restore() }
      .onAppear {
        if !chat.draft.isEmpty { localDraft = chat.draft }
      }
      .onChange(of: chat.draft) { next in
        if !chat.busy && !next.isEmpty && next != localDraft { localDraft = next }
      }
      .onReceive(
        NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)
      ) { _ in
        Task { await chat.restore() }
      }
  }
  @ViewBuilder private func permissionChoices(_ a: ChatApproval) -> some View {
    ForEach(a.choices) { choice in Button(choice.title) { chat.choose(a, option: choice.id) } }
    Button("取消请求") { chat.choose(a, option: nil) }
  }
  private func applyRename() {
    chat.saveBotName(nameDraft)
    renaming = false
  }
  private func send() {
    let trimmed = localDraft.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty, !chat.busy else { return }
    chat.draft = trimmed
    localDraft = ""
    Task { await chat.send() }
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
  private var symbol: String? {
    switch line.kind {
    case .summary: return "sparkles"
    case .command: return "terminal"
    case .tool: return "wrench"
    case .files: return "doc.on.doc"
    case .plan: return "checklist"
    case .user, .answer: return nil
    }
  }
  private var label: String {
    if line.kind == .answer { return botName }
    if line.kind == .summary && line.text.isEmpty { return "思考" }
    return line.kind.rawValue
  }
  var body: some View {
    VStack(alignment: .leading, spacing: 4) {
      HStack(spacing: 5) {
        if let symbol { Image(systemName: symbol) }
        Text(label)
        if !line.state.isEmpty { Text(line.state).fontWeight(.regular) }
      }.font(.caption.weight(.semibold)).foregroundStyle(.secondary)
      if !line.text.isEmpty {
        Text(line.text).font(line.kind == .command ? .callout.monospaced() : .body)
          .lineLimit(line.kind == .command && !expanded ? 3 : nil)
          .textSelection(.enabled).frame(maxWidth: .infinity, alignment: .leading)
      }
      if !line.detail.isEmpty {
        WorkDeckDisclosure(title: "输出", isExpanded: $expanded) {
          Text(line.detail).font(.caption.monospaced()).textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
      } else if line.kind == .command && line.text.count > 120 {
        Button(expanded ? "收起命令" : "展开命令") { expanded.toggle() }.buttonStyle(.link)
      }
    }
    .padding(line.user ? 9 : 0)
    .background(
      line.user ? Color.accentColor.opacity(0.07) : Color.clear,
      in: RoundedRectangle(cornerRadius: 8))
  }
}
