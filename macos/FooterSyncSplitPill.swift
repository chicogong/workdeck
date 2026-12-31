import SwiftUI

struct FooterSyncSplitPill: View {
  @ObservedObject var model: WorkspaceModel
  let active: Bool
  @State private var hoverLeft = false
  @State private var hoverRight = false

  private var aheadCount: Int { model.syncHistory?.aheadCount ?? 0 }
  private var isError: Bool { !model.syncError.isEmpty }

  private var statusLabel: String {
    if model.syncing { return model.L("同步中…", "Syncing…") }
    if isError { return model.L("同步异常", "Sync Error") }
    if let st = model.syncHistory?.sync {
      if st.checkFailed == true || st.lastPushError != nil { return model.L("请检查同步", "Check sync") }
      if st.behind > 0 { return "↑\(aheadCount) ↓\(st.behind)" }
      if st.dirty > 0 { return model.L("\(st.dirty) 未提交", "\(st.dirty) uncommitted") }
    }
    if aheadCount > 0 { return model.L("\(aheadCount) 条待推", "\(aheadCount) ahead") }
    return model.L("提交历史", "History")
  }

  private var dotColor: Color {
    if isError { return .red }
    if aheadCount > 0 { return .orange }
    return adaptivePine
  }

  var body: some View {
    HStack(spacing: 0) {
      Button {
        model.openHistory()
      } label: {
        HStack(spacing: 6) {
          if model.syncing {
            ProgressView()
              .controlSize(.mini)
              .scaleEffect(0.75)
              .frame(width: 10, height: 10)
          } else {
            Circle()
              .fill(dotColor)
              .frame(width: 7, height: 7)
          }
          Text(statusLabel)
            .font(.system(size: 11.5, weight: active ? .semibold : .medium))
            .foregroundStyle(isError ? Color.red : (active ? adaptivePine : Color.primary))
            .lineLimit(1)
          Spacer(minLength: 2)
          Image(systemName: "clock.arrow.circlepath")
            .font(.system(size: 10, weight: .medium))
            .foregroundStyle(active ? adaptivePine : Color.secondary.opacity(0.75))
        }
        .padding(.leading, 9)
        .padding(.trailing, 7)
        .frame(maxWidth: .infinity, minHeight: 28, maxHeight: 28)
        .background(
          active
            ? adaptivePine.opacity(0.14)
            : (hoverLeft ? Color.primary.opacity(0.06) : Color.clear)
        )
        .contentShape(Rectangle())
      }
      .buttonStyle(.plain)
      .onHover { hoverLeft = $0 }
      .help(model.L("查看工作区提交历史、协作者统计与同步状态（不会误触同步）", "Open Commit History & contributor stats"))
      .accessibilityLabel(model.L("提交历史", "Commit History"))

      Rectangle()
        .fill(Color.primary.opacity(0.10))
        .frame(width: 1, height: 15)

      Button {
        model.syncAuto()
      } label: {
        Image(systemName: "arrow.triangle.2.circlepath")
          .font(.system(size: 10.5, weight: .semibold))
          .foregroundStyle(isError ? Color.red : Color.secondary)
          .frame(width: 28, height: 28)
          .background(hoverRight ? Color.primary.opacity(0.07) : Color.clear)
          .contentShape(Rectangle())
      }
      .buttonStyle(.plain)
      .disabled(model.syncing)
      .onHover { hoverRight = $0 }
      .help(model.syncHelpText)
      .accessibilityLabel(model.L("手动同步工作区", "Manual Sync"))
    }
    .background(
      RoundedRectangle(cornerRadius: 8, style: .continuous)
        .fill(Color.primary.opacity(0.035))
    )
    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    .overlay(
      RoundedRectangle(cornerRadius: 8, style: .continuous)
        .strokeBorder(
          isError
            ? Color.red.opacity(0.35)
            : (active ? adaptivePine.opacity(0.38) : Color.primary.opacity(0.09)),
          lineWidth: 1
        )
    )
  }
}
