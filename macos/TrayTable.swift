import AppKit
import SwiftUI

/// The native table owns selection, keyboard navigation, type selection and drag feedback.
struct TrayTable: NSViewRepresentable {
  static let draggedTypes: [NSPasteboard.PasteboardType] = [Coordinator.localType, .fileURL, .URL, .string]
  @ObservedObject var model: WorkspaceModel
  func makeCoordinator() -> Coordinator { Coordinator(model) }
  func makeNSView(context: Context) -> NSScrollView {
    let table = WorkTable()
    table.toggleCurrent = { [weak model] in
      guard let model, let selectedID = model.selected, let r = model.record(for: selectedID),
        r.isTodo, r.state != "canceled"
      else { return false }
      model.act("todo.set", r, ["state": r.state == "todo" ? "completed" : "todo"])
      return true
    }
    let column = NSTableColumn(identifier: NSUserInterfaceItemIdentifier("item"))
    column.resizingMask = .autoresizingMask
    table.addTableColumn(column)
    table.columnAutoresizingStyle = .uniformColumnAutoresizingStyle
    table.headerView = nil
    table.style = .inset
    table.selectionHighlightStyle = .regular
    table.usesAutomaticRowHeights = false
    table.allowsMultipleSelection = false
    table.allowsEmptySelection = true
    table.dataSource = context.coordinator
    table.delegate = context.coordinator
    table.setDraggingSourceOperationMask([.move, .copy], forLocal: true)
    table.setDraggingSourceOperationMask([], forLocal: false)
    table.registerForDraggedTypes(Self.draggedTypes)
    table.setAccessibilityLabel("工作清单")
    let scroll = NSScrollView()
    scroll.hasVerticalScroller = true
    scroll.autohidesScrollers = true
    scroll.documentView = table
    table.backgroundColor = .controlBackgroundColor
    return scroll
  }
  func updateNSView(_ scroll: NSScrollView, context: Context) {
    guard let table = scroll.documentView as? NSTableView else { return }
    let c = context.coordinator
    let rows = model.rows()
    c.updating = true
    defer { c.updating = false }
    if c.rowsVersion != model.rowsVersion {
      c.rowsVersion = model.rowsVersion
      let sameStructure =
        c.rows.count == rows.count
        && zip(c.rows, rows).allSatisfy { $0.id == $1.id && $0.section == $1.section }
      if sameStructure {
        var changed = IndexSet()
        for (idx, pair) in zip(c.rows, rows).enumerated() where pair.0 != pair.1 {
          changed.insert(idx)
        }
        c.rows = rows
        if !changed.isEmpty {
          table.reloadData(forRowIndexes: changed, columnIndexes: IndexSet(integer: 0))
        }
      } else {
        let origin = scroll.contentView.bounds.origin
        c.rows = rows
        c.rebuildIndex()
        table.reloadData()
        scroll.contentView.scroll(to: origin)
        scroll.reflectScrolledClipView(scroll.contentView)
      }
    }
    if c.busy != model.busy {
      c.busy = model.busy
      let visible = table.rows(in: table.visibleRect)
      if visible.location != NSNotFound {
        for i in visible.location..<NSMaxRange(visible) {
          (table.view(atColumn: 0, row: i, makeIfNecessary: false) as? TrayCell)?.check.isEnabled =
            !model.busy
        }
      }
    }
    let selectionChanged = c.lastSelected != model.selected
    c.lastSelected = model.selected
    let index = model.selected.flatMap { c.rowIndexByID[$0] }
    if let index, table.selectedRow != index {
      table.selectRowIndexes(IndexSet(integer: index), byExtendingSelection: false)
      if selectionChanged { table.scrollRowToVisible(index) }
    } else if index == nil && table.selectedRow != -1 {
      table.deselectAll(nil)
    }
  }

