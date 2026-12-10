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
  case divider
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
}

struct MarkdownView: View, Equatable {
  let text: String
  var body: some View {
    let blocks = MarkdownRenderCache.parseBlocks(text)
    VStack(alignment: .leading, spacing: 6) {
      ForEach(Array(blocks.enumerated()), id: \.offset) { _, block in
        switch block {
        case .heading(let level, let headingText):
          let size: CGFloat = level <= 2 ? 16 : 14
          Text(MarkdownRenderCache.renderInline(headingText, baseSize: size, baseWeight: .semibold))
            .font(.system(size: size, weight: .semibold))
            .padding(.top, level <= 2 ? 10 : 6)
            .textSelection(.enabled)
            .fixedSize(horizontal: false, vertical: true)
        case .paragraph(let p):
          Text(MarkdownRenderCache.renderInline(p))
            .font(.body)
            .lineSpacing(3)
            .textSelection(.enabled)
            .fixedSize(horizontal: false, vertical: true)
        case .bullet(let indent, let marker, let itemText):
          HStack(alignment: .firstTextBaseline, spacing: 6) {
            Text(marker)
              .font(.body)
              .foregroundStyle(marker == "☑" ? Color.green : Color.secondary)
              .frame(minWidth: 14, alignment: .leading)
            Text(MarkdownRenderCache.renderInline(itemText))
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
            Text(MarkdownRenderCache.renderInline(q))
              .font(.body)
              .foregroundStyle(.secondary)
              .lineSpacing(3)
              .textSelection(.enabled)
              .fixedSize(horizontal: false, vertical: true)
          }
          .fixedSize(horizontal: false, vertical: true)
          .padding(.vertical, 2)
        case .code(_, let codeText):
          Text(codeText)
            .font(.system(.caption, design: .monospaced))
            .textSelection(.enabled)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(10)
            .background(
              RoundedRectangle(cornerRadius: 8).fill(Color.secondary.opacity(0.09))
            )
        case .divider:
          Divider().padding(.vertical, 4)
        }
      }
    }
  }
}
