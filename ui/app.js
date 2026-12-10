"use strict";
const nativePanel = Boolean(
  window.webkit?.messageHandlers?.workdeckPanel &&
    new URLSearchParams(location.search).has("panel"),
);
document.documentElement.classList.toggle("native-panel", nativePanel);
const $ = (s, root = document) => root.querySelector(s);
const esc = (x) =>
  String(x ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ],
  );
const states = {
  todo: "个人待办",
  completed: "已完成",
  inbox: "待整理",
  organized: "已整理",
  backlog: "待办储备",
  ready: "待领取",
  doing: "执行中",
  review: "方案评审",
  verify: "交付验收",
  blocked: "已阻塞",
  done: "已完成",
  product: "产品档案",
  resource: "资源指针",
};
const eventNames = {
  progress: "进展",
  reclaim: "收回领取",
  capture: "记录想法",
  create: "新建任务",
  ready: "开放领取",
  claim: "领取",
  plan: "提交方案",
  approve: "批准方案",
  check: "核验清单",
  report: "提交交付",
  accept: "验收通过",
  block: "登记阻塞",
  reopen: "退回修改",
  release: "释放任务",
  organize: "整理想法",
  link: "关联想法",
  update: "调整安排",
  delegate: "委派验收",
  restore: "恢复",
  register: "登记",
};
const $main = $("#main"),
  detail = $("#detail"),
  editor = $("#editor");
let secret =
  location.hash.slice(1) || sessionStorage.getItem("workdeck-key") || "";
if (location.hash) {
  sessionStorage.setItem("workdeck-key", secret);
  history.replaceState(null, "", location.pathname + location.search);
}
let records = [],
  catalog = { repos: [], resources: [], legacy: [], notices: [] },
  page = "today",
  current = "",
  currentRevision = -1,
  selection = null,
  catalogQuery = "",
  snapshot = "",
  lastCatalogStamp = null,
  loadSequence = 0;
let submitEditor = null,
  toastTimer = 0;
async function api(action, fields = {}) {
  const res = await fetch("/api", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-WorkDeck": secret },
    body: JSON.stringify({ ...fields, action }),
  });
  if (!res.ok) {
    let err;
    try {
      err = (await res.json()).error;
    } catch {}
    throw Error(err || "连接失败，请重新打开 WorkDeck");
  }
  const value = await res.json();
  if (
    nativePanel &&
    [
      "add",
      "resource.add",
      "product.save",
      "update",
      "agent.bind",
      "inbox.apply",
      "delegate",
      "reopen",
      "reclaim",
    ].includes(action)
  ) {
    window.webkit.messageHandlers.workdeckPanel.postMessage({
      event: "saved",
      id: value?.id || fields.id || "",
    });
  }
  return value;
}
const btn = (label, act, arg = "", kind = "secondary") =>
  `<button type="button" class="${kind}" data-act="${esc(act)}" data-arg="${esc(arg)}">${esc(label)}</button>`;
const link = (label, url) =>
  /^https:\/\//i.test(url || "")
    ? `<a rel="noreferrer noopener" class="link" target="_blank" href="${esc(url)}">${esc(label)} ↗</a>`
    : "";
const kindLabels = {
  bug: "Bug",
  feature: "需求",
  decision: "决策",
  chore: "杂项",
};
const kindBadge = (k) =>
  k && kindLabels[k]
    ? `<span class="kind-pill kind-${esc(k)}">${esc(kindLabels[k])}</span>`
    : "";
const decisionBadge = (r) =>
  r?.need_decision
    ? '<span class="pill urgent-pill">需拍板</span>'
    : "";
const pill = (state) =>
  `<span class="pill ${esc(state)}">${esc(states[state] || state)}</span>`;
const priority = (p) =>
  p ? `<span class="prio ${esc(p)}">${esc(p)}</span>` : "";
const tasks = () => records.filter((r) => r.id.startsWith("TASK-"));
const byState = (...ss) => records.filter((r) => ss.includes(r.state));
const stamp = (v) =>
  v
    ? new Date(v).toLocaleString("zh-CN", {
        month: "numeric",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      })
    : "";
