import Darwin
import Foundation

typealias RPCObject = [String: Any]

struct ChatFailure: LocalizedError {
  let errorDescription: String?
  init(_ message: String) { errorDescription = message }
}

struct ChatCommandCandidate: Hashable, Codable {
  let executable: String
  let arguments: [String]
  let extraPaths: [String]

  init(executable: String, arguments: [String] = [], extraPaths: [String] = []) {
    self.executable = executable
    self.arguments = arguments
    self.extraPaths = extraPaths
  }
}

/// ACP Registry & config-driven provider descriptor.
/// Preserves legacy rawValue / markerFile compatibility while supporting
/// Cursor, Antigravity, and user/cached ACP Registry entries.
struct ChatProvider: Identifiable, Hashable, Codable {
  let id: String
  let rawValue: String
  let isACP: Bool
  let candidates: [ChatCommandCandidate]
  let markerFile: String
  let aliases: [String]

  var executable: String { candidates.first?.executable ?? id }
  var arguments: [String] { candidates.first?.arguments ?? [] }

  var emptyHint: String {
    !isACP
      ? "发送第一条消息后，即可在 Codex 打开同一对话。"
      : "\(rawValue) 通过通用 ACP 协议连接，使用本机已配置的模型与权限。"
  }

  static let codex = ChatProvider(
    id: "codex",
    rawValue: "Codex",
    isACP: false,
    candidates: [
      ChatCommandCandidate(executable: "codex", arguments: ["app-server", "--listen", "stdio://"])
    ],
    markerFile: "coordinator-thread",
    aliases: ["codex", "Codex", "codex-acp"]
  )

  static let cursor = ChatProvider(
    id: "cursor",
    rawValue: "Cursor",
    isACP: true,
    candidates: [
      ChatCommandCandidate(executable: "cursor-agent", arguments: ["acp"]),
      ChatCommandCandidate(executable: "agent", arguments: ["acp"]),
    ],
    markerFile: "coordinator-cursor-thread",
    aliases: ["cursor", "Cursor", "cursor-agent"]
  )

  static let openCode = ChatProvider(
    id: "opencode",
    rawValue: "OpenCode",
    isACP: true,
    candidates: [
      ChatCommandCandidate(
        executable: "opencode", arguments: ["acp"],
        extraPaths: [NSHomeDirectory() + "/.opencode/bin"])
    ],
    markerFile: "coordinator-opencode-thread",
    aliases: ["opencode", "OpenCode"]
  )

  static let gemini = ChatProvider(
    id: "gemini",
    rawValue: "Gemini CLI",
    isACP: true,
    candidates: [
      ChatCommandCandidate(executable: "gemini", arguments: ["--experimental-acp"])
    ],
    markerFile: "coordinator-gemini-thread",
    aliases: ["gemini", "Gemini CLI", "gemini-cli"]
  )

  static let claude = ChatProvider(
    id: "claude-acp",
    rawValue: "Claude Code",
    isACP: true,
    candidates: [
      ChatCommandCandidate(executable: "claude-agent-acp", arguments: []),
      ChatCommandCandidate(executable: "claude-code-acp", arguments: []),
    ],
    markerFile: "coordinator-claude-thread",
    aliases: ["claude", "claude-acp", "Claude Code", "claude-code-acp", "claude-agent-acp"]
  )

  static let codeBuddy = ChatProvider(
    id: "codebuddy-code",
    rawValue: "CodeBuddy",
    isACP: true,
    candidates: [
      ChatCommandCandidate(executable: "codebuddy", arguments: ["acp"])
    ],
    markerFile: "coordinator-codebuddy-thread",
    aliases: ["codebuddy", "codebuddy-code", "CodeBuddy"]
  )

  static let antigravity = ChatProvider(
    id: "antigravity-acp",
    rawValue: "Antigravity",
    isACP: true,
    candidates: [
      ChatCommandCandidate(executable: "antigravity-acp", arguments: []),
      ChatCommandCandidate(executable: "agy", arguments: ["acp"]),
    ],
    markerFile: "coordinator-antigravity-thread",
    aliases: ["antigravity", "antigravity-acp", "Antigravity", "agy"]
  )

  static let allCases: [ChatProvider] = [
    .codex, .cursor, .claude, .gemini, .openCode, .codeBuddy, .antigravity,
  ]

