import AppKit
import SwiftUI

let adaptivePine = Color(
  nsColor: NSColor(name: nil) { appearance in
    appearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
      ? .systemMint : NSColor(red: 0.07, green: 0.38, blue: 0.30, alpha: 1)
  })
private struct SidebarLabel: View {
  let title, symbol: String
  var detail: String? = nil
  var body: some View {
    HStack(alignment: .top, spacing: 7) {
      Image(systemName: symbol).resizable().scaledToFit().frame(width: 16, height: 16)
        .frame(width: 20, height: 20).accessibilityHidden(true)
      VStack(alignment: .leading, spacing: 2) {
        Text(title).lineLimit(1).frame(minHeight: 20)
        if let detail {
          Text(detail).font(.caption).foregroundStyle(.secondary).lineLimit(1)
        }
      }
    }
  }
}

private struct WorkerSidebarRow: View {
  let agent: AgentInfo
  var body: some View {
    let statusDot: Color? =
      agent.hasFreshActive
      ? Color.purple
      : (agent.isStaleOnly ? Color.orange : nil)
    let subtitle: String = {
      if let first = agent.freshActive.first {
        if !agent.staleActive.isEmpty {
          return first.parsedMeta.title + "（含 \(agent.staleActive.count) 项超24h）"
        }
        return first.parsedMeta.title
      }
      if let stale = agent.staleActive.first {
        return "待跟进 · 超24h · " + stale.parsedMeta.title
      }
      return agent.recent.first.map { "最近 · " + $0.0.parsedMeta.title } ?? "空闲 · 等待领取"
    }()
    HStack(alignment: .center, spacing: 8) {
      ZStack(alignment: .bottomTrailing) {
        ActorAvatarView(actor: agent.id, size: 20)
        if let dot = statusDot {
          Circle()
            .fill(dot)
            .frame(width: 7, height: 7)
            .overlay(Circle().stroke(Color(nsColor: .windowBackgroundColor), lineWidth: 1.2))
            .offset(x: 2, y: 2)
        }
      }
      .accessibilityHidden(true)
      VStack(alignment: .leading, spacing: 1) {
        Text(agent.id).font(.system(size: 13, weight: .medium)).lineLimit(1)
        Text(subtitle)
          .font(.caption)
          .foregroundStyle(agent.isStaleOnly ? Color.orange : Color.secondary)
          .lineLimit(1)
      }
    }
    .badge(agent.active.count)
  }
}

struct WorkDeckAutoGrowingTextField: View {
  let placeholder: String
  @Binding var text: String
  var minLines: Int = 1
  var maxLines: Int = 8
  var accessibilityLabelText: String? = nil
  var onSubmit: (() -> Void)? = nil
  @FocusState private var isFocused: Bool

  init(
    _ placeholder: String,
    text: Binding<String>,
    minLines: Int = 1,
    maxLines: Int = 8,
    accessibilityLabel: String? = nil,
    onSubmit: (() -> Void)? = nil
  ) {
    self.placeholder = placeholder
    self._text = text
    self.minLines = minLines
    self.maxLines = maxLines
    self.accessibilityLabelText = accessibilityLabel
    self.onSubmit = onSubmit
  }

  var body: some View {
    TextField(placeholder, text: $text, axis: .vertical)
      .textFieldStyle(.plain)
      .lineLimit(minLines...maxLines)
      .fixedSize(horizontal: false, vertical: true)
      .focused($isFocused)
      .onSubmit { onSubmit?() }
      .accessibilityLabel(accessibilityLabelText ?? placeholder)
      .padding(.horizontal, 10)
      .padding(.vertical, 7)
      .frame(maxWidth: .infinity, alignment: .leading)
      .background(
        RoundedRectangle(cornerRadius: 8, style: .continuous)
          .fill(Color(nsColor: .textBackgroundColor))
      )
      .overlay(
        RoundedRectangle(cornerRadius: 8, style: .continuous)
          .strokeBorder(
            isFocused ? adaptivePine.opacity(0.75) : Color.primary.opacity(0.14),
            lineWidth: isFocused ? 1.5 : 1
          )
      )
      .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
      .onTapGesture { isFocused = true }
      .animation(.easeOut(duration: 0.12), value: text)
  }
}

struct WorkDeckPrimaryButtonStyle: ButtonStyle {
  @Environment(\.isEnabled) private var isEnabled
  @State private var hovering = false
  func makeBody(configuration: Configuration) -> some View {
    configuration.label
      .font(.system(size: 12.5, weight: .medium))
      .foregroundStyle(Color.white)
      .padding(.horizontal, 12)
      .padding(.vertical, 5)
      .background(
        RoundedRectangle(cornerRadius: 7, style: .continuous)
          .fill(
            LinearGradient(
              colors: [
                adaptivePine.opacity(hovering ? 0.92 : 0.84),
                adaptivePine.opacity(hovering ? 1.0 : 0.96),
              ],
              startPoint: .top,
              endPoint: .bottom
            )
          )
      )
      .overlay(
        RoundedRectangle(cornerRadius: 7, style: .continuous)
          .strokeBorder(Color.white.opacity(0.20), lineWidth: 0.75)
      )
      .shadow(color: Color.black.opacity(configuration.isPressed ? 0.04 : 0.10), radius: 2, y: 1)
      .scaleEffect(configuration.isPressed ? 0.97 : 1)
      .opacity(isEnabled ? (configuration.isPressed ? 0.9 : 1) : 0.48)
      .animation(.easeOut(duration: 0.12), value: configuration.isPressed)
      .animation(.easeOut(duration: 0.12), value: hovering)
      .onHover { hovering = $0 }
  }
}

