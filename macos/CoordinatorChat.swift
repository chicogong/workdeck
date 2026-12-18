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
struct ChatChoice: Identifiable { let id, title, kind: String }
struct ChatApproval: Identifiable {
  let rpcID: Any
  let id: String
  let title, detail: String
  let permissions: RPCObject?
  var choices: [ChatChoice] = []
}

@MainActor final class CoordinatorChat: ObservableObject {
  let directory: URL
  private let catalogRoot: URL
  private let project: URL
  @Published var draft = ""
  @Published private(set) var lines: [ChatLine] = []
  @Published private(set) var approvals: [ChatApproval] = []
  @Published private(set) var busy = false
  @Published private(set) var status = ""
  @Published private(set) var error = ""
  @Published private(set) var turnID: String?
  static let defaultBotName = "WorkDeck Bot"
  @Published private(set) var botName: String = defaultBotName
  @Published private(set) var availableProviders: [ChatProvider] = ChatProvider.allCases
  @Published private(set) var provider: ChatProvider = .codex
  private var providerDrafts: [ChatProvider: String] = [:]
  private var codex: CodexSession?
  private var acp: ACPSession?
  private var connection: AgentConnection?
  @Published private var threadID: String?
  var desktopURL: URL? {
    guard !provider.isACP else { return nil }
    return threadID.flatMap { URL(string: "codex://threads/" + $0) }
  }
  private var lockFD: Int32 = -1
  private var marker: URL { directory.appendingPathComponent(provider.markerFile) }
  init(directory: URL, root: URL) {
    self.directory = directory.resolvingSymlinksInPath().standardizedFileURL
    let root = root.resolvingSymlinksInPath().standardizedFileURL
    catalogRoot = root
    project =
      self.directory.path == root.appendingPathComponent(".workdeck").path ? root : self.directory
    let loaded = ChatProviderRegistry.load()
    availableProviders = loaded
    let preference = self.directory.appendingPathComponent("coordinator-provider")
    if let name = try? Self.readMarker(preference),
      let saved = ChatProviderRegistry.resolve(name, from: loaded)
    {
      provider = saved
    }
    let nameFile = self.directory.appendingPathComponent("coordinator-name")
    if let custom = try? Self.readMarker(nameFile), !custom.isEmpty {
      botName = String(custom.prefix(40))
    }
  }

  func saveBotName(_ raw: String) {
    let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    let next = trimmed.isEmpty ? Self.defaultBotName : String(trimmed.prefix(40))
    botName = next
    let nameFile = directory.appendingPathComponent("coordinator-name")
    try? Data((next + "\n").utf8).write(to: nameFile, options: .atomic)
  }

  func selectProvider(_ next: ChatProvider) async {
    guard next != provider, !busy else { return }
    do {
      try lockWorkspace()
      try Data(next.rawValue.utf8).write(
        to: directory.appendingPathComponent("coordinator-provider"), options: .atomic)
      providerDrafts[provider] = draft
      stop()
      provider = next
      draft = providerDrafts[next] ?? ""
      lines = []
      error = ""
      await restore()
    } catch {
      if connection == nil { resetConnection() }
      self.error = error.localizedDescription
    }
  }

  private static func readMarker(_ marker: URL) throws -> String? {
    let fd = open(marker.path, O_RDONLY | O_NOFOLLOW | O_NONBLOCK)
    if fd < 0 && errno == ENOENT { return nil }
    guard fd >= 0 else { throw ChatFailure("无法读取当前工作区的对话编号。") }
    let file = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
    var info = stat()
    guard fstat(fd, &info) == 0, info.st_mode & S_IFMT == S_IFREG, info.st_size <= 256,
      let data = try file.read(upToCount: 257),
      let id = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines)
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

  private var instructions: String {
    let cli = Bundle.main.url(forAuxiliaryExecutable: "workdeck-cli")?.path ?? "workdeck"
    return
      "你是 WorkDeck 的主 Agent（当前名称：\(botName)），负责把用户的口语化想法梳理为结构化任务、管理优先级、派工协调和验收汇总。使用 CLI \(cli.debugDescription)，传入 --dir \(directory.path.debugDescription) 和 --catalog-root \(catalogRoot.path.debugDescription)。通过 skills.show --title workspace-coordinator 读取首次建库与任务协议。首次建库使用 init，要求扫描或刷新时用 catalog.scan，再用 catalog 核对结果。通过 brief 和 show 读取任务。只按用户授权开放或修改任务。"
  }

