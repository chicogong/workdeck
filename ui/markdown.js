"use strict";
// Render the Markdown structures used in workspace dashboards. All source text
// is escaped; only HTTPS links and other registered guides are navigable.
function guideMarkup(text, currentPath, guides) {
  const known = new Set(guides.map((g) => g.path));
  function inline(raw) {
    const pattern = /\[([^\]\n]+)\]\(([^)\s]+)\)|`([^`\n]+)`|\*\*([^*]+)\*\*/g;
    let out = "",
      end = 0;
    for (const m of raw.matchAll(pattern)) {
      out += esc(raw.slice(end, m.index));
      if (m[1]) {
        const url = new URL(currentPath, "https://workdeck.invalid/");
        let target;
        try {
          target = new URL(m[2], url);
        } catch {}
        const path = target?.pathname.slice(1);
        if (target?.origin === url.origin && known.has(path))
          out += btn(m[1], "guide", path, "text-btn");
        else if (/^https:\/\//i.test(m[2])) out += link(m[1], m[2]);
        else out += esc(m[1]);
      } else if (m[3]) out += "<code>" + esc(m[3]) + "</code>";
      else out += "<strong>" + esc(m[4]) + "</strong>";
      end = m.index + m[0].length;
    }
    return out + esc(raw.slice(end));
  }
  const lines = text.split(/\r?\n/),
    html = [];
  const cells = (line) =>
    line
      .trim()
      .replace(/^\||\|$/g, "")
      .split("|");
  let i = 0;
  while (i < lines.length) {
    const s = lines[i++];
    if (!s.trim()) continue;
    if (s.startsWith("```")) {
      const code = [];
      while (i < lines.length && !lines[i].startsWith("```"))
        code.push(lines[i++]);
      i++;
      html.push('<pre class="pre">' + esc(code.join("\n")) + "</pre>");
      continue;
    }
    if (
      s.trim().startsWith("|") &&
      /^\s*\|[\s:|-]+\|\s*$/.test(lines[i] || "")
    ) {
      i++;
      const rows = [];
      while (i < lines.length && lines[i].trim().startsWith("|"))
        rows.push(cells(lines[i++]));
      html.push(
        "<div class='table-scroll'><table><thead><tr>" +
          cells(s)
            .map((x) => "<th>" + inline(x) + "</th>")
            .join("") +
          "</tr></thead><tbody>" +
          rows
            .map(
              (r) =>
                "<tr>" +
                r.map((x) => "<td>" + inline(x) + "</td>").join("") +
                "</tr>",
            )
            .join("") +
          "</tbody></table></div>",
      );
      continue;
    }
    const h = s.match(/^#{1,6}\s+(.+)/);
    if (h) html.push("<h3>" + inline(h[1]) + "</h3>");
    else
      html.push(
        "<p>" +
          inline(s.replace(/^[-*]\s+/, "• ").replace(/^>\s?/, "")) +
          "</p>",
      );
  }
  return '<article class="guide">' + html.join("") + "</article>";
}
