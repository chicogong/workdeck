import AppKit
import Combine
import SwiftUI
import UserNotifications

@MainActor final class WorkspaceModel: ObservableObject {
  let api: WorkspaceAPI
  let root, directory: URL
  let coordinator: CoordinatorChat
  let triage: TriageEngine
  let chooseRoot: () -> Void
  private struct RowsCacheKey: Equatable {
    let recordsVersion: Int
    let catalogVersion: Int
    let area: DeskArea
    let agentName: String
    let search: String
    let includeRepos: Bool
    let showInfraProducts: Bool
    let libraryTier: LibraryTier
    let workflowStage: WorkflowStage
    let inboxProactiveOnly: Bool
    let inboxAgentFilter: String?
    let inboxProductFilter: String?
    let inboxPriorityFilter: String?
    let productFilter: String?
    let doneTypeFilter: String?
    let doneActorFilter: String?
  }
  private(set) var recordsVersion = 0
  private var catalogVersion = 0
  private var rowsCacheKey: RowsCacheKey?
  private var cachedRows: [TrayRow] = []
  private(set) var rowsVersion = 0
  // The fourth field is the next moment a counted record passes the 24h freshness boundary.
  private var boardSnapshotCache: (Int, Int, Date?, BoardSnapshot)?
  private var experienceCache: [String: (Int, [ExperienceAction])] = [:]
  private var previousStates: [String: String]?
  @Published private(set) var agentName = "coordinator"
  private var recordsByID: [String: WorkRecord] = [:]
  private var cachedStageCounts: [WorkflowStage: Int] = [:]
  private var filteredStageCountsCache: (Int, String, [WorkflowStage: Int])?
  private var shipLogEntriesCache: [ShipLogWindow: (Int, [ShipLogEntry])] = [:]
  private var shipLogActorsCache: [ShipLogWindow: (Int, [ActorCommonalityStat])] = [:]
  @Published private(set) var records: [WorkRecord] = [] {
    didSet {
      recordsVersion += 1
      rebuildDerivedCaches()
      agents = agentActivity()
      recentDeliveryCount = computeRecentDeliveryCount()
      updateDockBadge()
      dispatchNotificationsIfNeeded()
    }
  }
  private(set) var agents: [AgentInfo] = []
  private(set) var recentDeliveryCount = 0
  private(set) var openTodos: [WorkRecord] = []
  private(set) var inboxRecords: [WorkRecord] = []
  private(set) var inboxProactiveCount = 0
  private(set) var pendingAttentionCount = 0
  private(set) var runningScheduleCount = 0
  private(set) var activeRunningCount = 0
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
  @Published var showInfraProducts = false
  @Published var libraryTier: LibraryTier = .active
  @Published var workflowStage: WorkflowStage = .todo
  @Published var inboxProactiveOnly = false
  @Published var inboxAgentFilter: String? = nil
  @Published var inboxProductFilter: String? = nil
  @Published var inboxPriorityFilter: String? = nil
  @Published var productFilter: String? = nil
  @Published var doneTypeFilter: String? = nil
  @Published var doneActorFilter: String? = nil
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
  @Published var syncHistory: SyncHistoryResponse? = nil
  @Published var loadingSyncHistory = false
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
  @Published var autoCommitMilestonesEnabled: Bool = {
    if UserDefaults.standard.object(forKey: "workdeck.autoCommitMilestones") == nil { return true }
    return UserDefaults.standard.bool(forKey: "workdeck.autoCommitMilestones")
  }() {
    didSet {
      UserDefaults.standard.set(autoCommitMilestonesEnabled, forKey: "workdeck.autoCommitMilestones")
      if !autoCommitMilestonesEnabled {
        pendingLocalCommitTask?.cancel()
        pendingRemotePushTask?.cancel()
      }
    }
  }
  private var autoPulling = false
  private var lastAutoPullCheckAt: Date = .distantPast
  private var lastAutoPullNotifiedStatus = ""
  private var pendingLocalCommitTask: Task<Void, Never>?
  private var pendingLocalCommitIsMilestone = false
  private var pendingRemotePushTask: Task<Void, Never>?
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
    case .history: return "Commit History"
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
    let inst = r.activeInstanceID.flatMap { recordsByID[$0] }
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
  func cachedShipLogEntries(window: ShipLogWindow) -> [ShipLogEntry] {
    if let hit = shipLogEntriesCache[window], hit.0 == recordsVersion { return hit.1 }
    let built = ShipLogEngine.buildEntries(records: records, window: window)
    shipLogEntriesCache[window] = (recordsVersion, built)
    return built
  }
  func cachedShipLogActorStats(window: ShipLogWindow) -> [ActorCommonalityStat] {
    if let hit = shipLogActorsCache[window], hit.0 == recordsVersion { return hit.1 }
    let built = ShipLogEngine.buildActorStats(records: records, window: window)
    shipLogActorsCache[window] = (recordsVersion, built)
    return built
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
  private var triageCancellable: AnyCancellable?
  init(endpoint: URL, location: WorkspaceLocation, chooseRoot: @escaping () -> Void) {
    api = WorkspaceAPI(endpoint: endpoint)
    directory = URL(fileURLWithPath: location.data)
    root = URL(fileURLWithPath: location.root)
    coordinator = CoordinatorChat(directory: directory, root: root)
    triage = TriageEngine(directory: directory, root: root)
    self.chooseRoot = chooseRoot
    triageCancellable = triage.$proposals.sink { [weak self] _ in
      self?.objectWillChange.send()
    }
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
  func stageCount(_ stage: WorkflowStage) -> Int {
    guard let pf = productFilter?.trimmingCharacters(in: .whitespacesAndNewlines), !pf.isEmpty else {
      return cachedStageCounts[stage] ?? 0
    }
    if let hit = filteredStageCountsCache, hit.0 == recordsVersion, hit.1 == pf {
      return hit.2[stage] ?? 0
    }
    var counts: [WorkflowStage: Int] = [:]
    for r in records where Self.matchesProduct(r, filter: pf) {
      for s in WorkflowStage.allCases where s.matches(r) {
        counts[s, default: 0] += 1
      }
    }
    filteredStageCountsCache = (recordsVersion, pf, counts)
    return counts[stage] ?? 0
  }
  var filteredOpenTodoCount: Int {
    guard hasProductFilter else { return openTodos.count }
    return openTodos.filter { matchesProductFilter($0) }.count
  }
  var filteredActiveRunningCount: Int {
    guard hasProductFilter else { return activeRunningCount }
    return records.filter { r in
      guard matchesProductFilter(r) else { return false }
      return (r.isTask && r.state == "doing") || (r.isTodo && r.state == "todo" && !(r.owner ?? "").isEmpty)
    }.count
  }
  func record(for id: String) -> WorkRecord? {
    recordsByID[id]
  }
  func cachedBoardSnapshot() -> BoardSnapshot {
    if let hit = boardSnapshotCache, hit.0 == recordsVersion, hit.1 == catalogVersion,
      hit.2.map({ Date() <= $0 }) ?? true
    {
      return hit.3
    }
    let priorityTokens: Set<String> = ["P0", "P1", "P2", "P3", "P4"]
    let canonicalNames = Dictionary(
      products.map { ($0.name.lowercased(), $0.name) },
      uniquingKeysWith: { first, _ in first }
    )
    var hasAnyWork = false
    var waiting: [WorkRecord] = []
    var pendingSuggestions = 0
    var fresh24 = 0
    var nextFreshnessBoundary: Date?
    var prodMap: [String: (display: String, total: Int, done: Int, fresh: Int)] = [:]

    for r in records {
      let isWork = r.isTodo || r.isTask || r.isIdea
      if isWork {
        hasAnyWork = true
        let isClosed = ["done", "completed", "canceled"].contains(r.state)
        let isFresh = !isClosed && workFreshLevel(r.created) > 0
        if isFresh { fresh24 += 1 }
        if isFresh, let created = workDate(r.created) {
          // workFreshLevel stays > 0 while age <= 24h, so the record stops counting right after this moment.
          let boundary = created.addingTimeInterval(24 * 3600)
          if nextFreshnessBoundary == nil || boundary < nextFreshnessBoundary! {
            nextFreshnessBoundary = boundary
          }
        }
        if r.state != "canceled" {
          let raw = (r.parsedMeta.product ?? r.product ?? "").trimmingCharacters(in: .whitespaces)
          let normalized = (raw.isEmpty || priorityTokens.contains(raw.uppercased())) ? "未归类" : raw
          let key = normalized.lowercased()
          let preferredName = canonicalNames[key] ?? prodMap[key]?.display ?? normalized
          var cur = prodMap[key] ?? (preferredName, 0, 0, 0)
          cur.total += 1
          let isDone = ["done", "completed"].contains(r.state)
          if isDone { cur.done += 1 }
          if !isDone && isFresh { cur.fresh += 1 }
          prodMap[key] = cur
        }
      }
      if r.isTask && (r.isUrgentDecision || ["verify", "review"].contains(r.state)) {
        waiting.append(r)
      }
      if r.isSuggestion && r.state == "inbox" && (r.suggestionState ?? "pending") == "pending" {
        pendingSuggestions += 1
      }
    }
    waiting.sort { a, b in
      if a.isUrgentDecision != b.isUrgentDecision { return a.isUrgentDecision }
      return (a.priority ?? "P2") < (b.priority ?? "P2")
    }
    let p01Todos = openTodos.filter { ["P0", "P1"].contains($0.parsedMeta.priority ?? "") }.count
    let activeAgents = agents.filter { !$0.active.isEmpty }.count
    let prodStats = prodMap.map { key, v in
      ProductProgressStat(id: key, name: v.display, total: v.total, done: v.done, fresh: v.fresh)
    }
    .sorted { a, b in
      if a.open != b.open { return a.open > b.open }
      return a.total > b.total
    }
    .prefix(8)
    .map { $0 }

    let snap = BoardSnapshot(
      hasAnyWork: hasAnyWork,
      doingCount: activeRunningCount,
      waitingTasks: waiting,
      pendingSuggestionsCount: pendingSuggestions,
      p01TodoCount: p01Todos,
      fresh24Count: fresh24,
      activeAgentCount: activeAgents,
      productStats: prodStats
    )
    boardSnapshotCache = (recordsVersion, catalogVersion, nextFreshnessBoundary, snap)
    return snap
  }
  func replaceRecordsForTesting(_ items: [WorkRecord]) {
    records = items
  }
  private func rebuildDerivedCaches() {
    var byID: [String: WorkRecord] = [:]
    byID.reserveCapacity(records.count)
    var counts: [WorkflowStage: Int] = [:]
    var todos: [WorkRecord] = []
    var inbox: [WorkRecord] = []
    var proactive = 0
    var attention = 0
    var running = 0
    for r in records {
      byID[r.id] = r
      for stage in WorkflowStage.allCases where stage.matches(r) {
        counts[stage, default: 0] += 1
      }
      if r.state == "todo" {
        todos.append(r)
        if r.isTodo && !(r.owner ?? "").isEmpty { running += 1 }
      } else if r.state == "inbox" {
        inbox.append(r)
        if r.isProactive { proactive += 1 }
      }
      if r.isTask {
        if ["verify", "review", "blocked"].contains(r.state) || r.needDecision == true {
          attention += 1
        }
        if r.state == "doing" {
          running += 1
        }
      }
    }
    recordsByID = byID
    cachedStageCounts = counts
    inboxRecords = inbox
    inboxProactiveCount = proactive
    pendingAttentionCount = attention
    activeRunningCount = running
    openTodos = todos.sorted { a, b in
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
    var runningScheds = 0
    for r in records where r.isSchedule && r.state == "active" {
      if scheduleRuntime(for: r).open { runningScheds += 1 }
    }
    runningScheduleCount = runningScheds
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
  func isSecondaryProduct(_ p: ProductInfo) -> Bool {
    let k = (p.kind ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    return !k.isEmpty && k != "product"
  }
  var secondaryProductCount: Int {
    products.filter(isSecondaryProduct).count
  }
  func libraryTierTitle(_ tier: LibraryTier) -> String {
    switch tier {
    case .active: return L("主线", "Active")
    case .snapshot: return L("含快照", "+ Snapshots")
    case .all: return L("全部", "All")
    }
  }
  func libraryTierCount(_ tier: LibraryTier) -> Int {
    switch tier {
    case .active:
      return catalog.resources.filter { $0.normalizedTier == "active" }.count
    case .snapshot:
      return catalog.resources.filter { $0.normalizedTier == "active" || $0.normalizedTier == "snapshot" }.count
    case .all:
      return catalog.resources.count
    }
  }
  func filteredLibraryResources() -> [GuideInfo] {
    switch libraryTier {
    case .active:
      return catalog.resources.filter { $0.normalizedTier == "active" }
    case .snapshot:
      return catalog.resources.filter { $0.normalizedTier == "active" || $0.normalizedTier == "snapshot" }
    case .all:
      return catalog.resources
    }
  }
  private func compactResourceSubtitle(_ g: GuideInfo) -> String {
    var parts: [String] = []
    let prod = (g.product ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
    if !prod.isEmpty { parts.append(prod) }
    var shortPath = g.path
    if !prod.isEmpty {
      let marker = "/" + prod + "/"
      if let range = shortPath.range(of: marker) {
        shortPath = String(shortPath[range.upperBound...])
      } else if shortPath.hasPrefix(prod + "/") {
        shortPath = String(shortPath.dropFirst(prod.count + 1))
      }
    }
    let segs = shortPath.split(separator: "/").map(String.init)
    if segs.count > 3 {
      shortPath = segs.first! + "/…/" + segs.suffix(2).joined(separator: "/")
    }
    if !shortPath.isEmpty && shortPath != g.title {
      parts.append(shortPath)
    }
    if let updated = g.updated, updated.count >= 10 {
      parts.append(String(updated.prefix(10)))
    }
    if g.normalizedTier == "snapshot" {
      parts.append(L("快照", "Snapshot"))
    } else if g.normalizedTier == "archive" {
      parts.append(L("归档", "Archive"))
    }
    return parts.isEmpty ? g.path : parts.joined(separator: " · ")
  }
  private static let systemActors: Set<String> = ["human", "workdeck", "scheduler", "launchd", ""]
  private func agentActivity() -> [AgentInfo] {
    var entries: [String: AgentInfo] = [:]
    for r in records where r.state == "agent" && !Self.systemActors.contains(r.title.lowercased()) {
      entries[r.title] = AgentInfo(id: r.title)
    }
    for r in records where r.isTask || (r.isTodo && r.state == "todo" && !(r.owner ?? "").isEmpty) {
      for name in [r.owner, r.assignee].compactMap({ $0 })
        where !Self.systemActors.contains(name.lowercased())
      {
        if entries[name] == nil { entries[name] = AgentInfo(id: name) }
      }
      if let owner = r.owner, !Self.systemActors.contains(owner.lowercased()),
        (r.isTask && r.state == "doing") || (r.isTodo && r.state == "todo")
      {
        entries[owner, default: AgentInfo(id: owner)].active.append(r)
      }
      if r.isTask {
        for e in r.history ?? [] where !Self.systemActors.contains(e.actor.lowercased()) {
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

  var productScopedInboxRecords: [WorkRecord] {
    hasProductFilter ? inboxRecords.filter { matchesProductFilter($0) } : inboxRecords
  }
  var filteredInboxProactiveCount: Int {
    hasProductFilter ? productScopedInboxRecords.filter { $0.isProactive }.count : inboxProactiveCount
  }
  var inboxSuggestedAgents: [String] {
    Array(Set(productScopedInboxRecords.compactMap { $0.suggestedBot?.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }))
      .sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
  }
  var inboxProducts: [String] {
    Array(Set(productScopedInboxRecords.compactMap { $0.parsedMeta.product?.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }))
      .sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
  }
  var inboxPriorities: [String] {
    Array(Set(productScopedInboxRecords.compactMap { $0.parsedMeta.priority?.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }))
      .sorted { priorityRank($0) < priorityRank($1) }
  }
  var knownSuggestedAgents: [String] {
    var set = Set(["claude", "codex", "gemini", "grok-bot"])
    for a in agents where !a.id.isEmpty && a.id != "coordinator" { set.insert(a.id) }
    for r in records {
      if let b = r.suggestedBot?.trimmingCharacters(in: .whitespacesAndNewlines), !b.isEmpty { set.insert(b) }
    }
    return Array(set).sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
  }
  var hasActiveInboxFilters: Bool {
    inboxProactiveOnly || inboxAgentFilter != nil || inboxProductFilter != nil || inboxPriorityFilter != nil
  }
  func resetInboxFilters() {
    inboxProactiveOnly = false
    inboxAgentFilter = nil
    inboxProductFilter = nil
    inboxPriorityFilter = nil
  }
  var filteredInboxRecords: [WorkRecord] {
    inboxRecords.filter { r in
      if inboxProactiveOnly && !r.isProactive { return false }
      if let agent = inboxAgentFilter, !agent.isEmpty {
        guard let bot = r.suggestedBot, bot.caseInsensitiveCompare(agent) == .orderedSame else { return false }
      }
      if let prod = inboxProductFilter, !prod.isEmpty {
        guard let p = r.parsedMeta.product, p.caseInsensitiveCompare(prod) == .orderedSame else { return false }
      }
      if let prio = inboxPriorityFilter, !prio.isEmpty {
        guard let pr = r.parsedMeta.priority, pr.caseInsensitiveCompare(prio) == .orderedSame else { return false }
      }
      return true
    }
  }
  nonisolated static func matchesProduct(_ r: WorkRecord, filter: String?) -> Bool {
    guard let pf = filter, !pf.isEmpty else { return true }
    let prod = r.parsedMeta.product?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
    if pf == "__unassigned__" {
      return prod.isEmpty
    }
    return prod.caseInsensitiveCompare(pf) == .orderedSame
  }
  nonisolated static func filterDoneRecords(
    _ records: [WorkRecord],
    productFilter: String?,
    typeFilter: String?,
    actorFilter: String?
  ) -> [WorkRecord] {
    records.filter { r in
      guard WorkflowStage.done.matches(r) && matchesProduct(r, filter: productFilter) else { return false }
      if let tf = typeFilter, !tf.isEmpty {
        if tf == "task" && !r.isTask { return false }
        if tf == "todo" && !r.isTodo { return false }
      }
      if let af = actorFilter, !af.isEmpty {
        let actor = r.completedActor ?? r.owner ?? r.assignee ?? r.reportBy ?? ""
        if actor.caseInsensitiveCompare(af) != .orderedSame { return false }
      }
      return true
    }
  }
  func matchesProductFilter(_ r: WorkRecord) -> Bool {
    Self.matchesProduct(r, filter: productFilter)
  }
  var hasProductFilter: Bool {
    guard let pf = productFilter else { return false }
    return !pf.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
  }
  var hasActiveStageSubfilter: Bool {
    switch workflowStage {
    case .inbox: return hasActiveInboxFilters
    case .done: return hasActiveDoneFilters
    default: return false
    }
  }
  var hasActiveTrayFilter: Bool {
    hasProductFilter || hasActiveStageSubfilter
  }
  var hasAnyWorkspaceWork: Bool {
    records.contains { $0.isTodo || $0.isTask || $0.isIdea }
  }
  func resetAllTrayFilters() {
    productFilter = nil
    resetInboxFilters()
    resetDoneFilters()
    chooseFirst()
  }
  var productFilterDisplayName: String? {
    guard let pf = productFilter, !pf.isEmpty else { return nil }
    return pf == "__unassigned__" ? L("未归类", "Unassigned") : pf
  }
  var doneRecords: [WorkRecord] {
    records.filter { WorkflowStage.done.matches($0) && matchesProductFilter($0) }
  }
  var doneActors: [String] {
    var set = Set<String>()
    for r in doneRecords {
      if let actor = completedActor(for: r) ?? r.owner ?? r.assignee ?? r.reportBy {
        let trimmed = actor.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty { set.insert(trimmed) }
      }
    }
    return Array(set).sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
  }
  var hasActiveDoneFilters: Bool {
    doneTypeFilter != nil || doneActorFilter != nil
  }
  func resetDoneFilters() {
    doneTypeFilter = nil
    doneActorFilter = nil
  }
  var filteredDoneRecords: [WorkRecord] {
    Self.filterDoneRecords(
      records,
      productFilter: productFilter,
      typeFilter: doneTypeFilter,
      actorFilter: doneActorFilter
    )
  }
  private var trimmedSearch: String {
    search.trimmingCharacters(in: .whitespacesAndNewlines)
  }
  func matches(_ text: String) -> Bool {
    let q = trimmedSearch
    return q.isEmpty || text.localizedCaseInsensitiveContains(q)
  }
  private func matchesRecord(_ r: WorkRecord, query q: String) -> Bool {
    if r.id.localizedCaseInsensitiveContains(q)
      || r.title.localizedCaseInsensitiveContains(q)
      || r.body.localizedCaseInsensitiveContains(q)
    {
      return true
    }
    if let product = r.product, product.localizedCaseInsensitiveContains(q) { return true }
    if let owner = r.owner, owner.localizedCaseInsensitiveContains(q) { return true }
    if let assignee = r.assignee, assignee.localizedCaseInsensitiveContains(q) { return true }
    if let reporter = r.reporter, reporter.localizedCaseInsensitiveContains(q) { return true }
    if let tags = r.tags, tags.contains(where: { $0.localizedCaseInsensitiveContains(q) }) { return true }
    return false
  }
  private func matchesRow(_ row: TrayRow) -> Bool {
    let q = trimmedSearch
    guard !q.isEmpty else { return true }
    if row.id.localizedCaseInsensitiveContains(q)
      || row.title.localizedCaseInsensitiveContains(q)
      || row.subtitle.localizedCaseInsensitiveContains(q)
    {
      return true
    }
    if let r = record(for: row.id) {
      return matchesRecord(r, query: q)
    }
    return false
  }
  func workRow(_ r: WorkRecord) -> TrayRow {
    let currentState = effectiveState(r)
    if r.isSchedule {
      let rt = scheduleRuntime(for: r)
      let meta = r.parsedMeta
      let sym = rt.open ? "play.circle.fill" : (currentState == "paused" ? "pause.circle" : "repeat.circle")
      let info = [
        rt.badge,
        r.scheduleSpec,
        meta.product,
        r.scheduleTarget == "task" ? L("Agent 任务", "Agent Task") : L("个人待办", "TODO"),
      ].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
      return TrayRow(
        id: r.id, title: meta.title, subtitle: info, symbol: sym, state: currentState,
        priority: meta.priority, revision: r.revision, freshLevel: 0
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
      r.isProactive ? L("✦ 主动发现", "✦ Proactive") : nil,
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
      includeRepos: includeRepos, showInfraProducts: showInfraProducts, libraryTier: libraryTier,
      workflowStage: workflowStage,
      inboxProactiveOnly: inboxProactiveOnly, inboxAgentFilter: inboxAgentFilter,
      inboxProductFilter: inboxProductFilter, inboxPriorityFilter: inboxPriorityFilter,
      productFilter: productFilter, doneTypeFilter: doneTypeFilter, doneActorFilter: doneActorFilter)
    if rowsCacheKey == key { return cachedRows }
    let computed = computeRows()
    rowsCacheKey = key
    cachedRows = computed
    rowsVersion += 1
    return computed
  }
  private func computeRows() -> [TrayRow] {
    var result: [TrayRow] = []
    let q = trimmedSearch
    let isSearching = !q.isEmpty
    func group(_ key: String, _ title: String, _ rows: [TrayRow], always: Bool = false) {
      let visible = isSearching ? rows.filter(matchesRow) : rows
      guard !visible.isEmpty || (always && !isSearching) else { return }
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
      let allActive = records
        .filter { $0.isTask && ["doing", "ready", "backlog"].contains($0.state) && !$0.isUrgentDecision }
        .sorted {
          ($0.state == "doing" ? 0 : 1, priorityRank($0.priority), $1.updated)
            < ($1.state == "doing" ? 0 : 1, priorityRank($1.priority), $0.updated)
        }
      let activeTasks = (isSearching ? allActive : Array(allActive.prefix(12))).map(workRow)
      let allIdeas = records
        .filter { $0.isIdea && $0.state == "inbox" }
        .sorted { $0.updated > $1.updated }
      let ideas = (isSearching ? allIdeas : Array(allIdeas.prefix(8))).map(workRow)
      let allTodos = records
        .filter { $0.isTodo && $0.state == "todo" }
        .sorted { (priorityRank($0.priority), $1.updated) < (priorityRank($1.priority), $0.updated) }
      let activeTodos = (isSearching ? allTodos : Array(allTodos.prefix(10))).map(workRow)
      let allDone = records
        .filter { ($0.isTask && $0.state == "done") || ($0.isTodo && $0.state == "completed") || (isSearching && $0.state == "canceled") }
        .sorted { $0.updated > $1.updated }
      let recentDone = (isSearching ? allDone : Array(allDone.prefix(6))).map(workRow)
      group("board-attention", "待我拍板 / 验收", attention)
      group("board-active", "正在推进", activeTasks)
      group("board-inbox", "新想法 / 建议", ideas)
      group("board-todos", "活跃待办", activeTodos)
      group("board-done", "最近完成", recentDone)
    case .history:
      return []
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
      ].filter(matchesRow)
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
      if isSearching {
        let attention = records.filter {
          matchesProductFilter($0) && ($0.isUrgentDecision || ["review", "verify"].contains($0.state))
        }.sorted { ($0.priority ?? "P2") < ($1.priority ?? "P2") }
        group("review", "待确认", attention.map(workRow))
        group("todos", "待办", openTodos.filter { matchesProductFilter($0) }.map(workRow))
        group(
          "tasks", "进行中",
          records.filter { matchesProductFilter($0) && $0.isTask && ["ready", "doing", "backlog"].contains($0.state) }
            .sorted { ($0.priority ?? "P2") < ($1.priority ?? "P2") }.map(workRow))
        group("ideas", "收集", records.filter { matchesProductFilter($0) && $0.state == "inbox" }.map(workRow))
        group(
          "complete", "已完成",
          records.filter { matchesProductFilter($0) && ["completed", "done", "canceled", "organized"].contains($0.state) }
            .sorted { $0.updated > $1.updated }.map(workRow))
      } else {
        switch workflowStage {
        case .todo:
          group("todos", "待办", openTodos.filter { matchesProductFilter($0) }.map(workRow), always: true)
        case .inbox:
          let items = filteredInboxRecords.filter { matchesProductFilter($0) }.sorted { $0.updated > $1.updated }
          group("ideas", "收集", items.map(workRow), always: true)
        case .confirm:
          let items = records.filter { matchesProductFilter($0) && workflowStage.matches($0) }.sorted { a, b in
            if a.isUrgentDecision != b.isUrgentDecision { return a.isUrgentDecision }
            return (a.priority ?? "P2") < (b.priority ?? "P2")
          }
          group("review", "待确认", items.map(workRow), always: true)
        case .active:
          let items = records.filter { matchesProductFilter($0) && workflowStage.matches($0) }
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
          let items = filteredDoneRecords.sorted { $0.updated > $1.updated }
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
      let core = products.filter { !isSecondaryProduct($0) }
      let secondary = products.filter(isSecondaryProduct)
      group(
        "products", L("核心产品", "Core Products"),
        core.map { p in
          let sub = (p.shape?.isEmpty == false ? p.shape! : (p.summary.isEmpty ? L("定位待补充", "Summary pending") : p.summary))
          return TrayRow(id: "product:" + p.name, title: p.name, subtitle: sub, symbol: "square.stack.3d.up")
        })
      if showInfraProducts || isSearching {
        group(
          "products_infra", L("基础设施与运维", "Infrastructure & Ops"),
          secondary.map { p in
            let sub = (p.shape?.isEmpty == false ? p.shape! : (p.summary.isEmpty ? L("基础设施仓库", "Infrastructure repo") : p.summary))
            return TrayRow(id: "product:" + p.name, title: p.name, subtitle: sub, symbol: "wrench.and.screwdriver")
          })
      }
    case .library:
      let docs = filteredLibraryResources()
      for cat in docs.map(\.category).reduce(
        into: [String](), { if !$0.contains($1) { $0.append($1) } })
      {
        group(
          cat, cat,
          docs.filter { $0.category == cat }.map { g in
            TrayRow(
              id: "guide:" + g.path, title: g.title, subtitle: compactResourceSubtitle(g),
              symbol: "doc.text")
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
    if isSearching && result.isEmpty {
      let fallback = records
        .filter { matchesRecord($0, query: q) }
        .sorted {
          let aExact = $0.id.caseInsensitiveCompare(q) == .orderedSame
          let bExact = $1.id.caseInsensitiveCompare(q) == .orderedSame
          if aExact != bExact { return aExact }
          return $0.updated > $1.updated
        }
        .map(workRow)
      if !fallback.isEmpty {
        result.append(
          TrayRow(
            id: "section:global-search", title: L("全局匹配", "All Matches"), subtitle: "",
            symbol: "", section: true))
        result.append(contentsOf: fallback)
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
      if agentName != "coordinator" { agentName = "coordinator" }
      if area != .agent { area = .agent }
      if !search.isEmpty { search = "" }
      if route != nil { route = nil }
      if selected != nil { selected = nil }
    }
  }
  func navigate(_ a: DeskArea) {
    if area != a { area = a }
    if !search.isEmpty { search = "" }
    if route != nil { route = nil }
    let nextSelected: String?
    if a == .agent || a == .board || a == .history {
      nextSelected = nil
    } else {
      nextSelected = rows().first(where: { !$0.section })?.id
    }
    if selected != nextSelected { selected = nextSelected }
  }
  func jumpToStage(_ stage: WorkflowStage) {
    if workflowStage != stage { workflowStage = stage }
    navigate(.tray)
  }
  func openGuide() {
    if area != .settings { area = .settings }
    if !search.isEmpty { search = "" }
    if route != nil { route = nil }
    if selected != "guide" { selected = "guide" }
  }
  func openSettings() {
    if area != .settings { area = .settings }
    if !search.isEmpty { search = "" }
    if route != nil { route = nil }
    if selected != "paths" { selected = "paths" }
  }
  func openHistory() {
    if area != .history { area = .history }
    if !search.isEmpty { search = "" }
    if route != nil { route = nil }
    if selected != nil { selected = nil }
    loadSyncHistory()
  }
  func openRecord(_ record: WorkRecord) {
    reveal(record)
  }
  func filterByProduct(_ name: String) {
    if area != .tray { area = .tray }
    if route != nil { route = nil }
    if !search.isEmpty { search = "" }
    let nextFilter = name == "未归类" ? "__unassigned__" : name
    if productFilter != nextFilter { productFilter = nextFilter }
    if inboxProductFilter != nil { inboxProductFilter = nil }
    let nextSelected = rows().first(where: { !$0.section })?.id
    if selected != nextSelected { selected = nextSelected }
  }
  func chooseFirst() {
    if area == .history { return }
    let q = trimmedSearch
    if q.isEmpty && (area == .agent || area == .board) && selected == nil { return }
    let all = rows().filter { !$0.section }
    if !q.isEmpty {
      if let exact = all.first(where: { $0.id.caseInsensitiveCompare(q) == .orderedSame }) {
        if selected != exact.id { selected = exact.id }
        return
      }
      if !all.contains(where: { $0.id == selected }), selected != all.first?.id {
        selected = all.first?.id
      }
      return
    }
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
    if route != nil { route = nil }
    if selected != id { selected = id }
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
      if let owner = info.githubOwner, !owner.isEmpty {
        ActorAvatarRegistry.humanGitHubHandle = owner
      }
    } catch {
      syncAvailable = false
      syncBranch = ""
      syncRemoteURL = ""
      syncWebURL = ""
      syncHasUpstream = false
    }
  }
  func loadSyncHistory() {
    guard !loadingSyncHistory else { return }
    loadingSyncHistory = true
    Task {
      defer { self.loadingSyncHistory = false }
      do {
        let hist = try await api.get(SyncHistoryResponse.self, "sync", ["state": "history"])
        self.syncHistory = hist
        if let owner = hist.githubOwner, !owner.isEmpty {
          ActorAvatarRegistry.humanGitHubHandle = owner
        }
      } catch {
        self.notify(error.localizedDescription)
      }
    }
  }
  func installSyncHook() {
    Task {
      do {
        _ = try await api.request("sync", ["state": "hooks-install"])
        self.notify(L("已启用 post-commit 自动推送 Hook（首次秒推 / 60s 合并）", "Enabled post-commit auto-push hook"))
        self.loadSyncHistory()
      } catch {
        self.notify(error.localizedDescription)
      }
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
          let label = (result.commitSubject?.isEmpty == false ? result.commitSubject : result.summary) ?? "工作区变更"
          ops.append("已提交：" + label)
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
  func scheduleAutoCommit(milestone: Bool) {
    guard autoCommitMilestonesEnabled, syncAvailable else { return }
    if !milestone && pendingLocalCommitTask != nil && pendingLocalCommitIsMilestone {
      return
    }
    pendingLocalCommitTask?.cancel()
    pendingLocalCommitIsMilestone = milestone
    let delayNs: UInt64 = milestone ? 3_000_000_000 : 90_000_000_000
    pendingLocalCommitTask = Task { @MainActor [weak self] in
      try? await Task.sleep(nanoseconds: delayNs)
      guard let self, !Task.isCancelled else { return }
      self.pendingLocalCommitTask = nil
      self.pendingLocalCommitIsMilestone = false
      guard self.autoCommitMilestonesEnabled, self.syncAvailable, !self.syncing else { return }
      do {
        let res = try await self.api.get(SyncAutoResult.self, "sync", ["state": "commit"])
        if res.committed {
          self.syncDetail = "已本地提交：" + ((res.commitSubject?.isEmpty == false ? res.commitSubject : res.summary) ?? "工作区变更")
          if self.syncHasUpstream {
            self.scheduleThrottledRemotePush()
          }
        }
      } catch {
        // Silent fallback: never interrupt user flow on background local commit.
      }
    }
  }
  private func scheduleThrottledRemotePush() {
    pendingRemotePushTask?.cancel()
    pendingRemotePushTask = Task { @MainActor [weak self] in
      try? await Task.sleep(nanoseconds: 60_000_000_000)
      guard let self, !Task.isCancelled else { return }
      self.pendingRemotePushTask = nil
      guard self.autoCommitMilestonesEnabled, self.syncAvailable, self.syncHasUpstream, !self.syncing else { return }
      do {
        _ = try await self.api.get(SyncAutoResult.self, "sync", ["state": "auto"])
      } catch {
        // Respects server-side 429 cooldown and avoids intrusive alerts.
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
        let nextNotices = sortedOpenNotices(notices)
        if openNotices != nextNotices { openNotices = nextNotices }
      } else if data.records != nil && !openNotices.isEmpty {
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
        scheduleAutoCommit(milestone: false)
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
        let isMilestone = ["accept", "report", "reopen", "approve"].contains(action)
          || (action == "todo.set" && (extra["state"] as? String) == "completed")
        scheduleAutoCommit(milestone: isMilestone)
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

