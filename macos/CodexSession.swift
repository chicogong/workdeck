import Foundation

@MainActor final class CodexSession {
  private let rpc: AgentConnection
  private weak var chat: CoordinatorChat?
  private let directory: URL
  private static let source = "workdeck"
  private var threadID: String?
  private var summaryParts: [String: [Int: String]] = [:]
  private var itemDetails: [String: String] = [:]

  init(connection: AgentConnection, chat: CoordinatorChat) {
    rpc = connection
    self.chat = chat
    directory = chat.directory
    rpc.onEvent = { [weak self] in self?.event($0) }
  }

  func open(in project: URL, saved: String?, instructions: String) async throws -> String {
    if let saved, UUID(uuidString: saved) == nil { throw ChatFailure("保存的 Codex 对话编号无效。") }
    _ = try await rpc.request(
      "initialize",
      [
        "clientInfo": [
          "name": "workdeck", "title": "WorkDeck",
          "version": Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String
            ?? "dev",
        ]
      ])
    try rpc.notify("initialized")
    var cwd = project
    if let saved {
      // New chats use the project root. Old chats keep their recorded data directory.
      let metadata = try await rpc.request(
        "thread/read", ["threadId": saved, "includeTurns": false])
      cwd = try workspaceDirectory(metadata, project: project)
    }
    var params: RPCObject = [
      "cwd": cwd.path, "sandbox": "read-only", "approvalPolicy": "on-request",
      "approvalsReviewer": "user", "developerInstructions": instructions,
    ]
    if let saved { params["threadId"] = saved } else { params["threadSource"] = Self.source }
    let result = try await rpc.request(saved == nil ? "thread/start" : "thread/resume", params)
    guard try workspaceDirectory(result, project: project).path == cwd.path else {
      throw ChatFailure("Codex 返回了其他工作目录。")
    }
    guard (result["sandbox"] as? RPCObject)?["type"] as? String == "readOnly",
      result["approvalsReviewer"] as? String == "user"
    else { throw ChatFailure("当前 Codex 配置无法提供只读沙箱及手动审批，请检查 CLI 配置。") }
    guard let thread = result["thread"] as? RPCObject, let id = thread["id"] as? String,
      UUID(uuidString: id) != nil
    else { throw ChatFailure("Codex 没有返回有效会话编号。") }
    if let saved, saved != id { throw ChatFailure("Codex 返回了其他会话。") }
    threadID = id

    for turn in thread["turns"] as? [RPCObject] ?? [] {
      for item in turn["items"] as? [RPCObject] ?? [] { receiveItem(item) }
      if turn["status"] as? String == "inProgress" { chat?.started(turn["id"] as? String) }
    }
    if saved != nil, (thread["name"] as? String ?? "").isEmpty,
      let first = chat?.lines.first(where: { $0.user })
    {
      nameChat(id: id, message: first.text)
    }
    return id
  }

  private func workspaceDirectory(_ response: RPCObject, project: URL) throws -> URL {
    if let thread = response["thread"] as? RPCObject, let cwd = thread["cwd"] as? String {
      let path = URL(fileURLWithPath: cwd).resolvingSymlinksInPath().standardizedFileURL.path
      if path == directory.path { return directory }
      if path == project.path, thread["threadSource"] as? String == Self.source { return project }
    }
    throw ChatFailure("此会话属于其他工作区。可在当前工作区开始新对话。")
  }

  private func nameChat(id: String, message: String) {
    guard let first = message.split(whereSeparator: { $0.isNewline }).first else { return }
    Task {
      _ = try? await rpc.request(
        "thread/name/set", ["threadId": id, "name": "WorkDeck · " + String(first.prefix(48))])
    }
  }

