import Darwin
import Foundation
import SwiftUI

enum ChatKind: String {
  case user = "你"
  case answer = "主 Agent"
  case summary = "思考摘要"
  case plan = "计划"
  case command = "命令"
  case files = "文件变更"
  case tool = "工具"
}
struct ChatLine: Identifiable {
  let id: String
  let kind: ChatKind
  var user: Bool { kind == .user }
  var text: String
  var detail = ""
  var state = ""
}
struct ChatApproval: Identifiable {
  let rpcID: Any
  let id: String
  let title, detail: String
  let permissions: RPCObject?
}

@MainActor final class CoordinatorChat: ObservableObject {
  let directory: URL
  private let catalogRoot: URL
  private let project: URL
  private static let source = "workdeck"
  @Published var draft = ""
  @Published private(set) var lines: [ChatLine] = []
  @Published private(set) var approvals: [ChatApproval] = []
  @Published private(set) var busy = false
  @Published private(set) var status = ""
  @Published private(set) var error = ""
  @Published private(set) var turnID: String?
  private var connection: CodexConnection?
  @Published private var threadID: String?
  var desktopURL: URL? { threadID.flatMap { URL(string: "codex://threads/" + $0) } }
  private var lockFD: Int32 = -1
  private var summaryParts: [String: [Int: String]] = [:]
  private var itemDetails: [String: String] = [:]
  private var marker: URL { directory.appendingPathComponent("coordinator-thread") }
  init(directory: URL, root: URL) {
    self.directory = directory.resolvingSymlinksInPath().standardizedFileURL
    let root = root.resolvingSymlinksInPath().standardizedFileURL
    catalogRoot = root
    project =
      self.directory.path == root.appendingPathComponent(".workdeck").path ? root : self.directory
  }

