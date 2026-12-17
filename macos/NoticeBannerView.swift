import AppKit
import SwiftUI

func noticeSeverityAccent(_ normalizedSeverity: String) -> Color {
  switch normalizedSeverity {
  case "critical": return Color.red
  case "warn": return Color.orange
  default: return adaptivePine
  }
}

struct NoticeSeverityPill: View {
  let notice: WorkRecord

  private var accent: Color { noticeSeverityAccent(notice.normalizedSeverity) }

  var body: some View {
    Text(notice.severityLabel)
      .font(.system(size: 10, weight: .bold, design: .rounded))
      .padding(.horizontal, 6)
      .padding(.vertical, 2)
      .background(Capsule().fill(accent.opacity(0.14)))
      .foregroundStyle(accent)
      .fixedSize()
  }
}

private struct NoticeBannerRow: View {
  @ObservedObject var model: WorkspaceModel
  let notice: WorkRecord
  let compact: Bool
  @State private var hovering = false

  private var accent: Color { noticeSeverityAccent(notice.normalizedSeverity) }
  private var inFlight: Bool { model.isInFlight(notice.id) }

  private var metaLine: String {
    var parts: [String] = []
    if let product = notice.product?.trimmingCharacters(in: .whitespaces), !product.isEmpty {
      parts.append(product)
    }
    if let key = notice.noticeKey?.trimmingCharacters(in: .whitespaces), !key.isEmpty {
      if !parts.contains(where: { $0.caseInsensitiveCompare(key) == .orderedSame }) {
        parts.append(key)
      }
    }
    if let occ = notice.occurrences, occ > 1 {
      parts.append("×\(occ)")
    }
    let rel = workRelativeTime(notice.lastSeenAt ?? notice.updated)
    if !rel.isEmpty {
      parts.append(rel)
    }
    return parts.joined(separator: " · ")
  }

  private var summaryButton: some View {
    Button {
      model.select(notice.id)
    } label: {
      HStack(alignment: .center, spacing: 8) {
        NoticeSeverityPill(notice: notice)
        VStack(alignment: .leading, spacing: 2) {
          Text(notice.title)
            .font(.system(size: compact ? 12.5 : 13, weight: .semibold))
            .foregroundStyle(Color.primary)
            .lineLimit(compact ? 2 : 1)
          if !metaLine.isEmpty {
            Text(metaLine)
              .font(.caption2)
              .foregroundStyle(Color.secondary)
              .lineLimit(1)
          }
        }
        Spacer(minLength: 4)
      }
      .frame(maxWidth: .infinity, alignment: .leading)
      .contentShape(Rectangle())
    }
    .buttonStyle(.plain)
    .help(model.L("查看异常信号详情", "View notice details"))
  }

  private var actionControls: some View {
    HStack(spacing: 6) {
      if inFlight {
        ProgressView()
          .controlSize(.mini)
      }
      Menu {
        Button(model.L("转为个人待办 (TODO)", "Promote to TODO")) {
          model.promoteNotice(notice, target: "todo")
        }
        Button(model.L("转为 Agent 任务 (TASK)", "Promote to Agent Task")) {
          model.promoteNotice(notice, target: "task")
        }
      } label: {
        Text(model.L("转待办", "→ TODO"))
      } primaryAction: {
        model.promoteNotice(notice, target: "todo")
      }
      .menuStyle(.borderedButton)
      .controlSize(.small)
      .fixedSize()
      .help(model.L("一键转为个人待办；展开箭头可选择转为 Agent 任务", "Promote to TODO (or open menu for Agent Task)"))

      Button(model.L("静默 24h", "Snooze 24h")) {
        model.snoozeNotice(notice, duration: "24h")
      }
      .buttonStyle(.bordered)
      .controlSize(.small)
      .fixedSize()
      .help(model.L("暂缓该信号 24 小时", "Snooze this notice for 24 hours"))

      Button(model.L("忽略", "Dismiss")) {
        model.dismissNotice(notice)
      }
      .buttonStyle(.borderless)
      .controlSize(.small)
      .foregroundStyle(Color.secondary)
      .fixedSize()
      .help(model.L("关闭并忽略该信号", "Dismiss this notice"))
    }
    .disabled(inFlight)
    .opacity(inFlight ? 0.65 : 1)
  }

