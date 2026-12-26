import CryptoKit
import Foundation
import SwiftUI

enum TriageActionKind: String, Codable {
  case focusPriority = "focus_priority"
  case riskAlert = "risk_alert"
  case delegateReview = "delegate_review"
  // Legacy kinds retained for backward-compatible cache decoding
  case archiveOrDrop = "archive_or_drop"
  case promoteToTask = "promote_to_task"
  case unblockHint = "unblock_hint"

  var badgeTitle: String {
    switch self {
    case .focusPriority: return "重点关注"
    case .riskAlert: return "风险预警"
    case .delegateReview: return "交 Agent 代审"
    case .archiveOrDrop: return "清理建议"
    case .promoteToTask: return "聚合派单"
    case .unblockHint: return "阻塞建议"
    }
  }

  var primaryButtonTitle: String {
    switch self {
    case .focusPriority: return "查看详情"
    case .riskAlert: return "去对话处理"
    case .delegateReview: return "交 Agent 代审"
    case .archiveOrDrop: return "一键清理"
    case .promoteToTask: return "聚合为 Task"
    case .unblockHint: return "去对话处理"
    }
  }
}

struct TriageConfig: Codable {
  var provider: String = "opencode"
  var baseURL: String = ""
  var apiKey: String = ""
  var apiKeyEnv: String = ""
  var model: String = ""
  var maxItems: Int = 35
  var timeoutSec: Int = 45

  enum CodingKeys: String, CodingKey {
    case provider, model
    case baseURL = "base_url"
    case apiKey = "api_key"
    case apiKeyEnv = "api_key_env"
    case maxItems = "max_items"
    case timeoutSec = "timeout_sec"
  }

  init(
    provider: String = "opencode",
    baseURL: String = "",
    apiKey: String = "",
    apiKeyEnv: String = "",
    model: String = "",
    maxItems: Int = 35,
    timeoutSec: Int = 45
  ) {
    self.provider = provider
    self.baseURL = baseURL
    self.apiKey = apiKey
    self.apiKeyEnv = apiKeyEnv
    self.model = model
    self.maxItems = maxItems
    self.timeoutSec = timeoutSec
  }

  init(from decoder: Decoder) throws {
    let c = try decoder.container(keyedBy: CodingKeys.self)
    provider = (try? c.decode(String.self, forKey: .provider)) ?? "opencode"
    baseURL = (try? c.decode(String.self, forKey: .baseURL)) ?? ""
    apiKey = (try? c.decode(String.self, forKey: .apiKey)) ?? ""
    apiKeyEnv = (try? c.decode(String.self, forKey: .apiKeyEnv)) ?? ""
    model = (try? c.decode(String.self, forKey: .model)) ?? ""
    maxItems = (try? c.decode(Int.self, forKey: .maxItems)) ?? 35
    timeoutSec = (try? c.decode(Int.self, forKey: .timeoutSec)) ?? 45
  }

  var isDirectHTTP: Bool {
    provider == "openai_compatible" || !baseURL.isEmpty
  }

  func resolvedAPIKey(environment: [String: String] = ProcessInfo.processInfo.environment) -> String {
    let direct = apiKey.trimmingCharacters(in: .whitespacesAndNewlines)
    if !direct.isEmpty { return direct }
    let envName = apiKeyEnv.trimmingCharacters(in: .whitespacesAndNewlines)
    if !envName.isEmpty, let val = environment[envName]?.trimmingCharacters(in: .whitespacesAndNewlines), !val.isEmpty {
      return val
    }
    return ""
  }

  static var userConfigURL: URL {
    FileManager.default.homeDirectoryForCurrentUser
      .appendingPathComponent(".config", isDirectory: true)
      .appendingPathComponent("workdeck", isDirectory: true)
      .appendingPathComponent("triage-config.json")
  }

  static func runtimeDirectory(for directory: URL) -> URL {
    directory.appendingPathComponent(".runtime", isDirectory: true)
  }

  static func load(from directory: URL, configURL: URL? = nil) -> TriageConfig {
    let candidates: [URL] = [
      configURL ?? userConfigURL,
      runtimeDirectory(for: directory).appendingPathComponent("triage-config.json"),
      directory.appendingPathComponent("triage-config.json"),
    ]
    guard
      let data = candidates.compactMap({ try? Data(contentsOf: $0) }).first,
      let decoded = try? JSONDecoder().decode(TriageConfig.self, from: data)
    else {
      return TriageConfig()
    }
    let cleanProvider = decoded.provider.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    return TriageConfig(
      provider: cleanProvider.isEmpty ? "opencode" : cleanProvider,
      baseURL: decoded.baseURL.trimmingCharacters(in: .whitespacesAndNewlines),
      apiKey: decoded.apiKey.trimmingCharacters(in: .whitespacesAndNewlines),
      apiKeyEnv: decoded.apiKeyEnv.trimmingCharacters(in: .whitespacesAndNewlines),
      model: decoded.model.trimmingCharacters(in: .whitespacesAndNewlines),
      maxItems: min(max(decoded.maxItems, 10), 50),
      timeoutSec: min(max(decoded.timeoutSec, 10), 90)
    )
  }
}