private struct PressScaleButtonStyle: ButtonStyle {
  func makeBody(configuration: Configuration) -> some View {
    configuration.label
      .scaleEffect(configuration.isPressed ? 0.97 : 1)
      .opacity(configuration.isPressed ? 0.85 : 1)
      .animation(.easeOut(duration: 0.1), value: configuration.isPressed)
  }
}

private struct StagePillButton: View {
  let title: String
  let count: Int?
  let active: Bool
  let isAlert: Bool
  let action: () -> Void
  @State private var hovering = false
  var body: some View {
    Button(action: action) {
      HStack(spacing: 4) {
        Text(title)
          .fixedSize(horizontal: true, vertical: false)
        if let count {
          Text(String(count))
            .font(.system(size: 10, weight: .semibold, design: .rounded))
            .fixedSize(horizontal: true, vertical: false)
            .padding(.horizontal, 5)
            .padding(.vertical, 1)
            .background(
              Capsule().fill(
                active
                  ? Color.white.opacity(0.24)
                  : isAlert ? Color.orange.opacity(0.22) : Color.secondary.opacity(0.14)
              )
            )
        }
      }
      .fixedSize()
      .font(.caption.weight(active ? .semibold : .medium))
      .padding(.horizontal, 8)
      .padding(.vertical, 4)
      .background(
        Capsule().fill(
          active
            ? adaptivePine
            : isAlert
              ? Color.orange.opacity(hovering ? 0.20 : 0.12)
              : Color.secondary.opacity(hovering ? 0.16 : 0.08)
        )
      )
      .foregroundStyle(active ? Color.white : isAlert ? Color.orange : Color.primary)
      .contentShape(Capsule())
    }
    .buttonStyle(PressScaleButtonStyle())
    .onHover { hovering = $0 }
  }
}

private struct FooterIconButton: View {
  let symbol, help: String
  var active = false
  let action: () -> Void
  @State private var hovering = false
  var body: some View {
    Button(action: action) {
      Image(systemName: symbol)
        .font(.system(size: 13, weight: .medium))
        .foregroundStyle(active ? adaptivePine : Color.secondary)
        .frame(maxWidth: .infinity, minHeight: 28)
        .background(
          RoundedRectangle(cornerRadius: 6, style: .continuous)
            .fill(
              active
                ? adaptivePine.opacity(0.14)
                : hovering ? Color.primary.opacity(0.07) : Color.clear
            )
        )
        .contentShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
    }
    .buttonStyle(PressScaleButtonStyle())
    .onHover { hovering = $0 }
    .help(help)
    .accessibilityLabel(help)
  }
}

private struct FooterSyncButton: View {
  let symbol: String
  let title: String
  let isError: Bool
  let disabled: Bool
  let help: String
  let action: () -> Void
  @State private var hovering = false
  var body: some View {
    Button(action: action) {
      HStack(spacing: 6) {
        Image(systemName: symbol)
          .font(.system(size: 12, weight: .medium))
        Text(title)
          .font(.caption.weight(.medium))
          .lineLimit(1)
        Spacer(minLength: 4)
        Image(systemName: isError ? "exclamationmark.circle.fill" : "checkmark.circle")
          .font(.system(size: 11))
          .opacity(isError ? 0.9 : 0.45)
      }
      .foregroundStyle(isError ? Color.red : Color.secondary)
      .padding(.horizontal, 9)
      .padding(.vertical, 6)
      .frame(maxWidth: .infinity, alignment: .leading)
      .background(
        RoundedRectangle(cornerRadius: 7, style: .continuous)
          .fill(
            isError
              ? Color.red.opacity(hovering ? 0.14 : 0.08)
              : Color.primary.opacity(hovering ? 0.08 : 0.04)
          )
      )
      .overlay(
        RoundedRectangle(cornerRadius: 7, style: .continuous)
          .strokeBorder(
            isError ? Color.red.opacity(0.28) : Color.primary.opacity(0.07),
            lineWidth: 1
          )
      )
      .contentShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
    }
    .buttonStyle(PressScaleButtonStyle())
    .onHover { hovering = $0 }
    .disabled(disabled)
    .help(help)
    .accessibilityLabel(title)
  }
}

private struct SidebarSectionHeader<Trailing: View>: View {
  let title: String
  @Binding var isExpanded: Bool
  @ViewBuilder var trailing: () -> Trailing
  @State private var hovering = false

