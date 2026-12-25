import SwiftUI

enum ActorAvatarRegistry {
  private static let lock = NSLock()
  private static var _humanGitHubHandle: String = ""

  static var humanGitHubHandle: String {
    get {
      lock.lock()
      defer { lock.unlock() }
      return _humanGitHubHandle
    }
    set {
      lock.lock()
      _humanGitHubHandle = newValue
      lock.unlock()
    }
  }

  static func githubAvatarURL(for actor: String) -> URL? {
    let lower = actor.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    let owner = humanGitHubHandle.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    guard !owner.isEmpty else { return nil }
    if ["human", "user", "owner", "chico", "chicogong", "haorangong", owner].contains(lower) {
      var comps = URLComponents()
      comps.scheme = "https"
      comps.host = "github.com"
      comps.path = "/\(owner).png"
      comps.queryItems = [URLQueryItem(name: "size", value: "96")]
      return comps.url
    }
    return nil
  }
}

enum ActorBrand: String, Equatable {
  case grok
  case gemini
  case antigravity
  case codex
  case claude
  case cursor
  case opencode
  case human
  case system
  case custom

  static func resolve(_ actor: String) -> ActorBrand {
    let lower = actor.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    if lower.isEmpty { return .custom }
    let owner = ActorAvatarRegistry.humanGitHubHandle.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    if !owner.isEmpty && lower == owner { return .human }
    if lower.contains("grok") { return .grok }
    if lower == "agy" || lower.contains("antigravity") { return .antigravity }
    if lower.contains("gemini") { return .gemini }
    if lower.contains("codex") || lower.contains("openai") || lower.contains("chatgpt") || lower.contains("gpt") {
      return .codex
    }
    if lower.contains("claude") || lower.contains("anthropic") { return .claude }
    if lower.contains("cursor") { return .cursor }
    if lower.contains("opencode") { return .opencode }
    if ["human", "user", "owner", "chico", "chicogong", "haorangong"].contains(lower) { return .human }
    if ["launchd", "scheduler", "workdeck", "github-issue", "system", "bot"].contains(lower) {
      return .system
    }
    return .custom
  }

  var displayFamily: String {
    switch self {
    case .grok: return "Grok"
    case .gemini: return "Gemini"
    case .antigravity: return "Antigravity"
    case .codex: return "Codex"
    case .claude: return "Claude"
    case .cursor: return "Cursor"
    case .opencode: return "OpenCode"
    case .human: return "Human"
    case .system: return "System"
    case .custom: return "Agent"
    }
  }

  func accentColor(for actor: String) -> Color {
    switch self {
    case .grok: return Color(red: 0.14, green: 0.16, blue: 0.20)
    case .gemini: return Color(red: 0.22, green: 0.44, blue: 0.96)
    case .antigravity: return Color(red: 0.49, green: 0.23, blue: 0.93)
    case .codex: return Color(red: 0.05, green: 0.56, blue: 0.46)
    case .claude: return Color(red: 0.85, green: 0.47, blue: 0.34)
    case .cursor: return Color(red: 0.28, green: 0.34, blue: 0.88)
    case .opencode: return Color(red: 0.09, green: 0.54, blue: 0.36)
    case .human: return Color(red: 0.12, green: 0.42, blue: 0.32)
    case .system: return Color(red: 0.45, green: 0.48, blue: 0.54)
    case .custom:
      let palette: [Color] = [
        Color(red: 0.36, green: 0.44, blue: 0.86),
        Color(red: 0.12, green: 0.56, blue: 0.56),
        Color(red: 0.76, green: 0.42, blue: 0.26),
        Color(red: 0.54, green: 0.36, blue: 0.78),
        Color(red: 0.22, green: 0.56, blue: 0.38),
        Color(red: 0.72, green: 0.34, blue: 0.48),
      ]
      let hash = actor.unicodeScalars.reduce(0) { ($0 &* 31) &+ Int($1.value) }
      return palette[abs(hash) % palette.count]
    }
  }

  static func monogram(for actor: String) -> String {
    let trimmed = actor.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty else { return "?" }
    let parts = trimmed.split(whereSeparator: { $0 == "-" || $0 == "_" || $0 == " " })
    if parts.count >= 2, let a = parts[0].first, let b = parts[1].first {
      return String([a, b]).uppercased()
    }
    return String(trimmed.prefix(2)).uppercased()
  }
}