struct TriageProposal: Identifiable, Codable, Equatable {
  let id: String
  let signature: String
  let kind: TriageActionKind
  let title: String
  let reason: String
  let targetIDs: [String]
  let suggestedTaskTitle: String?
  let suggestedProduct: String?
  let suggestedPriority: String?
  let suggestedReviewer: String?
}

struct TriageCache: Codable {
  let fingerprint: String
  let provider: String
  let model: String
  let generatedAt: Date
  var proposals: [TriageProposal]
  var dismissedSignatures: [String]
}

private struct TriageSnapshotItem: Encodable {
  let id: String
  let type: String
  let title: String
  let product: String
  let priority: String
  let status: String
  let owner: String
  let updated: String
}

private struct RawTriageEnvelope: Decodable {
  let proposals: [RawTriageProposal]
}

private struct RawTriageProposal: Decodable {
  let kind: String
  let title: String
  let reason: String
  let targetIDs: [String]
  let suggestedTaskTitle: String?
  let suggestedProduct: String?
  let suggestedPriority: String?
  let suggestedReviewer: String?

  enum CodingKeys: String, CodingKey {
    case kind, title, reason
    case targetIDs = "target_ids"
    case suggestedTaskTitle = "suggested_task_title"
    case suggestedProduct = "suggested_product"
    case suggestedPriority = "suggested_priority"
    case suggestedReviewer = "suggested_reviewer"
  }

  init(from decoder: Decoder) throws {
    let c = try decoder.container(keyedBy: CodingKeys.self)
    kind = (try? c.decode(String.self, forKey: .kind)) ?? ""
    title = (try? c.decode(String.self, forKey: .title)) ?? ""
    reason = (try? c.decode(String.self, forKey: .reason)) ?? ""
    if let arr = try? c.decode([String].self, forKey: .targetIDs) {
      targetIDs = arr
    } else if let single = try? c.decode(String.self, forKey: .targetIDs) {
      targetIDs = [single]
    } else {
      targetIDs = []
    }
    suggestedTaskTitle = try? c.decodeIfPresent(String.self, forKey: .suggestedTaskTitle)
    suggestedProduct = try? c.decodeIfPresent(String.self, forKey: .suggestedProduct)
    suggestedPriority = try? c.decodeIfPresent(String.self, forKey: .suggestedPriority)
    suggestedReviewer = try? c.decodeIfPresent(String.self, forKey: .suggestedReviewer)
  }
}

/// Pure-BYOA asynchronous triage engine (OpenCode-first via `opencode run --archived --format json`).
/// Completely isolated from `CoordinatorChat` so Triage Desk never blocks on chat sessions or locks.
private final class LockedDataBuffer: @unchecked Sendable {
  private let lock = NSLock()
  private var data = Data()
  func append(_ chunk: Data) {
    guard !chunk.isEmpty else { return }
    lock.lock()
    data.append(chunk)
    lock.unlock()
  }
  func snapshot() -> Data {
    lock.lock()
    defer { lock.unlock() }
    return data
  }
}

@MainActor final class TriageEngine: ObservableObject {
  let directory: URL
  let projectRoot: URL

  @Published private(set) var proposals: [TriageProposal] = []
  @Published private(set) var isRunning = false
  @Published private(set) var isApplyingID: String?
  @Published private(set) var error = ""
  @Published private(set) var lastGeneratedAt: Date?
  @Published private(set) var lastProviderLabel: String = "OpenCode"
  @Published private(set) var isStale = false

  private var cache: TriageCache?
  private var activeProcess: Process?
  private var runTask: Task<Void, Never>?

  var runtimeDirectoryURL: URL { TriageConfig.runtimeDirectory(for: directory) }
  var cacheURL: URL { runtimeDirectoryURL.appendingPathComponent("triage-cache.json") }
  var debugRawURL: URL { runtimeDirectoryURL.appendingPathComponent("triage-last-raw.txt") }

  init(directory: URL, root: URL) {
    self.directory = directory.resolvingSymlinksInPath().standardizedFileURL
    self.projectRoot = root.resolvingSymlinksInPath().standardizedFileURL
    let cfg = TriageConfig.load(from: self.directory)
    lastProviderLabel = displayName(for: cfg.isDirectHTTP ? "openai_compatible" : cfg.provider, model: cfg.model)
    loadPersistedCache()
  }

  func syncWithRecords(_ records: [WorkRecord]) {
    let cfg = TriageConfig.load(from: directory)
    let snapshot = buildSnapshot(from: records, maxItems: cfg.maxItems)
    let fp = fingerprint(for: snapshot)
    let validIDs = Set(records.map(\.id))
    if var cached = cache {
      let filtered = cached.proposals.filter { p in
        !cached.dismissedSignatures.contains(p.signature)
          && !p.targetIDs.isEmpty
          && p.targetIDs.allSatisfy { validIDs.contains($0) }
      }
      if filtered != proposals {
        proposals = filtered
      }
      cached.proposals = filtered
      cache = cached
      isStale = cached.fingerprint != fp && !snapshot.isEmpty
    } else {
      isStale = !snapshot.isEmpty
    }
  }