  var body: some View {
    HStack(spacing: 4) {
      Button {
        withAnimation(.easeInOut(duration: 0.16)) {
          isExpanded.toggle()
        }
      } label: {
        HStack(spacing: 5) {
          Image(systemName: "chevron.right")
            .font(.system(size: 9.5, weight: .semibold))
            .foregroundStyle(Color.secondary.opacity(0.85))
            .rotationEffect(.degrees(isExpanded ? 90 : 0))
            .frame(width: 11)
          Text(title)
            .font(.caption.weight(.semibold))
            .foregroundStyle(Color.secondary)
          Spacer(minLength: 4)
        }
        .padding(.vertical, 3)
        .padding(.horizontal, 4)
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
      }
      .buttonStyle(.plain)
      .accessibilityAddTraits(.isHeader)
      .accessibilityValue(isExpanded ? "已展开" : "已收起")
      trailing()
    }
    .background(
      RoundedRectangle(cornerRadius: 6, style: .continuous)
        .fill(hovering ? Color.primary.opacity(0.055) : Color.clear)
    )
    .onHover { hovering = $0 }
  }
}

struct SourceColumn: View {
  @ObservedObject var model: WorkspaceModel
  @State private var showAllWorkers = false
  @State private var workspaceExpanded = true
  @State private var agentsExpanded = true

