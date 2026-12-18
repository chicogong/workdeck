import Foundation

struct ExperienceAction: Equatable, Identifiable {
  enum Kind: Equatable {
    case externalURL(URL)
    case localPreview(URL, port: String)
    case guide(String)
    case finder(URL)
  }

  let id: String
  let label: String
  let symbol: String
  let priority: Int
  let kind: Kind
}

struct NotificationCandidate: Equatable {
  let recordID: String
  let title: String
  let body: String
}

private let trailingPunctuation = CharacterSet(
  charactersIn: "、。）」】），；：！？)}],.;:`\"'!?"
)

private func cleanExtractedToken(_ raw: String) -> String {
  var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
  while let last = s.unicodeScalars.last, trailingPunctuation.contains(last) {
    s.removeLast()
  }
  if s.hasPrefix("`") && s.hasSuffix("`") && s.count > 2 {
    s = String(s.dropFirst().dropLast())
  }
  return s
}

private func isLoopbackHost(_ host: String) -> Bool {
  let lower = host.lowercased()
  return lower == "localhost" || lower == "127.0.0.1"
}

private func classifyURL(_ raw: String) -> ExperienceAction? {
  let cleaned = cleanExtractedToken(raw)
  guard let url = URL(string: cleaned), let scheme = url.scheme?.lowercased(),
    let host = url.host?.lowercased()
  else { return nil }

  if scheme == "http" {
    guard isLoopbackHost(host) else { return nil }
    let portText = url.port.map { ":\($0)" } ?? ""
    return ExperienceAction(
      id: "url:" + url.absoluteString,
      label: portText.isEmpty ? "本地预览" : "本地预览 (\(portText))",
      symbol: "globe",
      priority: 2,
      kind: .localPreview(url, port: portText)
    )
  }

  guard scheme == "https" else { return nil }

  if host == "github.com" || host.hasSuffix(".github.com") {
    let parts = url.pathComponents
    if let pullIdx = parts.firstIndex(of: "pull"), pullIdx + 1 < parts.count {
      let num = parts[pullIdx + 1]
      return ExperienceAction(
        id: "url:" + url.absoluteString,
        label: Int(num) != nil ? "打开 PR #\(num)" : "打开 PR",
        symbol: "arrow.triangle.pull",
        priority: 1,
        kind: .externalURL(url)
      )
    }
    if let issueIdx = parts.firstIndex(of: "issues"), issueIdx + 1 < parts.count {
      let num = parts[issueIdx + 1]
      return ExperienceAction(
        id: "url:" + url.absoluteString,
        label: Int(num) != nil ? "打开 Issue #\(num)" : "打开 Issue",
        symbol: "exclamationmark.circle",
        priority: 1,
        kind: .externalURL(url)
      )
    }
    if parts.contains("actions") {
      return ExperienceAction(
        id: "url:" + url.absoluteString,
        label: "查看 CI",
        symbol: "checkmark.seal",
        priority: 4,
        kind: .externalURL(url)
      )
    }
    return ExperienceAction(
      id: "url:" + url.absoluteString,
      label: "打开 GitHub",
      symbol: "link",
      priority: 4,
      kind: .externalURL(url)
    )
  }

  return ExperienceAction(
    id: "url:" + url.absoluteString,
    label: "打开预览",
    symbol: "safari",
    priority: 2,
    kind: .externalURL(url)
  )
}

private func resolveWorkspacePath(_ raw: String, workspaceRoot: URL) -> ExperienceAction? {
  var cleaned = cleanExtractedToken(raw)
  while cleaned.hasPrefix("./") { cleaned = String(cleaned.dropFirst(2)) }
  guard !cleaned.isEmpty,
    !cleaned.contains("://"),
    !cleaned.hasPrefix("/"),
    !cleaned.hasPrefix("~"),
    !cleaned.contains("..")
  else { return nil }
  let lower = cleaned.lowercased()
  if lower.contains("/personal/notes/") || lower.hasPrefix("personal/notes/") {
    return nil
  }

  let rootReal = workspaceRoot.resolvingSymlinksInPath().standardizedFileURL.path
  let candidate = workspaceRoot.appendingPathComponent(cleaned).resolvingSymlinksInPath().standardizedFileURL
  guard candidate.path == rootReal || candidate.path.hasPrefix(rootReal + "/") else { return nil }
  if candidate.path.lowercased().contains("/personal/notes/") { return nil }
  guard FileManager.default.fileExists(atPath: candidate.path) else { return nil }

  let base = candidate.lastPathComponent
  if lower.hasSuffix(".md") {
    return ExperienceAction(
      id: "guide:" + cleaned,
      label: "阅读 " + base,
      symbol: "doc.text",
      priority: 3,
      kind: .guide(cleaned)
    )
  }
  return ExperienceAction(
    id: "finder:" + candidate.path,
    label: "在 Finder 显示 " + base,
    symbol: "folder",
    priority: 3,
    kind: .finder(candidate)
  )
}

