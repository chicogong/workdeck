import AppKit
import SwiftUI

private let mdLinkDetector = try? NSDataDetector(
  types: NSTextCheckingResult.CheckingType.link.rawValue)

private enum MarkdownBlock {
  case heading(level: Int, text: String)
  case paragraph(String)
  case bullet(indent: Int, marker: String, text: String)
  case quote(String)
  case code(lang: String, text: String)
  case image(alt: String, filename: String)
  case divider
}

private let mdAttachmentImageRegex = try? NSRegularExpression(
  pattern: #"(?:file://|(?:/[^\s`'"()<>]*|\.?)?/?)attachments/([^/\s`'"()<>]+\.(?:png|jpe?g|webp|gif))"#,
  options: [.caseInsensitive]
)

private func extractAttachmentFilename(_ raw: String) -> String? {
  var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
  if s.hasPrefix("`") && s.hasSuffix("`") && s.count > 2 {
    s = String(s.dropFirst().dropLast())
  }
  let lower = s.lowercased()
  if lower.hasPrefix("http://") || lower.hasPrefix("https://") { return nil }
  let nsRange = NSRange(s.startIndex..., in: s)
  guard let match = mdAttachmentImageRegex?.firstMatch(in: s, range: nsRange),
    match.numberOfRanges >= 2,
    let nameRange = Range(match.range(at: 1), in: s)
  else { return nil }
  let name = String(s[nameRange])
  if name.isEmpty || name.hasPrefix(".") || name.contains("..") { return nil }
  return name
}

private func parseMarkdownImageLine(_ trimmed: String) -> (String, String)? {
  guard trimmed.hasPrefix("!["), trimmed.hasSuffix(")") else { return nil }
  guard let mid = trimmed.range(of: "](") else { return nil }
  let alt = String(trimmed[trimmed.index(trimmed.startIndex, offsetBy: 2)..<mid.lowerBound])
  let target = String(trimmed[mid.upperBound..<trimmed.index(before: trimmed.endIndex)])
  guard let filename = extractAttachmentFilename(target) else { return nil }
  return (alt, filename)
}