  init(
    id: String, rawValue: String, isACP: Bool = true, candidates: [ChatCommandCandidate],
    markerFile: String? = nil, aliases: [String] = []
  ) {
    self.id = id
    self.rawValue = rawValue
    self.isACP = isACP
    self.candidates = candidates
    self.markerFile = markerFile ?? "coordinator-\(id)-thread"
    self.aliases = aliases.isEmpty ? [id, rawValue] : aliases
  }

  init?(rawValue: String) {
    guard let matched = ChatProviderRegistry.resolve(rawValue, from: ChatProvider.allCases) else {
      return nil
    }
    self = matched
  }
}

enum ChatProviderRegistry {
  struct CustomAgentEntry: Decodable {
    let id: String
    let name: String
    let command: String?
    let args: [String]?
    let executable: String?
    let arguments: [String]?
    let extraPaths: [String]?
    let aliases: [String]?
  }

  struct RegistryEnvelope: Decodable {
    let agents: [ACPRegistryEntry]
  }

  struct ACPRegistryEntry: Decodable {
    let id: String
    let name: String
    let distribution: ACPDistribution?
  }

  struct ACPDistribution: Decodable {
    let binary: [String: ACPBinaryTarget]?
    let npx: ACPNpxTarget?
  }

  struct ACPBinaryTarget: Decodable {
    let cmd: String?
    let args: [String]?
  }

  struct ACPNpxTarget: Decodable {
    let package: String
    let args: [String]?
  }

  static func defaultSearchPaths(
    environment: [String: String] = ProcessInfo.processInfo.environment
  ) -> [String] {
    let envPaths = (environment["PATH"] ?? "").split(separator: ":").map(String.init)
    let home = NSHomeDirectory()
    let standard = [
      "/opt/homebrew/bin", "/usr/local/bin",
      home + "/.local/bin", home + "/.npm-global/bin",
      "/usr/bin", "/bin",
    ]
    var seen = Set<String>()
    return (envPaths + standard).filter { $0.hasPrefix("/") && seen.insert($0).inserted }
  }

  static func resolveExecutable(
    for provider: ChatProvider,
    environment: [String: String] = ProcessInfo.processInfo.environment
  ) -> (executable: URL, arguments: [String], searchPaths: [String])? {
    let basePaths = defaultSearchPaths(environment: environment)
    for candidate in provider.candidates {
      let extra = candidate.extraPaths.filter { $0.hasPrefix("/") }
      var seen = Set<String>()
      let searchPaths = (basePaths + extra).filter { seen.insert($0).inserted }
      if candidate.executable.hasPrefix("/") {
        let direct = URL(fileURLWithPath: candidate.executable)
        if FileManager.default.isExecutableFile(atPath: direct.path) {
          return (direct, candidate.arguments, searchPaths)
        }
        continue
      }
      if let found = searchPaths
        .map({ URL(fileURLWithPath: $0).appendingPathComponent(candidate.executable) })
        .first(where: { FileManager.default.isExecutableFile(atPath: $0.path) })
      {
        return (found, candidate.arguments, searchPaths)
      }
    }
    return nil
  }

  private final class InstallProbeCache: @unchecked Sendable {
    private let lock = NSLock()
    private var entries: [String: (installed: Bool, expiresAt: Date)] = [:]
    private let ttl: TimeInterval = 30

    func get(_ key: String) -> Bool? {
      lock.lock()
      defer { lock.unlock() }
      guard let entry = entries[key], entry.expiresAt > Date() else { return nil }
      return entry.installed
    }

    func set(_ key: String, installed: Bool) {
      lock.lock()
      defer { lock.unlock() }
      entries[key] = (installed, Date().addingTimeInterval(ttl))
    }
  }

  private static let installProbeCache = InstallProbeCache()

  static func isInstalled(
    _ provider: ChatProvider,
    environment: [String: String]? = nil
  ) -> Bool {
    if let environment {
      return resolveExecutable(for: provider, environment: environment) != nil
    }
    let key = provider.id.lowercased()
    if let cached = installProbeCache.get(key) {
      return cached
    }
    let found = resolveExecutable(for: provider, environment: ProcessInfo.processInfo.environment) != nil
    installProbeCache.set(key, installed: found)
    return found
  }