  private func areaSymbol(_ area: DeskArea) -> String {
    switch area {
    case .board: return "gauge.with.dots.needle.67percent"
    case .tray: return "tray.full"
    case .schedules: return "repeat.circle"
    case .products: return "square.stack.3d.up"
    default: return "folder"
    }
  }
  private func areaHelp(_ area: DeskArea) -> String {
    switch area {
    case .board: return model.L("全局大盘：只读观测进度、待验收队列与 24h 新接入", "Mission Board: overview of runs, reviews & intake")
    case .tray: return model.L("工作台：记录想法、管理待办与处理待确认交付", "Desk: capture ideas, manage TODOs & reviews")
    case .schedules: return model.L("周期任务：查看运行中/未运行周期模板与 Agent 认领状态", "Schedules: recurring templates, live runs & agent claims")
    case .products: return model.L("产品：管理各个产品档案、蓝图与关联仓库", "Products: product cards, blueprints & repos")
    case .library: return model.L("资料库：浏览本地文档、资源与仓库目录", "Library: local docs, resources & repositories")
    default: return model.areaTitle(area)
    }
  }
  @ViewBuilder
  private var sidebarList: some View {
    let workers = model.agents.filter { $0.id != "coordinator" }
    let triageBadgeCount = model.pendingAttentionCount + model.triage.proposals.count
    List(
      selection: Binding<String?>(
        get: {
          if model.area == .agent { return "agent:" + model.agentName }
          return model.area.rawValue
        },
        set: { value in
          guard let value else { return }
          if let area = DeskArea(rawValue: value) {
            model.navigate(area)
          } else if value.hasPrefix("agent:") {
            let name = String(value.dropFirst(6))
            model.showAgent(name)
            if name == "coordinator" { model.select(nil) }
          }
        })
    ) {
      Section {
        SidebarSectionHeader(title: model.L("工作区", "Workspace"), isExpanded: $workspaceExpanded) {
          EmptyView()
        }
        if workspaceExpanded {
          ForEach(DeskArea.workspaceAreas, id: \.rawValue) { area in
            SidebarLabel(title: model.areaTitle(area), symbol: areaSymbol(area))
              .badge(area == .tray ? model.pendingAttentionCount : (area == .schedules ? model.runningScheduleCount : 0))
              .help(areaHelp(area))
              .tag(area.rawValue)
            if area == .tray {
              SidebarLabel(
                title: model.L("助手", "Assistant"),
                symbol: "sparkles"
              )
              .badge(triageBadgeCount)
              .help(model.L("\(model.coordinator.botName)：卡点巡检、AI 提案与对话 (⌘J)", "\(model.coordinator.botName): radar, AI proposals & chat (⌘J)"))
              .tag("agent:coordinator")
            }
          }
        }
      }
      Section {
        SidebarSectionHeader(title: model.L("执行团队", "Agents"), isExpanded: $agentsExpanded) {
          Button {
            model.panel("registeragent")
          } label: {
            Image(systemName: "plus")
              .font(.system(size: 11, weight: .semibold))
              .foregroundStyle(Color.secondary)
              .frame(width: 22, height: 22)
              .contentShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
          }
          .buttonStyle(.plain)
          .help("添加执行者")
          .accessibilityLabel("添加执行者")
        }
        if agentsExpanded {
          if workers.isEmpty {
            Text(model.L("暂无执行者", "No agents yet"))
              .font(.caption)
              .foregroundStyle(Color.secondary)
              .padding(.vertical, 2)
          } else {
            let activeWorkers = workers.filter { $0.hasFreshActive || $0.isStaleOnly }
            let idleWorkers = workers.filter { !$0.hasFreshActive && !$0.isStaleOnly }
            let visibleIdleLimit = max(0, 5 - activeWorkers.count)
            let primaryIdle = Array(idleWorkers.prefix(visibleIdleLimit))
            let overflowIdle = Array(idleWorkers.dropFirst(visibleIdleLimit))
            let visibleWorkers: [AgentInfo] = {
              if showAllWorkers || overflowIdle.isEmpty {
                return workers
              }
              var base = activeWorkers + primaryIdle
              if model.area == .agent,
                let sel = overflowIdle.first(where: { $0.id == model.agentName })
              {
                base.append(sel)
              }
              return base
            }()

            ForEach(visibleWorkers) { agent in
              WorkerSidebarRow(agent: agent).tag("agent:" + agent.id)
            }

            if !overflowIdle.isEmpty {
              Button {
                withAnimation(.easeInOut(duration: 0.16)) {
                  showAllWorkers.toggle()
                }
              } label: {
                HStack(spacing: 6) {
                  Image(systemName: showAllWorkers ? "chevron.up" : "chevron.down")
                    .font(.system(size: 10, weight: .semibold))
                  Text(
                    showAllWorkers
                      ? model.L("收起空闲协作者", "Hide idle agents")
                      : model.L("其余 \(overflowIdle.count) 位空闲协作者", "\(overflowIdle.count) more idle")
                  )
                  .font(.caption)
                }
                .foregroundStyle(Color.secondary)
                .padding(.vertical, 2)
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
              }
              .buttonStyle(.plain)
            }
          }
        }
      }
    }
    .listStyle(.sidebar)
    .scrollContentBackground(.hidden)
    .frame(maxHeight: .infinity)
  }
  @ViewBuilder
  private var syncStatusStrip: some View {
    if model.syncing || !model.syncDetail.isEmpty || !model.syncError.isEmpty {
      VStack(alignment: .leading, spacing: 4) {
        if model.syncing {
          ProgressView(value: model.syncProgress, total: 1.0)
            .progressViewStyle(.linear)
            .controlSize(.small)
          Text(model.syncStep.isEmpty ? "正在同步…" : model.syncStep)
            .font(.caption2)
            .foregroundStyle(adaptivePine)
            .lineLimit(2)
        } else if !model.syncError.isEmpty {
          HStack(alignment: .top, spacing: 4) {
            Text("同步失败：" + model.syncError)
              .font(.caption2)
              .foregroundStyle(Color.red)
              .lineLimit(2)
            Spacer(minLength: 2)
            Button {
              model.syncError = ""
            } label: {
              Image(systemName: "xmark")
                .font(.system(size: 9, weight: .semibold))
                .foregroundStyle(Color.secondary)
                .frame(width: 20, height: 20)
                .contentShape(Circle())
            }
            .buttonStyle(.plain)
          }
        } else if !model.syncDetail.isEmpty {
          HStack(alignment: .top, spacing: 4) {
            Text(model.syncDetail)
              .font(.caption2)
              .foregroundStyle(Color.secondary)
              .lineLimit(2)
            Spacer(minLength: 2)
            Button {
              model.syncDetail = ""
            } label: {
              Image(systemName: "xmark")
                .font(.system(size: 9, weight: .semibold))
                .foregroundStyle(Color.secondary)
                .frame(width: 20, height: 20)
                .contentShape(Circle())
            }
            .buttonStyle(.plain)
          }
        }
      }
      .padding(.horizontal, 10)
      .padding(.vertical, 6)
      .background(Color.primary.opacity(0.025))
      Divider()
    }
  }
  private var footerBar: some View {
    VStack(spacing: 6) {
      if model.syncAvailable {
        FooterSyncSplitPill(
          model: model,
          active: model.area == .history
        )
      } else {
        FooterSyncButton(
          symbol: "arrow.triangle.2.circlepath.circle",
          title: model.syncing ? "开启中…" : "开启同步",
          isError: false,
          disabled: model.syncing,
          help: model.syncHelpText
        ) {
          model.initSync()
        }
      }
      HStack(spacing: 4) {
        FooterIconButton(
          symbol: "book.closed",
          help: "使用指南与 AI 接入",
          active: model.area == .settings && model.selected == "guide"
        ) {
          model.openGuide()
        }
        FooterIconButton(symbol: "sparkles.rectangle.stack", help: "复制 AI 接入指令") {
          model.copyAIOnboardingPrompt()
        }
        FooterIconButton(symbol: "globe", help: "在浏览器中打开") {
          NSWorkspace.shared.open(model.api.endpoint)
        }
        FooterIconButton(
          symbol: "gearshape",
          help: "工作区设置",
          active: model.area == .settings && model.selected != "guide"
        ) {
          model.openSettings()
        }
      }
    }
    .padding(.horizontal, 10)
    .padding(.vertical, 8)
  }
  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack(spacing: 8) {
        Image(nsImage: NSApp.applicationIconImage)
          .resizable()
          .frame(width: 24, height: 24)
        Text("WorkDeck")
          .font(.system(size: 15, weight: .semibold, design: .rounded))
          .lineLimit(1)
        Spacer(minLength: 0)
      }
      .padding(.horizontal, 12)
      .padding(.top, 12)
      .padding(.bottom, 10)