  private func receiveItem(_ item: RPCObject, completed: Bool = true) {
    guard let id = item["id"] as? String else { return }
    let status = item["status"] as? String
    let state = status == "failed" || status == "declined" ? "未完成" : (completed ? "已结束" : "进行中")
    switch item["type"] as? String {
    case "userMessage":
      let text = (item["content"] as? [RPCObject] ?? []).compactMap { $0["text"] as? String }
        .joined(separator: "\n")
      chat?.update(id, .user) { $0.text = text }
    case "agentMessage", "plan":
      let kind: ChatKind = item["type"] as? String == "plan" ? .plan : .answer
      if let text = item["text"] as? String, !text.isEmpty {
        chat?.update(id, kind) { $0.text = text }
      }
    case "reasoning":
      let text = (item["summary"] as? [String] ?? []).joined(separator: "\n\n")
      chat?.update(id, .summary) { line in
        if !text.isEmpty { line.text = text }
        line.state = state
      }
      if completed { summaryParts.removeValue(forKey: id) }
    case "commandExecution":
      let command = item["command"] as? String ?? ""
      itemDetails[id] = command
      chat?.update(id, .command) { line in
        line.text = command
        if let output = item["aggregatedOutput"] as? String {
          line.detail = String(output.suffix(8192))
        }
        line.state = (item["exitCode"] as? Int).map { "退出码 " + String($0) } ?? state
      }
    case "fileChange":
      let changes = item["changes"] as? [RPCObject] ?? []
      itemDetails[id] = changes.map {
        [$0["path"] as? String, $0["diff"] as? String].compactMap { $0 }.joined(separator: "\n")
      }.joined(separator: "\n")
      chat?.update(id, .files) {
        $0.text = changes.compactMap { $0["path"] as? String }.joined(separator: "\n")
        $0.state = state
      }
    case "mcpToolCall", "dynamicToolCall", "webSearch":
      chat?.update(id, .tool) {
        $0.text = item["tool"] as? String ?? item["query"] as? String ?? "搜索"
        $0.state = state
      }
    default: break
    }
  }
  private func event(_ msg: RPCObject) {
    guard let method = msg["method"] as? String, let p = msg["params"] as? RPCObject else { return }
    if let id = msg["id"] {
      guard threadID != nil, p["threadId"] as? String == threadID,
        let turn = p["turnId"] as? String, turn == chat?.turnID
      else {
        rpc.unsupported(id)
        return
      }
      let item = p["itemId"] as? String ?? ""
      let title: String
      switch method {
      case "item/commandExecution/requestApproval": title = "允许执行命令？"
      case "item/fileChange/requestApproval": title = "允许修改文件？"
      case "item/permissions/requestApproval": title = "允许本轮访问？"
      default:
        rpc.unsupported(id)
        return
      }
      let perms = p["permissions"] as? RPCObject
      if method == "item/permissions/requestApproval" && perms == nil {
        rpc.reply(id, result: ["permissions": [:], "scope": "turn"])
        return
      }
      var details = [
        p["command"] as? String ?? itemDetails[item], p["cwd"] as? String,
        p["grantRoot"] as? String, p["reason"] as? String,
      ].compactMap { $0 }
      for field in ["permissions", "networkApprovalContext", "commandActions"] {
        if let value = p[field], !(value is NSNull), JSONSerialization.isValidJSONObject(value),
          let data = try? JSONSerialization.data(
            withJSONObject: value, options: [.prettyPrinted, .sortedKeys])
        {
          details.append(String(decoding: data, as: UTF8.self))
        }
      }
      chat?.addApproval(
        ChatApproval(
          rpcID: id, id: String(describing: id), title: title,
          detail: details.joined(separator: "\n"), permissions: perms))
      return
    }
    guard let threadID, p["threadId"] as? String == threadID else { return }
    if method == "turn/started", let turn = p["turn"] as? RPCObject {
      chat?.started(turn["id"] as? String)
      return
    }
    if method == "serverRequest/resolved", let id = p["requestId"] {
      chat?.removeApproval(String(describing: id))
      return
    }
    if method == "turn/completed", let turn = p["turn"] as? RPCObject,
      turn["id"] as? String == chat?.turnID
    {
      let failure = turn["error"] as? RPCObject
      chat?.finished(failure.map { $0["message"] as? String ?? "回复失败" })
      itemDetails = [:]
      summaryParts = [:]
      return
    }
    guard let active = chat?.turnID, p["turnId"] as? String == active else { return }
    switch method {
    case "item/started", "item/completed":
      if let item = p["item"] as? RPCObject {
        receiveItem(item, completed: method == "item/completed")
      }
    case "item/agentMessage/delta", "item/plan/delta":
      if let id = p["itemId"] as? String, let text = p["delta"] as? String {
        chat?.update(id, method == "item/plan/delta" ? .plan : .answer) { $0.text += text }
      }
    case "item/reasoning/summaryTextDelta":
      if let id = p["itemId"] as? String, let index = p["summaryIndex"] as? Int,
        let delta = p["delta"] as? String
      {
        summaryParts[id, default: [:]][index, default: ""] += delta
        let parts = summaryParts[id] ?? [:]
        chat?.update(id, .summary) {
          $0.text = parts.sorted { $0.key < $1.key }.map(\.value).joined(separator: "\n\n")
          $0.state = "进行中"
        }
      }
    case "item/commandExecution/outputDelta":
      if let id = p["itemId"] as? String, let delta = p["delta"] as? String {
        chat?.update(id, .command) { $0.detail = String(($0.detail + delta).suffix(8192)) }
      }
    case "error":
      if p["willRetry"] as? Bool != true {
        chat?.reportError((p["error"] as? RPCObject)?["message"] as? String ?? "Codex 返回错误")
      }
    default: break
    }
  }

  func send(_ text: String, id: String, nameNewChat: Bool) async throws -> String? {
    let reply = try await rpc.request(
      "turn/start",
      [
        "threadId": id, "summary": "auto", "input": [["type": "text", "text": text]],
      ])
    if nameNewChat { nameChat(id: id, message: text) }
    return (reply["turn"] as? RPCObject)?["id"] as? String
  }

  func interrupt(_ id: String, turn: String) async throws {
    _ = try await rpc.request("turn/interrupt", ["threadId": id, "turnId": turn])
  }

  func decide(_ approval: ChatApproval, allow: Bool) {
    if let profile = approval.permissions {
      rpc.reply(approval.rpcID, result: ["permissions": allow ? profile : [:], "scope": "turn"])
    } else {
      rpc.reply(approval.rpcID, result: ["decision": allow ? "accept" : "decline"])
    }
  }
}