private func extractInlineAttachmentImages(_ rawLine: String) -> [(String, String)] {
  guard let regex = mdAttachmentImageRegex else { return [] }
  let nsRange = NSRange(rawLine.startIndex..., in: rawLine)
  var seen = Set<String>()
  var out: [(String, String)] = []
  let prefix = rawLine
    .replacingOccurrences(of: #"^[-*]\s+"#, with: "", options: .regularExpression)
    .components(separatedBy: CharacterSet(charactersIn: ":："))
    .first?.trimmingCharacters(in: .whitespaces) ?? ""
  for match in regex.matches(in: rawLine, range: nsRange) {
    guard match.numberOfRanges >= 2,
      let fullRange = Range(match.range, in: rawLine),
      let nameRange = Range(match.range(at: 1), in: rawLine)
    else {
      continue
    }
    let before = rawLine[..<fullRange.lowerBound].lowercased()
    if before.hasSuffix("http://") || before.hasSuffix("https://") || before.contains("http://") && !before.hasSuffix(" ") && !before.hasSuffix("(") && !before.hasSuffix("`") {
      if let tokenStart = rawLine[..<fullRange.lowerBound].lastIndex(where: { $0.isWhitespace || $0 == "(" || $0 == "`" }) {
        let token = rawLine[rawLine.index(after: tokenStart)..<fullRange.upperBound].lowercased()
        if token.hasPrefix("http://") || token.hasPrefix("https://") { continue }
      } else if rawLine[..<fullRange.upperBound].lowercased().hasPrefix("http") {
        continue
      }
    }
    let name = String(rawLine[nameRange])
    if name.isEmpty || name.hasPrefix(".") || name.contains("..") || !seen.insert(name).inserted {
      continue
    }
    let caption = (!prefix.isEmpty && !prefix.contains(name) && prefix.count <= 60) ? prefix : name
    out.append((caption, name))
  }
  return out
}

private func parseMarkdownBlocks(_ raw: String) -> [MarkdownBlock] {
  let lines = raw.replacingOccurrences(of: "\r\n", with: "\n").split(
    separator: "\n", omittingEmptySubsequences: false
  ).map(String.init)
  var blocks: [MarkdownBlock] = []
  var i = 0
  var para: [String] = []

  func flushPara() {
    let joined = para.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
    if !joined.isEmpty { blocks.append(.paragraph(joined)) }
    para.removeAll(keepingCapacity: true)
  }

  while i < lines.count {
    let line = lines[i]
    let trimmed = line.trimmingCharacters(in: .whitespaces)

    if trimmed.isEmpty {
      flushPara()
      i += 1
      continue
    }

    if trimmed.hasPrefix("```") {
      flushPara()
      let lang = String(trimmed.dropFirst(3)).trimmingCharacters(in: .whitespaces)
      var codeLines: [String] = []
      i += 1
      while i < lines.count && !lines[i].trimmingCharacters(in: .whitespaces).hasPrefix("```") {
        codeLines.append(lines[i])
        i += 1
      }
      if i < lines.count { i += 1 }
      blocks.append(.code(lang: lang, text: codeLines.joined(separator: "\n")))
      continue
    }

    if trimmed == "---" || trimmed == "***" || trimmed == "___" {
      flushPara()
      blocks.append(.divider)
      i += 1
      continue
    }

    if let (alt, filename) = parseMarkdownImageLine(trimmed) {
      flushPara()
      blocks.append(.image(alt: alt, filename: filename))
      i += 1
      continue
    }

    if let (level, headingText) = parseHeading(trimmed) {
      flushPara()
      blocks.append(.heading(level: level, text: headingText))
      i += 1
      continue
    }

    if trimmed.hasPrefix("> ") || trimmed == ">" {
      flushPara()
      let text = trimmed.hasPrefix("> ") ? String(trimmed.dropFirst(2)) : ""
      blocks.append(.quote(text))
      i += 1
      continue
    }

    if let (indent, marker, itemText) = parseListLine(line) {
      flushPara()
      blocks.append(.bullet(indent: indent, marker: marker, text: itemText))
      for (cap, fname) in extractInlineAttachmentImages(itemText) {
        blocks.append(.image(alt: cap, filename: fname))
      }
      i += 1
      continue
    }

    let inlineImgs = extractInlineAttachmentImages(line)
    if !inlineImgs.isEmpty {
      flushPara()
      blocks.append(.paragraph(line))
      for (cap, fname) in inlineImgs {
        blocks.append(.image(alt: cap, filename: fname))
      }
      i += 1
      continue
    }

    para.append(line)
    i += 1
  }

  flushPara()
  return blocks
}

private func parseHeading(_ trimmed: String) -> (Int, String)? {
  var hashes = 0
  for ch in trimmed {
    if ch == "#" { hashes += 1 } else { break }
  }
  guard hashes >= 1 && hashes <= 4 else { return nil }
  let rest = trimmed.dropFirst(hashes)
  guard rest.first == " " else { return nil }
  return (hashes, rest.trimmingCharacters(in: .whitespaces))
}

private func parseListLine(_ line: String) -> (Int, String, String)? {
  var spaces = 0
  for ch in line {
    if ch == " " {
      spaces += 1
    } else if ch == "\t" {
      spaces += 2
    } else {
      break
    }
  }
  let rest = String(line.dropFirst(line.prefix(while: { $0 == " " || $0 == "\t" }).count))
  let level = min(spaces / 2, 3)

  if rest.hasPrefix("- [x] ") || rest.hasPrefix("- [X] ") {
    return (level, "☑", String(rest.dropFirst(6)))
  }
  if rest.hasPrefix("- [ ] ") {
    return (level, "☐", String(rest.dropFirst(6)))
  }
  if rest.hasPrefix("- ") || rest.hasPrefix("* ") {
    return (level, level == 0 ? "•" : "◦", String(rest.dropFirst(2)))
  }
  if let dot = rest.firstIndex(of: "."), dot > rest.startIndex {
    let prefix = rest[..<dot]
    let afterDot = rest.index(after: dot)
    if prefix.allSatisfy(\.isNumber), afterDot < rest.endIndex, rest[afterDot] == " " {
      let next = rest.index(after: afterDot)
      return (level, String(prefix) + ".", String(rest[next...]))
    }
  }
  return nil
}

private func renderInlineMarkdown(
  _ text: String,
  baseSize: CGFloat = 13,
  baseWeight: Font.Weight = .regular
) -> AttributedString {
  var result = AttributedString()
  let chars = Array(text)
  let n = chars.count
  var i = 0
  var bold = false

  func fontFor(isBold: Bool, mono: Bool) -> Font {
    let weight: Font.Weight = isBold ? .semibold : baseWeight
    if mono {
      return .system(size: max(baseSize - 0.5, 11.5), weight: weight, design: .monospaced)
    }
    return .system(size: baseSize, weight: weight)
  }

  func appendPlain(_ s: String, isBold: Bool) {
    guard !s.isEmpty else { return }
    var attr = AttributedString(s)
    if isBold || baseWeight != .regular {
      attr.font = fontFor(isBold: isBold, mono: false)
    }
    for match in mdLinkDetector?.matches(in: s, range: NSRange(s.startIndex..., in: s)) ?? [] {
      if let url = match.url, ["https", "http"].contains(url.scheme?.lowercased() ?? ""),
        let sr = Range(match.range, in: s), let range = Range(sr, in: attr)
      {
        attr[range].link = url
      }
    }
    result.append(attr)
  }

  var buffer = ""
  func flushBuffer() {
    if !buffer.isEmpty {
      appendPlain(buffer, isBold: bold)
      buffer = ""
    }
  }

  while i < n {
    if i + 1 < n && chars[i] == "*" && chars[i + 1] == "*" {
      flushBuffer()
      bold.toggle()
      i += 2
      continue
    }
    if chars[i] == "`" {
      var j = i + 1
      while j < n && chars[j] != "`" { j += 1 }
      if j < n {
        flushBuffer()
        let codeText = String(chars[(i + 1)..<j])
        var codeAttr = AttributedString(codeText)
        codeAttr.font = fontFor(isBold: bold, mono: true)
        codeAttr.backgroundColor = Color.secondary.opacity(0.14)
        result.append(codeAttr)
        i = j + 1
        continue
      }
    }
    if chars[i] == "[" {
      var closeBracket = i + 1
      while closeBracket < n && chars[closeBracket] != "]" && chars[closeBracket] != "\n" {
        closeBracket += 1
      }
      if closeBracket + 1 < n && chars[closeBracket] == "]" && chars[closeBracket + 1] == "(" {
        var closeParen = closeBracket + 2
        while closeParen < n && chars[closeParen] != ")" && chars[closeParen] != "\n" {
          closeParen += 1
        }
        if closeParen < n {
          let label = String(chars[(i + 1)..<closeBracket])
          let rawURL = String(chars[(closeBracket + 2)..<closeParen])
          if let url = URL(string: rawURL),
            ["https", "http"].contains(url.scheme?.lowercased() ?? "")
          {
            flushBuffer()
            var linkAttr = AttributedString(label)
            linkAttr.link = url
            if bold || baseWeight != .regular {
              linkAttr.font = fontFor(isBold: bold, mono: false)
            }
            result.append(linkAttr)
            i = closeParen + 1
            continue
          }
        }
      }
    }
    buffer.append(chars[i])
    i += 1
  }
  flushBuffer()
  return result
}

private final class CachedBlocks: NSObject {
  let blocks: [MarkdownBlock]
  init(_ blocks: [MarkdownBlock]) { self.blocks = blocks }
}

private final class CachedAttributed: NSObject {
  let value: AttributedString
  init(_ value: AttributedString) { self.value = value }
}

private enum RenderedMarkdownBlock: Sendable {
  case heading(level: Int, size: CGFloat, text: AttributedString)
  case paragraph(AttributedString)
  case bullet(indent: Int, marker: String, text: AttributedString)
  case quote(AttributedString)
  case code(lang: String, text: String)
  case image(alt: String, filename: String)
  case divider
}

private final class CachedRenderedBlocks: NSObject, @unchecked Sendable {
  let blocks: [RenderedMarkdownBlock]
  init(_ blocks: [RenderedMarkdownBlock]) { self.blocks = blocks }
}

private enum MarkdownRenderCache {
  static let blocks: NSCache<NSString, CachedBlocks> = {
    let c = NSCache<NSString, CachedBlocks>()
    c.countLimit = 256
    return c
  }()
  static let inline: NSCache<NSString, CachedAttributed> = {
    let c = NSCache<NSString, CachedAttributed>()
    c.countLimit = 512
    return c
  }()
  static let rendered: NSCache<NSString, CachedRenderedBlocks> = {
    let c = NSCache<NSString, CachedRenderedBlocks>()
    c.countLimit = 128
    return c
  }()
  static let images: NSCache<NSString, NSImage> = {
    let c = NSCache<NSString, NSImage>()
    c.countLimit = 48
    return c
  }()

  static func loadAttachmentImage(filename: String, in attachmentsDir: URL) -> (URL, NSImage)? {
    guard !filename.isEmpty, !filename.hasPrefix("."), !filename.contains("/"),
      !filename.contains("\\"), !filename.contains("..")
    else { return nil }
    let base = attachmentsDir.resolvingSymlinksInPath().standardizedFileURL
    let target = base.appendingPathComponent(filename).resolvingSymlinksInPath().standardizedFileURL
    guard target.path.hasPrefix(base.path + "/") else { return nil }
    let key = target.path as NSString
    if let hit = images.object(forKey: key) { return (target, hit) }
    guard let img = NSImage(contentsOf: target) else { return nil }
    images.setObject(img, forKey: key)
    return (target, img)
  }

  static func parseBlocks(_ text: String) -> [MarkdownBlock] {
    let key = text as NSString
    if let hit = blocks.object(forKey: key) { return hit.blocks }
    let parsed = parseMarkdownBlocks(text)
    blocks.setObject(CachedBlocks(parsed), forKey: key)
    return parsed
  }

  static func renderInline(
    _ text: String,
    baseSize: CGFloat = 13,
    baseWeight: Font.Weight = .regular
  ) -> AttributedString {
    let weightTag = baseWeight == .semibold ? "s" : "r"
    let key = "\(Int(baseSize * 10))|\(weightTag)|\(text)" as NSString
    if let hit = inline.object(forKey: key) { return hit.value }
    let rendered = renderInlineMarkdown(text, baseSize: baseSize, baseWeight: baseWeight)
    inline.setObject(CachedAttributed(rendered), forKey: key)
    return rendered
  }

  static func cachedRendered(_ text: String) -> [RenderedMarkdownBlock]? {
    rendered.object(forKey: text as NSString)?.blocks
  }

  static func buildRendered(_ text: String) -> [RenderedMarkdownBlock] {
    if let hit = cachedRendered(text) { return hit }
    let rawBlocks = parseMarkdownBlocks(text)
    let out: [RenderedMarkdownBlock] = rawBlocks.map { block in
      switch block {
      case .heading(let level, let headingText):
        let size: CGFloat = level <= 2 ? 16 : 14
        return .heading(
          level: level, size: size,
          text: renderInline(headingText, baseSize: size, baseWeight: .semibold))
      case .paragraph(let p):
        return .paragraph(renderInline(p))
      case .bullet(let indent, let marker, let itemText):
        return .bullet(indent: indent, marker: marker, text: renderInline(itemText))
      case .quote(let q):
        return .quote(renderInline(q))
      case .code(let lang, let codeText):
        return .code(lang: lang, text: codeText)
      case .image(let alt, let filename):
        return .image(alt: alt, filename: filename)
      case .divider:
        return .divider
      }
    }
    rendered.setObject(CachedRenderedBlocks(out), forKey: text as NSString)
    return out
  }
}

private struct CodeBlockView: View {
  let codeText: String
  @State private var copied = false
  var body: some View {
    ZStack(alignment: .topTrailing) {
      Text(codeText)
        .font(.system(.caption, design: .monospaced))
        .textSelection(.enabled)
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.leading, 10)
        .padding(.vertical, 10)
        .padding(.trailing, 54)
      Button {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(codeText, forType: .string)
        copied = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { copied = false }
      } label: {
        Label(copied ? "已复制" : "复制", systemImage: copied ? "checkmark" : "doc.on.doc")
          .labelStyle(.titleOnly)
          .font(.caption2.weight(.medium))
      }
      .buttonStyle(.bordered)
      .controlSize(.mini)
      .padding(6)
    }
    .background(RoundedRectangle(cornerRadius: 8).fill(Color.secondary.opacity(0.09)))
  }
}

