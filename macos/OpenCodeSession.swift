import ACPModel
import Foundation

/// Maps any ACP v1 agent session onto the same timeline as Codex. The agent owns history.
@MainActor final class ACPSession {
  private let rpc: AgentConnection
  private let providerName: String
  private weak var chat: CoordinatorChat?
  private var session: SessionId?
  private var prompting = false
  private var cancelling = false
  private var turnToken = UUID()
  private var planID = UUID().uuidString
  private var lastChunk: (kind: ChatKind, id: String)?
  private var embeddedContext = false
  private let contextURI = "workdeck://workspace/coordinator"

  init(connection: AgentConnection, chat: CoordinatorChat) {
    rpc = connection
    providerName = connection.provider.rawValue
    self.chat = chat
    connection.onEvent = { [weak self] in self?.event($0) }
  }

  private func object<T: Encodable>(_ value: T) throws -> RPCObject {
    guard
      let obj = try JSONSerialization.jsonObject(with: JSONEncoder().encode(value)) as? RPCObject
    else { throw ChatFailure("无效的 ACP 消息。") }
    return obj
  }

  private func decode<T: Decodable>(_ type: T.Type, _ value: RPCObject) throws -> T {
    try JSONDecoder().decode(type, from: JSONSerialization.data(withJSONObject: value))
  }

  func open(in cwd: URL, saved: String?) async throws -> String {
    let hello = InitializeRequest(
      protocolVersion: 1,
      clientCapabilities: ClientCapabilities(
        fs: FileSystemCapabilities(readTextFile: false, writeTextFile: false), terminal: false),
      clientInfo: ClientInfo(name: "workdeck", title: "WorkDeck"))
    let reply = try await rpc.request("initialize", object(hello))
    let info = try decode(InitializeResponse.self, reply)
    guard info.protocolVersion == 1 else { throw ChatFailure("\(providerName) 未协商到 ACP v1。") }
    embeddedContext = info.agentCapabilities.promptCapabilities?.embeddedContext == true
    if let saved {
      guard info.agentCapabilities.loadSession == true else {
        throw ChatFailure("当前 \(providerName) 无法恢复会话。")
      }
      try await verifyWorkspace(saved, cwd)
      session = SessionId(saved)
      _ = try await rpc.request(
        "session/load", object(LoadSessionRequest(sessionId: SessionId(saved), cwd: cwd.path)))
      lastChunk = nil
      return saved
    }
    let response = try await rpc.request("session/new", object(NewSessionRequest(cwd: cwd.path)))
    let id = try decode(NewSessionResponse.self, response).sessionId.value
    guard !id.isEmpty, id.utf8.count <= 255,
      !id.contains(where: { $0.isWhitespace || $0.isNewline })
    else { throw ChatFailure("\(providerName) 会话编号无效。") }
    session = SessionId(id)
    return id
  }

  private func verifyWorkspace(_ id: String, _ cwd: URL) async throws {
    var cursor: String?
    var seen = Set<String>()
    repeat {
      let page = try await rpc.request(
        "session/list", object(ListSessionsRequest(cwd: cwd.path, cursor: cursor)))
      let sessions = try decode(ListSessionsResponse.self, page)
      if sessions.sessions.contains(where: {
        $0.sessionId.value == id
          && URL(fileURLWithPath: $0.cwd).resolvingSymlinksInPath().standardizedFileURL.path
            == cwd.path
      }) {
        return
      }
      cursor = sessions.nextCursor
    } while cursor.map { seen.insert($0).inserted } == true
    throw ChatFailure("在此工作区找不到保存的 \(providerName) 会话，可从对话选项新建。")
  }

  func prompt(_ message: String, context: String) async throws {
    guard let session else { throw ChatFailure("\(providerName) 尚未连接。") }
    turnToken = UUID()
    planID = UUID().uuidString
    prompting = true
    cancelling = false
    lastChunk = nil
    defer {
      chat?.clearACPApprovals()
      prompting = false
      lastChunk = nil
    }
    var blocks = [ContentBlock.text(TextContent(text: message))]
    if embeddedContext {
      blocks.append(
        .resource(
          ResourceContent(
            resource: .text(
              EmbeddedTextResourceContents(
                text: context, uri: contextURI, mimeType: "text/plain")))))
    } else {
      blocks.append(.text(TextContent(text: "[WorkDeck 协调上下文]\n" + context)))
    }
    chunk(.user, message, messageID: nil)
    lastChunk = nil
    let request = SessionPromptRequest(sessionId: session, prompt: blocks)
    let result = try await rpc.request("session/prompt", object(request), timeout: nil)
    let response = try decode(SessionPromptResponse.self, result)
    switch response.stopReason {
    case .endTurn, .cancelled: break
    case .refusal: throw ChatFailure("\(providerName) 拒绝了本轮请求。")
    case .maxTokens, .maxTurnRequests: throw ChatFailure("本轮达到 \(providerName) 的限制，可以继续提问。")
    }
  }