function toast(msg) {
  clearTimeout(toastTimer);
  const t = $("#toast");
  t.textContent = msg;
  t.hidden = false;
  t.classList.remove("toast-in");
  void t.offsetWidth;
  t.classList.add("toast-in");
  toastTimer = setTimeout(() => (t.hidden = true), 3200);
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
      if (!prio && /^P[0-4]$/i.test(token)) {
        prio = token.toUpperCase();
        title = rest;
      } else if (!tag && token.length <= 16) {
        tag = token;
        title = rest;
      } else {
        break;
      }
    }
  }
  return { prio, tag, title };
}
function rows(items, empty = "这里还没有记录") {
  return items.length
    ? items
        .map((r) => {
          const { prio, tag, title } = parseBracketMeta(r);
          return `<button class="row" data-act="show" data-arg="${esc(r.id)}">${priority(prio)}${kindBadge(r.kind)}<span class="grow"><span class="title">${esc(title)}</span><small class="meta line">${esc([tag, r.owner || r.assignee, r.reporter ? "提报:" + r.reporter : "", stamp(r.updated)].filter(Boolean).join(" · "))}</small></span>${decisionBadge(r)}${pill(r.state)}</button>`;
        })
        .join("")
    : `<div class="empty">${esc(empty)}</div>`;
}
function panel(title, body, more = "") {
  return `<section class="panel"><div class="panel-head"><h2>${esc(title)}</h2>${more}</div>${body}</section>`;
}
function heading(name, controls = "", date = "") {
  return `<div class="heading"><div>${date ? `<div class="date">${esc(date)}</div>` : ""}<h1>${esc(name)}</h1></div>${controls}</div>`;
}
async function refresh(force = false) {
  if (nativePanel) return;
  const n = ++loadSequence,
    data = await api("brief", { since: force ? "" : snapshot });
  if (n !== loadSequence || !data.records) return;
  snapshot = data.snapshot;
  records = data.records;
  if (typeof data.catalogStamp === "string") {
    const changed = lastCatalogStamp !== null && lastCatalogStamp !== data.catalogStamp;
    lastCatalogStamp = data.catalogStamp;
    if (changed) {
      api("catalog").then((c) => {
        catalog = c;
        render();
      }).catch(() => {});
    }
  }
  render();
  if (current && !detail.hidden && editor.hidden) {
    const rec = records.find((x) => x.id === current);
    if (rec && (force || rec.revision !== currentRevision)) {
      const scroll = detail.scrollTop;
      recordDetail(current);
      detail.scrollTop = scroll;
    }
  }
}
function go(p) {
  page = p;
  catalogQuery = "";
  current = "";
  mainFocusIndex = -1;
  sideEpoch++;
  sideTrail = [];
  sideView = null;
  sideVisibility("");
  render();
  $main.scrollTop = 0;
}
const modalHead = (title, sub = "") =>
  `<div class="modal-head"><div><small>${esc(sub)}</small><h2>${esc(title)}</h2></div><div class="head-buttons">${sideTrail.length ? btn("返回", "back", "", "close") : ""}${btn("关闭", "close", "", "close")}</div></div>`;
const section = (title, body) =>
  body
    ? `<div class="section"><h3>${esc(title)}</h3><div class="bodytext">${esc(body)}</div></div>`
    : "";
const markdownSection = (title, body) =>
  body
    ? `<div class="section"><h3>${esc(title)}</h3>${guideMarkup(body, "", catalog.resources || [])}</div>`
    : "";