private let urlRegex = try? NSRegularExpression(
  pattern: #"https?://[^\s<>\"'\)\]\u{3000}-\u{303F}\u{4E00}-\u{9FFF}\u{FF00}-\u{FFEF}]+"#,
  options: [.caseInsensitive]
)

private let relPathRegex = try? NSRegularExpression(
  pattern: #"(?:^|[\s`('\"（【])((?:[A-Za-z0-9._-]+/)+[A-Za-z0-9._-]+(?:\.[A-Za-z0-9]+)?)"#,
  options: []
)

func extractExperienceActions(
  for record: WorkRecord,
  workspaceRoot: URL,
  maxCount: Int = 4
) -> [ExperienceAction] {
  var results: [ExperienceAction] = []
  var seen = Set<String>()

  func add(_ action: ExperienceAction?) {
    guard let action, seen.insert(action.id).inserted else { return }
    results.append(action)
  }

  if let issue = record.issueURL, !issue.isEmpty {
    add(classifyURL(issue))
  }
  if let u = record.url, !u.isEmpty {
    add(classifyURL(u))
  }
  if let doc = record.doc, !doc.isEmpty {
    add(resolveWorkspacePath(doc, workspaceRoot: workspaceRoot))
  }

  var texts: [String] = []
  if let steps = record.steps, !steps.isEmpty { texts.append(steps) }
  if let evidence = record.evidence, !evidence.isEmpty { texts.append(evidence) }
  if let report = record.report, !report.isEmpty { texts.append(report) }
  if record.state == "review", let plan = record.plan, !plan.isEmpty { texts.append(plan) }
  if record.isTodo, !record.body.isEmpty { texts.append(record.body) }

  for text in texts {
    let nsRange = NSRange(text.startIndex..., in: text)
    if let matches = urlRegex?.matches(in: text, range: nsRange) {
      for m in matches {
        if let r = Range(m.range, in: text) {
          add(classifyURL(String(text[r])))
        }
      }
    }
    if let matches = relPathRegex?.matches(in: text, range: nsRange) {
      for m in matches where m.numberOfRanges >= 2 {
        if let r = Range(m.range(at: 1), in: text) {
          add(resolveWorkspacePath(String(text[r]), workspaceRoot: workspaceRoot))
        }
      }
    }
  }

  results.sort { a, b in
    if a.priority != b.priority { return a.priority < b.priority }
    return a.id < b.id
  }
  if results.count > maxCount {
    return Array(results.prefix(maxCount))
  }
  return results
}

/// V3.2 双节奏提醒：默认对阻塞/需拍板/方案评审与新开告警 Notice 发送原生应用通知；
/// verify 交付默认静默累计到 Dock 角标，也可按需开启即时通知。
func detectNotificationCandidates(
  previousStates: [String: String],
  records: [WorkRecord],
  notifyOnVerify: Bool = false
) -> [NotificationCandidate] {
  var out: [NotificationCandidate] = []
  for r in records {
    let prev = previousStates[r.id]
    guard prev != r.state else { continue }
    if r.isTask {
      switch r.state {
      case "review":
        let actor = r.planBy ?? r.owner ?? "Agent"
        out.append(
          NotificationCandidate(
            recordID: r.id,
            title: "待方案评审 · WorkDeck",
            body: "\(r.title)（\(actor) 已提交方案）"
          ))
      case "blocked":
        let actor = r.owner ?? "Agent"
        let urgent = r.needDecision == true
        out.append(
          NotificationCandidate(
            recordID: r.id,
            title: urgent ? "急需拍板 · WorkDeck" : "任务受阻 · WorkDeck",
            body: "\(r.title)（\(actor) \(urgent ? "需要你拍板后继续" : "登记了阻塞")）"
          ))
      case "verify" where notifyOnVerify:
        let actor = r.reportBy ?? r.owner ?? "Agent"
        let summary = (r.report ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let detail = summary.isEmpty ? "\(actor) 已提交交付，点击验收" : summary
        out.append(
          NotificationCandidate(
            recordID: r.id,
            title: "待验收：\(r.title)",
            body: detail
          ))
      default:
        break
      }
    } else if r.isNotice && r.state == "open" {
      let sev = (r.severity ?? "warn").lowercased()
      let prefix = sev == "critical" ? "严重告警" : (sev == "info" ? "工作区提醒" : "运行告警")
      let detail = r.body.trimmingCharacters(in: .whitespacesAndNewlines)
      out.append(
        NotificationCandidate(
          recordID: r.id,
          title: "\(prefix) · \(r.title)",
          body: detail.isEmpty ? "点击打开 WorkDeck 处理该信号" : detail
        ))
    }
  }
  return out
}