  func cancel() {
    runTask?.cancel()
    runTask = nil
    if let p = activeProcess, p.isRunning {
      p.terminate()
    }
    activeProcess = nil
    isRunning = false
  }

  func dismiss(_ proposal: TriageProposal) {
    proposals.removeAll { $0.id == proposal.id }
    if var cached = cache {
      cached.proposals.removeAll { $0.id == proposal.id }
      if !cached.dismissedSignatures.contains(proposal.signature) {
        cached.dismissedSignatures.append(proposal.signature)
      }
      cache = cached
      saveCache(cached)
    }
  }

  func run(records: [WorkRecord], products: [ProductInfo], force: Bool = false) {
    guard !isRunning else { return }
    let cfg = TriageConfig.load(from: directory)
    let snapshot = buildSnapshot(from: records, maxItems: cfg.maxItems)
    guard !snapshot.isEmpty else {
      error = ""
      proposals = []
      isStale = false
      return
    }
    let fp = fingerprint(for: snapshot)
    if !force, let cached = cache, cached.fingerprint == fp, !cached.proposals.isEmpty {
      syncWithRecords(records)
      return
    }

    error = ""
    isRunning = true
    let providerDisplay = displayName(for: cfg.provider, model: cfg.model)
    lastProviderLabel = providerDisplay

    let allowedIDs = Set(snapshot.map(\.id))
    let allowedProducts = Set(products.map { $0.name.lowercased() })
    let productDisplayByLower = Dictionary(
      products.map { ($0.name.lowercased(), $0.name) },
      uniquingKeysWith: { first, _ in first }
    )
    let dismissed = Set(cache?.dismissedSignatures ?? [])
    let prompt = buildPrompt(snapshot: snapshot, products: products.map(\.name))

    runTask = Task { [weak self] in
      guard let self else { return }
      do {
        let rawOutput: String
        if cfg.isDirectHTTP {
          rawOutput = try await self.invokeDirectHTTP(config: cfg, prompt: prompt)
        } else {
          rawOutput = try await self.invokeBYOA(config: cfg, prompt: prompt)
        }
        guard !Task.isCancelled else { return }
        let parsed = try self.parseAndValidate(
          rawOutput: rawOutput,
          allowedIDs: allowedIDs,
          allowedProducts: allowedProducts,
          productDisplayByLower: productDisplayByLower,
          dismissedSignatures: dismissed
        )
        let newCache = TriageCache(
          fingerprint: fp,
          provider: cfg.provider,
          model: cfg.model,
          generatedAt: Date(),
          proposals: parsed,
          dismissedSignatures: Array(dismissed)
        )
        self.cache = newCache
        self.proposals = parsed
        self.lastGeneratedAt = newCache.generatedAt
        self.lastProviderLabel = providerDisplay
        self.isStale = false
        self.saveCache(newCache)
      } catch {
        if !Task.isCancelled {
          self.error = error.localizedDescription
        }
      }
      self.activeProcess = nil
      self.isRunning = false
      self.runTask = nil
    }
  }

