"use strict";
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
const nav = [
  ["today", "◫", "今日工作台"],
  ["inbox", "▤", "想法收件箱"],
  ["tasks", "☷", "任务池"],
  ["reviews", "✓", "评审与验收"],
  ["products", "▦", "产品与仓库"],
  ["resources", "◇", "资源与看板"],
];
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
  history.replaceState(null, "", location.pathname);
}
let records = [],
  catalog = { repos: [], resources: [], legacy: [], notices: [] },
  page = "today",
  filter = "",
  current = "",
  selection = null,
  catalogQuery = "",
  workspace = "",
  lastData = "",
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
  return res.json();
}
const btn = (label, act, arg = "", kind = "secondary") =>
  `<button type="button" class="${kind}" data-act="${esc(act)}" data-arg="${esc(arg)}">${esc(label)}</button>`;
const link = (label, url) =>
  /^https:\/\//i.test(url || "")
    ? `<a rel="noreferrer noopener" class="link" target="_blank" href="${esc(url)}">${esc(label)} ↗</a>`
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
  toastTimer = setTimeout(() => (t.hidden = true), 3500);
}
function rows(items, empty = "这里还没有记录") {
  return items.length
    ? items
        .map(
          (r) =>
            `<button class="row" data-act="show" data-arg="${esc(r.id)}">${priority(r.priority)}<span class="grow"><span class="title">${esc(r.title)}</span><small class="meta line">${esc([r.product, r.owner || r.assignee, stamp(r.updated)].filter(Boolean).join(" · "))}</small></span>${pill(r.state)}</button>`,
        )
        .join("")
    : `<div class="empty">${esc(empty)}</div>`;
}
function panel(title, body, more = "") {
  return `<section class="panel"><div class="panel-head"><h2>${esc(title)}</h2>${more}</div>${body}</section>`;
}
function heading(name, controls = "", date = "") {
  return `<div class="heading"><div>${date ? `<div class="date">${esc(date)}</div>` : ""}<h1>${esc(name)}</h1></div>${controls}</div>`;
}
function tabs(opts, active) {
  return `<div class="tabs">${opts.map(([value, label]) => btn(label, "filter", value, "chip" + (value === active ? " active" : ""))).join("")}</div>`;
}
function navigation() {
  const counts = {
    inbox: byState("inbox").length,
    reviews: byState("review", "verify").length,
  };
  $("#nav").innerHTML = nav
    .map(
      ([k, s, n], i) =>
        (i === 4 ? '<div class="navsplit"></div>' : "") +
        `<button aria-label="${n}" class="nav ${page === k ? "active" : ""}" data-act="nav" data-arg="${k}"><span class="icon" aria-hidden="true">${s}</span><span class="label">${n}</span>${counts[k] ? `<em>${counts[k]}</em>` : ""}</button>`,
    )
    .join("");
  $("#crumb").textContent = "工作区  /  " + nav.find((n) => n[0] === page)[2];
  $("#data-location").textContent = "Markdown · 本机";
  $("#data-location").title = workspace;
}
function render() {
  navigation();
  if (page === "today") {
    let date = new Date().toLocaleDateString("zh-CN", {
      month: "long",
      day: "numeric",
      weekday: "long",
    });
    const cards = [
      ["待你确认", byState("review", "verify").length, "reviews", "◷"],
      ["正在执行", byState("doing").length, "doing", "↗"],
      ["等待领取", byState("ready").length, "ready", "☷"],
    ];
    $main.innerHTML =
      heading(
        "今日工作台",
        btn("＋ 记录想法", "capture", "", "primary"),
        date,
      ) +
      `<div class="stats">${cards.map(([t, n, a, s]) => `<button class="stat" data-act="jump" data-arg="${a}"><span>${t}</span><i>${s}</i><strong>${n}</strong></button>`).join("")}</div>` +
      panel(
        "需要你确认",
        rows(
          byState("review", "verify").slice(0, 5),
          "方案和交付报告会出现在这里。",
        ),
        btn("查看全部 →", "nav", "reviews", "text-btn"),
      ) +
      `<div class="columns">${panel("Agent 正在做", rows(byState("doing", "blocked").slice(0, 5), "暂时没有已领取的任务。"))}${panel(
        "接下来可领取",
        rows(
          byState("ready")
            .sort((a, b) => a.priority.localeCompare(b.priority))
            .slice(0, 5),
          "将待办发布到任务池，Agent 即可领取。",
        ),
      )}</div>` +
      panel(
        "最近的想法",
        rows(
          byState("inbox", "organized").slice(0, 3),
          "把零碎想法记在收件箱，之后再整理。",
        ),
        btn("打开收件箱 →", "nav", "inbox", "text-btn"),
      );
    return;
  }
  if (page === "inbox") {
    $main.innerHTML =
      heading("想法收件箱", btn("＋ 记录想法", "capture", "", "primary")) +
      tabs(
        [
          ["", "全部想法"],
          ["inbox", "待整理"],
          ["organized", "已整理"],
        ],
        filter,
      ) +
      panel(
        "原始记录",
        rows(
          byState(...(filter ? [filter] : ["inbox", "organized"])),
          "收件箱为空。可直接输入，也可使用 macOS 听写。",
        ),
      );
    return;
  }
  if (page === "tasks" || page === "reviews") {
    const rev = page === "reviews",
      ss = rev
        ? ["review", "verify"]
        : ["backlog", "ready", "doing", "blocked", "review", "verify", "done"];
    $main.innerHTML =
      heading(
        rev ? "评审与验收" : "任务池",
        rev ? "" : btn("＋ 新建任务", "newtask", "", "primary"),
      ) +
      tabs([["", "全部"], ...ss.map((s) => [s, states[s]])], filter) +
      panel(
        rev ? "等待决策" : "工作事项",
        rows(
          tasks().filter(
            (r) => (!filter || r.state === filter) && ss.includes(r.state),
          ),
          "没有符合当前筛选的任务。",
        ),
      );
    return;
  }
  if (page === "products") {
    $main.innerHTML =
      heading("产品与仓库", btn("＋ 产品档案", "newproduct", "", "primary")) +
      tabs(
        [
          ["", "产品"],
          ["repos", "全部仓库"],
          ["legacy", "指挥中心事项"],
        ],
        filter,
      ) +
      `<input class="searchfield" id="catalog-q" aria-label="筛选目录" placeholder="按名称或路径筛选" value="${esc(catalogQuery)}"><div id="catalog-results"></div>`;
    renderCatalog();
    return;
  }
  if (page === "resources") {
    $main.innerHTML =
      heading("资源与看板", btn("＋ 登记资源", "newresource", "", "primary")) +
      panel(
        "我的资源",
        rows(byState("resource"), "在此登记云盘、部署、设计稿和看板的链接。"),
      ) +
      panel(
        "工作区导航",
        catalog.resources.length
          ? catalog.resources
              .map(
                (g) =>
                  `<button class="row" data-act="guide" data-arg="${esc(g.path)}"><span class="grow"><strong>${esc(g.title)}</strong><small class="meta line">${esc(g.path)}</small></span><span class="pill">${esc(g.category)}</span></button>`,
              )
              .join("")
          : '<div class="empty">当前目录未发现预设的工作区导航文件。</div>',
      );
    return;
  }
}
function renderCatalog() {
  const q = catalogQuery.toLowerCase(),
    matches = (r) =>
      [r.title, r.name, r.path, r.body, r.product].some((x) =>
        x?.toLowerCase().includes(q),
      );
  const repos = catalog.repos.filter(
    (r) => (filter === "repos" || r.product) && matches(r),
  );
  let html = catalog.notices
    .map((n) => `<p class="banner">${esc(n)}</p>`)
    .join("");
  if (filter === "legacy") {
    const old = catalog.legacy.filter(matches);
    html += panel(
      "既有事项 · 只读",
      old.length
        ? old
            .map(
              (r) =>
                `<div class="row"><div><h3>${esc(r.title)}</h3><small>${esc(r.state)}</small><p class="sub">${esc(r.next)}</p></div></div>`,
            )
            .join("")
        : '<p class="empty">没有匹配的事项。</p>',
    );
  } else {
    const cards = byState("product").filter(matches);
    if (cards.length && !filter) {
      html += panel("产品档案", rows(cards));
    }
    html += `<div class="grid">${repos.map((r) => `<button class="repo" data-act="repo" data-arg="${esc(r.path)}"><h3>${esc(r.name)}</h3><div class="meta">${esc(r.path)}</div></button>`).join("")}</div>`;
    if (!repos.length && !cards.length)
      html += '<div class="empty">没有匹配的产品或仓库。</div>';
  }
  $("#catalog-results").innerHTML = html;
}
async function refresh(force = false) {
  const n = ++loadSequence,
    data = await api("brief");
  if (n !== loadSequence) return;
  const before = records.find((r) => r.id === current)?.revision;
  const version = JSON.stringify(data.records.map((r) => [r.id, r.revision]));
  workspace = data.workspace;
  records = data.records;
  if (version !== lastData || force) {
    lastData = version;
    render();
    if (
      current &&
      detail.open &&
      !editor.open &&
      (force || before !== records.find((r) => r.id === current)?.revision)
    ) {
      const scroll = detail.scrollTop;
      recordDetail(current);
      detail.scrollTop = scroll;
    }
  }
}
function go(p, f = "") {
  page = p;
  filter = f;
  catalogQuery = "";
  current = "";
  if (detail.open) detail.close();
  render();
  $main.scrollTop = 0;
}
const modalHead = (title, sub = "") =>
  `<div class="modal-head"><div><small>${esc(sub)}</small><h2>${esc(title)}</h2></div>${btn("关闭", "close", "", "close")}</div>`;
