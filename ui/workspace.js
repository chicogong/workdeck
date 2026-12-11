"use strict";
const names = { today: "工作台", products: "产品", resources: "资料库" };
let selectedAgent = "",
  skillStates = [],
  syncState = null,
  draftText = "",
  captureKind = "inbox",
  workflowStage = "todo",
  inboxKindFilter = "all",
  suggestionStateFilter = "all";
let sideTrail = [],
  sideView = null,
  sideEpoch = 0;
const workflowStages = [
  { id: "todo", label: "待办", match: (r) => r.id.startsWith("TODO-") && r.state === "todo" },
  { id: "inbox", label: "收集", match: (r) => r.state === "inbox" },
  { id: "confirm", label: "待确认", urgent: true, match: (r) => r.id.startsWith("TASK-") && (["verify", "blocked", "review"].includes(r.state) || Boolean(r.need_decision)) },
  { id: "active", label: "进行中", conditional: true, match: (r) => r.id.startsWith("TASK-") && ["backlog", "ready", "doing"].includes(r.state) },
  { id: "done", label: "已完成", match: (r) => ["done", "completed"].includes(r.state) },
];
const avatar = (name, main = false) =>
  `<span class="avatar ${main ? "lead" : ""}" aria-hidden="true">${esc(main ? "✳" : Array.from(name.trim())[0]?.toUpperCase() || "A")}</span>`;
const region = (title, content, controls = "") =>
  `<section class="region"><div class="section-head"><h2>${esc(title)}</h2>${controls}</div>${content}</section>`;
const quiet = (str) => `<div class="empty">${esc(str)}</div>`;
const actionRow = (title, meta, act, arg, symbol = "↗") =>
  `<button type="button" class="entry" data-act="${esc(act)}" data-arg="${esc(arg)}"><span class="entry-mark">${esc(symbol)}</span><span class="grow"><strong>${esc(title)}</strong>${meta ? `<small>${esc(meta)}</small>` : ""}</span><span class="arrow">›</span></button>`;

