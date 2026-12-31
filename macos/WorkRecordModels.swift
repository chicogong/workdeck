import Foundation

private let isoStyleWithFraction = Date.ISO8601FormatStyle(includingFractionalSeconds: true)
private let isoStyleNoFraction = Date.ISO8601FormatStyle(includingFractionalSeconds: false)
private final class WorkDateCache: @unchecked Sendable {
  private let lock = NSLock()
  private var cache: [String: Date] = [:]
  func parse(_ value: String) -> Date? {
    if value.isEmpty { return nil }
    lock.lock()
    if let hit = cache[value] {
      lock.unlock()
      return hit
    }
    lock.unlock()
    let style = value.contains(".") ? isoStyleWithFraction : isoStyleNoFraction
    guard let parsed = try? style.parse(value) else { return nil }
    lock.lock()
    if cache.count > 4096 { cache.removeAll(keepingCapacity: true) }
    cache[value] = parsed
    lock.unlock()
    return parsed
  }
}
private let workDateCache = WorkDateCache()

func workDate(_ value: String) -> Date? {
  workDateCache.parse(value)
}
private let workDisplayDateTimeFormatter: DateFormatter = {
  let f = DateFormatter()
  f.locale = Locale(identifier: "en_US_POSIX")
  f.dateFormat = "yyyy-MM-dd HH:mm"
  return f
}()
func workFormatDateTime(_ iso: String) -> String {
  if let d = workDate(iso) {
    return workDisplayDateTimeFormatter.string(from: d)
  }
  return String(iso.prefix(16)).replacingOccurrences(of: "T", with: " ")
}
func workRelativeTime(_ iso: String) -> String {
  guard let date = workDate(iso) else { return "" }
  let diff = max(0, Date().timeIntervalSince(date))
  let mins = Int(diff / 60)
  if mins < 1 { return "刚刚" }
  if mins < 60 { return "\(mins)分钟前" }
  let hrs = mins / 60
  if hrs < 24 { return "\(hrs)小时前" }
  let days = hrs / 24
  if days == 1 { return "昨天" }
  if days < 7 { return "\(days)天前" }
  return ""
}
func workFreshLevel(_ iso: String) -> Int {
  guard let date = workDate(iso) else { return 0 }
  let hrs = Date().timeIntervalSince(date) / 3600
  if hrs <= 6 { return 2 }
  if hrs <= 24 { return 1 }
  return 0
}