  @MainActor final class Coordinator: NSObject, NSTableViewDataSource, NSTableViewDelegate {
    static let localType = NSPasteboard.PasteboardType("cc.workdeck.tray-record")
    let model: WorkspaceModel
    var rows: [TrayRow] = []
    var rowsVersion = -1
    var rowIndexByID: [String: Int] = [:]
    var lastSelected: String?
    func rebuildIndex() {
      var index: [String: Int] = Dictionary(minimumCapacity: rows.count)
      for (i, row) in rows.enumerated() where index[row.id] == nil {
        index[row.id] = i
      }
      rowIndexByID = index
    }
    var updating = false
    var busy = false
    init(_ model: WorkspaceModel) { self.model = model }
    func numberOfRows(in tableView: NSTableView) -> Int { rows.count }
    func tableView(_ t: NSTableView, shouldSelectRow i: Int) -> Bool { !rows[i].section }
    func tableView(_ t: NSTableView, heightOfRow i: Int) -> CGFloat { rows[i].section ? 32 : 48 }
    func tableView(_ t: NSTableView, typeSelectStringFor tableColumn: NSTableColumn?, row: Int)
      -> String?
    { rows[row].title }
    func tableViewSelectionDidChange(_ n: Notification) {
      guard !updating, let t = n.object as? NSTableView, t.selectedRow >= 0,
        t.selectedRow < rows.count
      else { return }
      model.select(rows[t.selectedRow].id)
    }
    func tableView(_ t: NSTableView, viewFor column: NSTableColumn?, row i: Int) -> NSView? {
      let row = rows[i]
      let identifier = NSUserInterfaceItemIdentifier(row.section ? "heading" : "record")
      let cell =
        (t.makeView(withIdentifier: identifier, owner: nil) as? TrayCell)
        ?? TrayCell(group: row.section)
      cell.identifier = identifier
      cell.update(row)
      cell.toggle = { [weak model] in
        guard let m = model, let r = m.records.first(where: { $0.id == row.id }),
          r.isTodo, r.state != "canceled"
        else {
          return
        }
        m.act("todo.set", r, ["state": r.state == "todo" ? "completed" : "todo"])
      }
      cell.check.isEnabled = !model.busy
      return cell
    }
    func tableView(_ t: NSTableView, pasteboardWriterForRow i: Int) -> NSPasteboardWriting? {
      let r = rows[i]
      guard model.area == .tray, r.id.hasPrefix("IDEA-") || r.state == "todo" else { return nil }
      let item = NSPasteboardItem()
      item.setString(r.id, forType: Self.localType)
      return item
    }
    enum Drop {
      case move(WorkRecord, String)
      case convert(WorkRecord)
      case capture
    }
    func destination(
      _ t: NSTableView, _ info: NSDraggingInfo, _ i: Int, _ op: NSTableView.DropOperation
    ) -> Drop? {
      guard model.area == .tray, !model.busy else { return nil }
      let pb = info.draggingPasteboard
      if let id = pb.string(forType: Self.localType) {
        guard let origin = info.draggingSource as? NSTableView, origin === t, model.search.isEmpty,
          let r = model.records.first(where: { $0.id == id }),
          let header = rows.firstIndex(where: { $0.id == "section:todos" })
        else { return nil }
        let end = rows[(header + 1)...].firstIndex(where: { $0.section }) ?? rows.count
        guard i >= header && (i < end || (i == end && op == .above)) else { return nil }
        if r.isIdea { return .convert(r) }
        guard r.state == "todo" else { return nil }
        let before = (i > header && i < end) ? rows[i].id : ""
        return .move(r, before)
      }
      return pb.availableType(from: [.fileURL, .URL, .string]) == nil ? nil : .capture
    }
    func tableView(
      _ t: NSTableView, validateDrop info: NSDraggingInfo, proposedRow i: Int,
      proposedDropOperation op: NSTableView.DropOperation
    ) -> NSDragOperation {
      guard let drop = destination(t, info, i, op) else { return [] }
      switch drop {
      case .move(_, let before):
        if !before.isEmpty { t.setDropRow(i, dropOperation: .above) }
        return .move
      case .convert:
        t.setDropRow(rows.firstIndex(where: { $0.id == "section:todos" }) ?? i, dropOperation: .on)
        return .copy
      case .capture:
        t.setDropRow(-1, dropOperation: .on)
        return .copy
      }
    }
    func tableView(
      _ t: NSTableView, acceptDrop info: NSDraggingInfo, row i: Int,
      dropOperation op: NSTableView.DropOperation
    ) -> Bool {
      guard let drop = destination(t, info, i, op) else { return false }
      switch drop {
      case .move(let record, let before):
        model.act("todo.move", record, ["before": before], selectResult: true)
      case .convert(let record): model.act("inbox.todo", record, selectResult: true)
      case .capture:
        guard let payload = Self.capturePayload(from: info.draggingPasteboard) else { return false }
        model.capture(payload.body, title: payload.title)
      }
      return true
    }

