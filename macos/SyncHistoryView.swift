import SwiftUI

enum SyncHistoryFilterMode: String, CaseIterable, Identifiable {
  case all = "全部"
  case structured = "里程碑"
  case legacy = "历史旧提交"
  var id: String { rawValue }
}

struct SyncHistoryListView: View {
  @ObservedObject var model: WorkspaceModel
  @State private var selectedActor: String? = nil
  @State private var filterMode: SyncHistoryFilterMode = .all
  @State private var searchText: String = ""

  private var history: SyncHistoryResponse? { model.syncHistory }

  private var filteredCommits: [SyncHistoryCommit] {
    guard let commits = history?.commits else { return [] }
    let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    return commits.filter { c in
      if let actor = selectedActor, c.actor.lowercased() != actor.lowercased() {
        return false
      }
      switch filterMode {
      case .all: break
      case .structured: if !c.structured { return false }
      case .legacy: if c.structured { return false }
      }
      if !q.isEmpty {
        let hay = [c.displayTitle, c.subject, c.actor, c.product ?? "", c.shortSHA]
          .joined(separator: " ")
          .lowercased()
        if !hay.contains(q) { return false }
      }
      return true
    }
  }

  private var groupedCommits: [(label: String, items: [SyncHistoryCommit])] {
    let cal = Calendar.current
    var today: [SyncHistoryCommit] = []
    var yesterday: [SyncHistoryCommit] = []
    var earlier: [SyncHistoryCommit] = []
    for c in filteredCommits {
      if let d = workDate(c.committedAt) {
        if cal.isDateInToday(d) {
          today.append(c)
        } else if cal.isDateInYesterday(d) {
          yesterday.append(c)
        } else {
          earlier.append(c)
        }
      } else {
        earlier.append(c)
      }
    }
    var groups: [(String, [SyncHistoryCommit])] = []
    if !today.isEmpty { groups.append((model.L("今天", "Today"), today)) }
    if !yesterday.isEmpty { groups.append((model.L("昨天", "Yesterday"), yesterday)) }
    if !earlier.isEmpty { groups.append((model.L("更早", "Earlier"), earlier)) }
    return groups
  }

