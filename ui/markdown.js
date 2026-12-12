"use strict";
// Render the Markdown structures used in workspace dashboards. All source text
// is escaped; only HTTPS links, workspace attachments, and registered guides are navigable.
function resolveAttachmentSrc(raw) {
  const s = String(raw || "")
    .trim()
    .replace(/^`(.+)`$/, "$1")
    .replace(/[、。）」】），；：！？)\]},.;:`"'!?]+$/g, "");
  if (!s || /^https?:\/\//i.test(s)) return "";
  const m = s.match(/(?:^|\/)attachments\/([^/\s\\?#]+\.(?:png|jpe?g|webp|gif))$/i);
  if (!m) return "";
  const name = m[1];
  if (!name || name.startsWith(".") || name.includes("..")) return "";
  return "/attachments/" + encodeURIComponent(name);
}

function attachmentFigure(src, alt) {
  const label = (alt || decodeURIComponent(src.split("/").pop() || "")).trim();
  return (
    '<figure class="md-image-figure">' +
    `<button type="button" class="md-image-btn" data-act="zoom.image" data-arg="${esc(src)}" data-caption="${esc(label)}" title="点击放大查看">` +
    `<img src="${esc(src)}" alt="${esc(label)}" loading="lazy">` +
    "</button>" +
    (label ? `<figcaption>${esc(label)}</figcaption>` : "") +
    "</figure>"
  );
}

function guideMarkup(text, currentPath, guides) {
  const known = new Set((guides || []).map((g) => g.path));
  function inlineCodeOnly(raw) {
    let out = "",
      end = 0;
    for (const m of raw.matchAll(/`([^`\n]+)`/g)) {
      out += esc(raw.slice(end, m.index)) + "<code>" + esc(m[1]) + "</code>";
      end = m.index + m[0].length;
    }
    return out + esc(raw.slice(end));
  }
  function inline(raw) {
    const pattern = /!\[([^\]\n]*)\]\(([^)\s]+)\)|\[([^\]\n]+)\]\(([^)\s]+)\)|`([^`\n]+)`|\*\*([^*]+)\*\*/g;
    let out = "",
      end = 0;
    for (const m of raw.matchAll(pattern)) {
      out += esc(raw.slice(end, m.index));
      if (m[2]) {
        const src = resolveAttachmentSrc(m[2]);
        out += src ? attachmentFigure(src, m[1]) : esc(m[1] || m[2]);
      } else if (m[3]) {
        const url = new URL(currentPath || "", "https://workdeck.invalid/");
        let target;
        try {
          target = new URL(m[4], url);
        } catch {}
        let path = target?.pathname.slice(1) || "";
        try {
          path = decodeURIComponent(path);
        } catch {}
        if (target?.origin === url.origin && known.has(path))
          out += btn(m[3], "guide", path, "text-btn");
        else if (/^https:\/\//i.test(m[4])) out += link(m[3], m[4]);
        else out += esc(m[3]);
      } else if (m[5]) out += "<code>" + esc(m[5]) + "</code>";
      else out += "<strong>" + inlineCodeOnly(m[6]) + "</strong>";
      end = m.index + m[0].length;
    }
    return out + esc(raw.slice(end));
  }
  function extractInlineAttachments(rawLine) {
    if (/!\[[^\]]*\]\([^)]+\)/.test(rawLine)) return [];
    const seen = new Set();
    const out = [];
    const re = /(?:file:\/\/|\/[^\s`'"()<>]+|(?:\.\/)?attachments)\/[^/\s`'"()<>]+\.(?:png|jpe?g|webp|gif)/gi;
    const prefixCaption = rawLine
      .replace(/^[-*]\s+/, "")
      .split(/[:：]\s*(?:file:\/\/|\/|(?:\.\/)?attachments\/)/i)[0]
      .trim();
    for (const m of rawLine.matchAll(re)) {
      const src = resolveAttachmentSrc(m[0]);
      if (src && !seen.has(src)) {
        seen.add(src);
        const cap = prefixCaption && prefixCaption !== m[0] && prefixCaption.length <= 60 ? prefixCaption : "";
        out.push(attachmentFigure(src, cap));
      }
    }
    return out;
  }
  const lines = String(text || "").split(/\r?\n/),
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
    const fence = s.match(/^\s*```(\S*)/);
    if (fence) {
      const lang = (fence[1] || "").toLowerCase();
      const code = [];
      while (i < lines.length && !/^\s*```/.test(lines[i]))
        code.push(lines[i++]);
      i++;
      const raw = code.join("\n");
      if (lang === "mermaid") {
        const svg = mermaidMarkup(raw);
        if (svg) {
          html.push(
            '<figure class="mermaid-figure"><div class="mermaid-scroll">' +
              svg +
              '</div><details class="mermaid-src"><summary>Mermaid 源码</summary><pre class="pre">' +
              esc(raw) +
              "</pre></details></figure>",
          );
          continue;
        }
      }
      html.push(
        '<div class="code-block"><button type="button" class="code-copy" data-act="copy.code">复制</button><pre class="pre">' +
          esc(raw) +
          "</pre></div>",
      );
      continue;
    }
    const imgLine = s.trim().match(/^!\[([^\]\n]*)\]\(([^)\s]+)\)$/);
    if (imgLine) {
      const src = resolveAttachmentSrc(imgLine[2]);
      if (src) {
        html.push(attachmentFigure(src, imgLine[1]));
        continue;
      }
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
    const h = s.match(/^(#{1,6})\s+(.+)/);
    if (h) {
      const tag = h[1].length >= 3 ? "h4" : "h3";
      html.push(`<${tag}>` + inline(h[2]) + `</${tag}>`);
      continue;
    }
    const bullet = s.match(/^(\s*)[-*]\s+(.+)/);
    if (bullet) {
      const cls =
        bullet[1].length >= 4
          ? ' class="indent-2"'
          : bullet[1].length >= 2
            ? ' class="indent"'
            : "";
      html.push(`<p${cls}>• ` + inline(bullet[2]) + "</p>");
      html.push(...extractInlineAttachments(bullet[2]));
    } else {
      const cleanLine = s.replace(/^>\s?/, "");
      html.push("<p>" + inline(cleanLine) + "</p>");
      html.push(...extractInlineAttachments(cleanLine));
    }
  }
  return '<article class="guide">' + html.join("") + "</article>";
}

// Lightweight zero-dependency Mermaid flowchart/graph -> SVG renderer.
// Returns "" for unsupported diagram types so callers fall back to <pre>.
function mermaidMarkup(src) {
  const rawLines = String(src || "")
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter((l) => l && !l.startsWith("%%"));
  if (!rawLines.length) return "";
  const head = rawLines[0].match(/^(?:flowchart|graph)\s+(LR|RL|TD|TB)\b/i);
  if (!head) return "";
  const dir = head[1].toUpperCase();
  const horiz = dir === "LR" || dir === "RL";

  const nodes = new Map();
  const groups = [];
  const groupStack = [];
  const edges = [];

  function cleanLabel(s) {
    return String(s || "")
      .trim()
      .replace(/^["']|["']$/g, "")
      .replace(/\\n/g, "\n");
  }
  function ensureNode(id, label, shape) {
    let n = nodes.get(id);
    if (!n) {
      n = {
        id,
        label: label || id,
        shape: shape || "rect",
        group: groupStack.length ? groupStack[groupStack.length - 1].id : "",
      };
      nodes.set(id, n);
      if (groupStack.length) groupStack[groupStack.length - 1].nodes.push(id);
    } else {
      if (label && n.label === n.id) n.label = label;
      if (shape && n.shape === "rect") n.shape = shape;
      if (!n.group && groupStack.length) {
        n.group = groupStack[groupStack.length - 1].id;
        groupStack[groupStack.length - 1].nodes.push(id);
      }
    }
    return n;
  }
  function parseNodeToken(tok) {
    const t = tok.trim();
    const patterns = [
      [/^([A-Za-z0-9_.-]+)\[\((.+)\)\]$/, "db"],
      [/^([A-Za-z0-9_.-]+)\(\[(.+)\]\)$/, "pill"],
      [/^([A-Za-z0-9_.-]+)\[(.+)\]$/, "rect"],
      [/^([A-Za-z0-9_.-]+)\((.+)\)$/, "round"],
      [/^([A-Za-z0-9_.-]+)\{(.+)\}$/, "diamond"],
      [/^([A-Za-z0-9_.-]+)$/, "rect"],
    ];
    for (const [re, shape] of patterns) {
      const m = t.match(re);
      if (m) return ensureNode(m[1], m[2] ? cleanLabel(m[2]) : "", shape);
    }
    return null;
  }

  const edgeRe = /\s*(<-->|<-\.->|<==>|-->|-\.->|==>|---)\s*(?:\|([^|]+)\|)?\s*/g;
  for (let idx = 1; idx < rawLines.length; idx++) {
    const line = rawLines[idx];
    if (/^end$/i.test(line)) {
      groupStack.pop();
      continue;
    }
    const sub = line.match(/^subgraph\s+([A-Za-z0-9_.-]+)(?:\[(.+)\])?$/i);
    if (sub) {
      const g = {
        id: sub[1],
        title: sub[2] ? cleanLabel(sub[2]) : cleanLabel(sub[1]),
        nodes: [],
      };
      groups.push(g);
      groupStack.push(g);
      continue;
    }
    const subFree = line.match(/^subgraph\s+(.+)$/i);
    if (subFree) {
      const g = {
        id: "g" + groups.length,
        title: cleanLabel(subFree[1]),
        nodes: [],
      };
      groups.push(g);
      groupStack.push(g);
      continue;
    }
    if (/^(?:classDef|class|style|linkStyle|click)\b/i.test(line)) continue;

    edgeRe.lastIndex = 0;
    const matches = [...line.matchAll(edgeRe)];
    if (matches.length) {
      let cursor = 0;
      const parts = [];
      for (const m of matches) {
        parts.push({
          nodeText: line.slice(cursor, m.index).trim(),
          op: m[1],
          label: cleanLabel(m[2] || ""),
        });
        cursor = m.index + m[0].length;
      }
      parts.push({ nodeText: line.slice(cursor).trim(), op: "", label: "" });
      for (let p = 0; p < parts.length - 1; p++) {
        const a = parseNodeToken(parts[p].nodeText);
        const b = parseNodeToken(parts[p + 1].nodeText);
        if (a && b) {
          edges.push({
            from: a.id,
            to: b.id,
            op: parts[p].op,
            label: parts[p].label,
          });
        }
      }
    } else {
      parseNodeToken(line);
    }
  }
  if (!nodes.size) return "";

  function charWidth(ch) {
    return /[\u2e80-\u9fff\uf900-\ufaff\uff00-\uffef]/.test(ch) ? 12.5 : 7.1;
  }
  function textWidth(s) {
    let w = 0;
    for (const ch of s) w += charWidth(ch);
    return w;
  }
  function wrapLabel(label, maxW) {
    const out = [];
    for (const para of label.split("\n")) {
      if (textWidth(para) <= maxW) {
        out.push(para);
        continue;
      }
      const tokens = para.match(/[A-Za-z0-9_.-]+|\s+|./g) || [para];
      let cur = "";
      for (const tok of tokens) {
        if (cur && textWidth(cur + tok) > maxW) {
          out.push(cur.trim());
          cur = /^\s+$/.test(tok) ? "" : tok;
        } else cur += tok;
      }
      if (cur.trim()) out.push(cur.trim());
    }
    return out.length ? out : [""];
  }

  for (const n of nodes.values()) {
    n.lines = wrapLabel(n.label, 178);
    const maxLine = Math.max(...n.lines.map(textWidth), 44);
    n.w = Math.ceil(Math.min(Math.max(maxLine + 28, 92), 210));
    n.h = Math.ceil(n.lines.length * 18 + (n.shape === "db" ? 24 : 18));
  }

  function layoutSubset(nodeIds, originX, originY, horizontal) {
    const set = new Set(nodeIds);
    const indeg = new Map(nodeIds.map((id) => [id, 0]));
    const adj = new Map(nodeIds.map((id) => [id, []]));
    for (const e of edges) {
      if (set.has(e.from) && set.has(e.to) && e.from !== e.to) {
        adj.get(e.from).push(e.to);
        indeg.set(e.to, (indeg.get(e.to) || 0) + 1);
      }
    }
    const rank = new Map();
    const q = nodeIds.filter((id) => (indeg.get(id) || 0) === 0);
    if (!q.length && nodeIds.length) q.push(nodeIds[0]);
    for (const id of q) rank.set(id, 0);
    const visited = new Set();
    while (q.length) {
      const u = q.shift();
      if (visited.has(u)) continue;
      visited.add(u);
      const ru = rank.get(u) || 0;
      for (const v of adj.get(u) || []) {
        rank.set(v, Math.max(rank.get(v) || 0, ru + 1));
        q.push(v);
      }
    }
    for (const id of nodeIds) {
      if (!rank.has(id)) rank.set(id, 0);
    }

    const layers = [];
    for (const id of nodeIds) {
      const r = rank.get(id);
      if (!layers[r]) layers[r] = [];
      layers[r].push(nodes.get(id));
    }
    const gapMain = 46,
      gapCross = 16;
    const colGap = (ci) => {
      let g = gapMain;
      for (const e of edges) {
        if (e.label && set.has(e.from) && set.has(e.to)) {
          const r1 = rank.get(e.from),
            r2 = rank.get(e.to);
          if (Math.min(r1, r2) === ci && Math.abs(r1 - r2) === 1)
            g = Math.max(g, Math.ceil(textWidth(e.label) + 36));
        }
      }
      return g;
    };
    if (horizontal) {
      let x = originX;
      let maxBottom = originY;
      const colWidths = layers.map((l) =>
        l ? Math.max(...l.map((n) => n.w)) : 0,
      );
      const colHeights = layers.map((l) =>
        l
          ? l.reduce((s, n) => s + n.h, 0) + Math.max(0, l.length - 1) * gapCross
          : 0,
      );
      const totalH = Math.max(...colHeights, 0);
      let lastGap = 0;
      layers.forEach((layer, ci) => {
        if (!layer) return;
        const cw = colWidths[ci];
        let y = originY + (totalH - colHeights[ci]) / 2;
        for (const n of layer) {
          n.x = x + (cw - n.w) / 2;
          n.y = y;
          y += n.h + gapCross;
          maxBottom = Math.max(maxBottom, n.y + n.h);
        }
        lastGap = colGap(ci);
        x += cw + lastGap;
      });
      return {
        w: Math.max(0, x - lastGap - originX),
        h: Math.max(0, maxBottom - originY),
      };
    } else {
      let y = originY;
      let maxRight = originX;
      const rowHeights = layers.map((l) =>
        l ? Math.max(...l.map((n) => n.h)) : 0,
      );
      const rowWidths = layers.map((l) =>
        l
          ? l.reduce((s, n) => s + n.w, 0) + Math.max(0, l.length - 1) * gapCross
          : 0,
      );
      const totalW = Math.max(...rowWidths, 0);
      layers.forEach((layer, ri) => {
        if (!layer) return;
        const rh = rowHeights[ri];
        let x = originX + (totalW - rowWidths[ri]) / 2;
        for (const n of layer) {
          n.x = x;
          n.y = y + (rh - n.h) / 2;
          x += n.w + gapCross;
          maxRight = Math.max(maxRight, n.x + n.w);
        }
        y += rh + gapMain;
      });
      return {
        w: Math.max(0, maxRight - originX),
        h: Math.max(0, y - gapMain - originY),
      };
    }
  }

  const pad = 16;
  let canvasW = 0,
    canvasH = pad;
  const subBoxes = [];

  if (groups.length) {
    const groupedSet = new Set();
    for (const g of groups) {
      const ids = [...new Set(g.nodes)];
      ids.forEach((id) => groupedSet.add(id));
      const boxPadX = 18,
        titleH = 30,
        boxPadBottom = 18;
      const dim = layoutSubset(ids, pad + boxPadX, canvasH + titleH, horiz);
      const boxW = Math.max(dim.w + boxPadX * 2, textWidth(g.title) + 32);
      const boxH = dim.h + titleH + boxPadBottom;
      subBoxes.push({
        title: g.title,
        x: pad,
        y: canvasH,
        w: boxW,
        h: boxH,
      });
      canvasW = Math.max(canvasW, pad + boxW + pad);
      canvasH += boxH + 46;
    }
    const ungrouped = [...nodes.keys()].filter((id) => !groupedSet.has(id));
    if (ungrouped.length) {
      const dim = layoutSubset(ungrouped, pad, canvasH, horiz);
      canvasW = Math.max(canvasW, pad + dim.w + pad);
      canvasH += dim.h + pad;
    } else {
      canvasH = canvasH - 46 + pad;
    }
    const targetBoxW = canvasW - pad * 2;
    for (const b of subBoxes) b.w = targetBoxW;
  } else {
    const dim = layoutSubset([...nodes.keys()], pad, pad, horiz);
    canvasW = dim.w + pad * 2;
    canvasH = dim.h + pad * 2;
  }

  const markerId = "mm-arrow-" + Math.random().toString(36).slice(2, 8);
  const parts = [
    `<svg class="mermaid-svg" viewBox="0 0 ${Math.ceil(canvasW)} ${Math.ceil(canvasH)}" width="${Math.ceil(canvasW)}" height="${Math.ceil(canvasH)}" role="img" aria-label="Mermaid 架构图">`,
    `<defs><marker id="${markerId}" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="6.5" markerHeight="6.5" orient="auto-start-reverse"><path d="M 1 1.5 L 9 5 L 1 8.5 z" class="mm-arrow"/></marker></defs>`,
  ];

  for (const b of subBoxes) {
    parts.push(
      `<g class="mm-sub"><rect x="${b.x}" y="${b.y}" width="${b.w}" height="${b.h}" rx="10" class="mm-sub-rect"/><text x="${b.x + 14}" y="${b.y + 20}" class="mm-sub-title">${esc(b.title)}</text></g>`,
    );
  }

  const labelParts = [];
  for (const e of edges) {
    const a = nodes.get(e.from),
      b = nodes.get(e.to);
    if (!a || !b) continue;
    const ax = a.x + a.w / 2,
      ay = a.y + a.h / 2;
    const bx = b.x + b.w / 2,
      by = b.y + b.h / 2;
    const sameGroup = a.group === b.group;
    let x1, y1, x2, y2, d, lx, ly;
    if (sameGroup && horiz) {
      if (bx >= ax) {
        x1 = a.x + a.w;
        y1 = ay;
        x2 = b.x;
        y2 = by;
      } else {
        x1 = a.x;
        y1 = ay;
        x2 = b.x + b.w;
        y2 = by;
      }
      const mx = (x1 + x2) / 2;
      d = `M ${x1} ${y1} C ${mx} ${y1}, ${mx} ${y2}, ${x2} ${y2}`;
      lx = mx;
      ly = (y1 + y2) / 2;
    } else {
      if (by >= ay) {
        x1 = ax;
        y1 = a.y + a.h;
        x2 = bx;
        y2 = b.y;
      } else {
        x1 = ax;
        y1 = a.y;
        x2 = bx;
        y2 = b.y + b.h;
      }
      const my = (y1 + y2) / 2;
      d = `M ${x1} ${y1} C ${x1} ${my}, ${x2} ${my}, ${x2} ${y2}`;
      lx = (x1 + x2) / 2;
      ly = my;
    }
    const dashed = e.op.includes(".") ? ' stroke-dasharray="5 4"' : "";
    const thick = e.op.includes("=") ? ' stroke-width="2.2"' : "";
    const mEnd = e.op.endsWith(">") ? ` marker-end="url(#${markerId})"` : "";
    const mStart = e.op.startsWith("<")
      ? ` marker-start="url(#${markerId})"`
      : "";
    parts.push(
      `<path d="${d}" class="mm-edge"${dashed}${thick}${mStart}${mEnd}/>`,
    );
    if (e.label) {
      const lw = Math.ceil(textWidth(e.label) + 14);
      const lh = 20;
      const clampedLx = Math.max(pad + lw / 2, Math.min(canvasW - pad - lw / 2, lx));
      labelParts.push(
        `<g class="mm-edge-tag"><rect x="${clampedLx - lw / 2}" y="${ly - lh / 2}" width="${lw}" height="${lh}" rx="5" class="mm-edge-label-bg"/><text x="${clampedLx}" y="${ly + 4}" text-anchor="middle" class="mm-edge-label">${esc(e.label)}</text></g>`,
      );
    }
  }

  for (const n of nodes.values()) {
    const cx = n.x + n.w / 2;
    const textStartY =
      n.y + (n.h - n.lines.length * 17) / 2 + 13 + (n.shape === "db" ? 3 : 0);
    let shapeSvg = "";
    if (n.shape === "db") {
      const ry = 6;
      shapeSvg =
        `<path d="M ${n.x} ${n.y + ry} A ${n.w / 2} ${ry} 0 0 1 ${n.x + n.w} ${n.y + ry} L ${n.x + n.w} ${n.y + n.h - ry} A ${n.w / 2} ${ry} 0 0 1 ${n.x} ${n.y + n.h - ry} Z" class="mm-node-rect mm-node-db"/>` +
        `<ellipse cx="${cx}" cy="${n.y + ry}" rx="${n.w / 2}" ry="${ry}" class="mm-node-rect mm-node-db"/>`;
    } else if (n.shape === "pill") {
      shapeSvg = `<rect x="${n.x}" y="${n.y}" width="${n.w}" height="${n.h}" rx="${n.h / 2}" class="mm-node-rect"/>`;
    } else if (n.shape === "round") {
      shapeSvg = `<rect x="${n.x}" y="${n.y}" width="${n.w}" height="${n.h}" rx="12" class="mm-node-rect"/>`;
    } else {
      shapeSvg = `<rect x="${n.x}" y="${n.y}" width="${n.w}" height="${n.h}" rx="7" class="mm-node-rect"/>`;
    }
    const textSvg = n.lines
      .map(
        (line, li) =>
          `<text x="${cx}" y="${textStartY + li * 17}" text-anchor="middle" class="mm-node-text">${esc(line)}</text>`,
      )
      .join("");
    parts.push(`<g class="mm-node">${shapeSvg}${textSvg}</g>`);
  }
  parts.push(...labelParts);

  parts.push("</svg>");
  return parts.join("");
}