      sidebarList
      Divider()
      syncStatusStrip
      footerBar
    }.tint(adaptivePine)
  }
}
struct TrayColumn: View {
  @ObservedObject var model: WorkspaceModel
  @FocusState private var capturing: Bool
  @State private var localDraft = ""
  private func submitCapture() {
    let trimmed = localDraft.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !model.busy, !trimmed.isEmpty else { return }
    model.draft = trimmed
    localDraft = ""
    model.capture()
  }
  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack {
        Text(
          model.area == .agent
            ? (model.agentName == "coordinator" ? model.coordinator.botName : model.agentName)
            : model.areaTitle(model.area)
        ).font(.system(size: 23, weight: .semibold)).accessibilityAddTraits(
          .isHeader)
        Spacer()
        if model.area == .agent {
          Button {
            model.select(nil)
          } label: {
            Image(systemName: "bubble.left.and.bubble.right")
          }
          .buttonStyle(.borderless).help("Agent 对话").accessibilityLabel("Agent 对话")
        } else if model.area == .board {
          if model.selected != nil {
            Button {
              model.select(nil)
            } label: {
              Label(model.L("总览", "Overview"), systemImage: "gauge.with.dots.needle.67percent")
                .font(.caption)
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .help(model.L("返回全局大盘总览", "Back to Board Overview"))
          }
          Menu {
            Button(model.L("使用指南与 AI 接入", "Guide & AI Setup")) { model.openGuide() }
            if model.hasExampleRecords {
              Button(model.L("一键清空演示示例", "Clear Demo Data")) { model.clearExamples() }
            } else {
              Button(model.L("载入演示示例（星云笔记）", "Load Demo Data")) { model.seedExamples() }
            }
          } label: {
            Image(systemName: "ellipsis.circle")
              .font(.system(size: 15))
              .foregroundStyle(Color.secondary)
          }
          .menuStyle(.borderlessButton)
          .menuIndicator(.hidden)
          .fixedSize()
          .help(model.L("大盘选项", "Board Options"))
          .accessibilityLabel(model.L("大盘选项", "Board Options"))
        } else if model.area != .settings && model.area != .history {
          Menu {
            switch model.area {
            case .agent, .settings, .board, .history: EmptyView()
            case .tray:
              Button(model.L("新建 Agent 任务", "New Agent Task")) { model.panel("newtask") }
            case .schedules:
              Button(model.L("新建周期任务", "New Schedule")) { model.panel("newschedule") }
              Button(model.L("检查到期 (Tick)", "Check Due (Tick)")) { model.tickSchedules() }
            case .products:
              Button(model.L("新建产品档案", "New Product")) { model.panel("newproduct") }
              if model.secondaryProductCount > 0 {
                Toggle(model.L("显示基础设施与运维", "Show Infra & Ops"), isOn: $model.showInfraProducts)
              }
            case .library:
              Button(model.L("登记资源", "Add Resource")) { model.panel("newresource") }
              Toggle(model.L("显示仓库和历史事项", "Show Repos & Legacy"), isOn: $model.includeRepos)
            }
          } label: {
            Image(systemName: "ellipsis.circle")
              .font(.system(size: 15))
              .foregroundStyle(Color.secondary)
          }
          .menuStyle(.borderlessButton)
          .menuIndicator(.hidden)
          .fixedSize()
          .help("列表选项")
          .accessibilityLabel("列表选项")
        }
      }.padding(.horizontal, 15).padding(.top, 14).padding(.bottom, 13)
      if model.area == .tray {
        if !model.openNotices.isEmpty {
          NoticeBannerStrip(model: model, compact: true)
            .padding(.horizontal, 12)
            .padding(.bottom, 8)
        }
        HStack(alignment: .bottom, spacing: 6) {
          Menu {
            Button("想法") {
              model.captureTodo = false
              capturing = true
            }
            Button("个人待办") {
              model.captureTodo = true
              capturing = true
            }
          } label: {
            Image(systemName: model.captureTodo ? "checklist" : "lightbulb")
          }.menuStyle(.borderlessButton).fixedSize().help("记录类型").accessibilityLabel("记录类型")
          TextField(model.captureTodo ? "添加个人待办" : "记下想法…", text: $localDraft, axis: .vertical)
            .textFieldStyle(.plain)
            .lineLimit(1...4)
            .fixedSize(horizontal: false, vertical: true)
            .focused($capturing).onSubmit { submitCapture() }
            .accessibilityLabel("快速记录")
          Button {
            submitCapture()
          } label: {
            Image(systemName: "arrow.up.circle.fill")
              .font(.system(size: 16))
              .frame(width: 24, height: 24)
              .contentShape(Circle())
          }.buttonStyle(.plain)
            .foregroundStyle(localDraft.isEmpty ? Color.secondary : adaptivePine)
            .disabled(
              model.busy || localDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            )
            .accessibilityLabel("记下").help("记下")
        }.padding(10).background(
          RoundedRectangle(cornerRadius: 8).fill(Color(nsColor: .textBackgroundColor))
        )
        .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(Color.secondary.opacity(0.24)))
        .padding(.horizontal, 12).padding(.bottom, 7)
        FlowRow(spacing: 5) {
          ForEach(WorkflowStage.allCases) { stage in
            let count = model.stageCount(stage)
            if !stage.isConditional || count > 0 || model.workflowStage == stage {
              StagePillButton(
                title: model.stageTitle(stage),
                count: count,
                active: model.workflowStage == stage,
                isAlert: stage == .confirm && count > 0
              ) {
                model.workflowStage = stage
                model.chooseFirst()
              }
            }
          }
        }
        .padding(.horizontal, 12)
        .padding(.bottom, model.workflowStage == .inbox && model.search.isEmpty ? 4 : 8)
        if model.workflowStage == .inbox && model.search.isEmpty {
          ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
              Button {
                model.inboxProactiveOnly.toggle()
                model.chooseFirst()
              } label: {
                HStack(spacing: 4) {
                  Text(model.L("✦ 仅看主动发现", "✦ Proactive Only"))
                    .font(.caption2.weight(model.inboxProactiveOnly ? .semibold : .medium))
                    .lineLimit(1)
                  if model.filteredInboxProactiveCount > 0 {
                    Text("\(model.filteredInboxProactiveCount)")
                      .font(.caption2.monospacedDigit())
                      .lineLimit(1)
                  }
                }
                .foregroundStyle(model.inboxProactiveOnly ? Color.white : adaptivePine)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Capsule().fill(model.inboxProactiveOnly ? adaptivePine : adaptivePine.opacity(0.12)))
                .fixedSize(horizontal: true, vertical: false)
              }
              .buttonStyle(.plain)

              Menu {
                Button(model.L("全部处理人", "All Agents")) {
                  model.inboxAgentFilter = nil
                  model.chooseFirst()
                }
                if !model.inboxSuggestedAgents.isEmpty {
                  Divider()
                  ForEach(model.inboxSuggestedAgents, id: \.self) { agent in
                    Button(agent) {
                      model.inboxAgentFilter = agent
                      model.chooseFirst()
                    }
                  }
                }
              } label: {
                Text(model.inboxAgentFilter.map { model.L("建议: ", "Agent: ") + $0 } ?? model.L("建议处理人", "Agent"))
                  .font(.caption2.weight(model.inboxAgentFilter != nil ? .semibold : .regular))
                  .lineLimit(1)
                  .fixedSize(horizontal: true, vertical: false)
              }
              .menuStyle(.borderlessButton)
              .padding(.horizontal, 7)
              .padding(.vertical, 3)
              .background(Capsule().fill(model.inboxAgentFilter != nil ? adaptivePine.opacity(0.14) : Color.secondary.opacity(0.1)))
              .fixedSize(horizontal: true, vertical: false)

              if !model.hasProductFilter {
                Menu {
                  Button(model.L("全部产品", "All Products")) {
                    model.inboxProductFilter = nil
                    model.chooseFirst()
                  }
                  if !model.inboxProducts.isEmpty {
                    Divider()
                    ForEach(model.inboxProducts, id: \.self) { prod in
                      Button(prod) {
                        model.inboxProductFilter = prod
                        model.chooseFirst()
                      }
                    }
                  }
                } label: {
                  Text(model.inboxProductFilter ?? model.L("产品", "Product"))
                    .font(.caption2.weight(model.inboxProductFilter != nil ? .semibold : .regular))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                }
                .menuStyle(.borderlessButton)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Capsule().fill(model.inboxProductFilter != nil ? adaptivePine.opacity(0.14) : Color.secondary.opacity(0.1)))
                .fixedSize(horizontal: true, vertical: false)
              }