  var body: some View {
    VStack(spacing: 0) {
      statusBanner
      Divider()
      actorFilterStrip
      filterRow
      Divider()

      if model.loadingSyncHistory && history == nil {
        VStack(spacing: 10) {
          ProgressView().controlSize(.small)
          Text(model.L("正在读取提交历史…", "Loading commit history…"))
            .font(.caption)
            .foregroundStyle(Color.secondary)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
      } else {
        let groups = groupedCommits
        if groups.isEmpty {
          let hasFilter = selectedActor != nil || filterMode != .all
            || !searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
          VStack(spacing: 8) {
            Image(systemName: "clock.arrow.circlepath")
              .font(.system(size: 26))
              .foregroundStyle(Color.secondary.opacity(0.6))
            Text(
              hasFilter
                ? model.L("暂无匹配的提交记录", "No matching commits")
                : model.L("暂无提交记录", "No commits yet")
            )
              .font(.subheadline.weight(.medium))
              .foregroundStyle(Color.secondary)
            if hasFilter {
              Button(model.L("重置筛选", "Reset Filters")) {
                selectedActor = nil
                filterMode = .all
                searchText = ""
              }
              .buttonStyle(.bordered)
              .controlSize(.small)
            }
          }
          .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
          ScrollView {
            LazyVStack(alignment: .leading, spacing: 12) {
              ForEach(groups, id: \.label) { group in
                LazyVStack(alignment: .leading, spacing: 6) {
                HStack {
                  Text(group.label)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(Color.secondary)
                  Spacer()
                  Text("\(group.items.count)")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(Color.secondary.opacity(0.8))
                }
                .padding(.horizontal, 4)

                  ForEach(group.items) { commit in
                    commitRow(commit)
                  }
                }
              }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
          }
        }
      }
    }
    .onAppear {
      if model.syncHistory == nil {
        model.loadSyncHistory()
      }
    }
  }

  private var statusBanner: some View {
    VStack(alignment: .leading, spacing: 8) {
      VStack(alignment: .leading, spacing: 6) {
        HStack(spacing: 6) {
          Circle()
            .fill((history?.aheadCount ?? 0) > 0 ? Color.orange : Color.secondary)
            .frame(width: 8, height: 8)
          Text(history?.branch.isEmpty == false ? (history?.branch ?? "main") : "main")
            .font(.caption.weight(.semibold).monospaced())
            .lineLimit(1)
            .truncationMode(.tail)
          if let h = history, let st = h.sync {
            Text(model.L("\(st.dirty) 未提交 · ↑\(h.aheadCount) ↓\(st.behind)", "\(st.dirty) unsaved · ↑\(h.aheadCount) ↓\(st.behind)"))
              .font(.caption2.monospacedDigit())
              .foregroundStyle(Color.secondary)
              .lineLimit(1)
              .fixedSize(horizontal: true, vertical: false)
            if h.aheadCount > 0 && st.behind > 0 {
              Text(model.L("已分叉", "Diverged"))
                .font(.caption2.weight(.semibold))
                .foregroundStyle(.orange)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
            }
          }
          Spacer(minLength: 4)
          Button {
            model.loadSyncHistory()
          } label: {
            Image(systemName: "arrow.clockwise")
              .font(.system(size: 11, weight: .semibold))
          }
          .buttonStyle(.borderless)
          .help(model.L("刷新提交历史", "Refresh commit history"))
        }

        HStack(spacing: 6) {
          if model.selected != nil {
            Button {
              model.select(nil)
            } label: {
              Label(model.L("统计总览", "Overview"), systemImage: "chart.bar.xaxis")
                .font(.caption2.weight(.medium))
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
            }
            .buttonStyle(.bordered)
            .controlSize(.mini)
            .fixedSize(horizontal: true, vertical: false)
            .help(model.L("返回协作者统计总览", "Back to contributor overview"))
          }
          Spacer(minLength: 4)
          Button {
            model.syncAuto()
          } label: {
            Text(model.syncing ? model.L("同步中…", "Syncing…") : model.L("立即同步", "Sync"))
              .font(.caption2.weight(.medium))
              .lineLimit(1)
              .fixedSize(horizontal: true, vertical: false)
          }
          .buttonStyle(.bordered)
          .controlSize(.mini)
          .fixedSize(horizontal: true, vertical: false)
          .disabled(model.syncing)
        }
      }

      if let st = history?.sync {
        let checked = st.lastChecked ?? model.L("尚未核对", "Never checked")
        Text(st.hasUpstream != true ? model.L("无上游", "No upstream") :
          (st.checkFailed == true ? model.L("远端未知 · ", "Remote unknown · ") : "") +
          model.L("上次联网 \(checked)", "Last checked \(checked)"))
          .font(.caption2).foregroundStyle(Color.secondary)
        if let failure = st.lastPushError, !failure.isEmpty {
          Text(failure).font(.caption2).foregroundStyle(.orange)
        }
      }
      HStack(spacing: 6) {
        let hookOn = history?.hookInstalled ?? false
        Image(systemName: hookOn ? "bolt.circle.fill" : "bolt.slash.circle")
          .font(.system(size: 11))
          .foregroundStyle(hookOn ? adaptivePine : Color.secondary)
        Text(history?.hookMessage ?? model.L("检查钩子状态", "Check hook status"))
        .font(.caption2)
        .foregroundStyle(Color.secondary)
        .lineLimit(1)
        Spacer()
        if !hookOn {
          Button(model.L("一键启用", "Enable")) {
            model.installSyncHook()
          }
          .buttonStyle(.borderedProminent)
          .tint(adaptivePine)
          .controlSize(.mini)
        }
      }
    }
    .padding(.horizontal, 14)
    .padding(.vertical, 10)
    .background(Color.primary.opacity(0.02))
  }

  private var actorFilterStrip: some View {
    ScrollView(.horizontal, showsIndicators: false) {
      HStack(spacing: 6) {
        actorChip(
          actor: nil,
          label: model.L("全部", "All"),
          count: history?.totalCommits ?? 0,
          active: selectedActor == nil
        )
        ForEach(history?.actors ?? []) { st in
          actorChip(
            actor: st.actor,
            label: st.actor,
            count: st.count,
            active: selectedActor?.lowercased() == st.actor.lowercased()
          )
        }
      }
      .padding(.horizontal, 12)
      .padding(.vertical, 8)
    }
  }

  private func actorChip(actor: String?, label: String, count: Int, active: Bool) -> some View {
    Button {
      selectedActor = actor
    } label: {
      HStack(spacing: 5) {
        if let actor {
          ActorAvatarView(actor: actor, size: 16)
        }
        Text(label)
          .font(.caption2.weight(active ? .semibold : .medium))
          .lineLimit(1)
        Text("\(count)")
          .font(.caption2.monospacedDigit())
          .foregroundStyle(active ? Color.white.opacity(0.85) : Color.secondary)
      }
      .padding(.leading, actor == nil ? 9 : 4)
      .padding(.trailing, 8)
      .padding(.vertical, 4)
      .foregroundStyle(active ? Color.white : Color.primary)
      .background(
        Capsule(style: .continuous)
          .fill(active ? adaptivePine : Color.primary.opacity(0.05))
      )
    }
    .buttonStyle(.plain)
  }

  private var filterRow: some View {
    ScrollView(.horizontal, showsIndicators: false) {
      HStack(spacing: 6) {
        ForEach(SyncHistoryFilterMode.allCases) { mode in
          let active = filterMode == mode
          Button {
            filterMode = mode
          } label: {
            Text(mode.rawValue)
              .font(.caption2.weight(active ? .semibold : .regular))
              .lineLimit(1)
              .fixedSize(horizontal: true, vertical: false)
              .foregroundStyle(active ? adaptivePine : Color.secondary)
              .padding(.horizontal, 8)
              .padding(.vertical, 3)
              .background(
                RoundedRectangle(cornerRadius: 6, style: .continuous)
                  .fill(active ? adaptivePine.opacity(0.12) : Color.clear)
              )
          }
          .buttonStyle(.plain)
        }
        if let h = history {
          Text("\(h.structuredCount)/\(h.totalCommits) " + model.L("结构化", "structured"))
            .font(.caption2)
            .lineLimit(1)
            .fixedSize(horizontal: true, vertical: false)
            .foregroundStyle(Color.secondary)
            .padding(.leading, 4)
        }
      }
      .padding(.horizontal, 12)
    }
    .padding(.bottom, 8)
  }

  private func commitRow(_ c: SyncHistoryCommit) -> some View {
    let isSelected = model.selected == "commit:" + c.sha
    return Button {
      model.select("commit:" + c.sha)
    } label: {
      HStack(alignment: .top, spacing: 9) {
        ActorAvatarView(actor: c.actor, size: 24)
          .padding(.top, 1)
        VStack(alignment: .leading, spacing: 4) {
          Text(c.displayTitle)
            .font(.system(size: 12.5, weight: .medium))
            .foregroundStyle(Color.primary)
            .lineLimit(2)
            .multilineTextAlignment(.leading)

          HStack(spacing: 6) {
            Text(c.actor)
              .font(.caption2.weight(.medium))
              .lineLimit(1)
              .fixedSize(horizontal: true, vertical: false)
              .foregroundStyle(Color.secondary)
            if let prod = c.product, !prod.isEmpty {
              Text(prod)
                .font(.caption2)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .foregroundStyle(adaptivePine)
                .padding(.horizontal, 5)
                .padding(.vertical, 1)
                .background(RoundedRectangle(cornerRadius: 4).fill(adaptivePine.opacity(0.10)))
            }
            if !c.pushed {
              Text(model.L("仅本地", "Local"))
                .font(.caption2.weight(.semibold))
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .foregroundStyle(Color.orange)
                .padding(.horizontal, 5)
                .padding(.vertical, 1)
                .background(RoundedRectangle(cornerRadius: 4).fill(Color.orange.opacity(0.14)))
            }
            Spacer(minLength: 4)
            Text(relativeTimeString(c.committedAt))
              .font(.caption2)
              .lineLimit(1)
              .fixedSize(horizontal: true, vertical: false)
              .foregroundStyle(Color.secondary.opacity(0.85))
          }
        }
      }
      .padding(.horizontal, 10)
      .padding(.vertical, 8)
      .background(
        RoundedRectangle(cornerRadius: 9, style: .continuous)
          .fill(isSelected ? adaptivePine.opacity(0.12) : Color.primary.opacity(0.025))
      )
      .overlay(
        RoundedRectangle(cornerRadius: 9, style: .continuous)
          .strokeBorder(isSelected ? adaptivePine.opacity(0.42) : Color.primary.opacity(0.05), lineWidth: 1)
      )
    }
    .buttonStyle(.plain)
  }

  private func relativeTimeString(_ iso: String) -> String {
    guard let d = workDate(iso) else { return String(iso.prefix(10)) }
    let secs = Int(Date().timeIntervalSince(d))
    if secs < 60 { return model.L("刚刚", "just now") }
    if secs < 3600 { return "\(secs / 60)" + model.L("分钟前", "m ago") }
    if secs < 86400 { return "\(secs / 3600)" + model.L("小时前", "h ago") }
    return "\(secs / 86400)" + model.L("天前", "d ago")
  }
}

struct SyncHistoryDetailView: View {
  @ObservedObject var model: WorkspaceModel
  let commit: SyncHistoryCommit?
  private enum OverviewTab: String, CaseIterable, Identifiable {
    case timeline
    case contributors
    var id: String { rawValue }
  }
  @State private var showRawMessage = false
  @State private var overviewTab: OverviewTab = .timeline

  var body: some View {
    if let c = commit {
      commitDetail(c)
    } else {
      overviewPage
    }
  }

  private var overviewPage: some View {
    let h = model.syncHistory
    let delivery = WorkTimelineBuilder.deliverySummary(records: model.records)
    let proactive = WorkTimelineBuilder.proactiveStats(records: model.records)
    return DetailPage(
      label: model.L("提交历史", "Commit History"),
      title: model.L("实时完成时间线与协作者统计", "Live Timeline & Contributors"),
      icon: "clock.arrow.circlepath"
    ) {
      if let h {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), spacing: 10)], spacing: 10) {
          statBox(title: model.L("最近提交", "Recent Commits"), value: "\(h.totalCommits)", sub: model.L("分支 \(h.branch) · 待推 \(h.aheadCount)", "Branch \(h.branch) · \(h.aheadCount) ahead"))
          statBox(title: model.L("交付与完成", "Delivered"), value: "\(delivery.completed)", sub: delivery.pendingVerify > 0 ? model.L("待验收 \(delivery.pendingVerify) 项", "\(delivery.pendingVerify) pending verify") : model.L("任务与待办闭环", "Tasks & TODOs closed"))
          statBox(title: model.L("✦ 主动发现闭环", "✦ Proactive Closed"), value: proactive.total > 0 ? "\(proactive.closed)/\(proactive.total)" : "0", sub: model.L("Agent 主动巡检发现", "Agent proactive discoveries"))
          statBox(title: model.L("活跃协作者", "Contributors"), value: "\(h.actors.count)", sub: model.L("含真人与 AI Agent", "Human & AI Agents"))
        }

        HStack(spacing: 6) {
          ForEach(OverviewTab.allCases) { tab in
            let active = overviewTab == tab
            Button {
              overviewTab = tab
            } label: {
              Text(tab == .timeline ? model.L("实时时间线", "Live Timeline") : model.L("协作者分布", "Contributors"))
                .font(.caption.weight(active ? .semibold : .medium))
                .lineLimit(1)
                .foregroundStyle(active ? Color.white : Color.primary)
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .background(Capsule().fill(active ? adaptivePine : Color.secondary.opacity(0.11)))
                .fixedSize(horizontal: true, vertical: false)
            }
            .buttonStyle(.plain)
          }
          Spacer()
        }

        if overviewTab == .timeline {
          LiveTimelineSectionView(model: model, commits: h.commits)
        } else if !h.actors.isEmpty {
          VStack(alignment: .leading, spacing: 10) {
            Text(model.L("协作者提交分布", "Commits by Contributor"))
              .font(.headline)
            let maxCount = max(1, h.actors.map(\.count).max() ?? 1)
            ForEach(h.actors) { st in
              HStack(spacing: 10) {
                ActorAvatarView(actor: st.actor, size: 26)
                VStack(alignment: .leading, spacing: 3) {
                  HStack {
                    Text(st.actor).font(.subheadline.weight(.semibold))
                    if let prods = st.products, !prods.isEmpty {
                      Text(prods.prefix(3).joined(separator: " · "))
                        .font(.caption2)
                        .foregroundStyle(Color.secondary)
                    }
                    Spacer()
                    Text("\(st.count) " + model.L("次提交", "commits"))
                      .font(.caption.monospacedDigit())
                      .foregroundStyle(Color.secondary)
                  }
                  GeometryReader { geo in
                    RoundedRectangle(cornerRadius: 4, style: .continuous)
                      .fill(adaptivePine.opacity(0.14))
                      .overlay(alignment: .leading) {
                        RoundedRectangle(cornerRadius: 4, style: .continuous)
                          .fill(adaptivePine)
                          .frame(width: max(8, geo.size.width * CGFloat(st.count) / CGFloat(maxCount)))
                      }
                  }
                  .frame(height: 6)
                }
              }
              .padding(10)
              .background(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                  .fill(Color.primary.opacity(0.025))
              )
            }
          }
        }
      } else {
        Text(model.L("点击左侧任意一条提交记录，查看完整变更、关联任务与 GitHub 链接。", "Select any commit on the left to inspect changes, linked records, and GitHub links."))
          .font(.subheadline)
          .foregroundStyle(Color.secondary)
      }
    }
  }


  private func deduplicatedCoAuthors(for c: SyncHistoryCommit) -> [String] {
    var seen: Set<String> = [c.actor.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()]
    var result: [String] = []
    for raw in c.coAuthors ?? [] {
      let name = raw.split(separator: "<").first.map { String($0).trimmingCharacters(in: .whitespacesAndNewlines) } ?? raw
      let key = name.lowercased()
      if !name.isEmpty && !seen.contains(key) {
        seen.insert(key)
        result.append(name)
      }
    }
    return result
  }

  private func commitDetail(_ c: SyncHistoryCommit) -> some View {
    DetailPage(
      label: c.structured ? model.L("结构化里程碑提交", "Structured Milestone Commit") : model.L("工作区同步提交", "Workspace Sync Commit"),
      title: c.displayTitle,
      icon: "point.topleft.down.curvedto.point.bottomright.up"
    ) {
      // Meta bar
      HStack(spacing: 10) {
        ActorBadgePill(actor: c.actor)
        let extraCoAuthors = deduplicatedCoAuthors(for: c)
        if !extraCoAuthors.isEmpty {
          ForEach(extraCoAuthors, id: \.self) { name in
            ActorBadgePill(actor: name, compact: true)
          }
        }
        Spacer()
        Button {
          NSPasteboard.general.clearContents()
          NSPasteboard.general.setString(c.shortSHA, forType: .string)
          model.notify(model.L("已复制 Commit SHA: \(c.shortSHA)", "Copied SHA: \(c.shortSHA)"))
        } label: {
          Text(c.shortSHA)
            .font(.caption.monospaced())
        }
        .buttonStyle(.bordered)
        .controlSize(.small)

        if let web = c.webURL, let url = URL(string: web) {
          Button {
            NSWorkspace.shared.open(url)
          } label: {
            Label(model.L("GitHub 查看", "GitHub"), systemImage: "arrow.up.right.square")
              .font(.caption)
          }
          .buttonStyle(.bordered)
          .controlSize(.small)
        }
      }

      HStack(spacing: 10) {
        Label(c.pushed ? model.L("上次核对时已在上游", "In cached upstream") : model.L("尚未确认推送", "Push unconfirmed"), systemImage: c.pushed ? "checkmark.circle.fill" : "clock.fill")
          .font(.caption)
          .foregroundStyle(c.pushed ? adaptivePine : Color.orange)
        if let prod = c.product, !prod.isEmpty {
          Text("· \(prod)").font(.caption).foregroundStyle(Color.secondary)
        }
        Text("· \(c.committedAt.replacingOccurrences(of: "T", with: " ").prefix(19))")
          .font(.caption.monospacedDigit())
          .foregroundStyle(Color.secondary)
      }

      // Outcome summary
      if let outcomes = c.outcome, !outcomes.isEmpty {
        VStack(alignment: .leading, spacing: 6) {
          Text(model.L("做了什么 / 交付结果", "Outcome"))
            .font(.headline)
          VStack(alignment: .leading, spacing: 6) {
            ForEach(outcomes, id: \.self) { line in
              HStack(alignment: .top, spacing: 8) {
                Circle().fill(adaptivePine).frame(width: 6, height: 6).padding(.top, 6)
                Text(line).font(.subheadline).textSelection(.enabled)
              }
            }
          }
          .padding(12)
          .frame(maxWidth: .infinity, alignment: .leading)
          .background(RoundedRectangle(cornerRadius: 10).fill(adaptivePine.opacity(0.06)))
        }
      }

      // Linked WorkDeck records
      if let ids = c.recordIDs, !ids.isEmpty {
        VStack(alignment: .leading, spacing: 8) {
          Text(model.L("关联任务与待办（点击直达）", "Linked Records"))
            .font(.headline)
          ForEach(ids, id: \.self) { rid in
            let rec = model.records.first(where: { $0.id == rid })
            Button {
              if let rec {
                model.openRecord(rec)
              } else {
                model.select(rid)
              }
            } label: {
              HStack(spacing: 10) {
                Image(systemName: rid.hasPrefix("TASK") ? "checklist" : (rid.hasPrefix("TODO") ? "checkmark.circle" : "lightbulb"))
                  .foregroundStyle(adaptivePine)
                VStack(alignment: .leading, spacing: 2) {
                  Text(rec?.parsedMeta.title ?? rid)
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(Color.primary)
                    .lineLimit(1)
                  HStack(spacing: 6) {
                    Text(rid).font(.caption2.monospaced()).foregroundStyle(Color.secondary)
                    if let st = rec?.state {
                      Text(st).font(.caption2.weight(.semibold)).foregroundStyle(adaptivePine)
                    }
                    if let p = rec?.product, !p.isEmpty {
                      Text("· \(p)").font(.caption2).foregroundStyle(Color.secondary)
                    }
                  }
                }
                Spacer()
                Image(systemName: "chevron.right")
                  .font(.caption)
                  .foregroundStyle(Color.secondary)
              }
              .padding(10)
              .background(RoundedRectangle(cornerRadius: 9).fill(Color.primary.opacity(0.03)))
              .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(Color.primary.opacity(0.08), lineWidth: 1))
            }
            .buttonStyle(.plain)
          }
        }
      }

      // Changed files
      if let files = c.files, !files.isEmpty {
        VStack(alignment: .leading, spacing: 8) {
          Text(model.L("变更文件（\(files.count)）", "Changed Files (\(files.count))"))
            .font(.headline)
          VStack(alignment: .leading, spacing: 5) {
            ForEach(files) { f in
              HStack(spacing: 8) {
                Text(f.status)
                  .font(.caption2.weight(.bold).monospaced())
                  .foregroundStyle(fileStatusColor(f.status))
                  .frame(width: 18)
                Text(f.path)
                  .font(.caption.monospaced())
                  .foregroundStyle(Color.primary)
                  .lineLimit(1)
                  .textSelection(.enabled)
                Spacer()
              }
            }
          }
          .padding(11)
          .background(RoundedRectangle(cornerRadius: 9).fill(Color.primary.opacity(0.025)))
        }
      }

      // Raw commit message toggle
      WorkDeckDisclosure(
        title: model.L("查看原始 Commit 信息与 Trailers", "Raw Commit Message & Trailers"),
        isExpanded: $showRawMessage
      ) {
        Text([c.subject, c.body ?? ""].filter { !$0.isEmpty }.joined(separator: "\n\n"))
          .font(.caption.monospaced())
          .foregroundStyle(Color.secondary)
          .textSelection(.enabled)
          .padding(10)
          .frame(maxWidth: .infinity, alignment: .leading)
          .background(RoundedRectangle(cornerRadius: 8).fill(Color.primary.opacity(0.03)))
      }
    }
  }

  private func statBox(title: String, value: String, sub: String) -> some View {
    VStack(alignment: .leading, spacing: 4) {
      Text(title).font(.caption).foregroundStyle(Color.secondary)
      Text(value).font(.title2.weight(.bold).monospacedDigit())
      Text(sub).font(.caption2).foregroundStyle(Color.secondary)
    }
    .padding(12)
    .frame(maxWidth: .infinity, alignment: .leading)
    .background(RoundedRectangle(cornerRadius: 10).fill(Color.primary.opacity(0.03)))
    .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.07), lineWidth: 1))
  }

  private func fileStatusColor(_ st: String) -> Color {
    if st.hasPrefix("A") { return adaptivePine }
    if st.hasPrefix("D") { return Color.red }
    return Color.orange
  }
}
