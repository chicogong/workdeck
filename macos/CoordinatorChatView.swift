import SwiftUI

struct CoordinatorChatView: View {
  @ObservedObject var chat: CoordinatorChat
  let model: WorkspaceModel
  @State private var followsTail = true
  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack {
        Label("主 Agent", systemImage: "bubble.left.and.bubble.right").font(
          .title3.weight(.semibold))
        Spacer()
        Text("Codex").foregroundStyle(.secondary)
        Menu {
          Button("新对话") { Task { await chat.newChat() } }.disabled(chat.busy)
          Button("添加执行者…") { model.panel("registeragent") }
          Menu("在其他宿主打开") {
            ForEach(["codex", "claude", "chatgpt", "gemini"], id: \.self) { host in
              Button(host == "chatgpt" ? "ChatGPT" : host.capitalized) { external(host) }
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
        }.menuStyle(.borderlessButton).fixedSize().accessibilityLabel("对话选项")
      }.padding(16)
      Divider()
      ScrollViewReader { proxy in
        ScrollView {
          LazyVStack(alignment: .leading, spacing: 14) {
            if chat.lines.isEmpty {
              Text("和主 Agent 整理想法、安排任务或检查交付。对话由本机 Codex 保存。").foregroundStyle(.secondary)
            }
            ForEach(chat.lines) { line in
              VStack(alignment: .leading, spacing: 4) {
                Text(line.user ? "你" : "主 Agent").font(.caption.weight(.semibold)).foregroundStyle(
                  .secondary)
                Text(line.text).textSelection(.enabled).frame(
                  maxWidth: .infinity, alignment: .leading)
              }
            }
            Color.clear.frame(height: 1).id("bottom").onAppear { followsTail = true }.onDisappear {
              followsTail = false
            }
          }.padding(16)
        }.onChange(of: chat.lines.count) { _ in
          if followsTail || chat.lines.last?.user == true {
            proxy.scrollTo("bottom", anchor: .bottom)
          }
        }
        .onChange(of: chat.lines.last?.text.utf8.count) { _ in
          if followsTail { proxy.scrollTo("bottom", anchor: .bottom) }
        }
      }
      if let a = chat.approvals.first {
        VStack(alignment: .leading, spacing: 6) {
          Text(a.title).font(.headline)
          ScrollView {
            Text(a.detail).font(.callout.monospaced()).textSelection(.enabled).frame(
              maxWidth: .infinity, alignment: .leading)
          }.frame(maxHeight: 120)
          HStack {
            Button(a.permissions == nil ? "允许一次" : "允许本轮") { chat.decide(a, allow: true) }
            Button("拒绝") { chat.decide(a, allow: false) }
          }
        }.padding(12).background(Color(nsColor: .controlBackgroundColor))
      }
      if !chat.error.isEmpty {
        Text(chat.error).foregroundStyle(.red).font(.callout).textSelection(.enabled).padding(
          .horizontal, 14)
      }
      Divider()
      VStack(alignment: .leading, spacing: 8) {
        TextField("给主 Agent 发消息…", text: $chat.draft, axis: .vertical).lineLimit(1...5)
          .textFieldStyle(.roundedBorder).accessibilityLabel("给主 Agent 发消息")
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
            Button("发送", action: send).buttonStyle(.borderedProminent)
              .disabled(chat.draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
          }
        }
      }.padding(12)
    }.task { await chat.restore() }
  }
  private func send() { Task { await chat.send() } }
  private func external(_ host: String) {
    Task {
      do {
        let result = try await model.api.get(
          [String: Bool].self, "agent.open",
          ["actor": "coordinator", "state": host, "note": chat.draft])
        model.notify(result["copied"] == true ? "已复制上下文，请在对话中粘贴" : "已打开对话")
      } catch { model.notify(error.localizedDescription) }
    }
  }
}
