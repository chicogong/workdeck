import AppKit
import SwiftUI

private let mdLinkDetector = try? NSDataDetector(
  types: NSTextCheckingResult.CheckingType.link.rawValue)

private enum MarkdownBlock: Identifiable {
  case heading(level: Int, text: String)
  case paragraph(String)
  case bullet(indent: Int, marker: String, text: String)
  case quote(String)
  case code(lang: String, text: String)

  var id: String {
    switch self {
    case .heading(let l, let t): return "h\(l):\(t)"
    case .paragraph(let t): return "p:\(t)"
    case .bullet(let i, let m, let t): return "b\(i):\(m):\(t)"
    case .quote(let t): return "q:\(t)"
    case .code(let l, let t): return "c\(l):\(t)"
    }
  }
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

private func renderInlineMarkdown(_ text: String) -> AttributedString {
  var result = AttributedString()
  let chars = Array(text)
  let n = chars.count
  var i = 0
  var bold = false

  func appendPlain(_ s: String, isBold: Bool) {
    guard !s.isEmpty else { return }
    var attr = AttributedString(s)
    if isBold { attr.font = .body.bold() }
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
        codeAttr.font = .system(.callout, design: .monospaced).weight(bold ? .semibold : .regular)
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
            if bold { linkAttr.font = .body.bold() }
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

struct MarkdownView: View {
  let text: String
  var body: some View {
    let blocks = parseMarkdownBlocks(text)
    VStack(alignment: .leading, spacing: 6) {
      ForEach(Array(blocks.enumerated()), id: \.offset) { _, block in
        switch block {
        case .heading(let level, let headingText):
          Text(renderInlineMarkdown(headingText))
            .font(
              level <= 2
                ? .system(size: 16, weight: .semibold)
                : .system(size: 14, weight: .semibold)
            )
            .padding(.top, level <= 2 ? 10 : 6)
            .textSelection(.enabled)
            .fixedSize(horizontal: false, vertical: true)
        case .paragraph(let p):
          Text(renderInlineMarkdown(p))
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
            Text(renderInlineMarkdown(itemText))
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
            Text(renderInlineMarkdown(q))
              .font(.body)
              .foregroundStyle(.secondary)
              .lineSpacing(3)
              .textSelection(.enabled)
              .fixedSize(horizontal: false, vertical: true)
          }
          .padding(.vertical, 2)
        case .code(_, let codeText):
          ScrollView(.horizontal, showsIndicators: false) {
            Text(codeText)
              .font(.system(.caption, design: .monospaced))
              .textSelection(.enabled)
              .frame(maxWidth: .infinity, alignment: .leading)
          }
          .padding(10)
          .background(
            RoundedRectangle(cornerRadius: 8).fill(Color.secondary.opacity(0.09))
          )
        }
      }
    }
  }
}