  func apply(_ proposal: TriageProposal, using model: WorkspaceModel) async -> String? {
    guard isApplyingID == nil else { return nil }
    isApplyingID = proposal.id
    defer { isApplyingID = nil }

    let recordByID = Dictionary(model.records.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
    let targets = proposal.targetIDs.compactMap { recordByID[$0] }
    guard !targets.isEmpty else {
      dismiss(proposal)
      return "目标记录已不存在，已移除该提案"
    }

    do {
      switch proposal.kind {
      case .archiveOrDrop:
        var count = 0
        for rec in targets {
          if rec.isTodo {
            _ = try await model.api.get(
              WorkRecord.self, "todo.set",
              [
                "id": rec.id,
                "revision": rec.revision,
                "state": "completed",
                "note": "整理台一键清理：\(proposal.reason)",
                "actor": "human",
              ])
            count += 1
          } else if rec.isIdea {
            _ = try await model.api.get(
              WorkRecord.self, "cancel",
              [
                "id": rec.id,
                "revision": rec.revision,
                "note": "整理台一键清理：\(proposal.reason)",
                "actor": "human",
              ])
            count += 1
          }
        }
        removeAfterApply(proposal)
        await model.refresh()
        return "已清理 \(count) 条待办"

      case .promoteToTask:
        let title = (proposal.suggestedTaskTitle ?? proposal.title)
          .trimmingCharacters(in: .whitespacesAndNewlines)
        let product = proposal.suggestedProduct ?? targets.first?.product ?? ""
        let priority = proposal.suggestedPriority ?? "P2"
        let sourceLines = targets.map { "- \($0.id): \($0.title)" }.joined(separator: "\n")
        let body = "由整理台聚合以下条目：\n\(sourceLines)\n\n原因：\(proposal.reason)"
        var fields: [String: Any] = [
          "title": title,
          "body": body,
          "priority": priority,
          "criteria": ["完成聚合后的核心目标并验证无回归"],
          "actor": "human",
        ]
        if !product.isEmpty { fields["product"] = product }
        let created = try await model.api.get(WorkRecord.self, "add", fields)

        for rec in targets {
          if rec.isTodo {
            _ = try? await model.api.get(
              WorkRecord.self, "todo.set",
              [
                "id": rec.id,
                "revision": rec.revision,
                "state": "completed",
                "note": "已聚合为 \(created.id)",
                "actor": "human",
              ])
          } else if rec.isIdea {
            _ = try? await model.api.get(
              WorkRecord.self, "cancel",
              [
                "id": rec.id,
                "revision": rec.revision,
                "note": "已聚合为 \(created.id)",
                "actor": "human",
              ])
          }
        }
        removeAfterApply(proposal)
        await model.refresh()
        return "已聚合创建 \(created.id)"

      case .delegateReview:
        let target = targets[0]
        let author = (target.owner ?? target.assignee ?? "").lowercased()
        let requested = (proposal.suggestedReviewer ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let candidates = ["codex", "claude", "opencode", "grok-bot"]
        let reviewer: String = {
          if !requested.isEmpty && requested != author { return requested }
          return candidates.first { $0 != author } ?? "codex"
        }()
        let product = proposal.suggestedProduct ?? target.product ?? ""
        let priority = proposal.suggestedPriority ?? target.priority ?? "P2"
        let taskTitle = "代审交付：\(String(target.parsedMeta.title.prefix(48)))"
        let body = """
        交叉代审目标：\(target.id)（原执行者：\(author.isEmpty ? "未标注" : author)）
        代审原因：\(proposal.reason)

        请独立复核该交付的改动、测试与风险：
        1. 若验证无问题，直接回报可放行结论；
        2. 若发现隐患或未验证项，立即标记 blocked 升级给人工审查。
        """
        var fields: [String: Any] = [
          "title": taskTitle,
          "body": body,
          "priority": priority,
          "assignee": reviewer,
          "criteria": ["独立交叉复核目标交付并给出明确放行或拦截结论"],
          "actor": "human",
        ]
        if !product.isEmpty { fields["product"] = product }
        let created = try await model.api.get(WorkRecord.self, "add", fields)
        removeAfterApply(proposal)
        await model.refresh()
        return "已派给 \(reviewer) 交叉代审（\(created.id)）"

      case .focusPriority, .riskAlert, .unblockHint:
        return nil
      }
    } catch {
      self.error = "执行失败：\(error.localizedDescription)"
      return nil
    }
  }

  // MARK: - Snapshot & Fingerprinting

  private func buildSnapshot(from records: [WorkRecord], maxItems: Int) -> [TriageSnapshotItem] {
    var chosen: [WorkRecord] = []
    var seen = Set<String>()

    func appendRecord(_ r: WorkRecord) {
      guard chosen.count < maxItems, seen.insert(r.id).inserted else { return }
      chosen.append(r)
    }

    // 1. Urgent decisions, blocked, verify, review, staleDoing tasks first
    let attentionTasks = records
      .filter {
        $0.isTask
          && ($0.state == "blocked" || $0.state == "verify" || $0.state == "review"
            || $0.isUrgentDecision || $0.isStaleDoing)
      }
      .sorted { $0.updated > $1.updated }
    for t in attentionTasks { appendRecord(t) }

    // 2. Active ready / doing tasks (P0/P1 first, then recency)
    let activeTasks = records
      .filter { $0.isTask && ($0.state == "ready" || $0.state == "doing") }
      .sorted { a, b in
        let pa = a.parsedMeta.priority ?? a.priority ?? "P2"
        let pb = b.parsedMeta.priority ?? b.priority ?? "P2"
        if pa != pb { return pa < pb }
        return a.updated > b.updated
      }
    for t in activeTasks.prefix(15) { appendRecord(t) }

    // 3. Active todos (P0/P1 first) and a few newest inbox ideas
    let activeTodos = records
      .filter { $0.isTodo && $0.state == "todo" }
      .sorted { $0.updated > $1.updated }
    for item in activeTodos.prefix(10) { appendRecord(item) }

    let recentInbox = records
      .filter { $0.isIdea && $0.state == "inbox" }
      .sorted { $0.updated > $1.updated }
    for item in recentInbox.prefix(8) { appendRecord(item) }

    return chosen.map { r in
      TriageSnapshotItem(
        id: r.id,
        type: r.isTask ? "task" : (r.isTodo ? "todo" : "idea"),
        title: String(r.title.prefix(120)),
        product: r.parsedMeta.product ?? r.product ?? "",
        priority: r.parsedMeta.priority ?? r.priority ?? "",
        status: r.state,
        owner: r.owner ?? r.assignee ?? "",
        updated: String(r.updated.prefix(10))
      )
    }
  }

  private func fingerprint(for items: [TriageSnapshotItem]) -> String {
    let canonical = items
      .sorted { $0.id < $1.id }
      .map { "\($0.id)|\($0.status)|\($0.priority)|\($0.product)|\($0.title)" }
      .joined(separator: "\n")
    let digest = SHA256.hash(data: Data(canonical.utf8))
    return digest.map { String(format: "%02x", $0) }.joined()
  }

  // MARK: - Prompt & BYOA Invocation

  private func buildPrompt(snapshot: [TriageSnapshotItem], products: [String]) -> String {
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.sortedKeys]
    let snapshotJSON = (try? encoder.encode(snapshot)).flatMap { String(data: $0, encoding: .utf8) } ?? "[]"
    let productList = products.isEmpty ? "（无预设产品）" : products.joined(separator: ", ")
    return """
    你是 WorkDeck 的首席参谋（Chief of Staff），帮用户节省注意力，而不是让用户手动整理杂物。以下已提供全部活跃任务与待办快照，严禁调用任何工具、命令或读取文件。
    请直接输出严格 JSON（不要输出任何解释或多余文字），按重要程度从高到低给出最多 5 条参谋简报：
    1. focus_priority（重点关注）：用户今天最应该亲自看/拍板的 1~2 项高优任务或关键交付（如 P0/P1 主线、对外发布、方向决策），说明为什么值得亲自看。
    2. risk_alert（风险预警）：主动暴露隐蔽风险（如 P1 长时间未动、受阻滞留、同一产品多任务可能冲突、优先级疑似标低），给出一句直击要害的风险提示。
    3. delegate_review（可交 Agent 代审）：对于低风险、常规工程交付（尤其是 state 为 verify/review 的任务），用户不必亲自细看，推荐一位不同于原 owner 的 Agent（从 codex、claude、opencode、grok-bot 中选）交叉代审，并填写 suggested_reviewer。

    已知产品列表：\(productList)
    输出 JSON 格式示例：
    {"proposals":[{"kind":"focus_priority","title":"优先拍板 Aimake v2.3 发布","reason":"涉及对外 npm 发布与主线闭环，建议先亲自验收","target_ids":["TASK-1"],"suggested_product":"aimake-studio","suggested_priority":"P1"},{"kind":"delegate_review","title":"常规 UI 修复可交 codex 代审","reason":"原执行者为 grok-bot，纯样式修复适合交 codex 交叉复核","target_ids":["TASK-2"],"suggested_product":"aimake-studio","suggested_reviewer":"codex"}]}

    硬约束：
    - target_ids 只能从下方快照的 id 中原样复制，严禁编造。
    - delegate_review 的 suggested_reviewer 绝对不能与目标任务的 owner 相同。
    - 不要针对普通参考资料/灵感输出低价值的清理建议，聚焦真正影响进度、风险和审查分流的条目。
    - title <= 26 字，reason <= 48 字，用简体中文。
    - 若当前一切正常无需关注，输出 {"proposals":[]}。

    当前快照：
    \(snapshotJSON)
    """
  }

  private func invokeDirectHTTP(config: TriageConfig, prompt: String) async throws -> String {
    let base = config.baseURL.trimmingCharacters(in: CharacterSet(charactersIn: "/ "))
    guard !base.isEmpty, let endpoint = URL(string: base + "/chat/completions") else {
      throw ChatFailure("triage-config.json 中 base_url 无效。")
    }
    guard !config.model.isEmpty else {
      throw ChatFailure("直连 API 模式请在 triage-config.json 中填写 model。")
    }
    let apiKey = config.resolvedAPIKey()
    let isLocalHost = base.contains("localhost") || base.contains("127.0.0.1")
    if apiKey.isEmpty && !isLocalHost {
      let hint = config.apiKeyEnv.isEmpty ? "api_key 或 api_key_env" : "环境变量 \(config.apiKeyEnv)"
      throw ChatFailure("缺少 API Key，请在 triage-config.json 配置 \(hint)。")
    }

    var req = URLRequest(url: endpoint)
    req.httpMethod = "POST"
    req.timeoutInterval = TimeInterval(config.timeoutSec)
    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    if !apiKey.isEmpty {
      req.setValue("Bearer \(apiKey)", forHTTPHeaderField: "Authorization")
    }
    let body: [String: Any] = [
      "model": config.model,
      "temperature": 0,
      "max_tokens": 1200,
      "messages": [
        ["role": "user", "content": prompt]
      ],
    ]
    req.httpBody = try JSONSerialization.data(withJSONObject: body)

    let (data, response) = try await URLSession.shared.data(for: req)
    let statusCode = (response as? HTTPURLResponse)?.statusCode ?? 0
    guard statusCode == 200 else {
      let detail = String(data: data, encoding: .utf8).map { String($0.prefix(160)) } ?? ""
      if statusCode == 401 {
        throw ChatFailure("API Key 无效或已过期（HTTP 401）。")
      } else if statusCode == 429 {
        throw ChatFailure("API 触发限流（HTTP 429），请稍后重试。")
      }
      throw ChatFailure("API 请求失败（HTTP \(statusCode)）：\(detail)")
    }
    guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
      let choices = obj["choices"] as? [[String: Any]],
      let first = choices.first,
      let message = first["message"] as? [String: Any],
      let content = message["content"] as? String
    else {
      throw ChatFailure("API 响应格式无法识别。")
    }
    return content
  }

  private func invokeBYOA(config: TriageConfig, prompt: String) async throws -> String {
    let env = ProcessInfo.processInfo.environment
    let paths = ChatProviderRegistry.defaultSearchPaths(environment: env) + [NSHomeDirectory() + "/.opencode/bin"]
    let (exeURL, args, stdinData) = try resolveCommand(config: config, prompt: prompt, searchPaths: paths)

    return try await withCheckedThrowingContinuation { continuation in
      let process = Process()
      let stdoutPipe = Pipe()
      let stderrPipe = Pipe()
      let stdinPipe = Pipe()

      var procEnv = env
      procEnv["PATH"] = paths.joined(separator: ":")
      procEnv["NO_COLOR"] = "1"
      procEnv["TERM"] = "dumb"
      process.environment = procEnv
      process.currentDirectoryURL = self.projectRoot
      process.executableURL = exeURL
      process.arguments = args
      process.standardOutput = stdoutPipe
      process.standardError = stderrPipe
      if stdinData != nil {
        process.standardInput = stdinPipe
      } else {
        process.standardInput = FileHandle.nullDevice
      }

      self.activeProcess = process

      let stdoutBox = LockedDataBuffer()
      let stderrBox = LockedDataBuffer()
      stdoutPipe.fileHandleForReading.readabilityHandler = { handle in
        stdoutBox.append(handle.availableData)
      }
      stderrPipe.fileHandleForReading.readabilityHandler = { handle in
        stderrBox.append(handle.availableData)
      }

      let timeoutWork = DispatchWorkItem { [weak process] in
        if let p = process, p.isRunning { p.terminate() }
      }
      DispatchQueue.global().asyncAfter(
        deadline: .now() + .seconds(config.timeoutSec), execute: timeoutWork
      )

      process.terminationHandler = { proc in
        timeoutWork.cancel()
        stdoutPipe.fileHandleForReading.readabilityHandler = nil
        stderrPipe.fileHandleForReading.readabilityHandler = nil
        stdoutBox.append(stdoutPipe.fileHandleForReading.readDataToEndOfFile())
        stderrBox.append(stderrPipe.fileHandleForReading.readDataToEndOfFile())
        let finalOut = stdoutBox.snapshot()
        let finalErr = stderrBox.snapshot()

        let outStr = String(data: finalOut, encoding: .utf8) ?? ""
        let errStr = String(data: finalErr, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if proc.terminationStatus == 0 {
          continuation.resume(returning: outStr)
        } else if proc.terminationReason == .uncaughtSignal {
          continuation.resume(throwing: ChatFailure("整理超时或已取消（\(config.timeoutSec)s）。"))
        } else {
          let rawDetail = Self.stripANSICodes(!errStr.isEmpty ? errStr : outStr).trimmingCharacters(in: .whitespacesAndNewlines)
          let detail = rawDetail.isEmpty ? "退出码 \(proc.terminationStatus)" : String(rawDetail.prefix(180))
          continuation.resume(throwing: ChatFailure("\(config.provider) 执行失败：\(detail)"))
        }
      }

      do {
        try process.run()
        if let data = stdinData {
          stdinPipe.fileHandleForWriting.write(data)
          try? stdinPipe.fileHandleForWriting.close()
        }
      } catch {
        timeoutWork.cancel()
        stdoutPipe.fileHandleForReading.readabilityHandler = nil
        stderrPipe.fileHandleForReading.readabilityHandler = nil
        continuation.resume(throwing: ChatFailure("无法启动 \(config.provider)：\(error.localizedDescription)"))
      }
    }
  }

  private func resolveCommand(
    config: TriageConfig, prompt: String, searchPaths: [String]
  ) throws -> (URL, [String], Data?) {
    func findBin(_ names: [String]) -> URL? {
      for name in names {
        for dir in searchPaths {
          let url = URL(fileURLWithPath: dir).appendingPathComponent(name)
          if FileManager.default.isExecutableFile(atPath: url.path) { return url }
        }
      }
      return nil
    }

    switch config.provider {
    case "claude", "claude-acp", "claude-code":
      guard let bin = findBin(["claude"]) else {
        throw ChatFailure("找不到 claude CLI，请检查安装或在 triage-config.json 改用 opencode。")
      }
      var args = ["-p", "--output-format", "json", "--disallowedTools", "Bash,Edit,Write,NotebookEdit"]
      if !config.model.isEmpty { args += ["--model", config.model] }
      args.append(prompt)
      return (bin, args, nil)

    case "codex":
      guard let bin = findBin(["codex"]) else {
        throw ChatFailure("找不到 codex CLI。")
      }
      var args = ["exec"]
      if !config.model.isEmpty { args += ["-c", "model=\"\(config.model)\""] }
      args.append("-")
      return (bin, args, Data(prompt.utf8))

    default: // "opencode"
      guard let bin = findBin(["opencode"]) else {
        throw ChatFailure("找不到 opencode CLI，请先安装或切换到其他整理引擎。")
      }
      var args = ["run", "--archived", "--format", "default"]
      if !config.model.isEmpty { args += ["-m", config.model] }
      args.append(prompt)
      return (bin, args, nil)
    }
  }

  // MARK: - Strict Parsing & Whitelist Validation

  func parseAndValidate(
    rawOutput: String,
    allowedIDs: Set<String>,
    allowedProducts: Set<String>,
    productDisplayByLower: [String: String],
    dismissedSignatures: Set<String>
  ) throws -> [TriageProposal] {
    // Save last raw output (capped at 24KB) into gitignored .runtime/ for quick diagnostics
    try? FileManager.default.createDirectory(at: runtimeDirectoryURL, withIntermediateDirectories: true)
    if let rawData = String(rawOutput.prefix(24_000)).data(using: .utf8) {
      try? rawData.write(to: debugRawURL, options: .atomic)
    }

    if let cliError = extractNDJSONError(from: rawOutput) {
      throw ChatFailure("整理引擎返回错误：\(String(cliError.prefix(160)))")
    }

    let textPayload = extractAssistantText(from: rawOutput)
    guard let envelope = decodeEnvelope(from: textPayload) ?? decodeEnvelope(from: rawOutput) else {
      let preview = textPayload
        .replacingOccurrences(of: "\n", with: " ")
        .trimmingCharacters(in: .whitespacesAndNewlines)
      let hint = preview.isEmpty ? "（空输出）" : "（摘要：\(String(preview.prefix(90)))）"
      throw ChatFailure("模型返回未包含有效 JSON 提案，请重试。\(hint)")
    }

    let validPriorities: Set<String> = ["P0", "P1", "P2", "P3"]
    var seenSignatures = Set<String>()
    var results: [TriageProposal] = []

    for raw in envelope.proposals {
      guard let kind = TriageActionKind(rawValue: raw.kind) else { continue }
      let cleanTitle = raw.title.trimmingCharacters(in: .whitespacesAndNewlines)
      let cleanReason = raw.reason.trimmingCharacters(in: .whitespacesAndNewlines)
      guard !cleanTitle.isEmpty, !cleanReason.isEmpty else { continue }

      // Strict ID whitelist: drop any hallucinated IDs
      let validTargets = Array(Set(raw.targetIDs.map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }))
        .filter { allowedIDs.contains($0) }
        .sorted()
      guard !validTargets.isEmpty else { continue }

      let sig = "\(kind.rawValue):\(validTargets.joined(separator: ","))"
      guard !dismissedSignatures.contains(sig), seenSignatures.insert(sig).inserted else { continue }

      let prodRaw = (raw.suggestedProduct ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
      let validatedProduct = allowedProducts.contains(prodRaw) ? productDisplayByLower[prodRaw] : nil

      let prioRaw = (raw.suggestedPriority ?? "").trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
      let validatedPriority = validPriorities.contains(prioRaw) ? prioRaw : nil

      let taskTitle = raw.suggestedTaskTitle?.trimmingCharacters(in: .whitespacesAndNewlines)
      let validReviewers: Set<String> = ["codex", "claude", "opencode", "grok-bot", "gemini"]
      let revRaw = (raw.suggestedReviewer ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
      let validatedReviewer = validReviewers.contains(revRaw) ? revRaw : nil

      results.append(
        TriageProposal(
          id: UUID().uuidString,
          signature: sig,
          kind: kind,
          title: String(cleanTitle.prefix(36)),
          reason: String(cleanReason.prefix(90)),
          targetIDs: validTargets,
          suggestedTaskTitle: (taskTitle?.isEmpty == false) ? taskTitle : nil,
          suggestedProduct: validatedProduct,
          suggestedPriority: validatedPriority,
          suggestedReviewer: validatedReviewer
        )
      )
      if results.count >= 5 { break }
    }
    return results
  }

  func extractNDJSONError(from raw: String) -> String? {
    for line in raw.split(whereSeparator: \.isNewline) {
      guard let data = line.data(using: .utf8),
        let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
      else { continue }
      let eventType = (obj["type"] as? String)?.lowercased() ?? ""
      if eventType == "error" || obj["error"] != nil {
        if let errDict = obj["error"] as? [String: Any] {
          if let errData = errDict["data"] as? [String: Any], let msg = errData["message"] as? String, !msg.isEmpty {
            return msg
          }
          if let msg = errDict["message"] as? String, !msg.isEmpty { return msg }
          if let name = errDict["name"] as? String, !name.isEmpty { return name }
        }
        if let msg = obj["error"] as? String, !msg.isEmpty { return msg }
        if let msg = obj["message"] as? String, !msg.isEmpty { return msg }
      }
    }
    return nil
  }

  /// Extracts assistant text from `opencode run --format json` NDJSON events,
  /// `claude -p --output-format json` wrapper, or plain text fallback.
  nonisolated static func stripANSICodes(_ text: String) -> String {
    text.replacingOccurrences(
      of: "\\u{001B}\\[[0-9;?]*[ -/]*[@-~]",
      with: "",
      options: .regularExpression
    )
  }

  func stripANSI(_ text: String) -> String {
    Self.stripANSICodes(text)
  }

  func extractAssistantText(from raw: String) -> String {
    let trimmed = stripANSI(raw).trimmingCharacters(in: .whitespacesAndNewlines)
    if let data = trimmed.data(using: .utf8),
      let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
    {
      if obj["proposals"] != nil { return trimmed }
      if let result = obj["result"] as? String { return result }
    }

    var chunks: [String] = []
    var sawNDJSON = false
    for line in trimmed.split(whereSeparator: \.isNewline) {
      guard let data = line.data(using: .utf8),
        let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
      else { continue }
      sawNDJSON = true
      let eventType = (obj["type"] as? String)?.lowercased() ?? ""
      // Skip reasoning/thinking/tool events so braces in thoughts never pollute JSON extraction
      if eventType == "reasoning" || eventType == "thinking" || eventType == "tool_use" || eventType == "tool_result" {
        continue
      }
      if let part = obj["part"] as? [String: Any] {
        let partType = (part["type"] as? String)?.lowercased() ?? ""
        if partType == "reasoning" || partType == "thinking" || partType == "tool" || partType == "step-start" || partType == "step-finish" {
          continue
        }
        if let text = part["text"] as? String, !text.isEmpty {
          chunks.append(text)
          continue
        }
      }
      if eventType == "text" || eventType == "assistant" || eventType.isEmpty {
        if let text = obj["text"] as? String, !text.isEmpty {
          chunks.append(text)
        } else if let delta = obj["delta"] as? String, !delta.isEmpty {
          chunks.append(delta)
        } else if let content = obj["content"] as? String, !content.isEmpty {
          chunks.append(content)
        }
      }
    }
    if !chunks.isEmpty { return chunks.joined() }
    return sawNDJSON ? "" : trimmed
  }

  private func decodeEnvelope(from text: String) -> RawTriageEnvelope? {
    let candidates = extractAllJSONObjects(from: text)
    // Prefer objects mentioning "proposals" first
    let ordered = candidates.filter { $0.contains("\"proposals\"") }
      + candidates.filter { !$0.contains("\"proposals\"") }
    for candidate in ordered {
      if let data = candidate.data(using: .utf8),
        let env = try? JSONDecoder().decode(RawTriageEnvelope.self, from: data)
      {
        return env
      }
    }
    return nil
  }

  func extractFirstJSONObject(from text: String) -> String? {
    extractAllJSONObjects(from: text).first
  }

  func extractAllJSONObjects(from text: String) -> [String] {
    var results: [String] = []
    var idx = text.startIndex
    while idx < text.endIndex {
      if text[idx] == "{" {
        var depth = 0
        var inString = false
        var escaped = false
        var cursor = idx
        var foundEnd: String.Index?
        while cursor < text.endIndex {
          let ch = text[cursor]
          if inString {
            if escaped {
              escaped = false
            } else if ch == "\\" {
              escaped = true
            } else if ch == "\"" {
              inString = false
            }
          } else {
            if ch == "\"" {
              inString = true
            } else if ch == "{" {
              depth += 1
            } else if ch == "}" {
              depth -= 1
              if depth == 0 {
                foundEnd = cursor
                break
              }
            }
          }
          cursor = text.index(after: cursor)
        }
        if let end = foundEnd {
          results.append(String(text[idx...end]))
          idx = text.index(after: end)
          continue
        }
      }
      idx = text.index(after: idx)
    }
    return results
  }

  // MARK: - Persistence Helpers

  private func loadPersistedCache() {
    guard let data = try? Data(contentsOf: cacheURL) else { return }
    let decoder = JSONDecoder()
    decoder.dateDecodingStrategy = .iso8601
    guard let decoded = try? decoder.decode(TriageCache.self, from: data) else { return }
    cache = decoded
    proposals = decoded.proposals.filter { !decoded.dismissedSignatures.contains($0.signature) }
    lastGeneratedAt = decoded.generatedAt
    lastProviderLabel = displayName(for: decoded.provider, model: decoded.model)
  }

  private func saveCache(_ value: TriageCache) {
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
    encoder.dateEncodingStrategy = .iso8601
    guard let data = try? encoder.encode(value) else { return }
    try? FileManager.default.createDirectory(at: runtimeDirectoryURL, withIntermediateDirectories: true)
    try? data.write(to: cacheURL, options: .atomic)
  }

  private func removeAfterApply(_ proposal: TriageProposal) {
    proposals.removeAll { $0.id == proposal.id }
    if var cached = cache {
      cached.proposals.removeAll { $0.id == proposal.id }
      cache = cached
      saveCache(cached)
    }
  }

  private func displayName(for provider: String, model: String) -> String {
    let shortModel = model.split(separator: "/").last.map(String.init) ?? model
    let base: String = {
      switch provider.lowercased() {
      case "openai_compatible": return "直连 API"
      case "claude", "claude-acp", "claude-code": return "Claude Code"
      case "codex": return "Codex"
      default: return "OpenCode"
      }
    }()
    return shortModel.isEmpty ? base : "\(base) · \(shortModel)"
  }
}
