import Darwin
import Foundation

typealias RPCObject = [String: Any]

struct ChatFailure: LocalizedError {
  let errorDescription: String?
  init(_ message: String) { errorDescription = message }
}

/// One Codex App Server process per connected workspace. Only the UI actor
/// mutates request state. A serial pipe reader preserves notification order.
@MainActor final class CodexConnection {
  private let process = Process()
  private let input = Pipe()
  private let output = Pipe()
  private let writer = DispatchQueue(label: "WorkDeck.Codex.send")
  private var nextID = 0
  private var pending: [Int: CheckedContinuation<RPCObject, Error>] = [:]
  private(set) var closed = false
  var onEvent: ((RPCObject) -> Void)?
  var onClose: ((String) -> Void)?

  func start(in directory: URL) throws {
    var environment = ProcessInfo.processInfo.environment
    let paths =
      (environment["PATH"] ?? "").split(separator: ":").map(String.init)
      + [
        "/opt/homebrew/bin", "/usr/local/bin", NSHomeDirectory() + "/.local/bin", "/usr/bin",
        "/bin",
      ]
    let absolute = paths.filter { $0.hasPrefix("/") }
    guard
      let exe = absolute.map({ URL(fileURLWithPath: $0).appendingPathComponent("codex") })
        .first(where: { FileManager.default.isExecutableFile(atPath: $0.path) })
    else {
      throw ChatFailure("找不到 Codex CLI。安装 codex 并运行 codex login 后重试。")
    }
    environment["PATH"] = absolute.joined(separator: ":")
    process.environment = environment
    process.currentDirectoryURL = directory
    process.executableURL = exe
    process.arguments = ["app-server", "--listen", "stdio://"]
    process.standardInput = input
    process.standardOutput = output
    process.standardError = FileHandle.nullDevice
    _ = fcntl(input.fileHandleForWriting.fileDescriptor, F_SETNOSIGPIPE, 1)
    try process.run()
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
      DispatchQueue.main.async { [weak self] in self?.close("Codex 连接已断开，可重试并恢复对话。") }
    }
  }

  private func write(_ value: RPCObject) throws {
    guard !closed else { throw ChatFailure("Codex 连接已关闭。") }
    var bytes = try JSONSerialization.data(withJSONObject: value)
    bytes.append(10)
    let handle = input.fileHandleForWriting
    let packet = bytes
    writer.async { [weak self] in
      do { try handle.write(contentsOf: packet) } catch {
        DispatchQueue.main.async { [weak self] in self?.close("发送到 Codex 失败。") }
      }
    }
  }

  func request(_ method: String, _ params: RPCObject) async throws -> RPCObject {
    nextID += 1
    let id = nextID
    return try await withCheckedThrowingContinuation { continuation in
      pending[id] = continuation
      do { try write(["id": id, "method": method, "params": params]) } catch {
        pending.removeValue(forKey: id)?.resume(throwing: error)
        return
      }
      DispatchQueue.main.asyncAfter(deadline: .now() + 45) { [weak self] in
        if self?.pending[id] != nil { self?.close("Codex 请求超时，可重试并恢复对话。") }
      }
    }
  }
  func notify(_ method: String) throws { try write(["method": method, "params": [:]]) }
  func reply(_ id: Any, result: RPCObject) { try? write(["id": id, "result": result]) }
  func unsupported(_ id: Any) {
    try? write(["id": id, "error": ["code": -32601, "message": "Unsupported client request"]])
  }
  private func receive(_ data: Data) {
    guard !closed else { return }
    guard let msg = (try? JSONSerialization.jsonObject(with: data)) as? RPCObject else {
      close("Codex 返回了无法识别的消息。")
      return
    }
    if msg["method"] != nil {
      onEvent?(msg)
      return
    }
    guard let id = msg["id"] as? Int, let c = pending.removeValue(forKey: id) else { return }
    if let error = msg["error"] as? RPCObject {
      c.resume(throwing: ChatFailure(error["message"] as? String ?? "Codex 请求失败。"))
    } else if let result = msg["result"] as? RPCObject {
      c.resume(returning: result)
    } else {
      c.resume(throwing: ChatFailure("无法识别 Codex 响应。"))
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