function agentActivity() {
  const agents = new Map(
    byState("agent")
      .filter((r) => r.title !== "coordinator")
      .map((r) => [r.title, { name: r.title, ongoing: [], events: [] }]),
  );
  for (const r of tasks()) {
    for (const event of r.history || []) {
      const name = event.actor;
      if (!name || ["human", "workdeck"].includes(name)) continue;
      const a = agents.get(name) || { name, ongoing: [], events: [] };
      a.events.push({ ...event, task: r });
      agents.set(name, a);
    }
    for (const name of [r.owner, r.assignee].filter(Boolean))
      if (!agents.has(name))
        agents.set(name, { name, ongoing: [], events: [] });
    if (r.state === "doing" && r.owner) agents.get(r.owner).ongoing.push(r);
  }
  for (const a of agents.values())
    a.events.sort((a, b) => b.at.localeCompare(a.at));
  return [...agents.values()].sort(
    (a, b) =>
      b.ongoing.length - a.ongoing.length ||
      (b.events[0]?.at || "").localeCompare(a.events[0]?.at || ""),
  );
}
function agentRows() {
  const people = agentActivity();
  return (
    people
      .map((a) => {
        const last = a.events[0],
          task =
            a.ongoing[0] ||
            last?.task ||
            tasks().find((t) => t.assignee === a.name);
        const busy = a.ongoing.length > 0;
        return `<button class="person" data-act="agent" data-arg="${esc(a.name)}"><span class="avatar-wrap">${avatar(a.name)}<i class="status-dot ${busy ? "busy" : "idle"}" aria-hidden="true"></i></span><span class="grow"><strong>${esc(a.name)}</strong><small>${esc(busy ? "执行中 · " + a.ongoing.length + " 项" : last ? (eventNames[last.action] || last.action) + " · " + stamp(last.at) : task ? "已指派" : "空闲 · 等待领取")}</small>${task ? `<span class="workname">${esc(task.title + (last?.action === "progress" && last.task.id === task.id ? " · " + last.note : ""))}</span>` : ""}</span><span class="arrow">›</span></button>`;
      })
      .join("") || quiet("暂无执行者，点击右上角 ＋ 添加")
  );
}
function renderOverview() {
  const skills = skillStates
    .map(
      (s) =>
        `<div class="skill-mini"><span>${s.name === "workspace-coordinator" ? "协调员" : "执行者"}</span><small>${s.scope ? "已安装 · " + esc(s.scope) : "未安装"}</small></div>`,
    )
    .join("");
  const syncBlock =
    syncState?.available === false
      ? `<div class="skill-mini"><span>Git 远端同步</span><small>未配置远端</small></div>`
      : `<div class="skill-mini"><span>${esc(syncState?.label || "Git 远端同步")}</span>${btn("一键同步", "sync", "auto", "secondary small")}</div>`;
  $("#overview").innerHTML =
    `<div class="lead-card"><div class="person-title"><span class="avatar-wrap">${avatar("主", true)}<i class="status-dot online" aria-hidden="true"></i></span><div><h3>WorkDeck Bot</h3><small>工作区指挥官 · 在线</small></div>${btn("设置", "agent", "coordinator", "text-btn")}</div><button type="button" class="lead-button" data-act="chat" data-arg="coordinator">发起对话 ↗ <kbd class="kbd-pill">⌘J</kbd></button></div>` +
    region("工作区同步", syncBlock) +
    region(
      "执行团队",
      agentRows(),
      btn("＋ 添加", "registeragent", "", "text-btn"),
    ) +
    region("Codex Skills", skills, btn("管理", "skills", "", "text-btn"));
}
function navigation() {
  $("#nav").innerHTML = Object.entries(names)
    .map(
      ([k, n]) =>
        `<button class="nav ${page === k ? "active" : ""}" aria-current="${page === k ? "page" : "false"}" data-act="nav" data-arg="${k}">${n}</button>`,
    )
    .join("");
}
function composer() {
  return `<form id="capture-form" class="composer"><textarea aria-label="想法、建议或待办" id="capture-text" placeholder="随手记一个想法、外部建议或个人待办…（⌘↵ 提交）" rows="2" required>${esc(draftText)}</textarea><div class="composer-tools"><select aria-label="记录类型" id="capture-kind"><option value="inbox" ${captureKind === "inbox" ? "selected" : ""}>想法（收集箱）</option><option value="suggestion" ${captureKind === "suggestion" ? "selected" : ""}>建议（收集箱）</option><option value="todo" ${captureKind === "todo" ? "selected" : ""}>个人待办</option></select><button type="submit" class="primary">记下 <span aria-hidden="true">↵</span></button></div></form>`;
}
function workflowBar() {
  const visible = workflowStages.filter(
    (s) => !s.conditional || records.some(s.match) || workflowStage === s.id,
  );
  const cards = visible
    .map((s) => {
      const count = records.filter(s.match).length;
      const active = workflowStage === s.id;
      const hasAlert = s.urgent && count > 0;
      return `<button type="button" class="wf-step ${active ? "active" : ""} ${hasAlert ? "has-alert" : ""}" data-act="stage" data-arg="${s.id}" aria-pressed="${active}"><span class="wf-top"><span class="wf-label">${s.label}</span></span><strong class="wf-count">${count}</strong></button>`;
    })
    .join("");
  return `<div class="wf-wrap" role="region" aria-label="工作托盘视图"><div class="wf-bar">${cards}</div></div>`;
}
function decisionRecords() {
  const list = tasks().filter(
    (r) => ["blocked", "review", "verify"].includes(r.state) || Boolean(r.need_decision),
  );
  const rank = (r) =>
    r.need_decision || r.state === "blocked" ? 0 : r.state === "review" ? 1 : 2;
  return list.sort(
    (a, b) =>
      rank(a) - rank(b) ||
      (a.priority || "P2").localeCompare(b.priority || "P2") ||
      b.updated.localeCompare(a.updated),
  );
}
function decisions(items = null) {
  const waiting = items || decisionRecords();
  if (!waiting.length)
    return '<div class="empty empty-ok">✓ 全部拍板与验收已清空，AI 团队正在顺畅推进</div>';
  return waiting
    .map((r) => {
      const urgent = r.state === "blocked" || Boolean(r.need_decision);
      const plan = r.state === "review";
      const label = urgent
        ? r.need_decision
          ? "急需拍板"
          : "任务已阻塞"
        : plan
          ? "待审方案"
          : "待验收交付";
      const preview = previewSummary(
        urgent ? r.issues || r.body : (plan ? r.plan : r.report) || r.body,
      );
      const expLinks = !urgent
        ? extractExperienceActions(r)
            .slice(0, 2)
            .map((x) =>
              x.kind === "url"
                ? `<a rel="noreferrer noopener" class="chip exp-chip small" target="_blank" href="${esc(x.target)}">${esc(x.label)} ↗</a>`
                : "",
            )
            .join("")
        : "";
      const primaryBtn = urgent
        ? btn("拍板并开放领取", "ready", r.id, "primary small")
        : btn(plan ? "批准方案" : "验收通过", plan ? "approve" : "accept", r.id, "primary small");
      const secondaryBtn = urgent
        ? btn("与 Bot 讨论 ↗", "chat", "coordinator", "secondary small")
        : btn("退回修改", "reopen", r.id, "secondary small");
      return `<article class="decision ${urgent ? "urgent" : ""}"><div class="decision-label"><i></i>${label} ${priority(r.priority)} ${kindBadge(r.kind)}<span>${esc(r.product || "")}</span></div><h3>${esc(r.title)}</h3><p>${esc(preview)}</p><div class="decision-actions">${primaryBtn}${secondaryBtn}${expLinks}${btn(urgent ? "查看阻塞详情 ›" : plan ? "读方案 ›" : "看证据与体验步骤 ›", "show", r.id, "text-btn")}</div></article>`;
    })
    .join("");
}
function sourceActor(r) {
  const actor = r.history?.[0]?.actor;
  return actor && actor !== "human" ? actor : "";
}