  private func savedThread() throws -> String? {
    let fd = open(marker.path, O_RDONLY | O_NOFOLLOW | O_NONBLOCK)
    if fd < 0 && errno == ENOENT { return nil }
    guard fd >= 0 else { throw ChatFailure("无法读取当前工作区的对话编号。") }
    let file = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
    var info = stat()
    guard fstat(fd, &info) == 0, info.st_mode & S_IFMT == S_IFREG, info.st_size <= 100,
      let data = try file.read(upToCount: 101),
      let id = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines),
      UUID(uuidString: id) != nil
    else { throw ChatFailure("保存的对话编号无效，可开始新对话。") }
    return id
  }

  private func lockWorkspace() throws {
    if lockFD >= 0 { return }
    let fd = open(
      directory.appendingPathComponent(".coordinator-chat.lock").path,
      O_RDWR | O_CREAT | O_NOFOLLOW | O_CLOEXEC, 0o600)
    guard fd >= 0 else { throw ChatFailure("无法打开工作区会话锁。") }
    guard flock(fd, LOCK_EX | LOCK_NB) == 0 else {
      Darwin.close(fd)
      throw ChatFailure("另一个工作台正在使用这个工作区的主 Agent 对话。")
    }
    lockFD = fd
  }

  private func connect() async throws -> CodexConnection {
    if let connection, threadID != nil { return connection }
    try lockWorkspace()
    let c = CodexConnection()
    connection = c
    c.onEvent = { [weak self] msg in self?.event(msg) }
    c.onClose = { [weak self, weak c] reason in
      guard let self, self.connection === c else { return }
      self.resetConnection()
      self.error = reason
    }
    do {
      let saved = try savedThread()
      try c.start(in: directory)
      _ = try await c.request(
        "initialize",
        [
          "clientInfo": [
            "name": "workdeck", "title": "WorkDeck",
            "version": Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String
              ?? "dev",
          ]
        ])
      try c.notify("initialized")
      let cli = Bundle.main.url(forAuxiliaryExecutable: "workdeck-cli")?.path ?? "workdeck"
      let instructions =
        "你是 WorkDeck 的主 Agent，负责讨论、整理想法和验收。使用 CLI \(cli.debugDescription)，传入 --dir \(directory.path.debugDescription) 和 --catalog-root \(catalogRoot.path.debugDescription)。通过 skills.show --title workspace-coordinator 读取首次建库与任务协议。首次建库使用 init，要求扫描或刷新时用 catalog.scan，再用 catalog 核对结果。通过 brief 和 show 读取任务。只按用户授权开放或修改任务。"
      var cwd = project
      if let saved {
        // New chats use the project root. Old chats keep their recorded data directory.
        let metadata = try await c.request(
          "thread/read", ["threadId": saved, "includeTurns": false])
        cwd = try workspaceDirectory(metadata)
      }
      var params: RPCObject = [
        "cwd": cwd.path, "sandbox": "read-only", "approvalPolicy": "on-request",
        "approvalsReviewer": "user", "developerInstructions": instructions,
      ]
      if let saved { params["threadId"] = saved } else { params["threadSource"] = Self.source }
      let result = try await c.request(saved == nil ? "thread/start" : "thread/resume", params)
      guard try workspaceDirectory(result).path == cwd.path else {
        throw ChatFailure("Codex 返回了其他工作目录。")
      }
      guard (result["sandbox"] as? RPCObject)?["type"] as? String == "readOnly",
        result["approvalsReviewer"] as? String == "user"
      else { throw ChatFailure("当前 Codex 配置无法提供只读沙箱及手动审批，请检查 CLI 配置。") }
      guard let thread = result["thread"] as? RPCObject, let id = thread["id"] as? String,
        UUID(uuidString: id) != nil
      else { throw ChatFailure("Codex 没有返回有效会话编号。") }
      if let saved, saved != id { throw ChatFailure("Codex 返回了其他会话。") }
      if saved == nil { try Data((id + "\n").utf8).write(to: marker, options: .atomic) }
      threadID = id
      lines = []
      for turn in thread["turns"] as? [RPCObject] ?? [] {
        for item in turn["items"] as? [RPCObject] ?? [] { receiveItem(item) }
        if turn["status"] as? String == "inProgress" { turnID = turn["id"] as? String }
      }
      if saved != nil, (thread["name"] as? String ?? "").isEmpty,
        let first = lines.first(where: { $0.user })
      {
        nameChat(c, id: id, message: first.text)
      }
      return c
    } catch {
      if connection === c { stop() }
      throw error
    }
  }

  private func workspaceDirectory(_ response: RPCObject) throws -> URL {
    if let thread = response["thread"] as? RPCObject, let cwd = thread["cwd"] as? String {
      let path = URL(fileURLWithPath: cwd).resolvingSymlinksInPath().standardizedFileURL.path
      if path == directory.path { return directory }
      if path == project.path, thread["threadSource"] as? String == Self.source { return project }
    }
    throw ChatFailure("此会话属于其他工作区。可在当前工作区开始新对话。")
  }

  func restore() async {
    guard !busy, connection == nil, FileManager.default.fileExists(atPath: marker.path) else {
      return
    }
    busy = true
    status = "正在恢复对话"
    error = ""
    do { _ = try await connect() } catch { self.error = error.localizedDescription }
    busy = turnID != nil
    status = busy ? "正在回复" : ""
  }
  func send() async {
    let message = draft.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !busy, !message.isEmpty else { return }
    busy = true
    error = ""
    status = "正在连接 Codex"
    do {
      let isNew = connection == nil && !FileManager.default.fileExists(atPath: marker.path)
      let c = try await connect()
      guard let threadID else { throw ChatFailure("会话未连接。") }
      if turnID != nil {
        status = "正在回复"
        return
      }
      status = "正在回复"
      let result = try await c.request(
        "turn/start",
        ["threadId": threadID, "summary": "auto", "input": [["type": "text", "text": message]]])
      if draft.trimmingCharacters(in: .whitespacesAndNewlines) == message { draft = "" }
      if busy, let turn = result["turn"] as? RPCObject { turnID = turn["id"] as? String }
      if isNew { nameChat(c, id: threadID, message: message) }
    } catch {
      busy = false
      status = ""
      self.error = error.localizedDescription
    }
  }
  func newChat() async {
    guard !busy else { return }
    do {
      try lockWorkspace()
      // A blank chat has no provider thread until the first message. Codex
      // retains the previous transcript; only this workspace's pointer changes.
      if unlink(marker.path) != 0 && errno != ENOENT { throw ChatFailure("无法更换工作区对话。") }
      stop()
      lines = []
      error = ""
    } catch {
      if connection == nil { resetConnection() }
      self.error = error.localizedDescription
    }
  }
  func interrupt() async {
    guard let c = connection, let threadID, let turnID else { return }
    do {
      status = "正在停止"
      _ = try await c.request("turn/interrupt", ["threadId": threadID, "turnId": turnID])
    } catch { self.error = error.localizedDescription }
  }
  private func nameChat(_ c: CodexConnection, id: String, message: String) {
    guard let first = message.split(whereSeparator: { $0.isNewline }).first else { return }
    Task {
      _ = try? await c.request(
        "thread/name/set", ["threadId": id, "name": "WorkDeck · " + String(first.prefix(48))])
    }
  }

  private func update(_ id: String, _ kind: ChatKind, _ edit: (inout ChatLine) -> Void) {
    if let index = lines.lastIndex(where: { $0.id == id }) {
      edit(&lines[index])
    } else {
      var row = ChatLine(id: id, kind: kind, text: "")
      edit(&row)
      lines.append(row)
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
      update(id, .user) { $0.text = text }
    case "agentMessage", "plan":
      let kind: ChatKind = item["type"] as? String == "plan" ? .plan : .answer
      if let text = item["text"] as? String, !text.isEmpty { update(id, kind) { $0.text = text } }
    case "reasoning":
      let text = (item["summary"] as? [String] ?? []).joined(separator: "\n\n")
      update(id, .summary) { line in
        if !text.isEmpty { line.text = text }
        line.state = state
      }
      if completed { summaryParts.removeValue(forKey: id) }
    case "commandExecution":
      let command = item["command"] as? String ?? ""
      itemDetails[id] = command
      update(id, .command) { line in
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
      update(id, .files) {
        $0.text = changes.compactMap { $0["path"] as? String }.joined(separator: "\n")
        $0.state = state
      }
    case "mcpToolCall", "dynamicToolCall", "webSearch":
      update(id, .tool) {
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
        let turn = p["turnId"] as? String, turn == turnID
      else {
        connection?.unsupported(id)
        return
      }
      let item = p["itemId"] as? String ?? ""
      let title: String
      switch method {
      case "item/commandExecution/requestApproval": title = "允许执行命令？"
      case "item/fileChange/requestApproval": title = "允许修改文件？"
      case "item/permissions/requestApproval": title = "允许本轮访问？"
      default:
        connection?.unsupported(id)
        return
      }
      let perms = p["permissions"] as? RPCObject
      if method == "item/permissions/requestApproval" && perms == nil {
        connection?.reply(id, result: ["permissions": [:], "scope": "turn"])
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
      approvals.append(
        ChatApproval(
          rpcID: id, id: String(describing: id), title: title,
          detail: details.joined(separator: "\n"), permissions: perms))
      return
    }
    guard let threadID, p["threadId"] as? String == threadID else { return }
    if method == "turn/started", let turn = p["turn"] as? RPCObject {
      turnID = turn["id"] as? String
      busy = true
      status = "正在回复"
      return
    }
    if method == "serverRequest/resolved", let id = p["requestId"] {
      approvals.removeAll { $0.id == String(describing: id) }
      return
    }
    if method == "turn/completed", let turn = p["turn"] as? RPCObject,
      turn["id"] as? String == turnID
    {
      if let failure = turn["error"] as? RPCObject {
        error = failure["message"] as? String ?? "回复失败"
      }
      busy = false
      status = ""
      turnID = nil
      approvals = []
      itemDetails = [:]
      summaryParts = [:]
      return
    }
    guard let active = turnID, p["turnId"] as? String == active else { return }
    switch method {
    case "item/started", "item/completed":
      if let item = p["item"] as? RPCObject {
        receiveItem(item, completed: method == "item/completed")
      }
    case "item/agentMessage/delta", "item/plan/delta":
      if let id = p["itemId"] as? String, let text = p["delta"] as? String {
        update(id, method == "item/plan/delta" ? .plan : .answer) { $0.text += text }
      }
    case "item/reasoning/summaryTextDelta":
      if let id = p["itemId"] as? String, let index = p["summaryIndex"] as? Int,
        let delta = p["delta"] as? String
      {
        summaryParts[id, default: [:]][index, default: ""] += delta
        let parts = summaryParts[id] ?? [:]
        update(id, .summary) {
          $0.text = parts.sorted { $0.key < $1.key }.map(\.value).joined(separator: "\n\n")
          $0.state = "进行中"
        }
      }
    case "item/commandExecution/outputDelta":
      if let id = p["itemId"] as? String, let delta = p["delta"] as? String {
        update(id, .command) { $0.detail = String(($0.detail + delta).suffix(8192)) }
      }
    case "error":
      if p["willRetry"] as? Bool != true {
        error = (p["error"] as? RPCObject)?["message"] as? String ?? "Codex 返回错误"
      }
    default: break
    }
  }
  func decide(_ approval: ChatApproval, allow: Bool) {
    guard approvals.contains(where: { $0.id == approval.id }), let c = connection else { return }
    if let profile = approval.permissions {
      c.reply(approval.rpcID, result: ["permissions": allow ? profile : [:], "scope": "turn"])
    } else {
      c.reply(approval.rpcID, result: ["decision": allow ? "accept" : "decline"])
    }
    approvals.removeAll { $0.id == approval.id }
  }
  private func resetConnection() {
    if lockFD >= 0 {
      Darwin.close(lockFD)
      lockFD = -1
    }
    connection = nil
    threadID = nil
    turnID = nil
    busy = false
    status = ""
    approvals = []
    itemDetails = [:]
    summaryParts = [:]
  }
  func stop() {
    let c = connection
    resetConnection()
    c?.close()
  }
}