  func cancel() throws {
    guard let session, prompting, !cancelling else { return }
    cancelling = true
    chat?.clearACPApprovals()
    try rpc.notify("session/cancel", ["sessionId": session.value])
    let token = turnToken
    Task { [weak self] in
      try? await Task.sleep(nanoseconds: 8_000_000_000)
      guard let self, self.prompting, self.turnToken == token else { return }
      self.rpc.close("\(self.providerName) 未响应停止请求，已断开连接。可重新打开会话。")
    }
  }

  func choose(_ approval: ChatApproval, option: String?) {
    let selected = option.flatMap { id in
      approval.choices.contains(where: { $0.id == id }) ? id : nil
    }
    let outcome =
      selected.map { PermissionOutcome(optionId: $0) } ?? PermissionOutcome(cancelled: true)
    permissionReply(approval.rpcID, outcome)
  }

  private func permissionReply(_ id: Any, _ outcome: PermissionOutcome) {
    if let result = try? object(RequestPermissionResponse(outcome: outcome)) {
      rpc.reply(id, result: result)
    }
  }

  private func event(_ msg: RPCObject) {
    guard let method = msg["method"] as? String, let params = msg["params"] as? RPCObject else {
      return
    }
    if let id = msg["id"] {
      guard method == "session/request_permission" else {
        rpc.unsupported(id)
        return
      }
      guard prompting, !cancelling,
        let request = try? decode(RequestPermissionRequest.self, params),
        request.sessionId == session, !request.options.isEmpty
      else {
        permissionReply(id, PermissionOutcome(cancelled: true))
        return
      }
      let tool = request.toolCall
      var detail =
        tool.content.compactMap(\.displayText) + (tool.locations ?? []).compactMap(\.path)
      if let raw = (params["toolCall"] as? RPCObject)?["rawInput"],
        JSONSerialization.isValidJSONObject(raw),
        let data = try? JSONSerialization.data(
          withJSONObject: raw, options: [.sortedKeys, .prettyPrinted])
      {
        detail.append(String(decoding: data, as: UTF8.self))
      }
      chat?.addApproval(
        ChatApproval(
          rpcID: id, id: UUID().uuidString, title: tool.title ?? "\(providerName) 请求权限",
          detail: detail.joined(separator: "\n"), permissions: nil,
          choices: request.options.map {
            ChatChoice(id: $0.optionId, title: $0.name, kind: $0.kind)
          }))
      return
    }
    guard method == "session/update",
      let notification = try? decode(SessionUpdateNotification.self, params),
      notification.sessionId == session
    else { return }
    let messageID = (params["update"] as? RPCObject)?["messageId"] as? String
    switch notification.update {
    case .userMessageChunk(.text(let t)):
      if !prompting && !t.text.hasPrefix("[WorkDeck 协调上下文]\n") {
        if lastChunk?.kind != .user { planID = UUID().uuidString }
        chunk(.user, t.text, messageID: messageID)
      }
    case .agentMessageChunk(.text(let t)): chunk(.answer, t.text, messageID: messageID)
    case .agentThoughtChunk:
      // ACP has no guarantee that this block contains a user-facing summary.
      if lastChunk?.kind != .summary { chunk(.summary, "", messageID: messageID) }
    case .toolCall(let tool):
      showTool(tool.toolCallId, tool.title, tool.kind, tool.status, tool.content)
    case .toolCallUpdate(let tool):
      showTool(tool.toolCallId, tool.title, tool.kind, tool.status, tool.content)
    case .plan(let plan):
      lastChunk = nil
      chat?.update(planID, .plan) {
        $0.text = plan.entries.map { "• " + $0.content }.joined(separator: "\n")
      }
    default: break
    }
  }

  private func chunk(_ kind: ChatKind, _ text: String, messageID: String?) {
    let id =
      messageID.map { "acp-\(kind)-" + $0 } ?? (lastChunk?.kind == kind ? lastChunk?.id : nil)
      ?? UUID().uuidString
    lastChunk = (kind, id)
    chat?.update(id, kind) { $0.text += text }
  }

  private func showTool(
    _ id: String, _ title: String?, _ kind: ToolKind?, _ status: ToolStatus?,
    _ output: [ToolCallContent]?
  ) {
    lastChunk = nil
    let role: ChatKind
    switch kind {
    case .execute: role = .command
    case .edit, .delete, .move: role = .files
    default: role = .tool
    }
    chat?.update("acp-tool-" + id, role) {
      if let title { $0.text = title }
      if let output {
        $0.detail = String(output.compactMap(\.displayText).joined(separator: "\n").suffix(8192))
      }
      if let status {
        switch status {
        case .pending: $0.state = "待执行"
        case .inProgress: $0.state = "进行中"
        case .completed: $0.state = "已结束"
        case .failed: $0.state = "未完成"
        }
      }
    }
  }
}