function ideaRow(r) {
  const { prio, tag, title } = parseBracketMeta(r);
  const sug = suggestedSummary(r);
  const meta = [
    tag,
    r.reporter ? "提报:" + r.reporter : sourceActor(r),
    r.converted_to?.length ? `已转 ${r.converted_to.length} 项` : "",
    sug ? "建议:" + sug : "",
    r.state === "organized" ? "已整理" : "",
    stamp(r.created),
  ]
    .filter(Boolean)
    .join(" · ");
  return `<button type="button" class="entry" data-act="show" data-arg="${esc(r.id)}"><span class="entry-mark">${r.kind === "suggestion" ? "◈" : "✧"}</span>${kindBadge(r.kind)}<span class="grow"><strong>${esc(title)}</strong>${meta ? `<small>${esc(meta)}</small>` : ""}</span>${suggestionStateBadge(r)}${priority(prio)}<span class="arrow">›</span></button>`;
}
function todoRow(r) {
  if (r.id.startsWith("TODO-")) {
    const { prio, tag, title } = parseBracketMeta(r);
    const doneBy = completedActor(r) ? `✓ ${completedActor(r)}` : "";
    const meta = [tag, doneBy || sourceActor(r), r.doc ? "关联文档" : ""]
      .filter(Boolean)
      .join(" · ");
    return `<div data-todo="${esc(r.id)}" draggable="${r.state === "todo"}" class="todo-line ${r.state === "completed" ? "finished" : ""}"><button class="check" role="checkbox" aria-checked="${r.state === "completed"}" aria-label="${esc(title)}" data-act="toggle" data-arg="${esc(r.id)}">${r.state === "completed" ? "✓" : ""}</button><button type="button" class="grow todo-open" data-act="show" data-arg="${esc(r.id)}"><span>${esc(title)}</span>${meta ? `<small>${esc(meta)}</small>` : ""}</button>${priority(prio)}${meta ? "" : "<small>个人</small>"}</div>`;
  }
  return `<button class="todo-line" data-act="show" data-arg="${esc(r.id)}"><i class="task-symbol ${esc(r.state)}"></i>${priority(r.priority)}${kindBadge(r.kind)}<span class="grow">${esc(r.title)}<small>${esc([r.product, completedActor(r) ? "✓ " + completedActor(r) : r.owner || r.assignee].filter(Boolean).join(" · "))}</small></span>${decisionBadge(r)}${pill(r.state)}</button>`;
}
function deliveryWeek() {
  const dates = Array.from({ length: 7 }, (_, i) => {
    const d = new Date();
    d.setDate(d.getDate() - 6 + i);
    return d;
  });
  const dayIndex = new Map(dates.map((d, i) => [d.toDateString(), i]));
  const counts = Array(7).fill(0);
  for (const r of records) {
    let lastAt = null;
    if (r.id.startsWith("TASK-")) {
      for (const e of r.history || []) {
        if (["report", "accept"].includes(e.action)) lastAt = e.at;
      }
    } else if (r.id.startsWith("TODO-") && r.state === "completed") {
      for (const e of r.history || []) {
        if (
          e.action === "complete" ||
          (e.action === "todo.set" && String(e.note || "").startsWith("completed"))
        ) {
          lastAt = e.at;
        }
      }
    }
    if (!lastAt) continue;
    const idx = dayIndex.get(new Date(lastAt).toDateString());
    if (idx !== undefined) counts[idx]++;
  }
  const total = counts.reduce((a, b) => a + b, 0),
    peak = Math.max(...counts, 1);
  return `<div class="weekly"><span>近 7 天完成 <b>${total}</b></span><div class="week-bars" role="img" aria-label="近七日每日完成 ${counts.join("、")}">${counts.map((n, i) => `<i class="level-${Math.ceil((n / peak) * 4)}" title="${esc(dates[i].toLocaleDateString())} · ${n} 项"></i>`).join("")}</div></div>`;
}
function dashboard() {
  const topHeader =
    heading(
      "工作台",
      deliveryWeek(),
      new Date().toLocaleDateString("zh-CN", {
        month: "long",
        day: "numeric",
        weekday: "long",
      }),
    ) +
    composer() +
    workflowBar();
  const activeStage = workflowStages.find((s) => s.id === workflowStage) || workflowStages[0];
  let filtered = records.filter(activeStage.match);
  let inboxSubbar = "";
  if (activeStage.id === "inbox") {
    const kindTabs = [
      ["all", "全部"],
      ["idea", "想法"],
      ["suggestion", "建议"],
    ]
      .map(
        ([v, label]) =>
          `<button type="button" class="subfilter-chip ${inboxKindFilter === v ? "active" : ""}" data-act="inboxfilter" data-arg="${v}">${label}</button>`,
      )
      .join("");
    const stateTabs =
      inboxKindFilter === "suggestion"
        ? [
            ["all", "全部状态"],
            ["pending", "待看"],
            ["adopted", "已采纳"],
            ["declined", "未采纳"],
          ]
            .map(
              ([v, label]) =>
                `<button type="button" class="subfilter-chip ${suggestionStateFilter === v ? "active" : ""}" data-act="sugstate" data-arg="${v}">${label}</button>`,
            )
            .join("")
        : "";
    inboxSubbar = `<div class="subfilter-bar">${kindTabs}${stateTabs ? `<span class="subfilter-sep">|</span>${stateTabs}` : ""}</div>`;
    if (inboxKindFilter === "idea") {
      filtered = filtered.filter((r) => r.kind !== "suggestion");
    } else if (inboxKindFilter === "suggestion") {
      filtered = filtered.filter((r) => r.kind === "suggestion");
      if (suggestionStateFilter !== "all") {
        filtered = filtered.filter((r) => (r.suggestion_state || "pending") === suggestionStateFilter);
      }
    }
  }
  if (activeStage.id === "todo") {
    filtered.sort(
      (a, b) =>
        (a.order || Number.MAX_SAFE_INTEGER) - (b.order || Number.MAX_SAFE_INTEGER) ||
        b.created.localeCompare(a.created) ||
        a.id.localeCompare(b.id),
    );
  } else if (activeStage.id === "confirm") {
    filtered.sort(
      (a, b) =>
        ((a.need_decision || a.state === "blocked") ? 0 : 1) -
          ((b.need_decision || b.state === "blocked") ? 0 : 1) ||
        (a.priority || "P2").localeCompare(b.priority || "P2") ||
        b.updated.localeCompare(a.updated),
    );
  } else {
    filtered.sort((a, b) => b.updated.localeCompare(a.updated));
  }
  const body =
    activeStage.id === "confirm"
      ? decisions(filtered)
      : activeStage.id === "todo"
        ? filtered.length
          ? filtered.map(todoRow).join("")
          : quiet("当前没有待办")
        : activeStage.id === "inbox"
          ? inboxSubbar +
            (filtered.length
              ? filtered.map(ideaRow).join("")
              : quiet(inboxKindFilter === "suggestion" ? "暂无匹配的建议" : "暂无想法"))
          : rows(filtered, `「${activeStage.label}」当前没有事项`);
  return (
    topHeader +
    region(
      activeStage.label,
      body,
      `<small>${filtered.length} 项</small>` + btn("＋ 任务", "newtask", "", "text-btn"),
    )
  );
}
function productList() {
  const map = new Map();
  const key = (s) => s.toLocaleLowerCase().trim();
  for (const p of catalog.products || [])
    map.set(key(p.name), {
      ...p,
      repos: [...new Set([...(p.repo ? [p.repo] : []), ...(p.repos || [])])],
    });
  for (const r of byState("product")) {
    const k = key(r.title),
      p = map.get(k) || {};
    map.set(k, {
      ...p,
      name: r.title,
      summary: r.body,
      shape: r.shape || p.shape,
      blueprint: r.blueprint,
      nextStep: r.nextStep,
      url: r.url || p.url,
      record: r,
      repos: [...new Set([...(p.repos || []), ...(r.repos || [])])],
    });
  }
  return [...map.values()];
}
function related(p) {
  const ids = [p.name, ...p.repos.map((x) => x.split("/").pop())].map((x) =>
    x.toLowerCase(),
  );
  return tasks().filter((t) => ids.includes(t.product?.toLowerCase()));
}
function productPage() {
  return (
    heading("产品", btn("＋ 产品档案", "newproduct", "", "secondary")) +
    `<input id="catalog-q" class="searchfield" aria-label="筛选产品" placeholder="查找产品" value="${esc(catalogQuery)}"><div id="catalog-results"></div>`
  );
}
function renderCatalog() {
  const q = catalogQuery.toLowerCase(),
    items = productList().filter((p) =>
      [p.name, p.summary, p.shape, ...p.repos].some((x) =>
        x?.toLowerCase().includes(q),
      ),
    );
  $("#catalog-results").innerHTML =
    items
      .map(
        (p, i) =>
          `<button class="product-entry" data-act="product" data-arg="${esc(p.name)}"><span class="product-glyph tone-${i % 4}" aria-hidden="true">${esc(p.name.slice(0, 1))}</span><span class="grow"><span class="product-name">${esc(p.name)} <small>${esc(p.shape || "")}</small></span><span class="description">${esc(p.summary || "定位待补充")}</span>${p.nextStep ? `<span class="meta">下一步 · ${esc(p.nextStep)}</span>` : ""}</span><span class="arrow">›</span></button>`,
      )
      .join("") || quiet("没有匹配的产品");
}
function showProduct(name) {
  const p = productList().find((x) => x.name === name);
  if (!p) return;
  const linked = related(p),
    next =
      p.nextStep ||
      linked.find((t) => !["done", "verify"].includes(t.state))?.title;
  current = "";
  openDetail(
    modalHead(p.name, p.shape || "产品档案") +
      section("产品定位", p.summary) +
      section("蓝图", p.blueprint) +
      (p.guide
        ? actionRow(
            p.guide.endsWith("README.md") ? "产品说明" : "阅读产品蓝图",
            p.guide,
            "guide",
            p.guide,
            "▧",
          )
        : "") +
      section("下一步", next || (p.gate ? null : "尚未登记")) +
      section("组合快照" + (p.asOf ? " · " + p.asOf : ""), p.stage) +
      section("快照中的下一步", p.gate) +
      section("目录", p.repos.join("\n")) +
      p.repos
        .filter((path) => catalog.repos.some((r) => r.path === path))
        .map((path) =>
          actionRow(
            path.split("/").pop(),
            "Git、PR 和 Issue",
            "repo",
            path,
            "⌘",
          ),
        )
        .join("") +
      link("产品链接", p.url) +
      region("关联工作", rows(linked, "暂无关联任务")) +
      btn("编辑产品档案", "editproduct", p.name),
  );
}
function productForm(name) {
  const p = productList().find((x) => x.name === name) || { repos: [] };
  showEditor(
    name ? "编辑产品档案" : "新建产品档案",
    field("产品名", "title", "text", p.name) +
      field("定位", "body", "area", p.summary) +
      field("产品形态", "shape", "text", p.shape, false) +
      field("蓝图", "blueprint", "area", p.blueprint, false) +
      field("下一步", "nextStep", "text", p.nextStep, false) +
      field("仓库目录 · 每行一个", "repos", "area", p.repos.join("\n"), false) +
      field("产品链接", "path", "url", p.url, false),
    async (f) => {
      if (p.name && f.title !== p.name) throw Error("已登记产品请保留原名称");
      await api("product.save", {
        ...f,
        id: p.record?.id,
        revision: p.record?.revision,
        repos: f.repos
          .split("\n")
          .map((x) => x.trim())
          .filter(Boolean),
      });
      if (nativePanel) return;
      await refresh(true);
      showProduct(f.title);
    },
  );
}
function library() {
  const groups = Map.groupBy
    ? Map.groupBy(catalog.resources, (x) => x.category)
    : catalog.resources.reduce(
        (m, x) => m.set(x.category, [...(m.get(x.category) || []), x]),
        new Map(),
      );
  return (
    heading("资料库", btn("＋ 资源", "newresource", "", "secondary")) +
    [...groups]
      .map(([k, docs]) =>
        region(
          k,
          docs
            .map((g) => actionRow(g.title, g.path, "guide", g.path, "▧"))
            .join(""),
        ),
      )
      .join("") +
    region("我的资源", rows(byState("resource"), "暂无自建资源")) +
    `<details class="region"><summary>仓库目录 · ${catalog.repos.length}</summary>${catalog.repos.map((r) => actionRow(r.name, r.path, "repo", r.path, "⌘")).join("")}</details><details class="region"><summary>指挥中心事项 · ${catalog.legacy.length}</summary>${catalog.legacy.map((x) => section(x.title, x.next || x.state)).join("")}</details>`
  );
}
function markSelection() {
  const trail = sideView ? [...sideTrail, sideView] : [];
  for (const row of $main.querySelectorAll("[data-act]")) {
    const selected = trail.some(
      (v) => v.a === row.dataset.act && v.arg === row.dataset.arg,
    );
    row.classList.toggle("selected", selected);
    if (selected) row.setAttribute("aria-current", "true");
    else row.removeAttribute("aria-current");
  }
}
function render() {
  const capture = $("#capture-form");
  if (capture) draftText = capture.querySelector("textarea").value;
  const active = document.activeElement,
    wasTyping = active?.id === "capture-text",
    cursor = wasTyping ? [active.selectionStart, active.selectionEnd] : null;
  navigation();
  $main.innerHTML =
    page === "agent"
      ? agentPage(selectedAgent)
      : page === "today"
      ? dashboard()
      : page === "products"
        ? productPage()
        : library();
  if (capture && page === "today") $("#capture-form").replaceWith(capture);
  if (page === "products") renderCatalog();
  if (page === "today") {
    for (const el of $main.querySelectorAll('[data-arg^="IDEA-"]'))
      el.draggable = true;
    if (workflowStage === "todo") {
      const group = $main.querySelector(".region");
      if (group) group.dataset.dropTodos = "";
    }
  }
  renderOverview();
  markSelection();
  if (wasTyping && $("#capture-text")) {
    $("#capture-text").focus({ preventScroll: true });
    $("#capture-text").setSelectionRange(...cursor);
  }
}
function agentPage(name) {
  if (name === "coordinator")
    return heading("主 Agent") + region("待整理想法", rows(byState("inbox"))) +
      region("待安排", rows(byState("backlog"))) + region("待我确认", rows(byState("review", "verify")));
  const activity = agentActivity().find((a) => a.name === name);
  const active = activity?.ongoing || [];
  const pending = tasks().filter((r) => r.assignee === name && r.state === "ready");
  const seen = new Set([...active, ...pending].map((r) => r.id));
  const recent = (activity?.events || []).flatMap(({task}) => {
    if (seen.has(task.id)) return [];
    seen.add(task.id);
    return [task];
  });
  return heading(name) + region("正在执行", rows(active, "当前未领取任务")) +
    region("已指派", rows(pending)) + region("最近工作", rows(recent));
}
function showAgent(name) {
  current = "";
  selectedAgent = name;
  page = "agent";
  sideTrail = [];
  render();
  const bound = byState("agent").find((r) => r.title === name);
  const host = bound?.url ? "linked" : defaultHost(name);
  openDetail(
    modalHead(name === "coordinator" ? "主 Agent" : name, "Agent 对话") +
      `<div class="section"><label for="agent-note">消息</label><textarea id="agent-note" placeholder="讨论什么？"></textarea><label for="agent-host">对话宿主</label><select id="agent-host">${[...(bound?.url ? [["linked", "已关联对话"]] : []), ["codex", "Codex 桌面端"], ["claude", "Claude"], ["chatgpt", "ChatGPT"], ["gemini", "Gemini"]].map(([key, label]) => `<option value="${key}" ${key === host ? "selected" : ""}>${label}</option>`).join("")}</select><div class="actions">${btn("打开对话 ↗", "chat", name, "primary")}${btn("关联对话", "bindagent", name, "text-btn")}</div></div>` +
      (name === "coordinator" ? "" : section("上次检查任务池", bound?.lastPoll ? stamp(bound.lastPoll) : "尚无检查记录")),
  );
}
function defaultHost(name) {
  const n = name.toLowerCase();
  return n.includes("claude")
    ? "claude"
    : n.includes("gemini")
      ? "gemini"
      : "codex";
}
function showSkills() {
  current = "";
  openDetail(
    modalHead("Skill 与工作流程", "协作") + btn("阅读工作流程", "guide", "WorkDeck/workflow.md") +
      skillStates
        .map(
          (s) =>
            `<div class="skill-item"><h3>${esc(s.name)}</h3>${btn("阅读随包 Skill", "guide", "WorkDeck/skills/" + s.name + "/SKILL.md")}<p>${esc(s.scope ? (s.matches ? "已安装" : "已安装 · 版本不同") + " · " + s.scope : "未安装")}</p>${s.path ? `<small>${esc(s.path)}</small>` : btn("安装到当前工作区", "install", s.name)}</div>`,
        )
        .join(""),
  );
}
async function deskAction(a, arg) {
  switch (a) {
    case "stage":
      workflowStage = arg;
      mainFocusIndex = -1;
      render();
      return true;
    case "inboxfilter":
      inboxKindFilter = arg || "all";
      if (inboxKindFilter !== "suggestion") suggestionStateFilter = "all";
      render();
      return true;
    case "sugstate":
      suggestionStateFilter = arg || "all";
      render();
      return true;
    case "product":
      showProduct(arg);
      return true;
    case "editproduct":
      productForm(arg);
      return true;
    case "agent":
      showAgent(arg);
      return true;
    case "registeragent":
    case "bindagent": {
      const bound = byState("agent").find((r) => r.title === arg);
      showEditor(
        a === "registeragent" ? "添加 Agent" : "关联现有对话",
        (a === "registeragent" ? field("名称", "actor") : "") +
          field("对话链接", "path", "text", bound?.url || "", false),
        async (f) => {
          const actor = f.actor?.trim() || arg;
          await api("agent.bind", {
            actor,
            path: f.path,
            revision: bound?.revision || 0,
          });
          if (nativePanel) return;
          await refresh(true);
          sideView = { a: "agent", arg: actor };
          showAgent(actor);
        },
      );
      return true;
    }

    case "chat": {
      const inAgentPanel =
        !detail.hidden && sideView?.a === "agent" && sideView.arg === arg;
      const bound = byState("agent").find((r) => r.title === arg)?.url;
      const host = inAgentPanel
        ? $("#agent-host").value
        : bound
          ? "linked"
          : defaultHost(arg);
      const taskContext =
        !detail.hidden && sideView?.a === "show" ? current : undefined;
      const message = inAgentPanel
        ? $("#agent-note").value
        : taskContext
          ? ""
          : $("#capture-text")?.value || "";
      const result = await api("agent.open", {
        actor: arg,
        state: host,
        note: message,
        id: taskContext,
      });
      toast(
        result.copied
          ? "已复制上下文，请在对话中粘贴"
          : host === "linked"
            ? "已打开关联对话"
            : "已打开 Codex 对话草稿",
      );
      return true;
    }
    case "skills":
      skillStates = await api("skills.status");
      showSkills();
      return true;
    case "install":
      skillStates = await api("skills.install", { title: arg });
      renderOverview();
      showSkills();
      toast("已安装到当前工作区");
      return true;
    case "sync": {
      const res = await api("sync", { state: arg || "auto" });
      await Promise.all([refresh(true), checkSyncStatus()]);
      toast(
        res?.message ||
          (res?.committed ? "已同步：" + res.summary : "工作区已是最新"),
      );
      return true;
    }
    case "toggle": {
      const r = records.find((x) => x.id === arg);
      if (!r) return true;
      const prevState = r.state;
      const nextState = prevState === "completed" ? "todo" : "completed";
      r.state = nextState;
      render();
      if (current === arg && !detail.hidden) recordDetail(arg);
      try {
        await api("todo.set", {
          id: arg,
          state: nextState,
          revision: r.revision,
        });
        await refresh();
      } catch (err) {
        r.state = prevState;
        render();
        if (current === arg && !detail.hidden) recordDetail(arg);
        throw err;
      }
      return true;
    }
  }
  return false;
}
function sideVisibility(show) {
  detail.hidden = show !== "detail";
  editor.hidden = show !== "editor";
  $("#overview").hidden = Boolean(show);
  document.body.classList.toggle("reading", Boolean(show));
}
function closeSide() {
  if (nativePanel) {
    window.webkit.messageHandlers.workdeckPanel.postMessage({ event: "close" });
    return;
  }
  sideEpoch++;
  if (!editor.hidden && sideView) {
    sideVisibility("detail");
    return;
  }
  current = "";
  sideView = null;
  sideTrail = [];
  sideVisibility("");
  renderOverview();
}
document.addEventListener("input", (e) => {
  if (e.target.id === "capture-text") draftText = e.target.value;
});
document.addEventListener("change", (e) => {
  if (e.target.id === "capture-kind") captureKind = e.target.value;
});
async function captureSubmit(form) {
  const b = form.querySelector("button[type=submit]");
  if (b.disabled) return;
  b.disabled = true;
  try {
    const input = $("#capture-text"),
      body = input.value.trim();
    if (!body) return;
    if (captureKind === "todo") {
      await api("todo.add", { body });
      workflowStage = "todo";
    } else if (captureKind === "suggestion") {
      await api("inbox.add", { body, kind: "suggestion" });
      workflowStage = "inbox";
      inboxKindFilter = "suggestion";
    } else {
      await api("inbox.add", { body });
      workflowStage = "inbox";
    }
    if (input.value.trim() === body) {
      draftText = "";
      input.value = "";
    }
    await refresh(true);
    $("#capture-text")?.focus();
    toast(captureKind === "todo" ? "已加入待办" : captureKind === "suggestion" ? "已记下建议" : "已记下");
  } catch (e) {
    fail(e);
  } finally {
    b.disabled = false;
  }
}
async function checkSyncStatus() {
  try {
    const raw = await api("sync", { state: "status" });
    const lines = String(raw || "").split("\n").map((x) => x.trim()).filter(Boolean);
    const dirty = lines.filter((x) => !x.startsWith("##")).length;
    const ahead = lines.some((x) => x.startsWith("##") && /ahead\s+\d+/i.test(x));
    syncState = {
      available: true,
      label: dirty > 0 ? `${dirty} 项变更待同步` : ahead ? "有提交待推送" : "已是最新",
    };
  } catch {
    syncState = { available: false, label: "未配置远端" };
  }
  renderOverview();
}
async function boot() {
  try {
    if (!nativePanel) {
      [catalog, skillStates] = await Promise.all([api("catalog"), api("skills.status")]);
      await refresh(true);
      checkSyncStatus();
      return;
    }
    const args = new URLSearchParams(location.search), action = args.get("panel"), id = args.get("arg") || "";
    if (["editproduct", "repo"].includes(action)) {
      const [directory, brief] = await Promise.all([api("catalog"), api("brief")]);
      catalog = directory;
      records = brief.records;
    } else if (action === "bindagent" || action === "registeragent") {
      records = (await api("brief")).records;
    } else if (["reopen", "delegate", "edit", "reclaim"].includes(action)) {
      records = [await api("show", {id})];
    }
    current = id;
    await dispatch(action, id, null);
  } catch (e) {
    if (nativePanel) {
      openDetail(section("打开失败", e.message));
      return;
    }
    $main.innerHTML =
      heading("工作区暂不可用") + section("读取失败", e.message);
  }
}
boot();