private struct GeminiSparkleShape: Shape {
  func path(in rect: CGRect) -> Path {
    let cx = rect.midX
    let cy = rect.midY
    let r = min(rect.width, rect.height) * 0.46
    let inner = r * 0.22
    var p = Path()
    p.move(to: CGPoint(x: cx, y: cy - r))
    p.addQuadCurve(to: CGPoint(x: cx + r, y: cy), control: CGPoint(x: cx + inner, y: cy - inner))
    p.addQuadCurve(to: CGPoint(x: cx, y: cy + r), control: CGPoint(x: cx + inner, y: cy + inner))
    p.addQuadCurve(to: CGPoint(x: cx - r, y: cy), control: CGPoint(x: cx - inner, y: cy + inner))
    p.addQuadCurve(to: CGPoint(x: cx, y: cy - r), control: CGPoint(x: cx - inner, y: cy - inner))
    p.closeSubpath()
    return p
  }
}

private struct GrokOrbitGlyph: View {
  let size: CGFloat
  var body: some View {
    ZStack {
      Circle()
        .trim(from: 0.14, to: 0.94)
        .stroke(Color.white, style: StrokeStyle(lineWidth: max(1.4, size * 0.12), lineCap: .round))
        .frame(width: size * 0.56, height: size * 0.56)
      Path { p in
        p.move(to: CGPoint(x: size * 0.22, y: size * 0.78))
        p.addLine(to: CGPoint(x: size * 0.80, y: size * 0.20))
      }
      .stroke(Color.white, style: StrokeStyle(lineWidth: max(1.5, size * 0.12), lineCap: .round))
    }
    .frame(width: size, height: size)
  }
}

private struct ClaudeSunburstGlyph: View {
  let size: CGFloat
  var body: some View {
    ZStack {
      ForEach(0..<8, id: \.self) { idx in
        Capsule()
          .fill(Color.white)
          .frame(width: max(1.3, size * 0.10), height: size * 0.28)
          .offset(y: -size * 0.20)
          .rotationEffect(.degrees(Double(idx) * 45))
      }
      Circle()
        .fill(Color.white)
        .frame(width: size * 0.18, height: size * 0.18)
    }
    .frame(width: size, height: size)
  }
}

private struct CodexRosetteGlyph: View {
  let size: CGFloat
  var body: some View {
    ZStack {
      ForEach(0..<6, id: \.self) { idx in
        RoundedRectangle(cornerRadius: size * 0.12, style: .continuous)
          .stroke(Color.white, lineWidth: max(1.1, size * 0.08))
          .frame(width: size * 0.28, height: size * 0.42)
          .offset(y: -size * 0.11)
          .rotationEffect(.degrees(Double(idx) * 60))
      }
    }
    .frame(width: size, height: size)
  }
}

private struct AntigravityPrismGlyph: View {
  let size: CGFloat
  var body: some View {
    ZStack {
      Path { p in
        p.move(to: CGPoint(x: size * 0.50, y: size * 0.14))
        p.addLine(to: CGPoint(x: size * 0.84, y: size * 0.82))
        p.addLine(to: CGPoint(x: size * 0.16, y: size * 0.82))
        p.closeSubpath()
      }
      .stroke(Color.white, style: StrokeStyle(lineWidth: max(1.4, size * 0.11), lineCap: .round, lineJoin: .round))
      Path { p in
        p.move(to: CGPoint(x: size * 0.33, y: size * 0.58))
        p.addLine(to: CGPoint(x: size * 0.67, y: size * 0.58))
      }
      .stroke(Color.white, style: StrokeStyle(lineWidth: max(1.3, size * 0.10), lineCap: .round))
    }
    .frame(width: size, height: size)
  }
}

struct ActorAvatarView: View {
  let actor: String
  var size: CGFloat = 22
  var showLiveDot: Bool = false

  private var brand: ActorBrand { ActorBrand.resolve(actor) }
  private var accent: Color { brand.accentColor(for: actor) }
  private var avatarURL: URL? {
    brand == .human ? ActorAvatarRegistry.githubAvatarURL(for: actor) : nil
  }

