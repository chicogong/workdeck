"use strict";

function getLang() {
  try {
    return localStorage.getItem("workdeck.lang") === "en" ? "en" : "zh";
  } catch {
    return "zh";
  }
}
function setLang(lang) {
  const next = lang === "en" ? "en" : "zh";
  try {
    localStorage.setItem("workdeck.lang", next);
  } catch {}
  if (typeof document !== "undefined") {
    document.documentElement.lang = next === "en" ? "en" : "zh-CN";
    document.title = next === "en" ? "WorkDeck · Workspace" : "WorkDeck · 工作区";
  }
  return next;
}
function t(zh, en) {
  return getLang() === "en" ? en : zh;
}

function esc(x) {
  return String(x ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ],
  );
}

function parseBracketMeta(r) {
  let prio = r.priority || "";
  let tag = r.product || "";
  let title = r.title || "";
  if (r.id?.startsWith("IDEA-") || r.id?.startsWith("TODO-")) {
    for (let i = 0; i < 2; i++) {
      const m = title.match(/^(?:\[([^\]]{1,20})\]|【([^】]{1,20})】)\s*/);
      if (!m) break;
      const token = (m[1] || m[2] || "").trim();
      const rest = title.slice(m[0].length).trim();
      if (!rest) break;
      if (/^P[0-4]$/i.test(token)) {
        if (!prio) prio = token.toUpperCase();
        title = rest;
      } else if ((!tag && token.length <= 16) || token.toLowerCase() === tag.toLowerCase()) {
        if (!tag) tag = token;
        title = rest;
      } else {
        break;
      }
    }
  }
  return { prio, tag, title };
}

function previewSummary(raw) {
  return String(raw || "")
    .replace(/```mermaid[\s\S]*?```/gi, "「含架构流程图」")
    .replace(/```[\s\S]*?```/g, "「含代码片段」")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

function extractExperienceActions(r, cat = null) {
  const activeCatalog = cat || (typeof catalog !== "undefined" ? catalog : { repos: [], resources: [] });
  const seen = new Set();
  const out = [];
  const trimPunct = (s) =>
    String(s || "")
      .trim()
      .replace(/[、。）」】），；：！？)\]},.;:`"'!?]+$/g, "")
      .replace(/^`(.+)`$/, "$1");
  const add = (item) => {
    if (!item || seen.has(item.id)) return;
    seen.add(item.id);
    out.push(item);
  };
  const classifyUrl = (raw) => {
    const cleaned = trimPunct(raw);
    let u;
    try {
      u = new URL(cleaned);
    } catch {
      return null;
    }
    const host = u.hostname.toLowerCase();
    if (u.protocol === "http:") {
      if (host !== "localhost" && host !== "127.0.0.1") return null;
      const port = u.port ? `(:${u.port})` : "";
      return {
        id: "url:" + u.href,
        label: port ? `本地预览 ${port}` : "本地预览",
        priority: 2,
        kind: "url",
        target: u.href,
      };
    }
    if (u.protocol !== "https:") return null;
    if (host === "github.com" || host.endsWith(".github.com")) {
      const parts = u.pathname.split("/").filter(Boolean);
      const pullIdx = parts.indexOf("pull");
      if (pullIdx >= 0 && parts[pullIdx + 1]) {
        const num = parts[pullIdx + 1];
        return {
          id: "url:" + u.href,
          label: /^\d+$/.test(num) ? `打开 PR #${num}` : "打开 PR",
          priority: 1,
          kind: "url",
          target: u.href,
        };
      }
      const issueIdx = parts.indexOf("issues");
      if (issueIdx >= 0 && parts[issueIdx + 1]) {
        const num = parts[issueIdx + 1];
        return {
          id: "url:" + u.href,
          label: /^\d+$/.test(num) ? `打开 Issue #${num}` : "打开 Issue",
          priority: 1,
          kind: "url",
          target: u.href,
        };
      }
      if (parts.includes("actions")) {
        return {
          id: "url:" + u.href,
          label: "查看 CI",
          priority: 4,
          kind: "url",
          target: u.href,
        };
      }
      return {
        id: "url:" + u.href,
        label: "打开 GitHub",
        priority: 4,
        kind: "url",
        target: u.href,
      };
    }
    return {
      id: "url:" + u.href,
      label: "打开预览",
      priority: 2,
      kind: "url",
      target: u.href,
    };
  };
  const classifyPath = (raw) => {
    const cleaned = trimPunct(raw).replace(/^(?:\.\/)+/, "");
    if (
      !cleaned ||
      cleaned.includes("://") ||
      cleaned.startsWith("/") ||
      cleaned.startsWith("~") ||
      cleaned.includes("..") ||
      cleaned.toLowerCase().includes("personal/notes/")
    )
      return null;
    const base = cleaned.split("/").pop() || cleaned;
    const normDoc = (r.doc || "").replace(/^(?:\.\/)+/, "");
    const inKnownRepo = (activeCatalog.repos || []).find(
      (item) => cleaned === item.path || cleaned.startsWith(item.path + "/"),
    );
    if (/\.md$/i.test(cleaned)) {
      const knownGuide =
        cleaned === normDoc ||
        (activeCatalog.resources || []).some((g) => g.path === cleaned) ||
        Boolean(inKnownRepo);
      if (!knownGuide) return null;
      return {
        id: "guide:" + cleaned,
        label: "阅读 " + base,
        priority: 3,
        kind: "guide",
        target: cleaned,
      };
    }
    if (inKnownRepo) {
      return {
        id: "repo:" + inKnownRepo.path,
        label: "打开仓库 " + inKnownRepo.name,
        priority: 3,
        kind: "repo",
        target: inKnownRepo.path,
      };
    }
    return null;
  };
  if (r.issue_url) add(classifyUrl(r.issue_url));
  if (r.url) add(classifyUrl(r.url));
  if (r.doc) add(classifyPath(r.doc));
  const texts = [
    r.steps,
    r.evidence,
    r.report,
    r.state === "review" ? r.plan : "",
    r.id?.startsWith("TODO-") ? r.body : "",
  ].filter(Boolean);
  const urlRe = /https?:\/\/[^\s<>"')\]\u3000-\u303F\u4E00-\u9FFF\uFF00-\uFFEF]+/gi;
  const pathRe = /(?:^|[\s`('"（【])((?:[A-Za-z0-9._-]+\/)+[A-Za-z0-9._-]+(?:\.[A-Za-z0-9]+)?)/g;
  for (const t of texts) {
    for (const m of t.matchAll(urlRe)) add(classifyUrl(m[0]));
    for (const m of t.matchAll(pathRe)) add(classifyPath(m[1]));
  }
  out.sort((a, b) => a.priority - b.priority || a.id.localeCompare(b.id));
  return out.slice(0, 4);
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    esc,
    parseBracketMeta,
    previewSummary,
    extractExperienceActions,
  };
}