let draggedRecord = null;
$main.addEventListener("dragstart", (e) => {
  const el = e.target.closest('[draggable="true"]');
  if (!el) return;
  const id = el.dataset.todo || el.dataset.arg;
  draggedRecord = records.find((r) => r.id === id);
  if (!draggedRecord) return;
  e.dataTransfer.setData("application/x-workdeck-record", id);
  e.dataTransfer.effectAllowed = "copyMove";
});
$main.addEventListener("dragend", () => {
  draggedRecord = null;
  $main.querySelector(".drop-target")?.classList.remove("drop-target");
});
function dropSite(e) {
  if (page !== "today" || e.target.closest("input,textarea,select"))
    return null;
  if (draggedRecord) {
    const zone = e.target.closest("[data-drop-todos]");
    if (!zone || workflowStage !== "todo") return null;
    return e.target.closest('[data-todo][draggable="true"]') || zone;
  }
  return e.dataTransfer.types.some((t) =>
    ["text/uri-list", "text/plain"].includes(t),
  )
    ? $("#capture-form")
    : null;
}
$main.addEventListener("dragover", (e) => {
  const el = dropSite(e);
  $main.querySelector(".drop-target")?.classList.remove("drop-target");
  if (!el) return;
  e.preventDefault();
  el.classList.add("drop-target");
  e.dataTransfer.dropEffect = draggedRecord?.state === "todo" ? "move" : "copy";
});
$main.addEventListener("dragleave", (e) => {
  if (!$main.contains(e.relatedTarget))
    $main.querySelector(".drop-target")?.classList.remove("drop-target");
});
$main.addEventListener("drop", async (e) => {
  const el = dropSite(e);
  if (!el) return;
  e.preventDefault();
  el.classList.remove("drop-target");
  const row = draggedRecord;
  draggedRecord = null;
  try {
    if (row) {
      await api(row.id.startsWith("IDEA-") ? "inbox.todo" : "todo.move", {
        id: row.id,
        revision: row.revision,
        before: el.dataset.todo || "",
        actor: "human",
      });
    } else {
      const body = (
        e.dataTransfer.getData("text/uri-list") ||
        e.dataTransfer.getData("text/plain")
      ).trim();
      if (!body) return;
      await api("inbox.add", { body });
    }
    await refresh(true);
  } catch (error) {
    fail(error);
  }
});