  var body: some View {
    ZStack(alignment: .bottomTrailing) {
      Group {
        if let url = avatarURL {
          AsyncImage(url: url) { phase in
            if case .success(let image) = phase {
              image.resizable().scaledToFill()
            } else {
              fallbackCircle
            }
          }
        } else {
          fallbackCircle
        }
      }
      .frame(width: size, height: size)
      .clipShape(Circle())
      .overlay(
        Circle()
          .strokeBorder(Color.white.opacity(0.24), lineWidth: 0.75)
      )

      if showLiveDot {
        Circle()
          .fill(Color.green)
          .frame(width: max(6, size * 0.30), height: max(6, size * 0.30))
          .overlay(
            Circle()
              .strokeBorder(Color(nsColor: .controlBackgroundColor), lineWidth: 1.2)
          )
          .offset(x: 1, y: 1)
      }
    }
    .help("\(actor) (\(brand.displayFamily))")
  }

  private var fallbackCircle: some View {
    ZStack {
      Circle()
        .fill(
          LinearGradient(
            colors: [accent, accent.opacity(0.78)],
            startPoint: .topLeading,
            endPoint: .bottomTrailing
          )
        )
      brandGlyph
    }
  }

  @ViewBuilder
  private var brandGlyph: some View {
    switch brand {
    case .grok:
      GrokOrbitGlyph(size: size * 0.84)
    case .gemini:
      GeminiSparkleShape()
        .fill(Color.white)
        .frame(width: size * 0.62, height: size * 0.62)
    case .antigravity:
      AntigravityPrismGlyph(size: size * 0.82)
    case .codex:
      CodexRosetteGlyph(size: size * 0.78)
    case .claude:
      ClaudeSunburstGlyph(size: size * 0.78)
    case .cursor:
      Image(systemName: "cursorarrow.rays")
        .font(.system(size: size * 0.48, weight: .semibold))
        .foregroundStyle(Color.white)
    case .opencode:
      Image(systemName: "chevron.left.forwardslash.chevron.right")
        .font(.system(size: size * 0.42, weight: .bold))
        .foregroundStyle(Color.white)
    case .human:
      Image(systemName: "person.fill")
        .font(.system(size: size * 0.48, weight: .semibold))
        .foregroundStyle(Color.white)
    case .system:
      Image(systemName: "bolt.fill")
        .font(.system(size: size * 0.46, weight: .semibold))
        .foregroundStyle(Color.white)
    case .custom:
      Text(ActorBrand.monogram(for: actor))
        .font(.system(size: max(8, size * 0.38), weight: .bold, design: .rounded))
        .foregroundStyle(Color.white)
        .lineLimit(1)
    }
  }
}

struct ActorBadgePill: View {
  let actor: String
  var compact: Bool = false

  private var brand: ActorBrand { ActorBrand.resolve(actor) }
  private var accent: Color { brand.accentColor(for: actor) }

  var body: some View {
    HStack(spacing: compact ? 4 : 5) {
      ActorAvatarView(actor: actor, size: compact ? 16 : 18)
      Text(actor)
        .font(compact ? .caption2.weight(.medium) : .caption.weight(.medium))
        .foregroundStyle(Color.primary)
        .lineLimit(1)
    }
    .padding(.leading, 3)
    .padding(.trailing, compact ? 7 : 8)
    .padding(.vertical, compact ? 2 : 3)
    .background(
      Capsule(style: .continuous)
        .fill(accent.opacity(0.10))
    )
    .overlay(
      Capsule(style: .continuous)
        .strokeBorder(accent.opacity(0.22), lineWidth: 0.75)
    )
  }
}

struct ActorAvatarStack: View {
  let actors: [String]
  var maxVisible: Int = 5
  var size: CGFloat = 20

  var body: some View {
    let shown = Array(actors.prefix(maxVisible))
    let extra = max(0, actors.count - shown.count)
    HStack(spacing: -size * 0.24) {
      ForEach(Array(shown.enumerated()), id: \.offset) { _, name in
        ActorAvatarView(actor: name, size: size)
          .overlay(
            Circle()
              .strokeBorder(Color(nsColor: .windowBackgroundColor), lineWidth: 1.4)
          )
      }
      if extra > 0 {
        Text("+\(extra)")
          .font(.system(size: max(9, size * 0.42), weight: .semibold, design: .rounded))
          .foregroundStyle(Color.secondary)
          .frame(width: size, height: size)
          .background(Circle().fill(Color.secondary.opacity(0.16)))
          .overlay(
            Circle()
              .strokeBorder(Color(nsColor: .windowBackgroundColor), lineWidth: 1.4)
          )
      }
    }
  }
}
