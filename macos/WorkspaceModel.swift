import AppKit
import SwiftUI
import UserNotifications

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
struct WorkRecord: Decodable, Identifiable, Equatable {
  let id, title, state, body, created, updated: String
  let revision: Int
  let order: Int?
  let product, priority, kind, doc, reporter, sourceChannel, reviewer, verifier, issueURL, owner,
    sessionRef, assignee, plan, report, evidence, steps, issues, planBy, reportBy: String?
  let suggestionState, decisionReason, supersededBy, suggestedHarness, suggestedModel, suggestedBot,
    suggestReason: String?
  let scheduleMode, scheduleSpec, timezone, missPolicy, scheduleTarget, dispatchMode, hostTag,
    nextRunAt, lastRunAt, lastPeriodKey, activeInstanceID, scheduleID, periodKey: String?
  let noticeKey, severity, sourceKind, firstSeenAt, lastSeenAt, resolvedAt, snoozedUntil,
    notifiedAt: String?
  let occurrences, failureThreshold: Int?
  let autoReady: Bool?
  let verify: Bool?
  let needDecision: Bool?
  let lastPoll: String?
  let url, shape, blueprint, nextStep, target: String?
  let repos, source, dependsOn, convertedTo: [String]?
  let checks: [WorkCheck]?
  let history: [WorkEvent]?
  enum CodingKeys: String, CodingKey {
    case id, title, state, body, created, updated, revision, order
    case product, priority, kind, doc, reporter, reviewer, verifier, owner, assignee, plan, report,
      evidence, steps, issues, planBy, reportBy
    case lastPoll, url, shape, blueprint, nextStep, target, repos, source, checks, history
    case timezone, severity, occurrences, verify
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
    if isTodo || isIdea {
      for _ in 0..<2 {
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
        if (displayPriority == nil || displayPriority!.isEmpty),
          ["P0", "P1", "P2", "P3", "P4"].contains(upper)
        {
          displayPriority = upper
          displayTitle = rest
        } else if (displayProduct == nil || displayProduct!.isEmpty), token.count <= 16 {
          displayProduct = token
          displayTitle = rest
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
struct ProductInfo: Decodable, Equatable {
  var name, summary: String
  var shape, stage, gate, asOf, repo, guide, url, blueprint, nextStep: String?
  var repos: [String]?
  var paths: [String] {
    var seen = Set<String>()
    return ([repo].compactMap { $0 } + (repos ?? [])).filter { seen.insert($0).inserted }
  }
}
struct GuideInfo: Decodable, Equatable { let path, title, category: String }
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
struct WorkspaceAPI {
  let endpoint: URL
  func request(_ action: String, _ fields: [String: Any] = [:]) async throws -> Data {
    guard let token = endpoint.fragment, let url = URL(string: "/api", relativeTo: endpoint) else {
      throw URLError(.badURL)
    }
    var req = URLRequest(url: url)
    req.httpMethod = "POST"
    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    req.setValue(token, forHTTPHeaderField: "X-WorkDeck")
    req.httpBody = try JSONSerialization.data(
      withJSONObject: fields.merging(["action": action]) { _, new in new })
    let (data, response) = try await URLSession.shared.data(for: req)
    guard (response as? HTTPURLResponse)?.statusCode == 200 else {
      let reason = (try? JSONDecoder().decode([String: String].self, from: data))?["error"]
      throw NSError(
        domain: "WorkDeck", code: 1, userInfo: [NSLocalizedDescriptionKey: reason ?? "工作区连接失败"])
    }
    return data
  }
  func get<T: Decodable>(_ type: T.Type, _ action: String, _ fields: [String: Any] = [:])
    async throws -> T
  {
    let data = try await request(action, fields)
    return try await Task.detached(priority: .userInitiated) {
      try JSONDecoder().decode(type, from: data)
    }.value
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
  let summary, message, status: String?
  let skippedAttachments: [String]?
  enum CodingKeys: String, CodingKey {
    case committed, pulled, pushed, summary, message, status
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
  let hasUpstream: Bool?
  let dirty: Int?
  enum CodingKeys: String, CodingKey {
    case git, branch, dirty
    case remoteName = "remote_name"
    case remoteURL = "remote_url"
    case webURL = "web_url"
    case hasUpstream = "has_upstream"
  }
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
  var isReadyToVerify: Bool {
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

@MainActor final class WorkspaceModel: ObservableObject {
  let api: WorkspaceAPI
  let root, directory: URL
  let coordinator: CoordinatorChat
  let chooseRoot: () -> Void
  private struct RowsCacheKey: Equatable {
    let recordsVersion: Int
    let catalogVersion: Int
    let area: DeskArea
    let agentName: String
    let search: String
    let includeRepos: Bool
    let workflowStage: WorkflowStage
  }
  private var recordsVersion = 0
  private var catalogVersion = 0
  private var rowsCacheKey: RowsCacheKey?
  private var cachedRows: [TrayRow] = []
  private var experienceCache: [String: (Int, [ExperienceAction])] = [:]
  private var previousStates: [String: String]?
  @Published private(set) var agentName = "coordinator"
  @Published private(set) var records: [WorkRecord] = [] {
    didSet {
      recordsVersion += 1
      agents = agentActivity()
      recentDeliveryCount = computeRecentDeliveryCount()
      updateDockBadge()
      dispatchNotificationsIfNeeded()
    }
  }
  private(set) var agents: [AgentInfo] = []
  private(set) var recentDeliveryCount = 0
  @Published private(set) var openNotices: [WorkRecord] = []
  @Published private(set) var memoriesStamp = ""
  @Published var catalog = DirectoryInfo() {
    didSet { catalogVersion += 1 }
  }
  @Published var skills: [SkillInfo] = []
  @Published var area: DeskArea = .board
  @Published var selected: String?
  @Published var route: PanelRoute?
  @Published var search = ""
  @Published var draft = ""
  @Published var captureTodo = false
  @Published var includeRepos = false
  @Published var workflowStage: WorkflowStage = .todo
  @Published var message = ""
  @Published var busy = false
  @Published private(set) var inFlightIDs: Set<String> = []
  @Published private(set) var optimisticStates: [String: String] = [:]
  @Published var syncing = false
  @Published var syncProgress: Double = 0
  @Published var syncStep = ""
  @Published var syncDetail = ""
  @Published var syncError = ""
  func isInFlight(_ id: String) -> Bool { inFlightIDs.contains(id) }
  func effectiveState(_ r: WorkRecord) -> String { optimisticStates[r.id] ?? r.state }
  func completedActor(for r: WorkRecord) -> String? {
    let current = effectiveState(r)
    guard current == "completed" || current == "done" else { return nil }
    if optimisticStates[r.id] == current { return "human" }
    return r.completedActor
  }
  @Published var syncAvailable = false
  @Published var syncBranch = ""
  @Published var syncRemoteURL = ""
  @Published var syncWebURL = ""
  @Published var syncHasUpstream = false
  @Published var autoPullEnabled: Bool = UserDefaults.standard.bool(forKey: "workdeck.autoPullEnabled") {
    didSet {
      UserDefaults.standard.set(autoPullEnabled, forKey: "workdeck.autoPullEnabled")
      if autoPullEnabled {
        Task { await self.autoPullIfEnabled(reason: "toggle") }
      } else {
        autoPullNotice = ""
        lastAutoPullNotifiedStatus = ""
      }
    }
  }
  @Published var autoPullNotice = ""
  private var autoPulling = false
  private var lastAutoPullCheckAt: Date = .distantPast
  private var lastAutoPullNotifiedStatus = ""
  var syncHelpText: String {
    if !syncAvailable {
      return "点击原地开启 Git 同步结构（只补不盖，不丢已有记录）"
    }
    let target = syncWebURL.isEmpty ? syncRemoteURL : syncWebURL
    let branchPart = syncBranch.isEmpty ? "" : "（分支 \(syncBranch)）"
    if !target.isEmpty {
      return "一键同步工作区至 \(target)\(branchPart)"
    }
    return "当前仅本地 Git\(branchPart)，点击可做本地快照；到「工作区设置 → 目录与同步」可绑定远端仓库"
  }
  @Published var language: AppLanguage = {
    let raw = UserDefaults.standard.string(forKey: "workdeck.lang") ?? "zh"
    return AppLanguage(rawValue: raw) ?? .zh
  }() {
    didSet {
      UserDefaults.standard.set(language.rawValue, forKey: "workdeck.lang")
      recordsVersion += 1
    }
  }
  func L(_ zh: String, _ en: String) -> String { language == .en ? en : zh }
  func areaTitle(_ a: DeskArea) -> String {
    guard language == .en else { return a.rawValue }
    switch a {
    case .agent: return "Agents"
    case .settings: return "Settings"
    case .board: return "Board"
    case .tray: return "Desk"
    case .schedules: return "Schedules"
    case .products: return "Products"
    case .library: return "Library"
    }
  }
  func stageTitle(_ s: WorkflowStage) -> String {
    guard language == .en else { return s.rawValue }
    switch s {
    case .todo: return "TODOs"
    case .inbox: return "Inbox"
    case .confirm: return "Confirm"
    case .active: return "Active"
    case .done: return "Done"
    }
  }
  func scheduleRuntime(for r: WorkRecord) -> ScheduleRuntime {
    let inst = r.activeInstanceID.flatMap { aid in records.first(where: { $0.id == aid }) }
    let isOpen = inst != nil && !["completed", "canceled", "done"].contains(inst!.state)
    let agent: String? = isOpen ? ([inst?.owner, inst?.assignee].compactMap { $0 }.first { !$0.isEmpty }) : nil
    let executing = isOpen && (["doing", "review", "verify"].contains(inst!.state) || (inst!.isTodo && agent != nil))
    let badge: String
    if isOpen, let agent {
      badge = executing ? L("● 运行中 · \(agent)", "● Running · \(agent)") : L("Agent 认领 · \(agent)", "Claimed · \(agent)")
    } else if isOpen, let inst {
      badge = inst.isTask ? L("运行中 · 待认领", "Open · Unclaimed") : L("运行中 · 待办", "Open TODO")
    } else if r.state == "active" {
      badge = L("未运行", "Idle")
    } else if r.state == "paused" {
      badge = L("已暂停", "Paused")
    } else {
      badge = L("已归档", "Archived")
    }
    return ScheduleRuntime(open: isOpen, isExecuting: executing, agent: agent, instance: isOpen ? inst : nil, badge: badge)
  }
  var runningScheduleCount: Int {
    records.filter { $0.isSchedule && $0.state == "active" && scheduleRuntime(for: $0).open }.count
  }
  func runSchedule(_ r: WorkRecord) {
    act("schedule.run", r)
    notify(L("已触发立即运行：\(r.title)", "Started run: \(r.title)"))
  }
  func tickSchedules() {
    guard !busy else { return }
    busy = true
    Task {
      defer { busy = false }
      do {
        _ = try await api.request("schedule.tick", ["actor": "human"])
        await refresh()
        notify(L("已检查并触发到期周期任务", "Checked and triggered due schedules"))
      } catch { notify(error.localizedDescription) }
    }
  }
  @Published var notifyEnabled: Bool = {
    if UserDefaults.standard.object(forKey: "workdeck.notifyEnabled") == nil { return true }
    return UserDefaults.standard.bool(forKey: "workdeck.notifyEnabled")
  }() {
    didSet { UserDefaults.standard.set(notifyEnabled, forKey: "workdeck.notifyEnabled") }
  }
  @Published var notifyOnVerify: Bool = UserDefaults.standard.bool(forKey: "workdeck.notifyOnVerify") {
    didSet { UserDefaults.standard.set(notifyOnVerify, forKey: "workdeck.notifyOnVerify") }
  }
  @Published private(set) var notificationAuthStatus = ""
  @Published var captureFocus = 0
  private var snapshot = ""
  private var lastCatalogStamp: String?
  private var fetchSerial = 0
  private var messageSerial = 0
  init(endpoint: URL, location: WorkspaceLocation, chooseRoot: @escaping () -> Void) {
    api = WorkspaceAPI(endpoint: endpoint)
    directory = URL(fileURLWithPath: location.data)
    root = URL(fileURLWithPath: location.root)
    coordinator = CoordinatorChat(directory: directory, root: root)
    self.chooseRoot = chooseRoot
  }

  private func computeRecentDeliveryCount() -> Int {
    let start = Calendar.current.startOfDay(for: Date())
    let since = Calendar.current.date(byAdding: .day, value: -6, to: start) ?? start
    return records.filter { r in
      if r.isTask {
        return (r.history ?? []).contains { e in
          ["report", "accept"].contains(e.action) && (workDate(e.at) ?? .distantPast) >= since
        }
      }
      if r.isTodo && r.state == "completed" {
        return (r.history ?? []).contains { e in
          (e.action == "complete" || (e.action == "todo.set" && (e.note ?? "").hasPrefix("completed")))
            && (workDate(e.at) ?? .distantPast) >= since
        }
      }
      return false
    }.count
  }
  var pendingAttentionCount: Int {
    records.filter { $0.isTask && (["verify", "review", "blocked"].contains($0.state) || $0.needDecision == true) }.count
  }
  func stageCount(_ stage: WorkflowStage) -> Int {
    records.filter { stage.matches($0) }.count
  }
  func experienceActions(for r: WorkRecord) -> [ExperienceAction] {
    if let cached = experienceCache[r.id], cached.0 == r.revision { return cached.1 }
    let actions = extractExperienceActions(for: r, workspaceRoot: root)
    experienceCache[r.id] = (r.revision, actions)
    return actions
  }
  private func updateDockBadge() {
    let pending = pendingAttentionCount
    NSApp?.dockTile.badgeLabel = pending > 0 ? String(pending) : nil
  }
  private func dispatchNotificationsIfNeeded() {
    let currentStates = Dictionary(uniqueKeysWithValues: records.map { ($0.id, $0.state) })
    defer { previousStates = currentStates }
    guard let prev = previousStates, notifyEnabled, Bundle.main.bundleIdentifier != nil else {
      return
    }
    let candidates = detectNotificationCandidates(
      previousStates: prev,
      records: records,
      notifyOnVerify: notifyOnVerify
    )
    guard !candidates.isEmpty else { return }
    let center = UNUserNotificationCenter.current()
    let appActive = NSApp?.isActive == true
    for item in candidates {
      if appActive && selected == item.recordID { continue }
      let content = UNMutableNotificationContent()
      content.title = item.title
      content.body = item.body
      content.sound = .default
      content.userInfo = ["recordID": item.recordID]
      let req = UNNotificationRequest(
        identifier: "workdeck-" + item.recordID + "-" + String(Date().timeIntervalSince1970),
        content: content,
        trigger: nil
      )
      center.add(req, withCompletionHandler: nil)
    }
  }
  func sendTestNativeNotification() {
    guard Bundle.main.bundleIdentifier != nil else {
      notificationAuthStatus = "当前为开发运行态，请从 /Applications/WorkDeck.app 启动后测试原生通知。"
      return
    }
    Task { @MainActor [weak self] in
      guard let self else { return }
      let center = UNUserNotificationCenter.current()
      let settings = await center.notificationSettings()
      switch settings.authorizationStatus {
      case .denied:
        self.notificationAuthStatus = "系统已禁用 WorkDeck 通知权限，请在「系统设置 → 通知 → WorkDeck」开启。"
        return
      case .notDetermined:
        let granted = (try? await center.requestAuthorization(options: [.alert, .sound, .badge])) ?? false
        if !granted {
          self.notificationAuthStatus = "未授予通知权限，可在「系统设置 → 通知 → WorkDeck」中开启。"
          return
        }
      default:
        break
      }
      let content = UNMutableNotificationContent()
      content.title = "WorkDeck 原生通知测试"
      content.body = "通知由 WorkDeck.app 直接投递，点击即可唤起并定位到对应任务。"
      content.sound = .default
      let req = UNNotificationRequest(
        identifier: "workdeck-test-" + String(Date().timeIntervalSince1970),
        content: content,
        trigger: nil
      )
      do {
        try await center.add(req)
        self.notificationAuthStatus = "已发送原生通知（若未弹出，请检查勿扰模式或系统通知设置）。"
      } catch {
        self.notificationAuthStatus = "发送失败：\(error.localizedDescription)"
      }
    }
  }
  var products: [ProductInfo] {
    var result = catalog.products
    for card in records where card.state == "product" {
      let i = result.firstIndex { $0.name.caseInsensitiveCompare(card.title) == .orderedSame }
      var p = i.map { result[$0] } ?? ProductInfo(name: card.title, summary: card.body)
      p.name = card.title
      p.summary = card.body
      p.shape = card.shape ?? p.shape
      p.blueprint = card.blueprint
      p.nextStep = card.nextStep
      p.repos = (p.repos ?? []) + (card.repos ?? [])
      p.url = card.url ?? p.url
      if let i { result[i] = p } else { result.append(p) }
    }
    return result
  }
  private func agentActivity() -> [AgentInfo] {
    var entries: [String: AgentInfo] = [:]
    for r in records where r.state == "agent" { entries[r.title] = AgentInfo(id: r.title) }
    for r in records where r.isTask || (r.isTodo && r.state == "todo" && !(r.owner ?? "").isEmpty) {
      for name in [r.owner, r.assignee].compactMap({ $0 }) where !name.isEmpty {
        if entries[name] == nil { entries[name] = AgentInfo(id: name) }
      }
      if let owner = r.owner, !owner.isEmpty,
        (r.isTask && r.state == "doing") || (r.isTodo && r.state == "todo")
      {
        entries[owner, default: AgentInfo(id: owner)].active.append(r)
      }
      if r.isTask {
        for e in r.history ?? [] where !["human", "workdeck", "scheduler", ""].contains(e.actor) {
          entries[e.actor, default: AgentInfo(id: e.actor)].recent.append((r, e))
        }
      }
    }
    return entries.values.map { a in
      var value = a
      value.recent.sort { $0.1.at > $1.1.at }
      return value
    }
    .sorted { a, b in
      if a.active.count != b.active.count { return a.active.count > b.active.count }
      return (a.recent.first?.1.at ?? a.id) > (b.recent.first?.1.at ?? b.id)
    }
  }
  private func priorityRank(_ p: String?) -> Int {
    switch (p ?? "").uppercased() {
    case "P0": return 0
    case "P1": return 1
    case "P2": return 2
    case "P3": return 3
    case "P4": return 4
    default: return 2
    }
  }
  var openTodos: [WorkRecord] {
    records.filter { $0.state == "todo" }.sorted { a, b in
      let x = a.order ?? Int.max
      let y = b.order ?? Int.max
      if x != y { return x < y }
      let pa = priorityRank(a.parsedMeta.priority)
      let pb = priorityRank(b.parsedMeta.priority)
      if pa != pb { return pa < pb }
      if a.updated != b.updated { return a.updated > b.updated }
      if a.created != b.created { return a.created > b.created }
      return a.id < b.id
    }
  }
  func matches(_ text: String) -> Bool {
    search.isEmpty || text.localizedCaseInsensitiveContains(search)
  }
  func workRow(_ r: WorkRecord) -> TrayRow {
    let currentState = effectiveState(r)
    if r.isSchedule {
      let rt = scheduleRuntime(for: r)
      let sym = rt.open ? "play.circle.fill" : (currentState == "paused" ? "pause.circle" : "repeat.circle")
      let info = [
        rt.badge,
        r.scheduleSpec,
        r.product,
        r.scheduleTarget == "task" ? L("Agent 任务", "Agent Task") : L("个人待办", "TODO"),
      ].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
      return TrayRow(
        id: r.id, title: r.title, subtitle: info, symbol: sym, state: currentState,
        priority: r.priority, revision: r.revision, freshLevel: 0
      )
    }
    let symbol: String
    switch currentState {
    case "verify", "review": symbol = "tray.and.arrow.down"
    case "todo": symbol = "square"
    case "completed": symbol = "checkmark.square.fill"
    case "canceled": symbol = "xmark.circle"
    case "doing": symbol = "play.circle"
    case "blocked": symbol = "pause.circle"
    case "inbox", "organized": symbol = "lightbulb"
    case "done": symbol = "checkmark.circle"
    default: symbol = "circle.dotted"
    }
    let meta = r.parsedMeta
    let doneBy = completedActor(for: r).map { "✓ " + $0 }
    let rel = workRelativeTime(r.created)
    let fresh = ["done", "completed", "canceled"].contains(currentState) ? 0 : workFreshLevel(r.created)
    let ownerStr: String? = doneBy ?? ((r.owner ?? r.assignee).map { "Agent: " + $0 } ?? r.reportBy)
    let info = [
      r.needDecision == true ? L("需拍板", "Decision") : nil,
      r.scheduleID != nil ? L("↻ 周期", "↻ Recurring") : nil,
      r.kindLabel,
      r.suggestionStateLabel,
      meta.product,
      ownerStr,
      r.suggestedSummary.map { L("建议: ", "Suggested: ") + $0 },
      r.isTodo ? (currentState == "canceled" ? L("已取消", "Canceled") : nil) : (stateNames[currentState] ?? currentState),
      rel.isEmpty ? nil : rel,
    ]
      .compactMap { $0 }.joined(separator: " · ")
    return TrayRow(
      id: r.id, title: meta.title, subtitle: info, symbol: symbol, state: currentState,
      priority: meta.priority, revision: r.revision, freshLevel: fresh
    )
  }
  func rows() -> [TrayRow] {
    let key = RowsCacheKey(
      recordsVersion: recordsVersion, catalogVersion: catalogVersion, area: area,
      agentName: agentName, search: search,
      includeRepos: includeRepos, workflowStage: workflowStage)
    if rowsCacheKey == key { return cachedRows }
    let computed = computeRows()
    rowsCacheKey = key
    cachedRows = computed
    return computed
  }
  private func computeRows() -> [TrayRow] {
    var result: [TrayRow] = []
    func group(_ key: String, _ title: String, _ rows: [TrayRow], always: Bool = false) {
      let visible = rows.filter { matches($0.title + " " + $0.subtitle) }
      guard !visible.isEmpty || (always && search.isEmpty) else { return }
      result.append(
        TrayRow(id: "section:" + key, title: title, subtitle: "", symbol: "", section: true))
      result.append(contentsOf: visible)
    }
    switch area {
    case .board:
      let attention = records
        .filter { $0.isTask && ($0.isUrgentDecision || ["review", "verify"].contains($0.state)) }
        .sorted {
          ($0.isUrgentDecision ? 0 : 1, priorityRank($0.priority), $1.updated)
            < ($1.isUrgentDecision ? 0 : 1, priorityRank($1.priority), $0.updated)
        }
        .map(workRow)
      let activeTasks = records
        .filter { $0.isTask && ["doing", "ready"].contains($0.state) && !$0.isUrgentDecision }
        .sorted {
          ($0.state == "doing" ? 0 : 1, priorityRank($0.priority), $1.updated)
            < ($1.state == "doing" ? 0 : 1, priorityRank($1.priority), $0.updated)
        }
        .prefix(12)
        .map(workRow)
      let ideas = records
        .filter { $0.isIdea && $0.state == "inbox" }
        .sorted { $0.updated > $1.updated }
        .prefix(8)
        .map(workRow)
      let activeTodos = records
        .filter { $0.isTodo && $0.state == "todo" }
        .sorted { (priorityRank($0.priority), $1.updated) < (priorityRank($1.priority), $0.updated) }
        .prefix(10)
        .map(workRow)
      let recentDone = records
        .filter { ($0.isTask && $0.state == "done") || ($0.isTodo && $0.state == "completed") }
        .sorted { $0.updated > $1.updated }
        .prefix(6)
        .map(workRow)
      group("board-attention", "待我拍板 / 验收", attention)
      group("board-active", "正在推进", Array(activeTasks))
      group("board-inbox", "新想法 / 建议", Array(ideas))
      group("board-todos", "活跃待办", Array(activeTodos))
      group("board-done", "最近完成", Array(recentDone))
    case .settings:
      return [
        TrayRow(
          id: "guide", title: "使用指南与 AI 接入", subtitle: "2 概念 · 4 步用法 · 一键复制给 AI",
          symbol: "book.closed"
        ),
        TrayRow(id: "paths", title: "目录与同步", subtitle: root.path, symbol: "folder"),
        TrayRow(
          id: "skills", title: "Skill 与工作流程", subtitle: "角色说明与安装状态", symbol: "puzzlepiece.extension"
        ),
        TrayRow(
          id: "memories", title: "记忆工作台", subtitle: "指针式上下文链接与暂存箱", symbol: "brain.head.profile"
        ),
      ].filter { matches($0.title + " " + $0.subtitle) }
    case .agent:
      if agentName == "coordinator" {
        group("ideas", "待整理想法", records.filter { $0.state == "inbox" }.map(workRow))
        group("backlog", "待安排", records.filter { $0.state == "backlog" }.map(workRow))
        group(
          "review", "待我拍板与验收",
          records.filter { $0.isUrgentDecision || ["review", "verify"].contains($0.state) }
            .sorted { ($0.isUrgentDecision ? 0 : 1) < ($1.isUrgentDecision ? 0 : 1) }.map(workRow))
      } else {
        let worker = agents.first { $0.id == agentName }
        let pending = records.filter { $0.state == "ready" && $0.assignee == agentName }
        let active = worker?.active ?? []
        group("active", "正在执行", active.map(workRow))
        group("assigned", "已指派", pending.map(workRow))
        var seen = Set((pending + active).map(\.id))
        let recent = (worker?.recent ?? []).compactMap {
          seen.insert($0.0.id).inserted ? $0.0 : nil
        }
        group("recent", "最近工作", recent.map(workRow))
      }
    case .tray:
      if !search.isEmpty {
        let attention = records.filter {
          $0.isUrgentDecision || ["review", "verify"].contains($0.state)
        }.sorted { ($0.priority ?? "P2") < ($1.priority ?? "P2") }
        group("review", "待确认", attention.map(workRow))
        group("todos", "待办", openTodos.map(workRow))
        group(
          "tasks", "进行中",
          records.filter { $0.isTask && ["ready", "doing", "backlog"].contains($0.state) }
            .sorted { ($0.priority ?? "P2") < ($1.priority ?? "P2") }.map(workRow))
        group("ideas", "收集", records.filter { $0.state == "inbox" }.map(workRow))
        group(
          "complete", "已完成",
          records.filter { ["completed", "done", "canceled", "organized"].contains($0.state) }
            .sorted { $0.updated > $1.updated }.map(workRow))
      } else {
        switch workflowStage {
        case .todo:
          group("todos", "待办", openTodos.map(workRow), always: true)
        case .inbox:
          let items = records.filter { $0.state == "inbox" }.sorted { $0.updated > $1.updated }
          group("ideas", "收集", items.map(workRow), always: true)
        case .confirm:
          let items = records.filter { workflowStage.matches($0) }.sorted { a, b in
            if a.isUrgentDecision != b.isUrgentDecision { return a.isUrgentDecision }
            return (a.priority ?? "P2") < (b.priority ?? "P2")
          }
          group("review", "待确认", items.map(workRow), always: true)
        case .active:
          let items = records.filter { workflowStage.matches($0) }
          let doing = items.filter { effectiveState($0) == "doing" }
            .sorted { (priorityRank($0.priority), $1.updated) < (priorityRank($1.priority), $0.updated) }
          let ready = items.filter { effectiveState($0) == "ready" }
            .sorted { (priorityRank($0.priority), $1.updated) < (priorityRank($1.priority), $0.updated) }
          let backlog = items.filter { effectiveState($0) == "backlog" }
            .sorted { (priorityRank($0.priority), $1.updated) < (priorityRank($1.priority), $0.updated) }
          if doing.isEmpty && ready.isEmpty && backlog.isEmpty {
            group("tasks", "进行中", [], always: true)
          } else {
            group("tasks-doing", "正在执行", doing.map(workRow))
            group("tasks-ready", "已就绪", ready.map(workRow))
            group("tasks-backlog", "待安排", backlog.map(workRow))
          }
        case .done:
          let items = records.filter { workflowStage.matches($0) }
            .sorted { $0.updated > $1.updated }
          group("complete", "已完成", items.map(workRow), always: true)
        }
      }
    case .schedules:
      let allSched = records.filter { $0.isSchedule }
      let running = allSched.filter { $0.state == "active" && scheduleRuntime(for: $0).open }
      let idle = allSched.filter { $0.state == "active" && !scheduleRuntime(for: $0).open }
      let other = allSched.filter { $0.state != "active" }
      group("sched_running", L("运行中", "Running"), running.map(workRow))
      group("sched_idle", L("未运行（启用中）", "Idle (Active)"), idle.map(workRow), always: running.isEmpty)
      group("sched_other", L("已暂停 / 已归档", "Paused / Archived"), other.map(workRow))
    case .products:
      group(
        "products", "产品目录",
        products.map {
          TrayRow(
            id: "product:" + $0.name, title: $0.name, subtitle: $0.shape ?? $0.summary,
            symbol: "square.stack.3d.up")
        })
    case .library:
      for cat in catalog.resources.map(\.category).reduce(
        into: [String](), { if !$0.contains($1) { $0.append($1) } })
      {
        group(
          cat, cat,
          catalog.resources.filter { $0.category == cat }.map {
            TrayRow(id: "guide:" + $0.path, title: $0.title, subtitle: $0.path, symbol: "doc.text")
          })
      }
      group("links", "我的资源", records.filter { $0.state == "resource" }.map(workRow))
      if includeRepos || !search.isEmpty {
        let partitions = Dictionary(grouping: catalog.repos) {
          String($0.path.split(separator: "/").first ?? "")
        }
        for key in partitions.keys.sorted() {
          group(
            "repo:" + key, "仓库 · " + key,
            (partitions[key] ?? []).map {
              TrayRow(id: "repo:" + $0.path, title: $0.name, subtitle: $0.path, symbol: "folder")
            })
        }
        group(
          "legacy", "指挥中心事项",
          catalog.legacy.enumerated().map {
            TrayRow(
              id: "legacy:" + String($0.offset), title: $0.element.title,
              subtitle: $0.element.state, symbol: "list.bullet.rectangle")
          })
      }
    }
    return result
  }
  func showAgent(_ name: String) {
    agentName = name
    navigate(.agent)
  }
  func toggleCoordinatorChat() {
    if area == .agent && agentName == "coordinator" {
      navigate(.tray)
    } else {
      agentName = "coordinator"
      area = .agent
      search = ""
      route = nil
      selected = nil
    }
  }
  func navigate(_ a: DeskArea) {
    area = a
    search = ""
    route = nil
    selected = nil
    chooseFirst()
  }
  func jumpToStage(_ stage: WorkflowStage) {
    workflowStage = stage
    navigate(.tray)
  }
  func openGuide() {
    area = .settings
    search = ""
    route = nil
    selected = "guide"
  }
  func openSettings() {
    area = .settings
    search = ""
    route = nil
    selected = "paths"
  }
  func filterByProduct(_ name: String) {
    area = .tray
    route = nil
    selected = nil
    search = name == "未归类" ? "" : name
    chooseFirst()
  }
  func chooseFirst() {
    if (area == .agent || area == .board) && selected == nil { return }
    let all = rows().filter { !$0.section }
    if !all.contains(where: { $0.id == selected }), selected != all.first?.id {
      selected = (area == .agent || area == .board) ? nil : all.first?.id
    }
  }
  func reveal(_ record: WorkRecord) {
    if area == .agent && rows().contains(where: { $0.id == record.id }) {
      select(record.id)
    } else if record.isNotice {
      select(record.id)
    } else if record.isSchedule {
      navigate(.schedules)
      selected = record.id
    } else if record.state == "product" {
      navigate(.products)
      selected = "product:" + record.title
    } else if record.state == "resource" {
      navigate(.library)
      selected = record.id
    } else {
      navigate(.tray)
      if WorkflowStage.confirm.matches(record) {
        workflowStage = .confirm
      } else if WorkflowStage.todo.matches(record) {
        workflowStage = .todo
      } else if WorkflowStage.inbox.matches(record) {
        workflowStage = .inbox
      } else if WorkflowStage.active.matches(record) {
        workflowStage = .active
      } else if WorkflowStage.done.matches(record) {
        workflowStage = .done
      }
      selected = record.id
    }
  }
  func select(_ id: String?) {
    route = nil
    selected = id
  }
  func panel(_ action: String, _ arg: String = "") { route = PanelRoute(action, arg) }
  func notify(_ text: String) {
    messageSerial += 1
    let n = messageSerial
    message = text
    Task {
      try? await Task.sleep(nanoseconds: 5_000_000_000)
      if n == messageSerial { message = "" }
    }
  }
  func load() async {
    do {
      catalog = try await api.get(DirectoryInfo.self, "catalog")
      chooseFirst()
    } catch { notify(error.localizedDescription) }
    await refresh()
    await checkSyncAvailability()
  }
  var hasExampleRecords: Bool {
    records.contains { $0.id.contains("000000000000e00") }
  }
  func checkSyncAvailability() async {
    do {
      let info = try await api.get(SyncInfo.self, "sync", ["state": "info"])
      syncAvailable = info.git
      syncBranch = info.branch ?? ""
      syncRemoteURL = info.remoteURL ?? ""
      syncWebURL = info.webURL ?? ""
      syncHasUpstream = info.hasUpstream ?? false
    } catch {
      syncAvailable = false
      syncBranch = ""
      syncRemoteURL = ""
      syncWebURL = ""
      syncHasUpstream = false
    }
  }
  func copySyncBindPrompt() {
    let text = [
      "请帮我为 WorkDeck 工作区（目录：\(directory.path)）配置跨机 Git 同步仓库：",
      "1. 先检查当前目录是否已初始化 Git 与校验钩子（没有则执行 workdeck sync init）；",
      "2. 协助我基于官方工作区模板仓库新建或绑定一个私有同步仓库；",
      "3. 配好 origin 远端并完成首次推送，不要让我手动敲终端命令。",
    ].joined(separator: "\n")
    NSPasteboard.general.clearContents()
    NSPasteboard.general.setString(text, forType: .string)
    notify("已复制绑定同步仓库指令，粘贴给你的 AI 即可")
  }
  func initSync() {
    guard !syncing else { return }
    syncing = true
    syncError = ""
    syncStep = "正在初始化同步结构…"
    syncProgress = 0.5
    Task {
      defer { syncing = false }
      do {
        _ = try await api.request("sync", ["state": "init"])
        await checkSyncAvailability()
        syncProgress = 1.0
        syncStep = ""
        syncDetail = "已初始化同步结构与校验钩子，绑定远端后即可一键同步"
        notify("已原地开启同步结构，不影响任何已有记录")
      } catch {
        syncProgress = 0
        syncStep = ""
        syncError = error.localizedDescription
        notify(error.localizedDescription)
      }
    }
  }
  func copyAIOnboardingPrompt() {
    let text = [
      "当前使用 WorkDeck 管理任务、待办与协作进展（工作区目录：\(directory.path)），请你按项目内的 INSTALL_BY_AI.md 文档协助我完成接入：",
      "1. 检查本地 workdeck CLI 是否可用；",
      "2. 配置当前工作区的 MCP 或 Skill，让你可以直接读写待办、想法和任务；",
      "3. 如需跨机或多人同步，协助配置当前工作区的 Git 远端仓库；",
      "4. 涉及路径选择或新建仓库时用白话向我确认即可，不要让我手动敲终端命令。",
    ].joined(separator: "\n")
    NSPasteboard.general.clearContents()
    NSPasteboard.general.setString(text, forType: .string)
    notify("已复制 AI 接入指令，粘贴给你的 AI 即可")
  }
  func seedExamples() {
    guard !busy else { return }
    busy = true
    Task {
      defer { busy = false }
      do {
        _ = try await api.request("examples.seed")
        await refresh()
        notify("已载入演示示例（星云笔记）")
      } catch { notify(error.localizedDescription) }
    }
  }
  func clearExamples() {
    guard !busy else { return }
    busy = true
    Task {
      defer { busy = false }
      do {
        _ = try await api.request("examples.clear")
        await refresh()
        notify("已清空演示示例，真实记录完好无损")
      } catch { notify(error.localizedDescription) }
    }
  }
  func syncAuto() {
    guard !syncing else { return }
    syncing = true
    syncError = ""
    syncDetail = ""
    syncProgress = 0.25
    syncStep = "1/3 扫描变更与附件体积…"
    Task {
      defer { syncing = false }
      do {
        try? await Task.sleep(nanoseconds: 140_000_000)
        syncProgress = 0.62
        syncStep = "2/3 提交、拉取并推送远端…"
        let result = try await api.get(SyncAutoResult.self, "sync", ["state": "auto"])
        syncProgress = 0.90
        syncStep = "3/3 校验并刷新工作区…"
        await refresh()
        var ops: [String] = []
        if result.committed {
          ops.append("已提交：" + (result.summary ?? "工作区变更"))
        } else {
          ops.append("无本地新变更")
        }
        if result.pulled { ops.append("已拉取远端") }
        if result.pushed { ops.append("已推送远端") }
        if let skipped = result.skippedAttachments, !skipped.isEmpty {
          ops.append("跳过 \(skipped.count) 个超大/视频附件")
        }
        let detail = ops.joined(separator: " · ")
        syncProgress = 1.0
        syncStep = ""
        syncDetail = detail
        if let msg = result.message, !msg.isEmpty {
          notify(msg)
        } else {
          notify(detail)
        }
      } catch {
        syncProgress = 0
        syncStep = ""
        syncError = error.localizedDescription
        notify(error.localizedDescription)
      }
    }
  }
  func autoPullIfEnabled(reason: String) async {
    guard autoPullEnabled, !syncing, !autoPulling else { return }
    let now = Date()
    let elapsed = now.timeIntervalSince(lastAutoPullCheckAt)
    if reason == "foreground" && elapsed < 15 { return }
    if reason == "timer" && elapsed < 55 { return }
    autoPulling = true
    lastAutoPullCheckAt = now
    defer { autoPulling = false }
    if !syncAvailable || !syncHasUpstream {
      await checkSyncAvailability()
    }
    guard syncAvailable, syncHasUpstream else { return }
    do {
      let result = try await api.get(SyncAutoPullResult.self, "sync", ["state": "auto-pull"])
      if result.pulled {
        autoPullNotice = ""
        lastAutoPullNotifiedStatus = ""
        await refresh()
        notify(L("已自动拉取远端更新", "Pulled remote updates"))
      } else if result.status == "skipped_no_upstream" {
        syncHasUpstream = false
      } else if result.status == "skipped_dirty" || result.status == "skipped_diverged" {
        let msg = result.message ?? L("已跳过自动拉取，请手动检查工作区同步状态", "Skipped auto-pull; check sync status manually")
        autoPullNotice = msg
        if lastAutoPullNotifiedStatus != result.status {
          lastAutoPullNotifiedStatus = result.status
          notify(msg)
        }
      } else if result.status == "up_to_date" {
        autoPullNotice = ""
        lastAutoPullNotifiedStatus = ""
      }
    } catch {
      // Transient network errors during background auto-pull stay non-intrusive.
    }
  }
  func refresh() async {
    fetchSerial += 1
    let serial = fetchSerial
    do {
      let data = try await api.get(Brief.self, "brief", ["since": snapshot])
      guard serial == fetchSerial else { return }
      snapshot = data.snapshot
      if let updated = data.records {
        records = updated
        chooseFirst()
      }
      if let notices = data.openNotices {
        openNotices = sortedOpenNotices(notices)
      } else if data.records != nil {
        openNotices = []
      }
      if let stamp = data.catalogStamp {
        let changed = lastCatalogStamp != nil && lastCatalogStamp != stamp
        lastCatalogStamp = stamp
        if changed {
          if let fresh = try? await api.get(DirectoryInfo.self, "catalog") {
            catalog = fresh
          }
        }
      }
      if let mStamp = data.memoriesStamp, mStamp != memoriesStamp {
        memoriesStamp = mStamp
      }
    } catch { if serial == fetchSerial { notify(error.localizedDescription) } }
  }
  func mutate(
    _ action: String, _ fields: [String: Any], selectResult: Bool = false,
    after: (() -> Void)? = nil
  ) {
    guard !busy else { return }
    busy = true
    let initialArea = area
    Task {
      defer { busy = false }
      do {
        let row = try await api.get(WorkRecord.self, action, fields)
        await refresh()
        if selectResult && area == initialArea {
          search = ""
          selected = row.id
          route = nil
        }
        after?()
      } catch {
        notify(error.localizedDescription)
        await refresh()
      }
    }
  }
  func capture(_ text: String? = nil, title: String? = nil) {
    let value = (text ?? draft).trimmingCharacters(in: .whitespacesAndNewlines)
    guard !value.isEmpty else { return }
    let isTyped = text == nil
    let asTodo = isTyped && captureTodo
    mutate(
      asTodo ? "todo.add" : "inbox.add",
      ["body": value, "title": title ?? "", "actor": "human"], selectResult: true
    ) {
      self.workflowStage = asTodo ? .todo : .inbox
      if isTyped && self.draft.trimmingCharacters(in: .whitespacesAndNewlines) == value {
        self.draft = ""
      }
    }
  }
  func quickVerify(_ r: WorkRecord) {
    let lastProgress = (r.history ?? []).reversed().first(where: { $0.action == "progress" && !($0.note ?? "").isEmpty })?.note
    let count = r.checks?.count ?? 0
    let note = (r.report?.isEmpty == false ? r.report! : nil) ?? lastProgress ?? "全部 \(count) 项验收标准已完成，转入待验收"
    let evidence = (r.evidence?.isEmpty == false ? r.evidence! : nil) ?? "验收清单 \(count)/\(count) 已全部勾选完成"
    let steps = (r.steps?.isEmpty == false ? r.steps! : nil) ?? "请按验收清单逐项核验并确认"
    var extra: [String: Any] = [
      "actor": r.owner ?? "human",
      "note": note,
      "evidence": evidence,
      "steps": steps,
    ]
    if let issues = r.issues, !issues.isEmpty { extra["issues"] = issues }
    act("report", r, extra)
  }
  func act(
    _ action: String, _ r: WorkRecord, _ extra: [String: Any] = [:], selectResult: Bool = false
  ) {
    guard !inFlightIDs.contains(r.id) else { return }
    let optimistic: String? = {
      switch action {
      case "todo.set": return extra["state"] as? String
      case "ready", "approve": return "ready"
      case "accept": return "done"
      case "cancel": return "canceled"
      case "report": return (r.needsVerify || (extra["request_verify"] as? Bool == true)) ? "verify" : "done"
      default: return nil
      }
    }()
    inFlightIDs.insert(r.id)
    if let optimistic {
      optimisticStates[r.id] = optimistic
      recordsVersion += 1
    }
    let initialArea = area
    let fields = extra.merging(["id": r.id, "revision": r.revision, "actor": "human"]) { _, b in b }
    Task {
      defer {
        inFlightIDs.remove(r.id)
        if optimistic != nil {
          optimisticStates.removeValue(forKey: r.id)
          recordsVersion += 1
        }
      }
      do {
        let row = try await api.get(WorkRecord.self, action, fields)
        await refresh()
        if selectResult && area == initialArea {
          search = ""
          selected = row.id
          route = nil
        }
      } catch {
        notify(error.localizedDescription)
        await refresh()
      }
    }
  }
  func moveTodo(_ r: WorkRecord, by delta: Int) {
    let items = openTodos
    guard let i = items.firstIndex(where: { $0.id == r.id }), items.indices.contains(i + delta)
    else { return }
    let before = delta < 0 ? items[i - 1].id : (i + 2 < items.count ? items[i + 2].id : "")
    act("todo.move", r, ["before": before])
  }
  func promoteNotice(_ notice: WorkRecord, target: String = "todo") {
    guard !inFlightIDs.contains(notice.id) else { return }
    let normalizedTarget = target == "task" ? "task" : "todo"
    inFlightIDs.insert(notice.id)
    Task {
      defer { inFlightIDs.remove(notice.id) }
      do {
        let created = try await api.get(
          WorkRecord.self, "notice.promote",
          [
            "id": notice.id,
            "target": normalizedTarget,
            "revision": notice.revision,
            "actor": "human",
          ])
        await refresh()
        if selected == notice.id {
          reveal(created)
        }
        notify(
          normalizedTarget == "task"
            ? L("已升级为 Agent 任务：\(created.title)", "Promoted to Agent Task: \(created.title)")
            : L("已升级为个人待办：\(created.title)", "Promoted to TODO: \(created.title)")
        )
      } catch {
        notify(error.localizedDescription)
        await refresh()
      }
    }
  }
  func snoozeNotice(_ notice: WorkRecord, duration: String = "24h") {
    guard !inFlightIDs.contains(notice.id) else { return }
    inFlightIDs.insert(notice.id)
    Task {
      defer { inFlightIDs.remove(notice.id) }
      do {
        _ = try await api.get(
          WorkRecord.self, "notice.snooze",
          [
            "id": notice.id,
            "snooze_for": duration,
            "revision": notice.revision,
            "actor": "human",
          ])
        await refresh()
        notify(L("已静默该信号 \(duration)", "Snoozed notice for \(duration)"))
      } catch {
        notify(error.localizedDescription)
        await refresh()
      }
    }
  }
  func dismissNotice(_ notice: WorkRecord) {
    guard !inFlightIDs.contains(notice.id) else { return }
    inFlightIDs.insert(notice.id)
    Task {
      defer { inFlightIDs.remove(notice.id) }
      do {
        _ = try await api.get(
          WorkRecord.self, "notice.dismiss",
          [
            "id": notice.id,
            "revision": notice.revision,
            "actor": "human",
          ])
        await refresh()
        notify(L("已忽略该信号", "Notice dismissed"))
      } catch {
        notify(error.localizedDescription)
        await refresh()
      }
    }
  }
  func resolveNotice(_ notice: WorkRecord) {
    guard !inFlightIDs.contains(notice.id) else { return }
    inFlightIDs.insert(notice.id)
    Task {
      defer { inFlightIDs.remove(notice.id) }
      do {
        _ = try await api.get(
          WorkRecord.self, "notice.resolve",
          [
            "id": notice.id,
            "revision": notice.revision,
            "actor": "human",
          ])
        await refresh()
        notify(L("已标记信号已解决", "Notice resolved"))
      } catch {
        notify(error.localizedDescription)
        await refresh()
      }
    }
  }
  func openChat(_ name: String, record: WorkRecord? = nil) {
    if name == "coordinator" {
      if let record {
        let context = "关联事项 " + record.id + " · " + record.title + "\n" + record.body
        if !coordinator.draft.contains(context) {
          coordinator.draft += (coordinator.draft.isEmpty ? "" : "\n\n") + context
        }
      }
      showAgent(name)
      return
    }
    let hasSessionRef = !(record?.sessionRef ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    let linked = records.contains { $0.state == "agent" && $0.title == name && $0.url != nil }
    let host = hasSessionRef ? "session" : inferredAgentHost(for: name, linked: linked)
    Task {
      do {
        let result = try await api.get(
          AgentOpenResult.self,
          "agent.open",
          ["actor": name, "state": host, "id": record?.id ?? ""])
        let label = agentHostLabel(result.host ?? host)
        if result.resumed == true {
          notify(
            result.copied == true
              ? "已回到 \(label) 原会话（上下文已复制到剪贴板）"
              : "已回到 \(label) 原会话")
        } else {
          notify(
            result.copied == true
              ? "已打开 \(label)（上下文已同步复制到剪贴板）"
              : "已打开 \(label) 对话")
        }
      } catch { notify(error.localizedDescription) }
    }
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