  private func connect() async throws -> AgentConnection {
    if let connection, threadID != nil { return connection }
    try lockWorkspace()
    let c = AgentConnection(provider)
    connection = c
    c.onClose = { [weak self, weak c] reason in
      guard let self, self.connection === c else { return }
      self.resetConnection()
      self.error = reason
    }
    do {
      let saved = try Self.readMarker(marker)
      try c.start(
        in: provider == .codex ? directory : project,
        environmentOverrides: [
          "WORKDECK_HOME": directory.path, "WORKDECK_CATALOG": catalogRoot.path,
        ])
      lines = []
      let id: String
      if provider.isACP {
        let session = ACPSession(connection: c, chat: self)
        acp = session
        id = try await session.open(in: project, saved: saved)
      } else {
        let session = CodexSession(connection: c, chat: self)
        codex = session
        id = try await session.open(in: project, saved: saved, instructions: instructions)
      }
      guard connection === c else { throw ChatFailure("会话已关闭。") }
      if saved == nil { try Data((id + "\n").utf8).write(to: marker, options: .atomic) }
      threadID = id
      return c
    } catch {
      if connection === c { stop() }
      throw error
    }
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
    status = "正在连接 " + provider.rawValue
    do {
      let isNew = connection == nil && !FileManager.default.fileExists(atPath: marker.path)
      let c = try await connect()
      guard let threadID else { throw ChatFailure("会话未连接。") }
      if turnID != nil {
        status = "正在回复"
        return
      }
      status = "正在回复"
      if let session = acp {
        turnID = UUID().uuidString
        draft = ""
        do {
          try await session.prompt(message, context: instructions)
        } catch {
          guard connection === c else { return }
          self.error = error.localizedDescription
          if draft.isEmpty { draft = message }
        }
        guard connection === c else { return }
        finished()
        return
      }
      guard let codex else { throw ChatFailure("Codex 尚未连接。") }
      let turn = try await codex.send(message, id: threadID, nameNewChat: isNew)
      if draft.trimmingCharacters(in: .whitespacesAndNewlines) == message { draft = "" }
      if busy { turnID = turn }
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
      // Each provider keeps its transcript. The next message creates a new session.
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
    guard let threadID, let turnID else { return }
    do {
      status = "正在停止"
      if let session = acp {
        try session.cancel()
        return
      }
      try await codex?.interrupt(threadID, turn: turnID)
    } catch { self.error = error.localizedDescription }
  }
  func update(_ id: String, _ kind: ChatKind, _ edit: (inout ChatLine) -> Void) {
    if let index = lines.lastIndex(where: { $0.id == id }) {
      edit(&lines[index])
    } else {
      var row = ChatLine(id: id, kind: kind, text: "")
      edit(&row)
      lines.append(row)
    }
  }

  func started(_ id: String?) {
    turnID = id
    busy = true
    status = "正在回复"
  }
  func finished(_ failure: String? = nil) {
    if let failure { error = failure }
    busy = false
    status = ""
    turnID = nil
    approvals = []
  }
  func removeApproval(_ id: String) { approvals.removeAll { $0.id == id } }
  func reportError(_ reason: String) { error = reason }

  func addApproval(_ approval: ChatApproval) { approvals.append(approval) }
  func choose(_ approval: ChatApproval, option: String?) {
    guard approvals.contains(where: { $0.id == approval.id }), let session = acp else {
      return
    }
    session.choose(approval, option: option)
    approvals.removeAll { $0.id == approval.id }
  }
  func clearACPApprovals() {
    for a in approvals { acp?.choose(a, option: nil) }
    approvals = []
  }

  func decide(_ approval: ChatApproval, allow: Bool) {
    guard approvals.contains(where: { $0.id == approval.id }), let codex else { return }
    codex.decide(approval, allow: allow)
    approvals.removeAll { $0.id == approval.id }
  }
  private func resetConnection() {
    if lockFD >= 0 {
      Darwin.close(lockFD)
      lockFD = -1
    }
    codex = nil
    acp = nil
    connection = nil
    threadID = nil
    turnID = nil
    busy = false
    status = ""
    approvals = []
  }
  func stop() {
    let c = connection
    resetConnection()
    c?.close()
  }
}