  static func resolve(_ raw: String, from providers: [ChatProvider]) -> ChatProvider? {
    let needle = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    guard !needle.isEmpty else { return nil }
    return providers.first { p in
      p.id.lowercased() == needle
        || p.rawValue.lowercased() == needle
        || p.aliases.contains(where: { $0.lowercased() == needle })
    }
  }

  /// Executable definitions must come from user configuration, never a shared workspace.
  static func load() -> [ChatProvider] {
    var result = ChatProvider.allCases
    let home = URL(fileURLWithPath: NSHomeDirectory())
    let candidateFiles: [URL] = [
      home.appendingPathComponent(".workdeck/acp-registry.json"),
      home.appendingPathComponent(".workdeck/acp-agents.json"),
    ]
    for file in candidateFiles {
      guard let data = try? Data(contentsOf: file) else { continue }
      for parsed in parseRegistryData(data) {
        if let idx = result.firstIndex(where: { $0.id.caseInsensitiveCompare(parsed.id) == .orderedSame }) {
          result[idx] = parsed
        } else {
          result.append(parsed)
        }
      }
    }
    return result
  }

  /// Parses either WorkDeck's custom `acp-agents.json` array or the official
  /// ACP Registry `registry.json` (`{ "agents": [...] }`) format.
  static func parseRegistryData(_ data: Data) -> [ChatProvider] {
    let decoder = JSONDecoder()
    if let custom = try? decoder.decode([CustomAgentEntry].self, from: data) {
      return custom.compactMap { entry -> ChatProvider? in
        let exe = (entry.command ?? entry.executable ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !entry.id.isEmpty, !entry.name.isEmpty, !exe.isEmpty else { return nil }
        let args = entry.args ?? entry.arguments ?? []
        let cleanID = sanitizeProviderID(entry.id)
        return ChatProvider(
          id: cleanID,
          rawValue: entry.name,
          isACP: true,
          candidates: [ChatCommandCandidate(executable: exe, arguments: args, extraPaths: entry.extraPaths ?? [])],
          aliases: entry.aliases ?? [cleanID, entry.name]
        )
      }
    }
    if let envelope = try? decoder.decode(RegistryEnvelope.self, from: data) {
      #if arch(arm64)
        let archKey = "darwin-aarch64"
      #else
        let archKey = "darwin-x86_64"
      #endif
      return envelope.agents.compactMap { entry -> ChatProvider? in
        guard !entry.id.isEmpty, !entry.name.isEmpty else { return nil }
        var specs: [ChatCommandCandidate] = []
        if let bin = entry.distribution?.binary?[archKey] ?? entry.distribution?.binary?["darwin"],
          let cmd = bin.cmd, !cmd.isEmpty
        {
          let base = URL(fileURLWithPath: cmd).lastPathComponent
          specs.append(ChatCommandCandidate(executable: base, arguments: bin.args ?? []))
        }
        if let npx = entry.distribution?.npx, !npx.package.isEmpty {
          specs.append(
            ChatCommandCandidate(
              executable: "npx", arguments: ["-y", npx.package] + (npx.args ?? [])))
        }
        guard !specs.isEmpty else { return nil }
        let cleanID = sanitizeProviderID(entry.id)
        return ChatProvider(
          id: cleanID,
          rawValue: entry.name,
          isACP: true,
          candidates: specs,
          aliases: [cleanID, entry.name]
        )
      }
    }
    return []
  }

  private static func sanitizeProviderID(_ raw: String) -> String {
    let allowed = CharacterSet.alphanumerics.union(CharacterSet(charactersIn: "-_"))
    return raw.lowercased().unicodeScalars.map { allowed.contains($0) ? Character($0) : "-" }.map(String.init).joined()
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
    guard let resolved = ChatProviderRegistry.resolveExecutable(for: provider, environment: environment) else {
      let names = provider.candidates.map(\.executable).joined(separator: " / ")
      throw ChatFailure("找不到 \(provider.rawValue) CLI。请安装 \(names) 后重试。")
    }
    environment["PATH"] = resolved.searchPaths.joined(separator: ":")
    process.environment = environment
    process.currentDirectoryURL = directory
    process.executableURL = resolved.executable
    process.arguments = resolved.arguments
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