  var body: some View {
    let rowFill = compact
      ? Color(nsColor: .textBackgroundColor)
      : Color(nsColor: .controlBackgroundColor)
    Group {
      if compact {
        VStack(alignment: .leading, spacing: 7) {
          summaryButton
          actionControls
        }
      } else {
        ViewThatFits(in: .horizontal) {
          HStack(alignment: .center, spacing: 10) {
            summaryButton
            actionControls
          }
          .frame(minWidth: 460)
          VStack(alignment: .leading, spacing: 8) {
            summaryButton
            actionControls
          }
        }
      }
    }
    .padding(.horizontal, 9)
    .padding(.vertical, 7)
    .background(
      RoundedRectangle(cornerRadius: 8, style: .continuous)
        .fill(rowFill)
    )
    .overlay(
      RoundedRectangle(cornerRadius: 8, style: .continuous)
        .strokeBorder(
          hovering ? accent.opacity(0.45) : accent.opacity(0.18),
          lineWidth: 1
        )
    )
    .onHover { hovering = $0 }
  }
}

struct NoticeBannerStrip: View {
  @ObservedObject var model: WorkspaceModel
  var compact: Bool = false
  @State private var expanded = false

  private var notices: [WorkRecord] { model.openNotices }

  private var leadAccent: Color {
    noticeSeverityAccent(notices.first?.normalizedSeverity ?? "info")
  }

  private var leadSymbol: String {
    switch notices.first?.normalizedSeverity {
    case "critical": return "exclamationmark.octagon.fill"
    case "warn": return "exclamationmark.triangle.fill"
    default: return "bell.badge.fill"
    }
  }

  var body: some View {
    if !notices.isEmpty {
      let visible = expanded ? notices : Array(notices.prefix(1))
      let remaining = max(0, notices.count - 1)
      VStack(alignment: .leading, spacing: 7) {
        HStack(spacing: 6) {
          Image(systemName: leadSymbol)
            .font(.system(size: 11.5, weight: .semibold))
            .foregroundStyle(leadAccent)
          Text(model.L("异常信号 · \(notices.count)", "Open Notices · \(notices.count)"))
            .font(.caption.weight(.semibold))
            .foregroundStyle(Color.primary)
          Spacer(minLength: 4)
          if remaining > 0 {
            Button {
              withAnimation(.easeInOut(duration: 0.16)) {
                expanded.toggle()
              }
            } label: {
              HStack(spacing: 3) {
                Text(
                  expanded
                    ? model.L("收起", "Collapse")
                    : model.L("展开其余 \(remaining) 条", "+\(remaining) more")
                )
                Image(systemName: expanded ? "chevron.up" : "chevron.down")
                  .font(.system(size: 9, weight: .semibold))
              }
              .font(.caption2.weight(.medium))
              .foregroundStyle(adaptivePine)
            }
            .buttonStyle(.plain)
            .help(
              expanded
                ? model.L("仅显示最高级别信号", "Show highest-severity notice only")
                : model.L("展开全部 \(notices.count) 条待处理信号", "Show all \(notices.count) open notices")
            )
          }
        }

        VStack(spacing: 6) {
          ForEach(visible) { notice in
            NoticeBannerRow(model: model, notice: notice, compact: compact)
          }
        }
      }
      .padding(compact ? 9 : 11)
      .background(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .fill(leadAccent.opacity(0.065))
      )
      .overlay(
        RoundedRectangle(cornerRadius: 10, style: .continuous)
          .strokeBorder(leadAccent.opacity(0.26), lineWidth: 1)
      )
      .onChange(of: notices.count) { count in
        if count <= 1 { expanded = false }
      }
      .accessibilityElement(children: .contain)
      .accessibilityLabel(model.L("待处理异常信号", "Open notices"))
    }
  }
}
