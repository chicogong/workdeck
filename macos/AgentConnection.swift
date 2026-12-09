import Darwin
import Foundation

typealias RPCObject = [String: Any]

struct ChatFailure: LocalizedError {
  let errorDescription: String?
  init(_ message: String) { errorDescription = message }
}

enum ChatProvider: String, CaseIterable {
  case codex = "Codex"
  case openCode = "OpenCode"
  case gemini = "Gemini CLI"
  case claude = "Claude Code"
  case codeBuddy = "CodeBuddy"

  var isACP: Bool { self != .codex }
  var executable: String {
    switch self {
    case .codex: return "codex"
    case .openCode: return "opencode"
    case .gemini: return "gemini"
    case .claude: return "claude-code-acp"
    case .codeBuddy: return "codebuddy"
    }
  }
  var arguments: [String] {
    switch self {
    case .codex: return ["app-server", "--listen", "stdio://"]
    case .openCode: return ["acp"]
    case .gemini: return ["--experimental-acp"]
    case .claude: return []
    case .codeBuddy: return ["acp"]
    }
  }
  var markerFile: String {
    switch self {
    case .codex: return "coordinator-thread"
    case .openCode: return "coordinator-opencode-thread"
    case .gemini: return "coordinator-gemini-thread"
    case .claude: return "coordinator-claude-thread"
    case .codeBuddy: return "coordinator-codebuddy-thread"
    }
  }
  var emptyHint: String {
    self == .codex
      ? "发送第一条消息后，即可在 Codex 打开同一对话。"
      : "\(rawValue) 通过通用 ACP 协议连接，使用本机已配置的模型与权限。"
  }
}

/// One stdio process per connected workspace. Only the UI actor
/// mutates request state. A serial pipe reader preserves notification order.
@MainActor final class AgentConnection {
  let provider: ChatProvider
  init(_ provider: ChatProvider) { self.provider = provider }
  private let process = Process()
  private let input = Pipe()
  private let output = Pipe()
  private let writer = DispatchQueue(label: "WorkDeck.Agent.send")
  private var nextID = 0
  private var pending: [Int: CheckedContinuation<RPCObject, Error>] = [:]
  private(set) var closed = false
  var onEvent: ((RPCObject) -> Void)?
  var onClose: ((String) -> Void)?

  func start(in directory: URL, environmentOverrides: [String: String] = [:]) throws {
    var environment = ProcessInfo.processInfo.environment.merging(environmentOverrides) { _, new in
      new
    }
    let paths =
      (environment["PATH"] ?? "").split(separator: ":").map(String.init)
      + [
        "/opt/homebrew/bin", "/usr/local/bin", NSHomeDirectory() + "/.local/bin",
        NSHomeDirectory() + "/.npm-global/bin", "/usr/bin", "/bin",
      ]
    let candidates = paths + (provider == .openCode ? [NSHomeDirectory() + "/.opencode/bin"] : [])
    let absolute = candidates.filter { $0.hasPrefix("/") }
    guard
      let exe = absolute.map({
        URL(fileURLWithPath: $0).appendingPathComponent(provider.executable)
      })
      .first(where: { FileManager.default.isExecutableFile(atPath: $0.path) })
    else {
      throw ChatFailure("找不到 \(provider.rawValue) CLI。请安装 \(provider.executable) 后重试。")
    }
    environment["PATH"] = absolute.joined(separator: ":")
    process.environment = environment
    process.currentDirectoryURL = directory
    process.executableURL = exe
    process.arguments = provider.arguments
    process.standardInput = input
    process.standardOutput = output
    process.standardError = FileHandle.nullDevice
    _ = fcntl(input.fileHandleForWriting.fileDescriptor, F_SETNOSIGPIPE, 1)
    try process.run()
    let name = provider.rawValue
    let stream = output.fileHandleForReading
    DispatchQueue.global(qos: .userInitiated).async { [weak self] in
      var buffer = Data()
      while true {
        let chunk = stream.availableData
        if chunk.isEmpty { break }
        buffer.append(chunk)
        while let newline = buffer.firstIndex(of: 10) {
          let line = Data(buffer[..<newline])
          buffer.removeSubrange(...newline)
          guard !line.isEmpty else { continue }
          DispatchQueue.main.async { [weak self] in self?.receive(line) }
        }
        if buffer.count > 16 * 1024 * 1024 { break }
      }
      DispatchQueue.main.async { [weak self] in self?.close("\(name) 连接已断开，可重试并恢复对话。") }
    }
  }

  private func write(_ value: RPCObject) throws {
    guard !closed else { throw ChatFailure("会话连接已关闭。") }
    var envelope = value
    if provider.isACP { envelope["jsonrpc"] = "2.0" }
    var bytes = try JSONSerialization.data(withJSONObject: envelope)
    bytes.append(10)
    let handle = input.fileHandleForWriting
    let packet = bytes
    writer.async { [weak self] in
      do { try handle.write(contentsOf: packet) } catch {
        DispatchQueue.main.async { [weak self] in self?.close("发送到 Agent 失败。") }
      }
    }
  }

  func request(_ method: String, _ params: RPCObject, timeout: TimeInterval? = 45) async throws
    -> RPCObject
  {
    nextID += 1
    let id = nextID
    return try await withCheckedThrowingContinuation { continuation in
      pending[id] = continuation
      do { try write(["id": id, "method": method, "params": params]) } catch {
        pending.removeValue(forKey: id)?.resume(throwing: error)
        return
      }
      guard let timeout else { return }
      DispatchQueue.main.asyncAfter(deadline: .now() + timeout) { [weak self] in
        if self?.pending[id] != nil { self?.close("Agent 请求超时，可重试并恢复对话。") }
      }
    }
  }
  func notify(_ method: String, _ params: RPCObject = [:]) throws {
    try write(["method": method, "params": params])
  }
  func reply(_ id: Any, result: RPCObject) { try? write(["id": id, "result": result]) }
  func unsupported(_ id: Any) {
    try? write(["id": id, "error": ["code": -32601, "message": "Unsupported client request"]])
  }
  private func receive(_ data: Data) {
    guard !closed else { return }
    guard let msg = (try? JSONSerialization.jsonObject(with: data)) as? RPCObject else {
      close("Agent 返回了无法识别的消息。")
      return
    }
    if msg["method"] != nil {
      onEvent?(msg)
      return
    }
    guard let id = msg["id"] as? Int, let c = pending.removeValue(forKey: id) else { return }
    if let error = msg["error"] as? RPCObject {
      c.resume(throwing: ChatFailure(error["message"] as? String ?? "Agent 请求失败。"))
    } else if let result = msg["result"] as? RPCObject {
      c.resume(returning: result)
    } else {
      c.resume(throwing: ChatFailure("无法识别 Agent 响应。"))
    }
  }

  func close(_ reason: String = "会话已关闭。") {
    guard !closed else { return }
    closed = true
    try? input.fileHandleForWriting.close()
    if process.isRunning { process.terminate() }
    let requests = pending
    pending.removeAll()
    for c in requests.values { c.resume(throwing: ChatFailure(reason)) }
    onClose?(reason)
  }
}