struct WorkEvent: Decodable, Equatable {
  let at, actor, action: String
  let note: String?
}
struct WorkCheck: Decodable, Equatable {
  let text: String
  let done: Bool
}
struct WorkComment: Decodable, Identifiable, Equatable {
  let id: String
  let at: String
  let actor: String
  let state: String?
  let kind: String?
  let body: String
}
struct WorkRecord: Decodable, Identifiable, Equatable {
  let id, title, state, body, created, updated: String
  let revision: Int
  let order: Int?
  let product, priority, kind, doc, reporter, sourceChannel, reviewer, verifier, issueURL, owner,
    sessionRef, assignee, plan, report, evidence, steps, issues, planBy, reportBy: String?
  let suggestionState, decisionReason, supersededBy, suggestedHarness, suggestedModel, suggestedBot,
    suggestReason, discoveryMode: String?
  let scheduleMode, scheduleSpec, timezone, missPolicy, scheduleTarget, dispatchMode, hostTag,
    nextRunAt, lastRunAt, lastPeriodKey, activeInstanceID, scheduleID, periodKey: String?
  let noticeKey, severity, sourceKind, firstSeenAt, lastSeenAt, resolvedAt, snoozedUntil,
    notifiedAt: String?
  let occurrences, failureThreshold: Int?
  let autoReady: Bool?
  let verify: Bool?
  let review, approved: Bool?
  let needDecision: Bool?
  let lastPoll: String?
  let url, shape, blueprint, nextStep, target: String?
  let repos, source, dependsOn, convertedTo: [String]?
  let checks: [WorkCheck]?
  let history: [WorkEvent]?
  let tags: [String]?
  let category: String?
  let score: Int?
  let comments: [WorkComment]?
  enum CodingKeys: String, CodingKey {
    case id, title, state, body, created, updated, revision, order
    case product, priority, kind, doc, reporter, reviewer, verifier, owner, assignee, plan, report,
      evidence, steps, issues, planBy, reportBy
    case lastPoll, url, shape, blueprint, nextStep, target, repos, source, checks, history, tags,
      category, score, comments
    case timezone, severity, occurrences, verify, review, approved
    case sourceChannel = "source_channel"
    case issueURL = "issue_url"
    case sessionRef = "session_ref"
    case needDecision = "need_decision"
    case dependsOn = "depends_on"
    case suggestionState = "suggestion_state"
    case decisionReason = "decision_reason"
    case supersededBy = "superseded_by"
    case convertedTo = "converted_to"
    case suggestedHarness = "suggested_harness"
    case suggestedModel = "suggested_model"
    case suggestedBot = "suggested_bot"
    case suggestReason = "suggest_reason"
    case discoveryMode = "discovery_mode"
    case scheduleMode = "schedule_mode"
    case scheduleSpec = "schedule_spec"
    case missPolicy = "miss_policy"
    case scheduleTarget = "schedule_target"
    case dispatchMode = "dispatch_mode"
    case hostTag = "host_tag"
    case autoReady = "auto_ready"
    case nextRunAt = "next_run_at"
    case lastRunAt = "last_run_at"
    case lastPeriodKey = "last_period_key"
    case activeInstanceID = "active_instance_id"
    case scheduleID = "schedule_id"
    case periodKey = "period_key"
    case noticeKey = "notice_key"
    case sourceKind = "source_kind"
    case failureThreshold = "failure_threshold"
    case firstSeenAt = "first_seen_at"
    case lastSeenAt = "last_seen_at"
    case resolvedAt = "resolved_at"
    case snoozedUntil = "snoozed_until"
    case notifiedAt = "notified_at"
  }
  var isIdea: Bool { id.hasPrefix("IDEA-") }
  var isTodo: Bool { id.hasPrefix("TODO-") }
  var isTask: Bool { id.hasPrefix("TASK-") }
  var isSchedule: Bool { id.hasPrefix("SCHED-") }
  var isNotice: Bool { id.hasPrefix("NOTICE-") }
  var normalizedDiscoveryMode: String {
    (discoveryMode ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
  }
  var isProactive: Bool { normalizedDiscoveryMode == "proactive" }
  var discoveryModeLabel: String? {
    switch normalizedDiscoveryMode {
    case "proactive": return "✦ 主动发现"
    case "reactive": return "被动触发"
    case "user": return "用户提出"
    default: return nil
    }
  }
  var normalizedSeverity: String {
    switch (severity ?? "info").lowercased() {
    case "critical": return "critical"
    case "warn", "warning": return "warn"
    default: return "info"
    }
  }
  var severityRank: Int {
    switch normalizedSeverity {
    case "critical": return 3
    case "warn": return 2
    default: return 1
    }
  }
  var severityLabel: String {
    switch normalizedSeverity {
    case "critical": return "CRITICAL"
    case "warn": return "WARN"
    default: return "INFO"
    }
  }
  var needsVerify: Bool { verify ?? false }
  var isSuggestion: Bool { isIdea && kind == "suggestion" }
  var isUrgentDecision: Bool { isTask && (state == "blocked" || needDecision == true) }
  var kindLabel: String? {
    switch kind {
    case "bug": return "Bug"
    case "feature": return "需求"
    case "decision": return "决策"
    case "chore": return "杂项"
    case "suggestion": return "建议"
    default: return nil
    }
  }
  var suggestionStateLabel: String? {
    guard isSuggestion else { return nil }
    switch suggestionState {
    case "pending": return "待看"
    case "adopted": return "已采纳"
    case "declined": return "未采纳"
    default: return nil
    }
  }
  var suggestedSummary: String? {
    let parts = [suggestedHarness, suggestedModel, suggestedBot].compactMap { v -> String? in
      guard let v, !v.isEmpty else { return nil }
      return v
    }
    return parts.isEmpty ? nil : parts.joined(separator: " / ")
  }
  var stateName: String { stateNames[state] ?? state }
  var completedActor: String? {
    guard state == "completed" || state == "done" else { return nil }
    if let e = (history ?? []).last(where: {
      $0.action == "accept" || $0.action == "complete"
        || ($0.action == "todo.set" && ($0.note ?? "").hasPrefix("completed"))
    }), !e.actor.isEmpty {
      return e.actor
    }
    return reportBy ?? history?.last?.actor
  }
  var parsedMeta: (title: String, priority: String?, product: String?) {
    var displayTitle = title
    var displayPriority = priority
    var displayProduct = product
    if isTodo || isIdea || isTask || isSchedule {
      for _ in 0..<3 {
        let open: Character? = displayTitle.first == "[" ? "[" : displayTitle.first == "【" ? "【" : nil
        let closeChar: Character? = open == "[" ? "]" : open == "【" ? "】" : nil
        guard let closeChar,
          let closeIdx = displayTitle.firstIndex(of: closeChar),
          closeIdx > displayTitle.startIndex
        else { break }
        let token = String(displayTitle[displayTitle.index(after: displayTitle.startIndex)..<closeIdx])
          .trimmingCharacters(in: .whitespaces)
        let rest = String(displayTitle[displayTitle.index(after: closeIdx)...])
          .trimmingCharacters(in: .whitespaces)
        guard !token.isEmpty, !rest.isEmpty else { break }
        let upper = token.uppercased()
        if ["P0", "P1", "P2", "P3", "P4"].contains(upper) {
          if displayPriority == nil || displayPriority!.isEmpty {
            displayPriority = upper
          }
          displayTitle = rest
        } else if token.count <= 24 {
          let isLowerSlug = isValidLowerSlug(token)
          if displayProduct == nil || displayProduct!.isEmpty {
            displayProduct = token
            displayTitle = rest
          } else if token.caseInsensitiveCompare(displayProduct!) == .orderedSame
            || token.lowercased().hasPrefix(displayProduct!.lowercased() + "-")
            || isLowerSlug
          {
            displayTitle = rest
          } else {
            break
          }
        } else {
          break
        }
      }
    }
    return (displayTitle, displayPriority, displayProduct)
  }
}
let stateNames = [
  "review": "待审方案", "verify": "待验收", "backlog": "待安排", "ready": "待领取", "doing": "执行中",
  "blocked": "受阻", "done": "已验收", "todo": "个人待办", "completed": "已完成", "canceled": "已取消",
  "inbox": "待整理", "organized": "已整理", "resource": "资源",
  "active": "启用中", "paused": "已暂停", "archived": "已归档",
  "open": "待处理", "snoozed": "已静默", "resolved": "已解决", "promoted": "已升级",
]
let eventNames = [
  "progress": "更新进度", "claim": "领取", "report": "提交交付", "plan": "提交方案", "approve": "批准方案",
  "ready": "开放领取", "check": "核验", "accept": "验收", "auto-done": "免验完成", "cancel": "取消任务", "reopen": "退回", "block": "受阻", "create": "建立任务",
  "release": "释放任务", "delegate": "委派验收", "capture": "记录", "reclaim": "收回", "link": "关联想法",
  "update": "调整任务", "todo.set": "更新状态", "todo.update": "更新待办",
  "inbox.adopt": "采纳建议", "inbox.decline": "不采纳建议", "supersede": "替代",
  "notice.open": "触发信号", "notice.seen": "复现信号", "notice.snooze": "静默信号",
  "notice.resolve": "解决信号", "notice.dismiss": "忽略信号", "notice.promote": "升级为待办",
]
enum LibraryTier: String, CaseIterable, Identifiable {
  case active, snapshot, all
  var id: String { rawValue }
}
struct ProductInfo: Decodable, Equatable {
  var name, summary: String
  var kind: String? = nil
  var shape, stage, gate, asOf, repo, guide, url, blueprint, nextStep: String?
  var repos: [String]?
  var paths: [String] {
    var seen = Set<String>()
    return ([repo].compactMap { $0 } + (repos ?? [])).filter { seen.insert($0).inserted }
  }
}
struct GuideInfo: Decodable, Equatable {
  let path, title, category: String
  var tier: String? = nil
  var product: String? = nil
  var updated: String? = nil
  var normalizedTier: String {
    let t = (tier ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    return t.isEmpty ? "active" : t
  }
}
struct RepoInfo: Decodable, Equatable {
  let name, path: String
  let purpose, remote: String?
}
struct LegacyInfo: Decodable, Equatable { let title, state, next: String }
struct DirectoryInfo: Decodable {
  var products: [ProductInfo] = []
  var resources: [GuideInfo] = []
  var repos: [RepoInfo] = []
  var legacy: [LegacyInfo] = []
}
struct Brief: Decodable {
  let snapshot: String
  let catalogStamp: String?
  let memoriesStamp: String?
  let records: [WorkRecord]?
  let openNotices: [WorkRecord]?
  enum CodingKeys: String, CodingKey {
    case snapshot, catalogStamp, memoriesStamp, records
    case openNotices = "open_notices"
  }
}
struct SkillInfo: Decodable, Identifiable {
  let name, scope: String
  let matches: Bool
  let path: String?
  let canUninstall: Bool?
  var id: String { name }
  enum CodingKeys: String, CodingKey {
    case name, scope, matches, path
    case canUninstall = "can_uninstall"
  }
}
struct MemoryLinkInfo: Decodable, Identifiable, Equatable {
  let id, title, domain, sourceType, injectMode: String
  let path, url, summary, resolvedPath: String?
  let exists: Bool
  enum CodingKeys: String, CodingKey {
    case id, title, domain, path, url, summary, exists
    case sourceType = "source_type"
    case injectMode = "inject_mode"
    case resolvedPath = "resolved_path"
  }
}
struct MemoryListResponse: Decodable {
  let links: [MemoryLinkInfo]
  let inboxCount: Int
  enum CodingKeys: String, CodingKey {
    case links
    case inboxCount = "inbox_count"
  }
}
struct MemoryShowResponse: Decodable {
  let link: MemoryLinkInfo
  let body: String
  let exists: Bool
}
struct MemoryAssembleResponse: Decodable {
  let count: Int
  let text: String
}
struct MemoryInboxResponse: Decodable {
  let inboxCount: Int
  let body: String
  enum CodingKeys: String, CodingKey {
    case body
    case inboxCount = "inbox_count"
  }
}

struct PanelRoute: Hashable {
  let action, argument: String
  init(_ action: String, _ argument: String = "") {
    self.action = action
    self.argument = argument
  }
}
struct TrayRow: Equatable {
  let id, title, subtitle, symbol: String
  var section = false
  var state = ""
  var priority: String? = nil
  var revision = 0
  var freshLevel = 0
}
struct SyncAutoResult: Decodable {
  let committed, pulled, pushed: Bool
  let summary, commitSubject, message, status: String?
  let skippedAttachments: [String]?
  enum CodingKeys: String, CodingKey {
    case committed, pulled, pushed, summary, message, status
    case commitSubject = "commit_subject"
    case skippedAttachments = "skipped_attachments"
  }
}
struct SyncAutoPullResult: Decodable, Equatable {
  let status: String
  let pulled: Bool
  let dirty: Int?
  let message: String?
}
struct SyncInfo: Decodable {
  let git: Bool
  let branch: String?
  let remoteName: String?
  let remoteURL: String?
  let webURL: String?
  let githubOwner: String?
  let hasUpstream: Bool?
  let dirty: Int?
  enum CodingKeys: String, CodingKey {
    case git, branch, dirty
    case remoteName = "remote_name"
    case remoteURL = "remote_url"
    case webURL = "web_url"
    case githubOwner = "github_owner"
    case hasUpstream = "has_upstream"
  }
}

struct SyncHistoryFileChange: Decodable, Identifiable, Equatable {
  let status: String
  let path: String
  var id: String { "\(status):\(path)" }
}

struct SyncHistoryCommit: Decodable, Identifiable, Equatable {
  let sha: String
  let shortSHA: String
  let subject: String
  let displayTitle: String
  let body: String?
  let outcome: [String]?
  let authorName: String
  let authorEmail: String
  let actor: String
  let coAuthors: [String]?
  let committedAt: String
  let action: String?
  let product: String?
  let recordIDs: [String]?
  let deepLink: String?
  let webURL: String?
  let structured: Bool
  let pushed: Bool
  let files: [SyncHistoryFileChange]?
  var id: String { sha }
  enum CodingKeys: String, CodingKey {
    case sha, subject, body, outcome, actor, action, product, structured, pushed, files
    case shortSHA = "short_sha"
    case displayTitle = "display_title"
    case authorName = "author_name"
    case authorEmail = "author_email"
    case coAuthors = "co_authors"
    case committedAt = "committed_at"
    case recordIDs = "record_ids"
    case deepLink = "deep_link"
    case webURL = "web_url"
  }
}

struct SyncHistoryActorStat: Decodable, Identifiable, Equatable {
  let actor: String
  let count: Int
  let lastAt: String
  let products: [String]?
  var id: String { actor }
  enum CodingKeys: String, CodingKey {
    case actor, count, products
    case lastAt = "last_at"
  }
}

struct ScheduleTickResult: Decodable {
  let triggered: Int
  let syncError: String?
  let hostSkipped: [String]?
  enum CodingKeys: String, CodingKey {
    case triggered
    case syncError = "sync_error"
    case hostSkipped = "host_skipped"
  }
}

struct SyncPreview: Decodable {
  let token: String
  let preview: String
}

struct SyncSnapshot: Decodable, Equatable {
  let dirty: Int
  let behind: Int
  let hasUpstream: Bool?
  let lastChecked: String?
  let checkFailed: Bool?
  let lastPushError: String?
  enum CodingKeys: String, CodingKey {
    case dirty, behind
    case hasUpstream = "has_upstream"
    case lastChecked = "last_checked"
    case checkFailed = "check_failed"
    case lastPushError = "last_push_error"
  }
}

struct SyncHistoryResponse: Decodable, Equatable {
  let sync: SyncSnapshot?
  let hookMessage: String?
  let branch: String
  let webURL: String?
  let githubOwner: String?
  let aheadCount: Int
  let hookInstalled: Bool
  let hookManaged: Bool
  let totalCommits: Int
  let structuredCount: Int
  let legacyCount: Int
  let actors: [SyncHistoryActorStat]
  let commits: [SyncHistoryCommit]
  enum CodingKeys: String, CodingKey {
    case branch, actors, commits, sync
    case hookMessage = "hook_message"
    case webURL = "web_url"
    case githubOwner = "github_owner"
    case aheadCount = "ahead_count"
    case hookInstalled = "hook_installed"
    case hookManaged = "hook_managed"
    case totalCommits = "total_commits"
    case structuredCount = "structured_count"
    case legacyCount = "legacy_count"
  }
}
func isValidLowerSlug(_ s: String) -> Bool {
  let utf8 = s.utf8
  guard let first = utf8.first, utf8.count <= 24 else { return false }
  guard (first >= 97 && first <= 122) || (first >= 48 && first <= 57) else { return false }
  for b in utf8.dropFirst() {
    let ok =
      (b >= 97 && b <= 122)
      || (b >= 48 && b <= 57)
      || b == 46
      || b == 95
      || b == 45
    if !ok { return false }
  }
  return true
}

func normalizeEscapedNewlines(_ raw: String) -> String {
  guard raw.contains("\\n") else { return raw }
  var out = ""
  out.reserveCapacity(raw.count)
  let chars = Array(raw)
  let n = chars.count
  var i = 0
  var inFence = false
  var inInlineCode = false
  while i < n {
    if !inInlineCode && i + 2 < n && chars[i] == "`" && chars[i + 1] == "`" && chars[i + 2] == "`" {
      inFence.toggle()
      out.append("```")
      i += 3
      continue
    }
    if !inFence && chars[i] == "`" {
      inInlineCode.toggle()
      out.append("`")
      i += 1
      continue
    }
    if !inFence && !inInlineCode && chars[i] == "\\" {
      if i + 1 < n && chars[i + 1] == "\\" {
        out.append("\\\\")
        i += 2
        continue
      }
      if i + 3 < n && chars[i + 1] == "r" && chars[i + 2] == "\\" && chars[i + 3] == "n" {
        out.append("\n")
        i += 4
        continue
      }
      if i + 1 < n && chars[i + 1] == "n" {
        out.append("\n")
        i += 2
        continue
      }
    }
    out.append(chars[i])
    i += 1
  }
  return out
}

enum WorkflowStage: String, CaseIterable, Identifiable {
  case todo = "待办"
  case inbox = "收集"
  case confirm = "待确认"
  case active = "进行中"
  case done = "已完成"
  var id: String { rawValue }
  var isConditional: Bool { self == .active }
  func matches(_ r: WorkRecord) -> Bool {
    switch self {
    case .todo: return r.isTodo && r.state == "todo"
    case .inbox: return r.state == "inbox"
    case .confirm: return r.isTask && (["verify", "blocked", "review"].contains(r.state) || r.needDecision == true)
    case .active: return r.isTask && ["backlog", "ready", "doing"].contains(r.state)
    case .done: return ["done", "completed"].contains(r.state)
    }
  }
}
enum AppLanguage: String, CaseIterable, Identifiable {
  case zh = "zh"
  case en = "en"
  var id: String { rawValue }
  var displayName: String { self == .zh ? "简体中文" : "English" }
}
struct ScheduleRuntime {
  let open: Bool
  let isExecuting: Bool
  let agent: String?
  let instance: WorkRecord?
  let badge: String
}
enum DeskArea: String {
  static let workspaceAreas: [Self] = [.board, .tray, .schedules, .products, .library]
  case agent = "协作"
  case settings = "工作区设置"
  case history = "提交历史"
  case board = "大盘"
  case tray = "工作台"
  case schedules = "周期任务"
  case products = "产品"
  case library = "资料库"
}
let staleDoingThreshold: TimeInterval = 24 * 60 * 60

extension WorkRecord {
  var isStaleDoing: Bool {
    guard (isTask && state == "doing") || (isTodo && state == "todo") else { return false }
    guard let ts = workDate(updated) else { return false }
    return Date().timeIntervalSince(ts) > staleDoingThreshold
  }
  var canReportAsHuman: Bool { owner == "human" && isReadyToVerify }
  var isReadyToVerify: Bool {
    if review == true && approved != true { return false }
    guard isTask, state == "doing", let checks, !checks.isEmpty else { return false }
    return checks.allSatisfy(\.done)
  }
}

struct AgentInfo: Identifiable {
  let id: String
  var active: [WorkRecord] = []
  var recent: [(WorkRecord, WorkEvent)] = []
  var freshActive: [WorkRecord] { active.filter { !$0.isStaleDoing } }
  var staleActive: [WorkRecord] { active.filter { $0.isStaleDoing } }
  var hasFreshActive: Bool { !freshActive.isEmpty }
  var isStaleOnly: Bool { freshActive.isEmpty && !staleActive.isEmpty }
}

func sortedOpenNotices(_ notices: [WorkRecord]) -> [WorkRecord] {
  notices.sorted { a, b in
    if a.severityRank != b.severityRank { return a.severityRank > b.severityRank }
    if a.updated != b.updated { return a.updated > b.updated }
    return a.id < b.id
  }
}


struct AgentOpenResult: Decodable {
  let opened: Bool?
  let copied: Bool?
  let host: String?
  let resumed: Bool?
  let sessionRef: String?
  enum CodingKeys: String, CodingKey {
    case opened, copied, host, resumed
    case sessionRef = "session_ref"
  }
}

func inferredAgentHost(for name: String, linked: Bool) -> String {
  if linked { return "linked" }
  let lower = name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
  if lower.contains("cursor") { return "cursor" }
  if lower.contains("claude") { return "claude" }
  if lower.contains("gemini") { return "gemini" }
  if lower.contains("chatgpt") || lower.contains("gpt") { return "chatgpt" }
  if lower.contains("orca") { return "orca" }
  if lower.contains("t3code") || lower.contains("t3-code") || lower.contains("t3 code") {
    return "t3code"
  }
  return "codex"
}

func agentHostLabel(_ host: String) -> String {
  switch host {
  case "linked": return "已关联"
  case "cursor": return "Cursor"
  case "codex": return "Codex"
  case "claude": return "Claude"
  case "gemini": return "Gemini"
  case "chatgpt": return "ChatGPT"
  case "orca": return "Orca Worktree"
  case "t3code": return "T3 Code"
  default: return host
  }
}