private struct AttachmentImageView: View {
  let alt: String
  let filename: String
  let attachmentsDir: URL
  var body: some View {
    if let (url, img) = MarkdownRenderCache.loadAttachmentImage(filename: filename, in: attachmentsDir) {
      VStack(alignment: .leading, spacing: 6) {
        Button {
          NSWorkspace.shared.open(url)
        } label: {
          Image(nsImage: img)
            .resizable()
            .scaledToFit()
            .frame(maxWidth: .infinity, maxHeight: 280)
            .clipShape(RoundedRectangle(cornerRadius: 8))
        }
        .buttonStyle(.plain)
        .help("点击在系统预览中查看大图")
        HStack {
          Text(alt.isEmpty ? url.lastPathComponent : alt)
            .font(.caption)
            .foregroundStyle(.secondary)
            .lineLimit(1)
          Spacer()
          Button("查看大图") { NSWorkspace.shared.open(url) }
            .buttonStyle(.link)
            .font(.caption)
        }
      }
      .padding(8)
      .background(RoundedRectangle(cornerRadius: 10).fill(Color.secondary.opacity(0.06)))
      .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.secondary.opacity(0.18)))
    }
  }
}

struct MarkdownView: View, Equatable {
  static func == (lhs: MarkdownView, rhs: MarkdownView) -> Bool {
    lhs.text == rhs.text && lhs.attachmentsDir == rhs.attachmentsDir
  }
  let text: String
  var attachmentsDir: URL? = nil
  @State private var asyncBlocks: [RenderedMarkdownBlock]? = nil
  @State private var asyncSource: String = ""