              Menu {
                Button(model.L("全部优先级", "All Priorities")) {
                  model.inboxPriorityFilter = nil
                  model.chooseFirst()
                }
                if !model.inboxPriorities.isEmpty {
                  Divider()
                  ForEach(model.inboxPriorities, id: \.self) { prio in
                    Button(prio) {
                      model.inboxPriorityFilter = prio
                      model.chooseFirst()
                    }
                  }
                }
              } label: {
                Text(model.inboxPriorityFilter ?? model.L("优先级", "Priority"))
                  .font(.caption2.weight(model.inboxPriorityFilter != nil ? .semibold : .regular))
                  .lineLimit(1)
                  .fixedSize(horizontal: true, vertical: false)
              }
              .menuStyle(.borderlessButton)
              .padding(.horizontal, 7)
              .padding(.vertical, 3)
              .background(Capsule().fill(model.inboxPriorityFilter != nil ? adaptivePine.opacity(0.14) : Color.secondary.opacity(0.1)))
              .fixedSize(horizontal: true, vertical: false)

              if model.hasActiveInboxFilters {
                Button(model.L("重置", "Reset")) {
                  model.resetInboxFilters()
                  model.chooseFirst()
                }
                .font(.caption2.weight(.medium))
                .buttonStyle(.plain)
                .foregroundStyle(Color.secondary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
              }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 2)
          }
          .padding(.bottom, 6)
        }
        if let prodLabel = model.productFilterDisplayName {
          HStack(spacing: 6) {
            Image(systemName: "line.3.horizontal.decrease.circle.fill")
              .font(.caption2)
              .foregroundStyle(adaptivePine)
            Text(model.L("产品筛选：\(prodLabel)", "Product: \(prodLabel)"))
              .font(.caption2.weight(.medium))
              .foregroundStyle(adaptivePine)
              .lineLimit(1)
            Spacer(minLength: 4)
            Button {
              model.productFilter = nil
              model.chooseFirst()
            } label: {
              HStack(spacing: 2) {
                Text(model.L("清除", "Clear"))
                Image(systemName: "xmark")
              }
              .font(.caption2.weight(.medium))
              .foregroundStyle(Color.secondary)
            }
            .buttonStyle(.plain)
          }
          .padding(.horizontal, 10)
          .padding(.vertical, 4)
          .background(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
              .fill(adaptivePine.opacity(0.08))
          )
          .padding(.horizontal, 12)
          .padding(.bottom, 6)
        }
        if model.workflowStage == .done && model.search.isEmpty {
          ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
              ForEach([(nil as String?, model.L("全部", "All")), ("task", model.L("任务", "Tasks")), ("todo", model.L("待办", "TODOs"))], id: \.1) { val, label in
                let active = model.doneTypeFilter == val
                Button {
                  model.doneTypeFilter = val
                  model.chooseFirst()
                } label: {
                  Text(label)
                    .font(.caption2.weight(active ? .semibold : .regular))
                    .lineLimit(1)
                    .foregroundStyle(active ? Color.white : Color.primary)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 3)
                    .background(Capsule().fill(active ? adaptivePine : Color.secondary.opacity(0.1)))
                    .fixedSize(horizontal: true, vertical: false)
                }
                .buttonStyle(.plain)
              }

              Menu {
                Button(model.L("全部执行者", "All Contributors")) {
                  model.doneActorFilter = nil
                  model.chooseFirst()
                }
                if !model.doneActors.isEmpty {
                  Divider()
                  ForEach(model.doneActors, id: \.self) { actor in
                    Button(actor) {
                      model.doneActorFilter = actor
                      model.chooseFirst()
                    }
                  }
                }
              } label: {
                Text(model.doneActorFilter.map { model.L("执行者: ", "By: ") + $0 } ?? model.L("执行者", "Contributor"))
                  .font(.caption2.weight(model.doneActorFilter != nil ? .semibold : .regular))
                  .lineLimit(1)
                  .fixedSize(horizontal: true, vertical: false)
              }
              .menuStyle(.borderlessButton)
              .padding(.horizontal, 7)
              .padding(.vertical, 3)
              .background(Capsule().fill(model.doneActorFilter != nil ? adaptivePine.opacity(0.14) : Color.secondary.opacity(0.1)))
              .fixedSize(horizontal: true, vertical: false)

              if model.hasActiveDoneFilters {
                Button(model.L("重置", "Reset")) {
                  model.resetDoneFilters()
                  model.chooseFirst()
                }
                .font(.caption2.weight(.medium))
                .buttonStyle(.plain)
                .foregroundStyle(Color.secondary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
              }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 2)
          }
          .padding(.bottom, 6)
        }
      }
      if model.area == .products && model.secondaryProductCount > 0 && model.search.isEmpty {
        HStack(spacing: 6) {
          Button {
            model.showInfraProducts.toggle()
          } label: {
            HStack(spacing: 5) {
              Image(systemName: model.showInfraProducts ? "chevron.down" : "chevron.right")
                .font(.system(size: 9, weight: .semibold))
              Text(model.L("基础设施与运维", "Infrastructure & Ops"))
                .font(.caption2.weight(model.showInfraProducts ? .semibold : .medium))
              Text("\(model.secondaryProductCount)")
                .font(.caption2.monospacedDigit())
                .foregroundStyle(model.showInfraProducts ? Color.white.opacity(0.9) : Color.secondary)
            }
            .foregroundStyle(model.showInfraProducts ? Color.white : Color.primary)
            .padding(.horizontal, 9)
            .padding(.vertical, 4)
            .background(Capsule().fill(model.showInfraProducts ? adaptivePine : Color.secondary.opacity(0.1)))
          }
          .buttonStyle(.plain)
          Spacer(minLength: 0)
        }
        .padding(.horizontal, 12)
        .padding(.bottom, 7)
      }
      if model.area == .library {
        ScrollView(.horizontal, showsIndicators: false) {
          HStack(spacing: 6) {
            ForEach(LibraryTier.allCases) { tier in
              let active = model.libraryTier == tier
              Button {
                model.libraryTier = tier
                model.chooseFirst()
              } label: {
                HStack(spacing: 4) {
                  Text(model.libraryTierTitle(tier))
                    .font(.caption2.weight(active ? .semibold : .regular))
                    .lineLimit(1)
                  Text("\(model.libraryTierCount(tier))")
                    .font(.caption2.monospacedDigit())
                    .opacity(active ? 0.9 : 0.7)
                }
                .foregroundStyle(active ? Color.white : Color.primary)
                .padding(.horizontal, 9)
                .padding(.vertical, 4)
                .background(Capsule().fill(active ? adaptivePine : Color.secondary.opacity(0.1)))
                .fixedSize(horizontal: true, vertical: false)
              }
              .buttonStyle(.plain)
            }
          }
          .padding(.horizontal, 12)
          .padding(.vertical, 2)
        }
        .padding(.bottom, 7)
      }
      Divider()
      if model.area == .history {
        SyncHistoryListView(model: model).frame(maxWidth: .infinity, maxHeight: .infinity)
      } else if model.area == .agent && model.rows().isEmpty {
        VStack(spacing: 8) {
          Image(systemName: "tray").font(.title2)
          Text(model.search.isEmpty ? "暂无相关事项" : "没有匹配的事项")
        }.foregroundStyle(.secondary).frame(maxWidth: .infinity, maxHeight: .infinity)
      } else {
        ZStack {
          // Keep TrayTable mounted even when empty so AppKit drag-and-drop capture stays active.
          TrayTable(model: model).frame(maxWidth: .infinity, maxHeight: .infinity)
          if model.area == .tray && !model.rows().contains(where: { !$0.section }) {
            trayEmptyOverlay
          }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
      }
      if model.area == .tray {
        let todoCount = model.filteredOpenTodoCount
        let doingCount = model.filteredActiveRunningCount
        Divider()
        HStack {
          Text(doingCount > 0 ? "待办 \(todoCount) · 执行中 \(doingCount)" : "待办 \(todoCount)")
          Spacer()
          Text("近 7 天完成 " + String(model.recentDeliveryCount))
        }.font(.caption).foregroundStyle(.secondary).padding(.horizontal, 14).padding(.vertical, 7)
      }
      if !model.message.isEmpty {
        Divider()
        Text(model.message).font(.caption).foregroundStyle(.secondary).padding(9).textSelection(
          .enabled
        ).accessibilityLabel(model.message)
      }
    }.background(Color(nsColor: .controlBackgroundColor)).tint(adaptivePine)
      .onChange(of: model.captureFocus) { _ in capturing = true }
      .onChange(of: model.includeRepos) { _ in model.chooseFirst() }
  }

  private var trayEmptyOverlay: some View {
    VStack(spacing: 10) {
      if !model.search.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
        Image(systemName: "magnifyingglass")
          .font(.title2)
          .foregroundStyle(.secondary)
        Text(model.L("没有匹配的事项", "No matching items"))
          .font(.subheadline.weight(.medium))
          .foregroundStyle(.secondary)
        Button(model.L("清空搜索", "Clear Search")) {
          model.search = ""
          model.chooseFirst()
        }
        .buttonStyle(.bordered)
        .controlSize(.small)
      } else if let prod = model.productFilterDisplayName {
        Image(systemName: "line.3.horizontal.decrease.circle")
          .font(.title2)
          .foregroundStyle(adaptivePine)
        Text(
          model.L(
            "当前筛选（\(prod)）下没有「\(model.stageTitle(model.workflowStage))」事项",
            "No \(model.stageTitle(model.workflowStage)) items for \(prod)"
          )
        )
        .font(.subheadline.weight(.medium))
        .foregroundStyle(.secondary)
        .multilineTextAlignment(.center)
        .padding(.horizontal, 16)
        HStack(spacing: 8) {
          Button(model.L("清除产品筛选", "Clear Product Filter")) {
            model.productFilter = nil
            model.chooseFirst()
          }
          .buttonStyle(.borderedProminent)
          .controlSize(.small)
          if model.hasActiveStageSubfilter {
            Button(model.L("重置全部筛选", "Reset All Filters")) {
              model.resetAllTrayFilters()
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
          }
        }
      } else if model.hasActiveStageSubfilter {
        Image(systemName: "line.3.horizontal.decrease.circle")
          .font(.title2)
          .foregroundStyle(.secondary)
        Text(model.L("当前筛选条件下没有匹配事项", "No items match current filters"))
          .font(.subheadline.weight(.medium))
          .foregroundStyle(.secondary)
        Button(model.L("重置筛选", "Reset Filters")) {
          model.resetAllTrayFilters()
        }
        .buttonStyle(.bordered)
        .controlSize(.small)
      } else {
        Image(systemName: "tray")
          .font(.title2)
          .foregroundStyle(.secondary)
        Text(
          model.L(
            "暂无\(model.stageTitle(model.workflowStage))事项",
            "No \(model.stageTitle(model.workflowStage)) items"
          )
        )
        .font(.subheadline)
        .foregroundStyle(.secondary)
      }
    }
    .padding(.horizontal, 16)
    .padding(.vertical, 12)
  }
}