const section = (title, body) =>
  body
    ? `<div class="section"><h3>${esc(title)}</h3><div class="bodytext">${esc(body)}</div></div>`
    : "";
function openDetail(html) {
  $("#detail-content").innerHTML = html;
  if (!detail.open) detail.showModal();
  detail.scrollTop = 0;
}
function recordDetail(id) {
  const r = records.find((x) => x.id === id);
  if (!r) return;
  current = id;
  let body =
    modalHead(r.title, r.id) +
    `<div class="actions">${pill(r.state)} ${priority(r.priority)} <small>${esc([r.product, r.owner || r.assignee].filter(Boolean).join(" · "))}</small></div>`;
  if (r.id.startsWith("IDEA-")) {
    body +=
      section("原始想法", r.body) +
      `<div class="actions">${btn("交给主 Agent 整理", "triage", id, "primary")}</div>` +
      panel(
        "关联任务",
        rows(
          tasks().filter((t) => t.source?.includes(id)),
          "整理后选中的任务会关联到这条原文。",
        ),
      );
  } else if (!r.id.startsWith("TASK-")) {
    body +=
      section(r.state === "product" ? "定位与下一步" : "资源说明", r.body) +
      link("打开链接", r.url);
    if (r.state === "product")
      body += panel(
        "关联工作",
        rows(tasks().filter((t) => t.product === r.title)),
      );
  } else {
    body += section("任务要求", r.body);
    if (r.source?.length || r.target)
      body += `<div class="actions">${[...(r.source || []), ...(r.target ? [r.target] : [])].map((x) => btn(records.find((y) => y.id === x)?.title || x, "show", x, "chip")).join("")}</div>`;
    body +=
      `<div class="section"><h3>验收标准</h3>${(r.checks || []).map((c) => `<div class="minirow">${c.done ? "☑" : "☐"}　${esc(c.text)}</div>`).join("")}</div>` +
      section("实施方案", r.plan) +
      section("交付结果", r.report) +
      section("验证证据", r.evidence) +
      section("如何体验", r.steps) +
      section("遗留问题", r.issues);
    const children = tasks().filter((x) => x.target === id);
    if (children.length) body += panel("独立验收", rows(children));
    let acts = [];
    if (["backlog", "ready"].includes(r.state))
      acts.push(btn("调整任务", "edit", id));
    if (r.state === "doing") acts.push(btn("收回领取", "reclaim", id));
    if (["backlog", "blocked"].includes(r.state))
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
    if (r.state === "done") acts.push(btn("重新打开", "reopen", id));
    body += `<div class="actions">${acts.join("")}</div>`;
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
  $("#editor-content").innerHTML =
    modalHead(title) +
    `<form id="ef">${html}<p class="error" role="alert" id="form-error"></p>${fn ? `<div class="actions"><button class="primary" type="submit">${esc(submit)}</button></div>` : ""}</form>`;
  if (!editor.open) editor.showModal();
  editor.scrollTop = 0;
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
  editor.close();
  await refresh(true);
  if (r?.id) recordDetail(r.id);
}
function capture() {
  showEditor(
    "记录想法",
    field("把想法按原话记下来", "body", "area") +
      '<div class="hint">可在输入框中使用 macOS 听写快捷键。保存后可交给主 Agent 拆解。</div>',
    async (f) => saved(await api("inbox.add", { body: f.body })),
    "存入收件箱",
  );
}
function newTask() {
  showEditor(
    "新建任务",
    field("任务标题", "title") +
      field("目标与范围", "body", "area") +
      field("所属产品", "product", "text", "", false) +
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
function newCard(product) {
  showEditor(
    product ? "登记产品档案" : "登记资源",
    field("名称", "title") +
      field(product ? "定位、蓝图与下一步" : "资源说明", "body", "area") +
      (!product ? field("所属产品", "product", "text", "", false) : "") +
      field("HTTPS 链接", "path", "url", "", false),
    async (f) => saved(await api(product ? "product.add" : "resource.add", f)),
  );
}
async function triage(id) {
  const prompt = await api("inbox.prompt", { id });
  selection = null;
  showEditor(
    "整理成任务",
    `<div class="section"><h3>使用常用的主 Agent</h3><p class="hint">把整理提示词交给 ChatGPT、Gemini 或已安装协调员 Skill 的 Agent。</p><textarea readonly id="prompt" aria-label="整理提示词">${esc(prompt)}</textarea>${btn("复制提示词", "copy")}</div><details><summary>使用本机 Ollama</summary><div id="models" class="actions">${btn("查看已安装模型", "models")}</div></details>` +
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
function searchDialog() {
  showEditor(
    "搜索工作区",
    '<input id="search-q" aria-label="搜索" placeholder="任务、想法、产品或仓库"><div id="search-results"></div>',
  );
  searchResults();
}
function searchResults() {
  const q = $("#search-q").value.trim().toLowerCase();
  const result = records
    .filter((r) =>
      [r.id, r.title, r.body, r.product, r.plan, r.evidence, r.steps].some(
        (v) => v?.toLowerCase().includes(q),
      ),
    )
    .slice(0, 12);
  const repo = q
    ? catalog.repos.filter((r) => r.path.toLowerCase().includes(q)).slice(0, 6)
    : [];
  $("#search-results").innerHTML =
    rows(result, repo.length ? "没有匹配的工作记录。" : "没有匹配的记录。") +
    repo.map((r) => btn(r.path, "repo", r.path, "chip")).join("");
}
async function dispatch(a, arg, el) {
  $("#form-error")?.replaceChildren();
  switch (a) {
    case "close":
      el.closest("dialog")?.close();
      return;
    case "nav":
      go(arg);
      return;
    case "filter":
      filter = arg;
      render();
      return;
    case "jump":
      arg === "reviews" ? go("reviews") : go("tasks", arg);
      return;
    case "show":
      if (editor.open) editor.close();
      recordDetail(arg);
      return;
    case "capture":
      capture();
      return;
    case "newtask":
      newTask();
      return;
    case "newproduct":
      newCard(true);
      return;
    case "newresource":
      newCard(false);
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
      if (!editor.open || current !== arg) return;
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
      const g = await api("resource", { path: arg });
      current = "";
      openDetail(
        modalHead(g.title, arg) +
          btn("打开本机原文件", "open.guide", arg) +
          guideMarkup(g.body, arg, catalog.resources),
      );
      return;
    }
    case "repo": {
      if (editor.open) editor.close();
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
    await api(a, base);
    await refresh(true);
    toast("状态已更新");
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
  if (editor.open && $("#form-error")) $("#form-error").textContent = e.message;
  else if (detail.open) {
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
  }
});
document.addEventListener("submit", async (e) => {
  e.preventDefault();
  if (!submitEditor) return;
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
$("#search-button").onclick = searchDialog;
document.addEventListener("keydown", (e) => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    if (!editor.open) searchDialog();
  }
});
detail.addEventListener("close", () => {
  if (!detail.open) current = "";
});
async function boot() {
  try {
    catalog = await api("catalog");
    await refresh(true);
  } catch (e) {
    $main.innerHTML =
      heading("工作区暂不可用") + section("读取失败", e.message);
  }
}
boot();
setInterval(() => {
  if (!document.hidden && !editor.open) refresh().catch(fail);
}, 4000);
window.addEventListener("focus", () => {
  if (!editor.open) refresh().catch(fail);
});