function skeletonMarkup() {
  return '<div class="skeleton-wrap" aria-busy="true" aria-label="加载中"><div class="skeleton-line w-60"></div><div class="skeleton-line w-95"></div><div class="skeleton-line w-85"></div><div class="skeleton-line w-70"></div></div>';
}
function openDetail(html, animate = true) {
  const box = $("#detail-content");
  box.innerHTML = html;
  sideVisibility("detail");
  $("#rail").scrollTop = 0;
  if (animate) {
    box.classList.remove("detail-in");
    void box.offsetWidth;
    box.classList.add("detail-in");
  }
}
function extractExperienceActions(r) {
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
    const inKnownRepo = (catalog.repos || []).find(
      (item) => cleaned === item.path || cleaned.startsWith(item.path + "/"),
    );
    if (/\.md$/i.test(cleaned)) {
      const knownGuide =
        cleaned === normDoc ||
        (catalog.resources || []).some((g) => g.path === cleaned) ||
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
  const texts = [r.steps, r.evidence, r.report, r.state === "review" ? r.plan : ""].filter(
    Boolean,
  );
  const urlRe = /https?:\/\/[^\s<>"')\]\u3000-\u303F\u4E00-\u9FFF\uFF00-\uFFEF]+/gi;
  const pathRe = /(?:^|[\s`('"（【])((?:[A-Za-z0-9._-]+\/)+[A-Za-z0-9._-]+(?:\.[A-Za-z0-9]+)?)/g;
  for (const t of texts) {
    for (const m of t.matchAll(urlRe)) add(classifyUrl(m[0]));
    for (const m of t.matchAll(pathRe)) add(classifyPath(m[1]));
  }
  out.sort((a, b) => a.priority - b.priority || a.id.localeCompare(b.id));
  return out.slice(0, 4);
}
function experienceBar(r) {
  const items = extractExperienceActions(r);
  if (!items.length) return "";
  const buttons = items
    .map((x) => {
      if (x.kind === "url")
        return `<a rel="noreferrer noopener" class="chip exp-chip" target="_blank" href="${esc(x.target)}">${esc(x.label)} ↗</a>`;
      if (x.kind === "guide") return btn(x.label, "guide", x.target, "chip exp-chip");
      return btn(x.label, "open.repo", x.target, "chip exp-chip");
    })
    .join("");
  return `<div class="experience-bar"><small>一键体验入口</small><div class="actions">${buttons}</div></div>`;
}
function recordDetail(id) {
  const r = records.find((x) => x.id === id);
  if (!r) return;
  current = id;
  currentRevision = r.revision ?? -1;
  const metaParts = [
    r.reporter ? `提报人: ${r.reporter}` : "",
    r.source_channel ? `来源: ${r.source_channel}` : "",
    r.reviewer ? `审查: ${r.reviewer}` : "",
    r.verifier ? `验收: ${r.verifier}` : "",
  ].filter(Boolean);
  const { prio, tag, title } = parseBracketMeta(r);
  let body =
    modalHead(title, r.id) +
    `<div class="actions">${pill(r.state)} ${decisionBadge(r)} ${priority(prio)} ${kindBadge(r.kind)} <small>${esc([tag, r.owner || r.assignee].filter(Boolean).join(" · "))}</small></div>`;
  if (metaParts.length || r.issue_url) {
    body += `<div class="meta-strip">${metaParts.map((m) => `<span>${esc(m)}</span>`).join("")}${r.issue_url ? link("关联 Issue", r.issue_url) : ""}</div>`;
  }
  if (r.id.startsWith("IDEA-")) {
    body +=
      markdownSection("原始想法", r.body) +
      `<div class="actions">${btn("与主 Agent 对话 ↗", "chat", "coordinator", "primary") + btn("整理为任务", "triage", id)}</div>` +
      panel(
        "关联任务",
        rows(
          tasks().filter((t) => t.source?.includes(id)),
          "整理后选中的任务会关联到这条原文。",
        ),
      );
  } else if (r.id.startsWith("TODO-")) {
    body +=
      markdownSection("待办内容", r.body) +
      (r.doc ? actionRow("阅读关联文档", r.doc, "guide", r.doc, "▧") : "") +
      `<div class="actions">${btn(r.state === "completed" ? "重新打开" : "勾选完成", "toggle", r.id)}</div>`;
  } else if (!r.id.startsWith("TASK-")) {
    body +=
      markdownSection(r.state === "product" ? "定位与下一步" : "资源说明", r.body) +
      link("打开链接", r.url);
    if (r.state === "product")
      body += panel(
        "关联工作",
        rows(tasks().filter((t) => t.product === r.title)),
      );
  } else {
    if (r.state === "blocked" || r.need_decision) {
      body += `<div class="urgent-banner"><strong>${r.need_decision ? "需要你拍板决策" : "任务当前已阻塞"}</strong><p>${esc(r.issues || "确认结论或协调资源后，点击下方按钮即可恢复执行。")}</p><div class="actions">${btn("拍板并开放领取", "ready", id, "primary small")}${btn("与 Bot 讨论 ↗", "chat", "coordinator", "secondary small")}</div></div>`;
    }
    let acts = [];
    if (r.state === "backlog")
      acts.push(btn("开放领取", "ready", id, "primary"));
    if (r.state === "review")
      acts.push(
        btn("批准方案", "approve", id, "primary"),
        btn("退回修改", "reopen", id),
      );
    if (r.state === "verify")
      acts.push(
        btn("验收通过", "accept", id, "primary"),
        btn("退回修改", "reopen", id),
        ...(!r.target ? [btn("交给其他 Agent 验收", "delegate", id)] : []),
      );
    if (r.state === "doing") acts.push(btn("收回领取", "reclaim", id));
    if (r.state === "done") acts.push(btn("重新打开", "reopen", id));
    if (["backlog", "ready"].includes(r.state))
      acts.push(btn("调整任务", "edit", id));
    acts.push(
      btn(
        "与 Agent 对话 ↗",
        "chat",
        r.owner || r.assignee || r.reportBy || "coordinator",
      ),
    );
    const exp = experienceBar(r);
    const docInExp = r.doc && exp.includes(`data-arg="${esc(r.doc)}"`);
    body +=
      `<div class="actions detail-action-bar">${acts.join("")}</div>` +
      exp +
      markdownSection("任务要求", r.body) +
      (r.doc && !docInExp ? actionRow("阅读关联文档", r.doc, "guide", r.doc, "▧") : "");
    if (r.depends_on?.length) {
      const depItems = r.depends_on
        .map((depId) => {
          const pre = records.find((y) => y.id === depId);
          if (!pre) return `<span class="pill blocked">${esc(depId)} · 前置缺失</span>`;
          const badge = pre.state === "done" ? "done" : "review";
          return `<button type="button" class="chip" data-act="show" data-arg="${esc(pre.id)}">${esc(pre.title)} <span class="pill ${badge}">${esc(states[pre.state] || pre.state)}</span></button>`;
        })
        .join("");
      body += `<div class="section"><h3>前置依赖</h3><div class="actions">${depItems}</div></div>`;
    }
    if (r.source?.length || r.target)
      body += `<div class="actions">${[...(r.source || []), ...(r.target ? [r.target] : [])].map((x) => btn(records.find((y) => y.id === x)?.title || x, "show", x, "chip")).join("")}</div>`;
    body +=
      `<div class="section"><h3>验收标准</h3>${(r.checks || []).map((c) => `<div class="minirow">${c.done ? "☑" : "☐"}　${esc(c.text)}</div>`).join("")}</div>` +
      markdownSection("实施方案", r.plan) +
      markdownSection("交付结果", r.report) +
      markdownSection("验证证据", r.evidence) +
      markdownSection("如何体验", r.steps) +
      markdownSection("遗留问题", r.issues);
    const children = tasks().filter((x) => x.target === id);
    if (children.length) body += panel("独立验收", rows(children));
    if (r.state === "ready" || r.state === "doing")
      body += section(
        "Worker 命令",
        r.state === "ready"
          ? "workdeck claim " + id + " --actor <Agent 名称>"
          : "workdeck show " + id,
      );
  }
  body += `<details class="section"><summary>操作记录 · ${r.history?.length || 0}</summary><ul class="history">${(
    r.history || []
  )
    .slice()
    .reverse()
    .map(
      (h) =>
        `<li>${esc(stamp(h.at))} · ${esc(h.actor)} · ${esc(eventNames[h.action] || h.action)} ${esc(h.note)}</li>`,
    )
    .join("")}</ul></details>`;
  openDetail(body);
}
function showEditor(title, html, fn = null, submit = "保存") {
  submitEditor = fn;
  const box = $("#editor-content");
  box.innerHTML =
    modalHead(title) +
    `<form id="ef">${html}<p class="error" role="alert" id="form-error"></p>${fn ? `<div class="actions"><button class="primary" type="submit">${esc(submit)}</button></div>` : ""}</form>`;
  sideVisibility("editor");
  $("#rail").scrollTop = 0;
  box.classList.remove("detail-in");
  void box.offsetWidth;
  box.classList.add("detail-in");
  requestAnimationFrame(() =>
    $("#ef textarea,#ef input:not([type=checkbox])")?.focus(),
  );
}
const field = (label, name, type = "text", value = "", required = true) =>
  `<label for="f-${name}">${esc(label)}</label>` +
  (type === "area"
    ? `<textarea id="f-${name}" name="${name}" ${required ? "required" : ""}>${esc(value)}</textarea>`
    : `<input id="f-${name}" name="${name}" type="${type}" value="${esc(value)}" ${required ? "required" : ""}>`);
const priorities = (p) =>
  `<label for="priority">优先级</label><select id="priority" name="priority">${["P0", "P1", "P2", "P3", "P4"].map((x) => `<option ${x === p ? "selected" : ""}>${x}</option>`).join("")}</select>`;
async function saved(r) {
  if (nativePanel) return;
  sideVisibility(sideView ? "detail" : "");
  await refresh(true);
  if (r?.id) {
    sideView = { a: "show", arg: r.id };
    recordDetail(r.id);
  }
}
const kindSelect = (k = "") =>
  `<label for="f-kind">任务类型（可选）</label><select id="f-kind" name="kind">${[["", "未指定"], ["feature", "需求"], ["bug", "Bug"], ["decision", "决策"], ["chore", "杂项"]].map(([v, l]) => `<option value="${v}" ${v === k ? "selected" : ""}>${l}</option>`).join("")}</select>`;
function newTask() {
  showEditor(
    "新建任务",
    field("任务标题", "title") +
      field("目标与范围", "body", "area") +
      field("所属产品", "product", "text", "", false) +
      kindSelect("") +
      priorities("P2") +
      field("验收标准 · 每行一项", "criteria", "area") +
      '<label><input type="checkbox" name="review">实施前需要方案评审</label>',
    async (f) =>
      saved(
        await api("add", {
          ...f,
          criteria: f.criteria.split("\n").filter((x) => x.trim()),
          review: f.review === "on",
        }),
      ),
    "存为待办",
  );
}
function newResource() {
  showEditor(
    "登记资源",
    field("名称", "title") +
      field("说明", "body", "area") +
      field("所属产品", "product", "text", "", false) +
      field("链接", "path", "url", "", false),
    async (f) => saved(await api("resource.add", f)),
  );
}
async function triage(id) {
  const prompt = await api("inbox.prompt", { id });
  selection = null;
  showEditor(
    "整理成任务",
    `<details><summary>整理提示词</summary><textarea readonly id="prompt" aria-label="整理提示词">${esc(prompt)}</textarea>${btn("复制提示词", "copy")}</details><details><summary>本机模型</summary><div id="models" class="actions">${btn("选择模型", "models")}</div></details>` +
      field("粘贴 Agent 返回的 JSON 任务包", "pack", "area") +
      btn("预览整理结果", "preview", id) +
      `<div id="proposals"></div>`,
  );
}
async function preview(id) {
  const raw = $("#f-pack")
    .value.trim()
    .replace(/^\x60\x60\x60(?:json)?\s*/i, "")
    .replace(/\x60\x60\x60$/, "");
  let pack;
  try {
    pack = JSON.parse(raw);
  } catch {
    throw Error("无法读取 JSON，请粘贴完整任务包");
  }
  const matches = await api("inbox.preview", { id, pack });
  selection = pack;
  $("#proposals").innerHTML =
    matches
      .map(
        (m, i) =>
          `<div class="proposal"><label><input type="checkbox" data-index="${i}" checked>${esc(m.proposal.title)} · ${esc(m.proposal.priority)}</label><p class="sub">${esc(m.proposal.body)}</p><p class="sub">${esc(m.proposal.criteria.join(" / "))}</p><p class="sub">${{ create: "加入待办储备", link: "关联已有同名任务", exists: "已关联" }[m.mode]} · ${m.proposal.review ? "先评审方案" : "可直接执行"}</p></div>`,
      )
      .join("") + btn("确认所选任务", "apply", id, "primary");
}
let searchIndex = 0;
function searchDialog() {
  searchIndex = 0;
  showEditor(
    "搜索工作区",
    '<input id="search-q" aria-label="搜索" placeholder="任务、想法、产品或仓库（↑↓ 选择，↵ 打开）"><div id="search-results"></div>',
  );
  searchResults();
}
function highlightSearchItem() {
  const items = [...document.querySelectorAll("#search-results [data-act]")];
  if (!items.length) return;
  searchIndex = ((searchIndex % items.length) + items.length) % items.length;
  items.forEach((el, i) => {
    el.classList.toggle("kbd-focus", i === searchIndex);
    if (i === searchIndex) el.scrollIntoView({ block: "nearest" });
  });
}
function searchResults() {
  const q = $("#search-q").value.trim().toLowerCase();
  searchIndex = 0;
  const result = records
    .filter((r) =>
      [r.id, r.title, r.body, r.product, r.kind, r.reporter, r.plan, r.evidence, r.steps].some(
        (v) => v?.toLowerCase().includes(q),
      ),
    )
    .slice(0, 12);
  const repo = q
    ? catalog.repos.filter((r) => r.path.toLowerCase().includes(q)).slice(0, 6)
    : [];
  $("#search-results").innerHTML =
    (q ? `<p class="search-meta">找到 ${result.length + repo.length} 项匹配</p>` : "") +
    rows(result, repo.length ? "没有匹配的工作记录。" : "没有匹配的记录。") +
    (repo.length ? `<div class="actions">${repo.map((r) => btn(r.path, "repo", r.path, "chip")).join("")}</div>` : "");
  highlightSearchItem();
}
async function dispatch(a, arg, el) {
  $("#form-error")?.replaceChildren();
  if (a === "back") {
    if (!editor.hidden) {
      closeSide();
      return;
    }
    const to = sideTrail.pop();
    if (to) {
      sideView = null;
      await dispatch(to.a, to.arg, null);
    }
    return;
  }
  if (["show", "guide", "repo", "product", "agent", "skills"].includes(a)) {
    if (
      el?.closest("#rail") &&
      sideView &&
      !detail.hidden &&
      (sideView.a !== a || sideView.arg !== arg)
    ) {
      sideTrail.push(sideView);
    } else if (el && !el.closest("#rail")) sideTrail = [];
    sideView = { a, arg };
    sideEpoch++;
    markSelection();
  }
  if (await deskAction(a, arg)) return;
  switch (a) {
    case "close":
      closeSide();
      return;
    case "nav":
      go(arg);
      return;
    case "show":
      if (!editor.hidden) sideVisibility(sideView ? "detail" : "");
      recordDetail(arg);
      return;
    case "newtask":
      newTask();
      return;
    case "newproduct":
      productForm("");
      return;
    case "newresource":
      newResource();
      return;
    case "triage":
      await triage(arg);
      return;
    case "copy":
      try {
        await navigator.clipboard.writeText($("#prompt").value);
      } catch {
        $("#prompt").focus();
        $("#prompt").select();
        if (!document.execCommand("copy"))
          throw Error("已选中提示词，请按 ⌘C 复制");
      }
      toast("已复制整理提示词");
      return;
    case "models": {
      const names = await api("models");
      $("#models").innerHTML = names.length
        ? `<select aria-label="本机模型" id="model">${names.map((n) => `<option>${esc(n)}</option>`).join("")}</select>` +
          btn("生成任务建议", "suggest", current)
        : '<span class="hint">本机没有可用模型。</span>';
      return;
    }
    case "suggest": {
      const pack = await api("suggest", { id: arg, note: $("#model").value });
      if (editor.hidden || current !== arg) return;
      $("#f-pack").value = JSON.stringify(pack, null, 2);
      if (pack.tasks.length) await preview(arg);
      else toast("本次没有可执行事项");
      return;
    }
    case "preview":
      await preview(arg);
      return;
    case "apply": {
      const chosen = [...$("#proposals").querySelectorAll("input:checked")].map(
        (i) => selection.tasks[Number(i.dataset.index)],
      );
      if (!chosen.length) throw Error("请勾选至少一个任务");
      await api("inbox.apply", {
        id: arg,
        pack: { idea: arg, tasks: chosen },
        actor: "human",
      });
      await saved({ id: arg });
      toast("已整理，任务和原文已关联");
      return;
    }
    case "guide": {
      const request = sideEpoch;
      openDetail(modalHead("正在加载文档…", arg) + skeletonMarkup(), false);
      const g = await api("resource", { path: arg });
      if (request !== sideEpoch) return;
      current = "";
      openDetail(
        modalHead(g.title, arg) +
          (g.bundled
            ? ""
            : `<div class="actions">${btn("打开原文件", "open.guide", arg)}</div><div id="doc-pr-panel" data-doc="${esc(arg)}"></div>`) +
          guideMarkup(
            g.body.replace(/^# ([^\n]+)\n/, (line, title) =>
              title.trim() === g.title.trim() ? "" : line,
            ),
            arg,
            g.resources || catalog.resources,
          ),
      );
      if (!g.bundled) loadDocPR(arg, request);
      return;
    }
    case "pr.resolve":
    case "pr.unresolve": {
      const box = $("#doc-pr-panel");
      const docPath = box?.dataset.doc;
      if (!docPath) return;
      await api("doc.pr.resolve", {
        path: docPath,
        id: arg,
        state: a === "pr.resolve" ? "resolved" : "unresolved",
      });
      toast(a === "pr.resolve" ? "已标记为已解决" : "已重新打开评审线程");
      await loadDocPR(docPath, sideEpoch);
      return;
    }
    case "pr.comment": {
      const box = $("#doc-pr-panel");
      const docPath = box?.dataset.doc;
      const input = arg
        ? box?.querySelector(`[data-reply-for="${CSS.escape(arg)}"]`)
        : $("#pr-new-comment");
      const note = input?.value.trim() || "";
      if (!docPath || !note) throw Error("请输入评论内容");
      await api("doc.pr.comment", { path: docPath, note, id: arg || "" });
      input.value = "";
      toast("已同步到 GitHub PR");
      await loadDocPR(docPath, sideEpoch);
      return;
    }
    case "repo": {
      if (!editor.hidden) sideVisibility(sideView ? "detail" : "");
      const r = catalog.repos.find((r) => r.path === arg);
      current = "";
      openDetail(
        modalHead(r.name, r.path) +
          section("职责", r.purpose) +
          `<div class="actions">${btn("在 Finder 打开", "open.repo", arg)}${btn("本机 Git 状态", "status", arg)}${link("GitHub 仓库", r.remote)}${r.remote ? btn("读取开放的 PR 和 Issue", "activity", arg) : ""}</div><p id="git-status" class="meta"></p><div id="activity"></div>` +
          panel(
            "关联任务",
            rows(
              tasks().filter(
                (t) => t.product?.toLowerCase() === r.name.toLowerCase(),
              ),
            ),
          ),
      );
      return;
    }
    case "open.guide":
    case "open.repo":
      await api(a, { path: arg });
      return;
    case "status": {
      const target = $("#git-status");
      const data = await api("repo.status", { path: arg });
      target.textContent =
        data.branch +
        " · " +
        (data.changes ? data.changes + " 个变更条目" : "工作区干净");
      return;
    }
    case "activity": {
      const target = $("#activity");
      const data = await api("activity", { path: arg });
      if (!target.isConnected) return;
      target.innerHTML = ["pr", "issue"]
        .map((k) =>
          panel(
            k === "pr" ? "开放的 PR" : "开放的 Issue",
            data[k].length
              ? data[k]
                  .map(
                    (v) =>
                      `<div class="row">${link("#" + v.number + " " + v.title, v.url)}</div>`,
                  )
                  .join("")
              : '<div class="empty">没有开放项。</div>',
          ),
        )
        .join("");
      return;
    }
  }
  const r = records.find((t) => t.id === arg);
  if (!r) throw Error("记录不存在，请刷新工作区");
  const base = { id: arg, actor: "human", revision: r.revision };
  if (["ready", "approve", "accept"].includes(a)) {
    const prevState = r.state;
    const prevNeed = r.need_decision;
    r.state = a === "accept" ? "done" : "ready";
    if (a === "ready") r.need_decision = false;
    render();
    if (current === arg && !detail.hidden) recordDetail(arg);
    toast(a === "accept" ? "已验收通过" : a === "approve" ? "方案已批准" : "已开放领取");
    try {
      await api(a, base);
      await refresh(true);
    } catch (err) {
      r.state = prevState;
      r.need_decision = prevNeed;
      render();
      if (current === arg && !detail.hidden) recordDetail(arg);
      throw err;
    }
    return;
  }
  if (["reopen", "delegate", "edit", "reclaim"].includes(a)) {
    let html =
      a === "reopen" || a === "reclaim"
        ? field(
            a === "reclaim" ? "确认原执行者已停止，填写收回原因" : "修改原因",
            "note",
            "area",
          )
        : field(
            a === "edit" ? "指派给（留空可自由领取）" : "验收 Agent（可选）",
            "assignee",
            "text",
            a === "edit" ? r.assignee : "",
            false,
          );
    if (a === "edit")
      html =
        field("任务标题", "title", "text", r.title) +
        field("目标与范围", "body", "area", r.body) +
        field(
          "验收标准 · 每行一项",
          "criteria",
          "area",
          r.checks.map((x) => x.text).join("\n"),
        ) +
        html +
        priorities(r.priority) +
        `<label><input type="checkbox" name="review" ${r.review ? "checked" : ""}>实施前需要方案评审</label>`;
    showEditor(
      {
        reopen: "退回修改",
        delegate: "创建独立验收任务",
        edit: "调整任务",
        reclaim: "收回领取",
      }[a],
      html,
      async (f) =>
        saved(
          await api(a === "edit" ? "update" : a, {
            ...base,
            ...f,
            ...(a === "edit"
              ? {
                  criteria: f.criteria.split("\n").filter((x) => x.trim()),
                  review: f.review === "on",
                }
              : {}),
          }),
        ),
      "确认",
    );
    return;
  }
}
function fail(e) {
  if (!editor.hidden && $("#form-error"))
    $("#form-error").textContent = e.message;
  else if (!detail.hidden) {
    let p = $("#detail-error");
    if (!p) {
      p = document.createElement("p");
      p.id = "detail-error";
      p.className = "error";
      $("#detail-content").prepend(p);
    }
    p.textContent = e.message;
  } else toast(e.message);
}
document.addEventListener("click", async (e) => {
  const el = e.target.closest("[data-act]");
  if (!el || el.disabled) return;
  el.disabled = true;
  try {
    await dispatch(el.dataset.act, el.dataset.arg, el);
  } catch (err) {
    fail(err);
  } finally {
    el.disabled = false;
    markSelection();
  }
});
document.addEventListener("submit", async (e) => {
  e.preventDefault();
  if (e.target.id === "capture-form") {
    await captureSubmit(e.target);
    return;
  }
  if (e.target.id !== "ef" || !submitEditor) return;
  const b = $("#ef [type=submit]");
  b.disabled = true;
  try {
    await submitEditor(Object.fromEntries(new FormData(e.target)));
  } catch (err) {
    fail(err);
  } finally {
    b.disabled = false;
  }
});
document.addEventListener("input", (e) => {
  if (e.target.id === "catalog-q") {
    catalogQuery = e.target.value;
    renderCatalog();
  }
  if (e.target.id === "search-q") searchResults();
  if (e.target.id === "f-pack") {
    selection = null;
    $("#proposals")?.replaceChildren();
  }
});
async function manualRefresh() {
  const btnEl = $("#refresh-button");
  if (btnEl) btnEl.classList.add("spinning");
  try {
    await refresh(true);
    toast("工作区已刷新");
  } catch (err) {
    fail(err);
  } finally {
    setTimeout(() => btnEl?.classList.remove("spinning"), 360);
  }
}
$("#search-button").onclick = searchDialog;
if ($("#refresh-button")) $("#refresh-button").onclick = manualRefresh;
let mainFocusIndex = -1;
function focusMainItem(delta) {
  const items = [...$main.querySelectorAll('.todo-line [data-act="show"], .entry[data-act="show"], .row[data-act="show"], .product-entry[data-act="product"]')];
  if (!items.length) return;
  items.forEach((el) => el.closest(".todo-line, .entry, .row, .product-entry")?.classList.remove("kbd-focus"));
  mainFocusIndex = mainFocusIndex < 0 ? (delta > 0 ? 0 : items.length - 1) : (mainFocusIndex + delta + items.length) % items.length;
  const target = items[mainFocusIndex];
  const rowEl = target.closest(".todo-line, .entry, .row, .product-entry") || target;
  rowEl.classList.add("kbd-focus");
  rowEl.scrollIntoView({ block: "nearest" });
}
document.addEventListener("keydown", (e) => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    if (editor.hidden) searchDialog();
    else $("#search-q")?.focus();
    return;
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "j" && !e.shiftKey) {
    e.preventDefault();
    showAgent("coordinator");
    return;
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "r" && !e.shiftKey) {
    e.preventDefault();
    manualRefresh();
    return;
  }
  if (!editor.hidden && $("#search-q") && (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Enter")) {
    const items = [...document.querySelectorAll("#search-results [data-act]")];
    if (!items.length) return;
    if (e.key === "ArrowDown") {
      e.preventDefault();
      searchIndex += 1;
      highlightSearchItem();
      return;
    }
    if (e.key === "ArrowUp") {
      e.preventDefault();
      searchIndex -= 1;
      highlightSearchItem();
      return;
    }
    if (e.key === "Enter" && document.activeElement?.id === "search-q") {
      e.preventDefault();
      items[searchIndex]?.click();
      return;
    }
  }
  if (e.key === "Escape" && (!detail.hidden || !editor.hidden)) {
    e.preventDefault();
    closeSide();
    return;
  }
  const typing = e.target && /INPUT|TEXTAREA|SELECT/.test(e.target.tagName);
  if (!typing && !e.metaKey && !e.ctrlKey && !e.altKey && editor.hidden) {
    if (e.key === "j" || e.key === "ArrowDown") {
      e.preventDefault();
      focusMainItem(1);
      return;
    }
    if (e.key === "k" || e.key === "ArrowUp") {
      e.preventDefault();
      focusMainItem(-1);
      return;
    }
    if (e.key === "Enter" && mainFocusIndex >= 0) {
      const focused = $main.querySelector(".kbd-focus [data-act='show'], .kbd-focus[data-act='show'], .kbd-focus[data-act='product']");
      if (focused) {
        e.preventDefault();
        focused.click();
        return;
      }
    }
    if (e.key === "c" && $("#capture-text")) {
      e.preventDefault();
      $("#capture-text").focus();
      return;
    }
  }
  if (
    (e.metaKey || e.ctrlKey) &&
    e.key === "Enter" &&
    e.target.id === "capture-text"
  )
    $("#capture-form").requestSubmit();
});
if (!nativePanel) setInterval(() => {
  if (!document.hidden && editor.hidden) refresh().catch(fail);
}, 4000);
if (!nativePanel) window.addEventListener("focus", () => {
  if (editor.hidden) refresh().catch(fail);
});
async function loadDocPR(docPath, requestEpoch) {
  const box = $("#doc-pr-panel");
  if (!box) return;
  try {
    const data = await api("doc.pr.comments", { path: docPath });
    if (requestEpoch !== sideEpoch || !box.isConnected) return;
    if (!data?.hasPR) {
      box.innerHTML = "";
      return;
    }
    const pr = data.pr;
    const threads = data.threads || [];
    const issueComments = data.issueComments || [];
    const threadHTML = threads
      .map((t) => {
        const lineLabel = t.line
          ? "L" + t.line
          : t.originalLine
            ? "原 L" + t.originalLine
            : "文件评论";
        const firstID = t.comments?.[0]?.databaseId || "";
        return `<div class="pr-thread"><div class="pr-head"><strong>${esc(lineLabel)}</strong>${t.isOutdated ? '<span class="pill">outdated</span>' : ""}${t.isResolved ? '<span class="pill done">已解决</span>' : '<span class="pill review">未解决</span>'}${btn(t.isResolved ? "重新打开" : "标记已解决", t.isResolved ? "pr.unresolve" : "pr.resolve", t.id, "text-btn")}</div>${(
          t.comments || []
        )
          .map(
            (c) =>
              `<div class="pr-comment"><strong>${esc(c.author)}</strong> <small>${esc(stamp(c.createdAt))}</small><div>${esc(c.body)}</div></div>`,
          )
          .join("")}${firstID ? `<div class="pr-reply-row"><input type="text" data-reply-for="${esc(String(firstID))}" placeholder="回复该评审线程…">${btn("回复", "pr.comment", String(firstID), "secondary small")}</div>` : ""}</div>`;
      })
      .join("");
    const issueHTML = issueComments
      .map(
        (c) =>
          `<div class="pr-thread"><div class="pr-comment"><strong>${esc(c.author)}</strong> <small>${esc(stamp(c.createdAt))}</small><div>${esc(c.body)}</div></div></div>`,
      )
      .join("");
    box.innerHTML = `<section class="pr-box"><div class="pr-head">${pr.isDraft ? '<span class="pill">Draft PR</span>' : '<span class="pill doing">PR</span>'}<strong>#${esc(pr.number)} ${esc(pr.title)}</strong>${data.unresolved ? `<span class="pill review">${esc(data.unresolved)} 条未解决</span>` : '<span class="pill done">全部已解决</span>'}${link("在 GitHub 查看", pr.url)}</div>${threadHTML || '<div class="empty">当前文档暂无行内评审评论</div>'}${issueComments.length ? `<details class="section"><summary>PR 主评论区 · ${issueComments.length}</summary>${issueHTML}</details>` : ""}<div class="pr-reply-row"><input id="pr-new-comment" type="text" placeholder="发表整体评审意见到 PR…">${btn("评论", "pr.comment", "", "primary small")}</div></section>`;
  } catch {
    if (box.isConnected) box.innerHTML = "";
  }
}