  private var resolvedBlocks: [RenderedMarkdownBlock]? {
    if let hit = MarkdownRenderCache.cachedRendered(text) { return hit }
    if text.count <= 1500 { return MarkdownRenderCache.buildRendered(text) }
    if asyncSource == text, let ready = asyncBlocks { return ready }
    return nil
  }

  var body: some View {
    Group {
      if let blocks = resolvedBlocks {
        LazyVStack(alignment: .leading, spacing: 6) {
          ForEach(Array(blocks.enumerated()), id: \.offset) { _, block in
            switch block {
            case .heading(let level, let size, let headingAttr):
              Text(headingAttr)
                .font(.system(size: size, weight: .semibold))
                .padding(.top, level <= 2 ? 10 : 6)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
            case .paragraph(let p):
              Text(p)
                .font(.body)
                .lineSpacing(3)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
            case .bullet(let indent, let marker, let itemAttr):
              HStack(alignment: .firstTextBaseline, spacing: 6) {
                Text(marker)
                  .font(.body)
                  .foregroundStyle(marker == "☑" ? Color.green : Color.secondary)
                  .frame(minWidth: 14, alignment: .leading)
                Text(itemAttr)
                  .font(.body)
                  .lineSpacing(3)
                  .textSelection(.enabled)
                  .fixedSize(horizontal: false, vertical: true)
              }
              .padding(.leading, CGFloat(indent) * 16)
            case .quote(let q):
              HStack(spacing: 8) {
                RoundedRectangle(cornerRadius: 1.5)
                  .fill(Color.secondary.opacity(0.45))
                  .frame(width: 3)
                Text(q)
                  .font(.body)
                  .foregroundStyle(.secondary)
                  .lineSpacing(3)
                  .textSelection(.enabled)
                  .fixedSize(horizontal: false, vertical: true)
              }
              .fixedSize(horizontal: false, vertical: true)
              .padding(.vertical, 2)
            case .code(_, let codeText):
              CodeBlockView(codeText: codeText)
            case .image(let alt, let filename):
              if let dir = attachmentsDir {
                AttachmentImageView(alt: alt, filename: filename, attachmentsDir: dir)
              }
            case .divider:
              Divider().padding(.vertical, 4)
            }
          }
        }
      } else {
        VStack(alignment: .leading, spacing: 8) {
          Text(String(text.prefix(600)))
            .font(.body)
            .foregroundStyle(.secondary)
            .lineSpacing(3)
            .fixedSize(horizontal: false, vertical: true)
        }
      }
    }
    .task(id: text) {
      guard text.count > 1500, MarkdownRenderCache.cachedRendered(text) == nil else { return }
      let snapshot = text
      let parsed = await Task.detached(priority: .userInitiated) {
        MarkdownRenderCache.buildRendered(snapshot)
      }.value
      if !Task.isCancelled && snapshot == text {
        asyncSource = snapshot
        asyncBlocks = parsed
      }
    }
  }
}