    static func capturePayload(from pb: NSPasteboard) -> (body: String, title: String?)? {
      let urls = (pb.readObjects(forClasses: [NSURL.self]) as? [URL]) ?? []
      if !urls.isEmpty {
        return (
          urls.map(\.absoluteString).joined(separator: "\n"),
          urls.count == 1 && urls[0].isFileURL ? urls[0].lastPathComponent : nil
        )
      }
      if let text = pb.string(forType: .string),
        !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
      {
        return (text, nil)
      }
      return nil
    }
  }
}

final class WorkTable: NSTableView {
  var toggleCurrent: (() -> Bool)?
  override func keyDown(with event: NSEvent) {
    if event.keyCode == 49,
      event.modifierFlags.intersection([.command, .option, .control, .shift]).isEmpty,
      toggleCurrent?() == true
    {
      return
    }
    super.keyDown(with: event)
  }
}
final class TrayCell: NSTableCellView {
  let check = NSButton()
  var toggle: (() -> Void)?
  private var isChecked = false
  @objc func didToggle() {
    isChecked.toggle()
    refreshAppearance()
    toggle?()
  }
  private let title = NSTextField(labelWithString: "")
  private let subtitle = NSTextField(labelWithString: "")
  private let freshDot = NSView()
  private let priorityBadge = NSTextField(labelWithString: "")
  private let mark = NSImageView()
  private let group: Bool
  init(group: Bool) {
    self.group = group
    super.init(frame: .zero)
    title.lineBreakMode = .byTruncatingTail
    subtitle.lineBreakMode = .byTruncatingTail
    title.setContentHuggingPriority(.defaultLow, for: .horizontal)
    title.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
    subtitle.setContentHuggingPriority(.defaultLow, for: .horizontal)
    subtitle.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
    title.font = .systemFont(ofSize: group ? 11 : 13, weight: group ? .semibold : .medium)
    title.textColor = group ? .secondaryLabelColor : .labelColor
    subtitle.font = .systemFont(ofSize: 11)
    subtitle.textColor = .secondaryLabelColor
    freshDot.wantsLayer = true
    freshDot.layer?.cornerRadius = 3
    freshDot.layer?.masksToBounds = true
    freshDot.setContentHuggingPriority(.required, for: .horizontal)
    freshDot.setContentCompressionResistancePriority(.required, for: .horizontal)
    freshDot.isHidden = true
    for badge in [priorityBadge] {
      badge.font = .systemFont(ofSize: 10, weight: .semibold)
      badge.alignment = .center
      badge.wantsLayer = true
      badge.layer?.cornerRadius = 4
      badge.layer?.masksToBounds = true
      badge.setContentHuggingPriority(.required, for: .horizontal)
      badge.setContentCompressionResistancePriority(.required, for: .horizontal)
      badge.isHidden = true
    }
    let labels = NSStackView(views: group ? [title] : [title, subtitle])
    labels.orientation = .vertical
    labels.alignment = .leading
    labels.spacing = 2
    labels.setContentHuggingPriority(.defaultLow, for: .horizontal)
    labels.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
    mark.setContentHuggingPriority(.required, for: .horizontal)
    mark.setContentCompressionResistancePriority(.required, for: .horizontal)
    check.isBordered = false
    check.title = ""
    check.imagePosition = .imageOnly
    check.setContentHuggingPriority(.required, for: .horizontal)
    check.setContentCompressionResistancePriority(.required, for: .horizontal)
    check.target = self
    check.action = #selector(didToggle)
    let line = NSStackView(views: group ? [labels] : [mark, check, labels, freshDot, priorityBadge])
    line.orientation = .horizontal
    line.distribution = .fill
    line.spacing = 8
    line.alignment = .centerY
    line.translatesAutoresizingMaskIntoConstraints = false
    addSubview(line)
    NSLayoutConstraint.activate([
      line.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 6),
      line.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -9),
      line.centerYAnchor.constraint(equalTo: centerYAnchor),
    ])
    if !group {
      mark.widthAnchor.constraint(equalToConstant: 24).isActive = true
      check.widthAnchor.constraint(equalToConstant: 24).isActive = true
      check.heightAnchor.constraint(equalToConstant: 24).isActive = true
      freshDot.widthAnchor.constraint(equalToConstant: 6).isActive = true
      freshDot.heightAnchor.constraint(equalToConstant: 6).isActive = true
      priorityBadge.widthAnchor.constraint(greaterThanOrEqualToConstant: 24).isActive = true
      priorityBadge.heightAnchor.constraint(equalToConstant: 16).isActive = true
    }
    self.textField = title
  }
  required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
  private var rowState = ""
  private var rowPriority: String?
  private var rowFreshLevel = 0
  override var backgroundStyle: NSView.BackgroundStyle {
    didSet { refreshAppearance() }
  }
  private func refreshAppearance() {
    let emphasized = backgroundStyle == .emphasized
    let config = NSImage.SymbolConfiguration(pointSize: 15, weight: .regular)
    let symbol = isChecked ? "checkmark.square.fill" : "square"
    check.image = NSImage(systemSymbolName: symbol, accessibilityDescription: nil)?
      .withSymbolConfiguration(config)
    if emphasized {
      check.contentTintColor = .white
      mark.contentTintColor = .white
    } else {
      check.contentTintColor = isChecked ? .systemGreen : .secondaryLabelColor
      mark.contentTintColor =
        rowState == "blocked"
        ? .systemRed
        : ["verify", "review"].contains(rowState)
          ? .systemOrange
          : rowState == "doing"
            ? .systemPurple
            : rowState == "completed" || rowState == "done" ? .systemGreen : .secondaryLabelColor
    }
    if rowFreshLevel > 0 {
      if emphasized {
        freshDot.layer?.backgroundColor = NSColor.white.withAlphaComponent(0.85).cgColor
      } else if rowFreshLevel >= 2 {
        freshDot.layer?.backgroundColor = NSColor.systemOrange.withAlphaComponent(0.85).cgColor
      } else {
        freshDot.layer?.backgroundColor = NSColor.systemTeal.withAlphaComponent(0.78).cgColor
      }
      freshDot.toolTip = rowFreshLevel >= 2 ? "6小时内新增" : "24小时内新增"
      freshDot.isHidden = false
    } else {
      freshDot.isHidden = true
    }
    if let prio = rowPriority, ["P0", "P1"].contains(prio) {
      priorityBadge.stringValue = " " + prio + " "
      if emphasized {
        priorityBadge.textColor = .white
        priorityBadge.layer?.backgroundColor = NSColor.white.withAlphaComponent(0.22).cgColor
      } else {
        priorityBadge.textColor = prio == "P0" ? .systemRed : .systemOrange
        priorityBadge.layer?.backgroundColor =
          (prio == "P0" ? NSColor.systemRed : NSColor.systemOrange).withAlphaComponent(0.14).cgColor
      }
      priorityBadge.isHidden = false
    } else {
      priorityBadge.isHidden = true
    }
  }
  func update(_ row: TrayRow) {
    title.stringValue = row.title
    subtitle.stringValue = row.subtitle
    subtitle.isHidden = row.subtitle.isEmpty
    rowState = row.state
    rowPriority = row.priority
    rowFreshLevel = row.freshLevel
    if !group {
      let isTodoCheck = row.id.hasPrefix("TODO-") && row.state != "canceled"
      mark.isHidden = isTodoCheck
      check.isHidden = !isTodoCheck
      isChecked = row.state == "completed"
      check.setAccessibilityLabel(row.title)
      mark.image = NSImage(systemSymbolName: row.symbol, accessibilityDescription: nil)
      refreshAppearance()
    }
    toolTip = row.title
    if row.id == "section:todos" { toolTip = "将想法拖到这里，或拖动待办调整顺序" }
    setAccessibilityLabel(
      [row.priority, row.title, row.subtitle].compactMap { $0 }.filter { !$0.isEmpty }.joined(
        separator: "，"))
  }
}
