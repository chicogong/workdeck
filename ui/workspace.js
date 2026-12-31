"use strict";
const navNames = () =>
  getLang() === "en"
    ? { board: "Board", today: "Desk", schedules: "Schedules", products: "Products", resources: "Library" }
    : { board: "大盘", today: "工作台", schedules: "周期任务", products: "产品", resources: "资料库" };
let selectedAgent = "",
  skillStates = [],
  syncState = null,
  syncProgress = {
    running: false,
    step: "",
    percent: 0,
    detail: "",
    error: "",
  },
  draftText = "",
  captureKind = "inbox",
  workflowStage = "todo",
  inboxKindFilter = "all",
  suggestionStateFilter = "all",
  inboxProactiveOnly = false,
  inboxAgentFilter = "all",
  doneTypeFilter = "all",
  doneActorFilter = "all",
  scheduleStateFilter = "active",
  scheduleModeFilter = "all",
  scheduleRunFilter = "all",
  libraryTierFilter = "active",
  daemonStatus = null;
let sideTrail = [],
  sideView = null,
  sideEpoch = 0;
const workflowStages = [
  { id: "todo", label: "待办", en: "TODOs", match: (r) => r.id.startsWith("TODO-") && r.state === "todo" },
  { id: "inbox", label: "收集", en: "Inbox", match: (r) => r.state === "inbox" },
  { id: "confirm", label: "待确认", en: "Confirm", urgent: true, match: (r) => r.id.startsWith("TASK-") && (["verify", "blocked", "review"].includes(r.state) || Boolean(r.need_decision)) },
  { id: "active", label: "进行中", en: "Active", conditional: true, match: (r) => r.id.startsWith("TASK-") && ["backlog", "ready", "doing"].includes(r.state) },
  { id: "done", label: "已完成", en: "Done", match: (r) => ["done", "completed"].includes(r.state) },
];
const stageLabel = (s) => (getLang() === "en" ? s.en || s.label : s.label);
function updateChromeI18n() {
  const isEn = getLang() === "en";
  document.documentElement.lang = isEn ? "en" : "zh-CN";
  document.title = isEn ? "WorkDeck · Workspace" : "WorkDeck · 工作区";
  const searchBtn = $("#search-button");
  if (searchBtn) {
    searchBtn.innerHTML = `<span class="search-icon" aria-hidden="true">⌕</span><span class="search-label">${isEn ? "Search" : "搜索"}</span> <kbd>⌘ K</kbd>`;
    searchBtn.setAttribute("aria-label", isEn ? "Search workspace" : "搜索工作区");
  }
  const refBtn = $("#refresh-button");
  if (refBtn) {
    refBtn.title = isEn ? "Refresh workspace (⌘R)" : "刷新工作区 (⌘R)";
    refBtn.setAttribute("aria-label", isEn ? "Refresh workspace" : "刷新工作区");
  }
  const setBtn = $("#settings-button");
  if (setBtn) {
    setBtn.title = isEn ? "Settings" : "设置";
    setBtn.setAttribute("aria-label", isEn ? "Settings" : "设置");
  }
}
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
      if (!name || ["human", "workdeck", "scheduler"].includes(name)) continue;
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
const STALE_DOING_MS = 24 * 60 * 60 * 1000;
function isStaleDoing(r, nowMs = Date.now()) {
  const ts = Date.parse(r?.updated || "");
  return Number.isFinite(ts) && nowMs - ts > STALE_DOING_MS;
}
function agentStatusSummary(a) {
  const nowMs = Date.now();
  const stale = a.ongoing.filter((r) => isStaleDoing(r, nowMs));
  const fresh = a.ongoing.filter((r) => !isStaleDoing(r, nowMs));
  const dotClass = fresh.length > 0 ? "busy" : stale.length > 0 ? "stale" : "idle";
  return { fresh, stale, dotClass };
}
function agentRows() {
  const people = agentActivity();
  return (
    people
      .map((a) => {
        const last = a.events[0],
          { fresh, stale, dotClass } = agentStatusSummary(a),
          task =
            fresh[0] ||
            stale[0] ||
            last?.task ||
            tasks().find((t) => t.assignee === a.name);
        const statusText =
          fresh.length > 0
            ? "执行中 · " + a.ongoing.length + " 项" + (stale.length > 0 ? `（含 ${stale.length} 项超 24h）` : "")
            : stale.length > 0
              ? `待跟进 · 超 24h 未更新（${stale.length} 项）`
              : last
                ? (eventNames[last.action] || last.action) + " · " + stamp(last.at)
                : task
                  ? "已指派"
                  : "空闲 · 等待领取";
        return `<button class="person" data-act="agent" data-arg="${esc(a.name)}"><span class="avatar-wrap">${avatar(a.name)}<i class="status-dot ${dotClass}" aria-hidden="true"></i></span><span class="grow"><strong>${esc(a.name)}</strong><small>${esc(statusText)}</small>${task ? `<span class="workname">${esc(task.title + (last?.action === "progress" && last.task.id === task.id ? " · " + last.note : ""))}</span>` : ""}</span><span class="arrow">›</span></button>`;
      })
      .join("") || quiet("暂无执行者，点击右上角 ＋ 添加")
  );
}
let memoryLinks = [],
  memoryInboxCount = 0,
  memoryDomainFilter = "all",
  memoryTagFilter = "",
  memorySearchQuery = "",
  memoryBrokenOnly = false,
  memoryKnownTags = [],
  memorySelected = new Set(),
  memoryPreview = { kind: "", title: "", body: "", items: [], doctor: null, loading: false, error: "" },
  memoryPreviewEpoch = 0,
  memoryListEpoch = 0;
function skillLabel(name) {
  if (name === "workspace-coordinator") return t("协调员", "Coordinator");
  if (name === "workspace-worker") return t("执行者", "Worker");
  if (name === "workspace-memory") return t("记忆工作台", "Memory");
  if (name === "workspace-onboarding") return t("工作区接入向导", "Workspace Onboarding");
  return name;
}
function renderOverview() {
  const skills = skillStates
    .map(
      (s) =>
        `<div class="skill-mini"><span>${esc(skillLabel(s.name))}</span><small>${s.scope ? t("已安装 · ", "Installed · ") + esc(s.scope) + (s.matches ? "" : t(" · 需更新", " · Outdated")) : t("未安装", "Not installed")}</small></div>`,
    )
    .join("");
  const syncBtn = syncProgress.running
    ? `<button type="button" class="secondary small" disabled>${esc(t("同步中…", "Syncing…"))}</button>`
    : btn(syncProgress.error ? t("重试同步", "Retry Sync") : t("一键同步", "Sync Now"), "sync", "auto", "secondary small");
  const syncProgressHtml = syncProgress.running
    ? `<div class="sync-progress"><progress class="sync-progress-bar" max="100" value="${syncProgress.percent}"></progress><small class="sync-step">${esc(syncProgress.step)}</small></div>`
    : syncProgress.error
      ? `<div class="sync-detail is-error">${esc(t("同步失败：", "Sync failed: "))}${esc(syncProgress.error)}</div>`
      : syncProgress.detail
        ? `<div class="sync-detail">${esc(syncProgress.detail)}</div>`
        : "";
  const syncBlock =
    syncState?.available === false
      ? `<div class="sync-card"><div class="sync-head"><span>${esc(t("当前仅本机保存", "Local only"))}</span>${btn(t("原地开启同步", "Enable Git Sync"), "syncinit", "", "secondary small")}</div><div class="sync-detail">${esc(t("可随时升级为独立 Git 同步目录，只补不盖，绝不影响已有记录。", "Upgrade to Git sync anytime without touching existing records."))}</div><div class="sync-actions">${btn(t("复制给 AI 帮我配", "Copy AI Setup"), "copyai", "", "text-btn")}<a class="text-btn" href="https://github.com/chicogong/workdeck-workspace-template" target="_blank" rel="noreferrer noopener">${esc(t("工作区模板 ↗", "Template ↗"))}</a></div></div>`
      : `<div class="sync-card"><div class="sync-head"><span>${esc(syncState?.label || t("Git 远端同步", "Git Remote Sync"))}</span>${syncBtn}</div>${syncProgressHtml}</div>`;
  const quickGuide = `<div class="guide-card"><div class="sync-actions">${btn(t("使用指南", "Guide"), "userguide", "", "secondary small")}${btn(t("设置", "Settings"), "settings", "", "secondary small")}${btn(t("记忆工作台", "Memory"), "memories", "", "secondary small")}${btn(t("复制 AI 指令", "Copy AI Prompt"), "copyai", "", "text-btn")}</div></div>`;
  $("#overview").innerHTML =
    `<div class="lead-card"><div class="person-title"><span class="avatar-wrap">${avatar("主", true)}<i class="status-dot online" aria-hidden="true"></i></span><div><h3>WorkDeck Bot</h3><small>${esc(t("工作区指挥官 · 在线", "Coordinator · Online"))}</small></div>${btn(t("配置", "Setup"), "agent", "coordinator", "text-btn")}</div><button type="button" class="lead-button" data-act="chat" data-arg="coordinator">${esc(t("发起对话 ↗", "Open Chat ↗"))} <kbd class="kbd-pill">⌘J</kbd></button></div>` +
    region(t("工作区同步", "Workspace Sync"), syncBlock) +
    region(t("设置与上手", "Settings & Guide"), quickGuide) +
    region(
      t("执行团队", "Agents"),
      agentRows(),
      btn(t("＋ 添加", "+ Add"), "registeragent", "", "text-btn"),
    ) +
    region("Agent Skills", skills, btn(t("管理", "Manage"), "skills", "", "text-btn"));
}
function navigation() {
  $("#nav").innerHTML = Object.entries(navNames())
    .map(
      ([k, n]) =>
        `<button class="nav ${page === k ? "active" : ""}" aria-current="${page === k ? "page" : "false"}" data-act="nav" data-arg="${k}">${esc(n)}</button>`,
    )
    .join("");
}
function composer() {
  return `<form id="capture-form" class="composer"><textarea aria-label="${esc(t("想法、建议或待办", "Idea, suggestion, or TODO"))}" id="capture-text" placeholder="${esc(t("随手记一个想法、外部建议或个人待办…（⌘↵ 提交）", "Capture an idea, suggestion, or TODO… (⌘↵ to submit)"))}" rows="2" required>${esc(draftText)}</textarea><div class="composer-tools"><select aria-label="${esc(t("记录类型", "Record type"))}" id="capture-kind"><option value="inbox" ${captureKind === "inbox" ? "selected" : ""}>${esc(t("想法（收集箱）", "Idea (Inbox)"))}</option><option value="suggestion" ${captureKind === "suggestion" ? "selected" : ""}>${esc(t("建议（收集箱）", "Suggestion (Inbox)"))}</option><option value="todo" ${captureKind === "todo" ? "selected" : ""}>${esc(t("个人待办", "Personal TODO"))}</option></select><button type="submit" class="primary">${esc(t("记下", "Save"))} <span aria-hidden="true">↵</span></button></div></form>`;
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
      return `<button type="button" class="wf-step ${active ? "active" : ""} ${hasAlert ? "has-alert" : ""}" data-act="stage" data-arg="${s.id}" aria-pressed="${active}"><span class="wf-top"><span class="wf-label">${esc(stageLabel(s))}</span></span><strong class="wf-count">${count}</strong></button>`;
    })
    .join("");
  return `<div class="wf-wrap" role="region" aria-label="${esc(t("工作托盘视图", "Work tray views"))}"><div class="wf-bar">${cards}</div></div>`;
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
function relTime(iso) {
  if (!iso) return "";
  const ts = Date.parse(iso);
  if (!Number.isFinite(ts)) return stamp(iso);
  const diff = Math.max(0, Date.now() - ts);
  const mins = Math.floor(diff / 60000);
  if (mins < 1) return "刚刚";
  if (mins < 60) return `${mins}分钟前`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}小时前`;
  const days = Math.floor(hrs / 24);
  if (days === 1) return "昨天";
  if (days < 7) return `${days}天前`;
  return stamp(iso);
}
function isFreshHours(iso, hours = 24) {
  const ts = Date.parse(iso || "");
  return Number.isFinite(ts) && Date.now() - ts <= hours * 3600000;
}
function freshBadge(r) {
  if (["done", "completed", "canceled"].includes(r.state)) return "";
  if (isFreshHours(r.created, 6)) return '<span class="badge-new hot" title="6 小时内新接入">新</span>';
  if (isFreshHours(r.created, 24)) return '<span class="badge-new" title="24 小时内新接入">新</span>';
  return "";
}
function recordKindLabel(r) {
  if (r.id.startsWith("TODO-")) return "待办";
  if (r.id.startsWith("IDEA-")) return r.kind === "suggestion" ? "建议" : "想法";
  if (r.id.startsWith("SCHED-")) return "周期";
  if (r.id.startsWith("NOTICE-")) return "信号";
  if (r.id.startsWith("TASK-")) return states[r.state] || "任务";
  return "记录";
}
function noticeBanner() {
  if (!openNotices.length) return "";
  const items = openNotices
    .slice(0, 5)
    .map((n) => {
      const sev = (n.severity || "info").toLowerCase();
      const sevLabel = sev === "critical" ? "CRITICAL" : sev === "warn" || sev === "warning" ? "WARN" : "INFO";
      const meta = [
        n.product,
        n.occurrences > 1 ? `×${n.occurrences}` : "",
        relTime(n.last_seen_at || n.updated || n.created),
      ]
        .filter(Boolean)
        .join(" · ");
      return `<div class="notice-item sev-${esc(sev)}"><button type="button" class="notice-item-main" data-act="show" data-arg="${esc(n.id)}"><span class="pill sev-${esc(sev)}">${esc(sevLabel)}</span><span class="grow"><strong>${esc(n.title)}</strong>${meta ? `<small>${esc(meta)}</small>` : ""}</span></button><div class="notice-item-actions">${btn(t("转待办", "→ TODO"), "notice.promote", n.id, "secondary small")}${btn(t("静默 24h", "Snooze 24h"), "notice.snooze", n.id, "text-btn")}${btn(t("忽略", "Dismiss"), "notice.dismiss", n.id, "text-btn")}</div></div>`;
    })
    .join("");
  const more = openNotices.length > 5 ? `<small>${esc(t(`共 ${openNotices.length} 条待处理异常信号`, `${openNotices.length} open notices`))}</small>` : "";
  return `<section class="notice-banner" role="status" aria-label="${esc(t("待处理异常信号", "Open notices"))}"><div class="notice-banner-head"><strong>${esc(t(`异常信号 · ${openNotices.length}`, `Open Notices · ${openNotices.length}`))}</strong>${more}</div><div class="notice-list">${items}</div></section>`;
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
    relTime(r.created),
  ]
    .filter(Boolean)
    .join(" · ");
  return `<button type="button" class="entry" data-act="show" data-arg="${esc(r.id)}"><span class="entry-mark">${r.kind === "suggestion" ? "◈" : "✧"}</span>${freshBadge(r)}${kindBadge(r.kind)}<span class="grow"><strong>${esc(title)}</strong>${meta ? `<small>${esc(meta)}</small>` : ""}</span>${suggestionStateBadge(r)}${priority(prio)}<span class="arrow">›</span></button>`;
}
function todoRow(r) {
  if (r.id.startsWith("TODO-")) {
    const { prio, tag, title } = parseBracketMeta(r);
    const doneBy = completedActor(r) ? `✓ ${completedActor(r)}` : "";
    const ownerTag = !doneBy && r.owner ? `Agent: ${r.owner}` : "";
    const meta = [tag, r.schedule_id ? t("↻ 周期", "↻ Recurring") : "", doneBy || ownerTag || sourceActor(r), r.doc ? t("关联文档", "Doc") : "", relTime(r.created)]
      .filter(Boolean)
      .join(" · ");
    return `<div data-todo="${esc(r.id)}" draggable="${r.state === "todo"}" class="todo-line ${r.state === "completed" ? "finished" : ""}"><button class="check" role="checkbox" aria-checked="${r.state === "completed"}" aria-label="${esc(title)}" data-act="toggle" data-arg="${esc(r.id)}">${r.state === "completed" ? "✓" : ""}</button><button type="button" class="grow todo-open" data-act="show" data-arg="${esc(r.id)}"><span>${freshBadge(r)}${esc(title)}</span>${meta ? `<small>${esc(meta)}</small>` : ""}</button>${priority(prio)}${meta ? "" : `<small>${esc(t("个人", "Personal"))}</small>`}</div>`;
  }
  const claimer = completedActor(r) ? "✓ " + completedActor(r) : (r.owner || r.assignee ? `Agent: ${r.owner || r.assignee}` : "");
  return `<button class="todo-line" data-act="show" data-arg="${esc(r.id)}"><i class="task-symbol ${esc(r.state)}"></i>${freshBadge(r)}${priority(r.priority)}${kindBadge(r.kind)}<span class="grow">${esc(r.title)}<small>${esc([r.product, r.schedule_id ? t("↻ 周期", "↻ Recurring") : "", claimer, relTime(r.updated || r.created)].filter(Boolean).join(" · "))}</small></span>${decisionBadge(r)}${pill(r.state)}</button>`;
}
const EXAMPLE_ID_RE = /000000000000e00[1-8]$/;
function hasExampleRecords() {
  return records.some((r) => EXAMPLE_ID_RE.test(r.id));
}
function aiOnboardingText() {
  return [
    "当前使用 WorkDeck 管理任务、待办与协作进展，请你按项目里的 INSTALL_BY_AI.md 文档协助我完成接入：",
    "1. 检查本地 workdeck CLI 是否可用；",
    "2. 配置当前工作区的 MCP 或 Skill，让你可以直接读写待办、想法、任务和周期性任务；",
    "3. 如果我要跨机或和伙伴同步，协助配置当前工作区的 Git 远端仓库；",
    "4. 遇到需要我选择目录或是否建仓时，用白话向我确认即可，不要让我手动敲终端命令。",
  ].join("\n");
}
async function copyText(text, okMsg) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
  }
  toast(okMsg);
}
function showUserGuide() {
  current = "";
  const hasEx = hasExampleRecords();
  openDetail(
    modalHead("WorkDeck 使用指南", "一页纸上手") +
      `<div class="guide">` +
      `<h3>1. 只需要记住两个概念</h3>` +
      `<p><strong>WorkDeck（工具）</strong>：装在你电脑上的控制台，用来随时记下待办、管理周期性任务、观测 AI 进度与验收交付，本身不存私人数据。</p>` +
      `<p><strong>工作区（文件夹）</strong>：存放你所有待办、想法、任务和周期模板的目录。一个人配 AI 或多人配 AI 都用同一套工作区；需要跨机或协作时，把它绑到一个 Git 仓库即可同步。</p>` +
      `<h3>2. 日常 4 步用法</h3>` +
      `<p>① <strong>随时随地记</strong>：在「工作台」随手记，或直接指挥任意 AI（手机助手、对话机器人、终端 Agent）远程写入工作区；</p>` +
      `<p>② <strong>AI 与周期任务自动推进</strong>：在「周期任务」页定义固定日历（如 <code>weekly@mon 09:00</code>）、完成后顺延（如 <code>7d</code>）或弹性周期模板，规则随 Git 跨设备同步，任意 AI 都能查看和触发；</p>` +
      `<p>③ <strong>看大盘掌握全局</strong>：平时只看「大盘」，通过 <strong>新</strong> 标记、周期到期提醒和进度条掌握所有产品与 Agent 动态；</p>` +
      `<p>④ <strong>人或 Agent 验收闭环</strong>：在「待确认」亲自拍板验收，或交给支持桌面操作（Computer Use）的 Agent 实机体验与打磨细节。</p>` +
      `<h3>3. 零命令行接入你的 AI</h3>` +
      `<p>不用记任何终端命令。点击下方按钮复制接入说明，粘贴到你常用的 AI 对话框里，AI 会自动帮你检查环境并接好工作区。</p>` +
      `<div class="actions">${btn("一键复制 AI 接入指令", "copyai", "", "primary")}<a class="secondary" href="https://github.com/chicogong/workdeck-workspace-template" target="_blank" rel="noreferrer noopener">查看工作区模板 ↗</a></div>` +
      `<h3>4. 演示示例数据</h3>` +
      `<p>${hasEx ? "当前工作区包含「星云笔记」演示示例，熟悉界面后可随时一键清空，绝不会影响你的真实记录。" : "如果你想先体验带进度、运行中 Agent 与验收卡片的大盘效果，可以随时载入一组演示示例，之后一键清空。"}</p>` +
      `<div class="actions">${hasEx ? btn("一键清空演示示例", "clearExamples", "", "secondary") : btn("载入演示示例（星云笔记）", "seedExamples", "", "secondary")}</div>` +
      `</div>`,
  );
}
function missionBoard() {
  const allWork = records.filter((r) => /^(TODO|TASK|IDEA)-/.test(r.id));
  const hasExamples = hasExampleRecords();
  const exampleBanner = hasExamples
    ? `<div class="example-banner"><div class="grow"><strong>当前包含演示示例（星云笔记）</strong><small>熟悉大盘与验收流程后可随时清空，绝不会影响你的真实记录。</small></div>${btn("一键清空示例", "clearExamples", "", "secondary small")}</div>`
    : allWork.length === 0
      ? `<div class="example-banner is-empty"><div class="grow"><strong>当前工作区为空</strong><small>可以先载入一组演示示例（星云笔记）熟悉大盘、进度条与验收卡片，随时一键清空。</small></div>${btn("载入演示示例", "seedExamples", "", "primary small")}</div>`
      : "";
  const doingTasks = tasks().filter((r) => r.state === "doing");
  const waitingTasks = decisionRecords();
  const pendingSugs = records.filter((r) => r.id.startsWith("IDEA-") && r.state === "inbox" && r.kind === "suggestion" && (r.suggestion_state || "pending") === "pending");
  const openTodos = records.filter((r) => r.id.startsWith("TODO-") && r.state === "todo");
  const p01Todos = openTodos.filter((r) => ["P0", "P1"].includes(parseBracketMeta(r).prio));
  const fresh24 = allWork.filter((r) => isFreshHours(r.created, 24) && !["done", "completed", "canceled"].includes(r.state));
  const activeAgents = agentActivity().filter((a) => a.ongoing.length > 0);
  const needHumanCount = waitingTasks.length + pendingSugs.length;

  const kpis = `<div class="board-kpis" role="region" aria-label="${esc(t("全局状态总览", "Overview"))}">
    <button type="button" class="kpi-card ${doingTasks.length ? "is-live" : ""}" data-act="boardjump" data-arg="active">
      <span class="kpi-label"><i></i>${esc(t("运行中", "Running"))}</span>
      <strong class="kpi-value">${doingTasks.length}</strong>
      <small>${esc(activeAgents.length ? t(`${activeAgents.length} 个 Agent 正在推进`, `${activeAgents.length} active agent(s)`) : t("当前无进行中任务", "No active tasks"))}</small>
    </button>
    <button type="button" class="kpi-card ${needHumanCount ? "is-alert" : "is-ok"}" data-act="boardjump" data-arg="confirm">
      <span class="kpi-label">${esc(t("待我拍板 / 验收", "Needs Review"))}</span>
      <strong class="kpi-value">${needHumanCount}</strong>
      <small>${esc(needHumanCount ? t(`${waitingTasks.length} 项任务 · ${pendingSugs.length} 条新建议`, `${waitingTasks.length} tasks · ${pendingSugs.length} suggestions`) : t("全部已清空", "All clear"))}</small>
    </button>
    <button type="button" class="kpi-card" data-act="boardjump" data-arg="todo">
      <span class="kpi-label">${esc(t("活跃待办", "Open TODOs"))}</span>
      <strong class="kpi-value">${openTodos.length}</strong>
      <small>${esc(t(`其中 P0/P1 重点 ${p01Todos.length} 项`, `${p01Todos.length} high-priority (P0/P1)`))}</small>
    </button>
    <button type="button" class="kpi-card ${fresh24.length ? "is-fresh" : ""}" data-act="boardjump" data-arg="inbox">
      <span class="kpi-label">${esc(t("24h 新接入", "New (24h)"))}</span>
      <strong class="kpi-value">${fresh24.length}</strong>
      <small>${esc(fresh24.length ? t("刚由 Agent 或本机写入", "Recently added") : t("近 24 小时暂无新增", "No new items in 24h"))}</small>
    </button>
  </div>`;

  const activeFeedItems = allWork
    .filter((r) => !["done", "completed", "canceled"].includes(r.state))
    .sort((a, b) => (b.updated || b.created || "").localeCompare(a.updated || a.created || ""));
  const doneFeedItems = allWork
    .filter((r) => ["done", "completed"].includes(r.state))
    .sort((a, b) => (b.updated || b.created || "").localeCompare(a.updated || a.created || ""))
    .slice(0, 4);
  const recentItems = [...activeFeedItems.slice(0, 8), ...doneFeedItems];
  const renderFeedRow = (r) => {
    const { prio, tag, title } = parseBracketMeta(r);
    const who = r.reporter || sourceActor(r) || r.owner || "human";
    const done = ["done", "completed"].includes(r.state);
    return `<button type="button" class="feed-row ${done ? "is-done" : ""}" data-act="show" data-arg="${esc(r.id)}">
      <span class="feed-left">${freshBadge(r)}<span class="feed-kind">${esc(recordKindLabel(r))}</span><strong class="feed-title">${esc(title || r.title)}</strong></span>
      <span class="feed-meta">${tag ? `<span class="feed-tag">${esc(tag)}</span>` : ""}${priority(prio)}<span class="feed-actor">${esc(who)}</span><time class="feed-time" title="${esc(stamp(r.updated || r.created))}">${esc(relTime(r.updated || r.created))}</time></span>
    </button>`;
  };
  const feedBuckets = [
    { label: t("活跃任务与待办", "Active Work"), items: activeFeedItems.filter((r) => !r.id.startsWith("IDEA-")).slice(0, 6) },
    { label: t("新想法 / 建议", "Inbox Ideas"), items: activeFeedItems.filter((r) => r.id.startsWith("IDEA-")).slice(0, 4) },
    { label: t("最近完成", "Recently Completed"), items: doneFeedItems },
  ].filter((b) => b.items.length > 0);
  const freshFeed = feedBuckets.length
    ? feedBuckets
        .map((b) => `<div class="board-feed-group"><div class="board-feed-head"><small>${esc(b.label)} · ${b.items.length}</small></div><div class="board-feed">${b.items.map(renderFeedRow).join("")}</div></div>`)
        .join("")
    : quiet(t("暂无近期动态", "No recent activity"));

  const humanQueue = needHumanCount
    ? `<div class="board-stack">${waitingTasks.slice(0, 4).map((r) => {
        const { title } = parseBracketMeta(r);
        return `<button type="button" class="entry" data-act="show" data-arg="${esc(r.id)}"><span class="entry-mark">●</span>${freshBadge(r)}${priority(r.priority)}<span class="grow"><strong>${esc(title)}</strong><small>${esc([stateLabel(r.state), r.product, relTime(r.updated)].filter(Boolean).join(" · "))}</small></span><span class="arrow">›</span></button>`;
      }).join("")}${pendingSugs.slice(0, 4).map((r) => ideaRow(r)).join("")}</div>`
    : `<div class="empty empty-ok">${esc(t("✓ 暂无需要人工拍板或验收的事项，安心观测即可", "✓ Nothing waiting for your approval or verification"))}</div>`;

  const prodStats = new Map();
  for (const r of allWork) {
    if (r.state === "canceled") continue;
    const { tag } = parseBracketMeta(r);
    const name = (tag || r.product || t("未归类", "Unassigned")).trim();
    const cur = prodStats.get(name) || { name, total: 0, done: 0, fresh: 0 };
    cur.total++;
    if (["done", "completed"].includes(r.state)) cur.done++;
    if (isFreshHours(r.created, 24) && !["done", "completed"].includes(r.state)) cur.fresh++;
    prodStats.set(name, cur);
  }
  const prodBars = [...prodStats.values()]
    .sort((a, b) => (b.total - b.done) - (a.total - a.done) || b.total - a.total)
    .slice(0, 8)
    .map((p) => {
      const open = p.total - p.done;
      const pct = p.total ? Math.round((p.done / p.total) * 100) : 0;
      return `<div class="prod-bar-row"><div class="prod-bar-head"><strong>${esc(p.name)}${p.fresh ? ` <span class="badge-new">+${p.fresh}${t("新", " new")}</span>` : ""}</strong><small>${esc(t(`待推进 ${open} · 已完成 ${p.done}/${p.total} (${pct}%)`, `Open ${open} · Done ${p.done}/${p.total} (${pct}%)`))}</small></div><progress class="prod-progress" max="100" value="${pct}"></progress></div>`;
    })
    .join("") || quiet(t("暂无产品进度数据", "No product progress yet"));

  const liveAgents = agentActivity().slice(0, 6);
  const agentPulse = liveAgents.length
    ? liveAgents
        .map((a) => {
          const { fresh, stale, dotClass } = agentStatusSummary(a);
          const last = a.events[0];
          const desc =
            fresh.length > 0
              ? `${t("正在执行", "Running")} · ${fresh[0].title}`
              : stale.length > 0
                ? `${t("待跟进（超 24h 未更新）", "Stale (>24h)")} · ${stale[0].title}`
                : last
                  ? `${eventNames[last.action] || last.action} · ${last.task.title}`
                  : t("待命中", "Idle");
          return `<button type="button" class="entry" data-act="agent" data-arg="${esc(a.name)}"><span class="status-dot ${dotClass} is-inline"></span><span class="grow"><strong>${esc(a.name)}</strong><small>${esc(desc)}${last ? " · " + relTime(last.at) : ""}</small></span><span class="arrow">›</span></button>`;
        })
        .join("")
    : quiet(t("暂无活跃 Agent 记录", "No agent activity yet"));

  const activeSchedules = schedules().filter((r) => r.state === "active");
  const runningSchedules = activeSchedules.filter((r) => scheduleRuntime(r).open);
  const schedList = activeSchedules
    .slice()
    .sort((a, b) => {
      const aRun = scheduleRuntime(a).open ? 0 : 1;
      const bRun = scheduleRuntime(b).open ? 0 : 1;
      if (aRun !== bRun) return aRun - bRun;
      const aDue = schedulesDue.some((d) => d.id === a.id) ? 0 : 1;
      const bDue = schedulesDue.some((d) => d.id === b.id) ? 0 : 1;
      return aDue - bDue || (a.next_run_at || "9999").localeCompare(b.next_run_at || "9999");
    })
    .slice(0, 5);
  const schedSummary = schedList.length
    ? `<div class="board-feed">${schedList
        .map((rec) => {
          const rt = scheduleRuntime(rec);
          const isOverdue = schedulesDue.some((d) => d.id === rec.id);
          return `<button type="button" class="feed-row" data-act="show" data-arg="${esc(rec.id)}">
            <span class="feed-left">${rt.badgeHtml}${isOverdue ? `<span class="pill sched-overdue">${esc(t("已到期", "Due"))}</span>` : scheduleModeBadge(rec.schedule_mode)}<strong class="feed-title">${esc(rec.title)}</strong></span>
            <span class="feed-meta"><span class="feed-tag">${esc(rec.schedule_spec || "")}</span><time class="feed-time">${esc(rec.next_run_at ? stamp(rec.next_run_at) : t("待完成顺延", "After done"))}</time></span>
          </button>`;
        })
        .join("")}</div>`
    : quiet(t("暂无启用中的周期任务，可在「周期任务」页新建固定或顺延计划", "No active schedules yet. Create one in Schedules."));

  const exampleToggle = hasExamples
    ? btn(t("清空示例", "Clear Demo"), "clearExamples", "", "secondary small")
    : btn(t("体验示例", "Load Demo"), "seedExamples", "", "secondary small");
  return (
    heading(
      t("全局大盘", "Mission Board"),
      `<div class="head-buttons">${deliveryWeek()}${btn(t("使用指南", "Guide"), "userguide", "", "secondary small")}${exampleToggle}</div>`,
      t("只读观测视图 · 聚焦最新接入、运行进度与最后一公里验收", "Read-only overview · recent intake, live runs & final verification"),
    ) +
    noticeBanner() +
    exampleBanner +
    kpis +
    region(t("刚接入动态", "Recent Intake"), freshFeed, `<small>${esc(t(`按创建时间倒序 · 最近 ${recentItems.length} 项`, `Latest ${recentItems.length} items`))}</small>`) +
    region(
      t("周期性任务", "Recurring Schedules"),
      schedSummary,
      `<div class="head-buttons"><small>${esc(t(`${runningSchedules.length} 项运行中 · ${activeSchedules.length} 项启用 · ${schedulesDue.length} 项到期`, `${runningSchedules.length} running · ${activeSchedules.length} active · ${schedulesDue.length} due`))}</small>${schedulesDue.length ? btn(t("立即触发到期", "Run Due"), "schedule.tick", "", "primary small") : ""}${btn(t("管理周期 ›", "Manage ›"), "nav", "schedules", "text-btn")}</div>`,
    ) +
    region(t("待我最后一步验收 / 拍板", "Needs Your Review"), humanQueue, `<small>${esc(t(`${needHumanCount} 项需关注`, `${needHumanCount} waiting`))}</small>`) +
    `<div class="board-grid">` +
    region(t("Agent 运行态", "Agent Activity"), agentPulse) +
    region(t("各产品进度", "Product Progress"), `<div class="prod-bars">${prodBars}</div>`) +
    `</div>`
  );
}
function scheduleRow(r) {
  const rt = scheduleRuntime(r);
  const isDue = schedulesDue.some((d) => d.id === r.id);
  const targetLabel = r.schedule_target === "task" ? t("任务", "Task") : t("待办", "TODO");
  const nextLabel = r.next_run_at
    ? (isDue ? t("已到期 · ", "Due · ") : t("下次 ", "Next ")) + stamp(r.next_run_at)
    : rt.open
      ? t("等待当前实例完成", "Waiting for active run")
      : t("待触发", "Ready");
  const meta = [
    r.schedule_spec,
    `${t("派生", "Target")}:${targetLabel}`,
    rt.agent ? `Agent: ${rt.agent}` : "",
    r.product,
    r.host_tag && r.host_tag !== "any" ? `${t("设备", "Host")}:${r.host_tag}` : "",
    nextLabel,
  ]
    .filter(Boolean)
    .join(" · ");
  let quickBtns = "";
  if (rt.open && rt.inst) {
    quickBtns =
      btn(t("查看实例", "View Run"), "show", rt.inst.id, "secondary small") +
      btn(t("编辑", "Edit"), "schedule.edit", r.id, "text-btn");
  } else if (r.state === "active") {
    quickBtns =
      btn(t("立即运行", "Run Now"), "schedule.run", r.id, "primary small") +
      btn(t("暂停", "Pause"), "schedule.pause", r.id, "secondary small") +
      btn(t("编辑", "Edit"), "schedule.edit", r.id, "text-btn");
  } else if (r.state === "paused") {
    quickBtns =
      btn(t("恢复", "Resume"), "schedule.resume", r.id, "primary small") +
      btn(t("立即运行", "Run Now"), "schedule.run", r.id, "secondary small") +
      btn(t("编辑", "Edit"), "schedule.edit", r.id, "text-btn");
  } else {
    quickBtns = btn(t("恢复", "Resume"), "schedule.resume", r.id, "secondary small");
  }
  return `<div class="sched-row"><button type="button" class="entry" data-act="show" data-arg="${esc(r.id)}"><span class="entry-mark">↻</span>${rt.badgeHtml}${isDue ? `<span class="pill sched-overdue">${esc(t("已到期", "Due"))}</span>` : ""}${scheduleModeBadge(r.schedule_mode)}<span class="grow"><strong>${esc(r.title)}</strong><small>${esc(meta)}</small></span>${priority(r.priority)}${r.state !== "active" ? pill(r.state) : ""}</button><div class="sched-row-actions">${quickBtns}</div></div>`;
}
function schedulesPage() {
  const all = schedules();
  const runTabs = [
    ["all", t("全部状态", "All")],
    ["running", t("运行中", "Running")],
    ["idle", t("未运行", "Idle")],
  ]
    .map(
      ([v, label]) =>
        `<button type="button" class="subfilter-chip ${scheduleRunFilter === v ? "active" : ""}" data-act="schedrunfilter" data-arg="${v}">${esc(label)}</button>`,
    )
    .join("");
  const stateTabs = [
    ["active", t("启用中", "Active")],
    ["all", t("全部", "All")],
    ["paused", t("已暂停", "Paused")],
    ["archived", t("已归档", "Archived")],
  ]
    .map(
      ([v, label]) =>
        `<button type="button" class="subfilter-chip ${scheduleStateFilter === v ? "active" : ""}" data-act="schedstate" data-arg="${v}">${esc(label)}</button>`,
    )
    .join("");
  const modeTabs = [
    ["all", t("全部模式", "All Modes")],
    ["fixed", t("固定日历", "Fixed")],
    ["after_completion", t("完成后顺延", "After Done")],
    ["flexible", t("弹性周期", "Flexible")],
  ]
    .map(
      ([v, label]) =>
        `<button type="button" class="subfilter-chip ${scheduleModeFilter === v ? "active" : ""}" data-act="schedmode" data-arg="${v}">${esc(label)}</button>`,
    )
    .join("");
  let list = all;
  if (scheduleStateFilter !== "all") {
    list = list.filter((r) => r.state === scheduleStateFilter);
  }
  if (scheduleModeFilter !== "all") {
    list = list.filter((r) => r.schedule_mode === scheduleModeFilter);
  }
  if (scheduleRunFilter === "running") {
    list = list.filter((r) => scheduleRuntime(r).open);
  } else if (scheduleRunFilter === "idle") {
    list = list.filter((r) => !scheduleRuntime(r).open);
  }
  list = list.slice().sort((a, b) => {
    const aRun = scheduleRuntime(a).open ? 0 : 1;
    const bRun = scheduleRuntime(b).open ? 0 : 1;
    if (aRun !== bRun) return aRun - bRun;
    const aDue = schedulesDue.some((d) => d.id === a.id) ? 0 : 1;
    const bDue = schedulesDue.some((d) => d.id === b.id) ? 0 : 1;
    if (aDue !== bDue) return aDue - bDue;
    return (a.next_run_at || "9999").localeCompare(b.next_run_at || "9999") || a.id.localeCompare(b.id);
  });
  const runningCount = all.filter((r) => r.state === "active" && scheduleRuntime(r).open).length;
  const idleCount = all.filter((r) => r.state === "active" && !scheduleRuntime(r).open).length;
  const daemonOk = Boolean(daemonStatus?.loaded);
  const daemonText = daemonStatus
    ? daemonOk
      ? t(`本机单心跳已运行（${daemonStatus.label || "com.aimake.workdeck.tick"}）`, `Local LaunchAgent running (${daemonStatus.label || "com.aimake.workdeck.tick"})`)
      : daemonStatus.installed
        ? t("LaunchAgent 已写入但尚未加载", "LaunchAgent installed but not loaded")
        : t("尚未启用本机后台心跳（任意 AI 与手动触发仍可随时使用）", "Local LaunchAgent not enabled (AI & manual runs still work)")
    : t("本机 macOS 单心跳状态（com.aimake.workdeck.tick）", "macOS LaunchAgent status (com.aimake.workdeck.tick)");
  const daemonCard = `<div class="daemon-bar ${daemonOk ? "is-ok" : ""}"><div class="grow"><strong>${esc(daemonText)}</strong><small>${esc(t("所有周期模板存于 .workdeck/schedules/ 随 Git 跨电脑同步；先停用旧主机，将 HOST_TAG 替换为已绑定的唯一主机标签，再运行 ", "Templates live in .workdeck/schedules/ and sync via Git. Stop the previous scheduler and replace HOST_TAG with the designated host before running "))}<code>workdeck schedule install-daemon --host HOST_TAG --with-sync</code>${esc(t("。", "."))}</small></div><div class="head-buttons">${btn(t("复制启用命令", "Copy Command"), "schedule.daemon.copy", "", "secondary small")}${btn(t("刷新状态", "Refresh"), "schedule.daemon.refresh", "", "text-btn")}</div></div>`;
  const filterBar = `<div class="subfilter-bar">${runTabs}<span class="subfilter-sep">|</span>${stateTabs}<span class="subfilter-sep">|</span>${modeTabs}</div>`;
  const rowsHtml = list.length
    ? list.map(scheduleRow).join("")
    : quiet(
        all.length
          ? t("当前筛选条件下没有周期任务", "No schedules match the current filters")
          : t("还没有周期任务，点击右上角「＋ 新建周期」创建固定日历、完成后顺延或弹性周期模板", "No schedules yet. Click + New Schedule to create one."),
      );
  return (
    heading(
      t("周期任务", "Schedules"),
      `<div class="head-buttons">${btn(t("检查到期 (Tick)", "Check Due (Tick)"), "schedule.tick", "", "secondary small")}${btn(t("＋ 新建周期", "+ New Schedule"), "newschedule", "", "primary small")}</div>`,
      t("Git 同步的跨设备周期模板 · 任意 AI 可通过 CLI / MCP 查看与触发", "Git-synced recurring templates · inspectable & runnable by any AI via CLI / MCP"),
    ) +
    daemonCard +
    region(
      t("周期模板", "Schedule Templates"),
      filterBar + rowsHtml,
      `<small>${esc(t(`${runningCount} 项运行中 · ${idleCount} 项未运行 · ${schedulesDue.length} 项已到期`, `${runningCount} running · ${idleCount} idle · ${schedulesDue.length} due`))}</small>`,
    )
  );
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
      t("工作台", "Desk"),
      deliveryWeek(),
      new Date().toLocaleDateString(getLang() === "en" ? "en-US" : "zh-CN", {
        month: "long",
        day: "numeric",
        weekday: "long",
      }),
    ) +
    noticeBanner() +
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
    if (inboxKindFilter === "idea") {
      filtered = filtered.filter((r) => r.kind !== "suggestion");
    } else if (inboxKindFilter === "suggestion") {
      filtered = filtered.filter((r) => r.kind === "suggestion");
      if (suggestionStateFilter !== "all") {
        filtered = filtered.filter((r) => (r.suggestion_state || "pending") === suggestionStateFilter);
      }
    }
    const proactiveCount = filtered.filter((r) => r.discovery_mode === "proactive").length;
    const proactiveBtn = `<button type="button" class="subfilter-chip ${inboxProactiveOnly ? "active" : ""}" data-act="inboxproactive">✦ 仅看主动发现${proactiveCount ? ` (${proactiveCount})` : ""}</button>`;
    const agentList = [...new Set(filtered.map((r) => (r.suggested_bot || "").trim()).filter(Boolean))].sort();
    const agentTabs = agentList.length
      ? `<span class="subfilter-sep">|</span>` +
        [["all", "全部处理人"], ...agentList.map((a) => [a, `建议: ${a}`])]
          .map(([v, label]) => `<button type="button" class="subfilter-chip ${inboxAgentFilter === v ? "active" : ""}" data-act="inboxagent" data-arg="${esc(v)}">${esc(label)}</button>`)
          .join("")
      : "";
    inboxSubbar = `<div class="subfilter-bar">${kindTabs}${stateTabs ? `<span class="subfilter-sep">|</span>${stateTabs}` : ""}<span class="subfilter-sep">|</span>${proactiveBtn}${agentTabs}</div>`;
    if (inboxProactiveOnly) {
      filtered = filtered.filter((r) => r.discovery_mode === "proactive");
    }
    if (inboxAgentFilter !== "all") {
      filtered = filtered.filter((r) => (r.suggested_bot || "").toLowerCase() === inboxAgentFilter.toLowerCase());
    }
  }
  let doneSubbar = "";
  if (activeStage.id === "done") {
    const typeTabs = [
      ["all", "全部"],
      ["task", "任务"],
      ["todo", "待办"],
    ]
      .map(
        ([v, label]) =>
          `<button type="button" class="subfilter-chip ${doneTypeFilter === v ? "active" : ""}" data-act="donefilter" data-arg="${v}">${label}</button>`,
      )
      .join("");
    const actorOf = (r) => (completedActor(r) || r.owner || r.assignee || r.reportBy || "").trim();
    const actorList = [...new Set(filtered.map(actorOf).filter(Boolean))].sort();
    const actorTabs = actorList.length
      ? `<span class="subfilter-sep">|</span>` +
        [["all", "全部执行者"], ...actorList.map((a) => [a, a])]
          .map(
            ([v, label]) =>
              `<button type="button" class="subfilter-chip ${doneActorFilter === v ? "active" : ""}" data-act="doneactor" data-arg="${esc(v)}">${esc(label)}</button>`,
          )
          .join("")
      : "";
    doneSubbar = `<div class="subfilter-bar">${typeTabs}${actorTabs}</div>`;
    if (doneTypeFilter === "task") {
      filtered = filtered.filter((r) => r.id.startsWith("TASK-"));
    } else if (doneTypeFilter === "todo") {
      filtered = filtered.filter((r) => r.id.startsWith("TODO-"));
    }
    if (doneActorFilter !== "all") {
      filtered = filtered.filter((r) => actorOf(r).toLowerCase() === doneActorFilter.toLowerCase());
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
              : inboxKindFilter !== "all" || suggestionStateFilter !== "all" || inboxProactiveOnly || inboxAgentFilter !== "all"
                ? `<div class="empty">${esc(t("当前筛选条件下没有匹配事项", "No items match current filters"))} ${btn(t("重置筛选", "Reset Filters"), "resetinbox", "", "text-btn")}</div>`
                : quiet(t("暂无想法", "No ideas yet")))
          : activeStage.id === "done"
            ? doneSubbar +
              (filtered.length
                ? rows(filtered, "")
                : doneTypeFilter !== "all" || doneActorFilter !== "all"
                  ? `<div class="empty">${esc(t("当前筛选条件下没有已完成记录", "No completed items match current filters"))} ${btn(t("重置筛选", "Reset Filters"), "resetdone", "", "text-btn")}</div>`
                  : quiet(t("暂无已完成记录", "No completed items yet")))
            : rows(filtered, `「${activeStage.label}」当前没有事项`);
  return (
    topHeader +
    region(
      stageLabel(activeStage),
      body,
      `<small>${esc(t(`${filtered.length} 项`, `${filtered.length} items`))}</small>` + btn(t("＋ 任务", "+ Task"), "newtask", "", "text-btn"),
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
    heading(t("产品", "Products"), btn(t("＋ 产品档案", "+ Product"), "newproduct", "", "secondary")) +
    `<input id="catalog-q" class="searchfield" aria-label="${esc(t("筛选产品", "Filter products"))}" placeholder="${esc(t("查找产品", "Search products"))}" value="${esc(catalogQuery)}"><div id="catalog-results"></div>`
  );
}
function isSecondaryProduct(p) {
  const k = (p?.kind || "").trim().toLowerCase();
  return Boolean(k) && k !== "product";
}
function renderProductRow(p, i) {
  const badge = p.shape || (isSecondaryProduct(p) ? p.kind : "");
  const fallbackDesc = isSecondaryProduct(p)
    ? t("基础设施仓库", "Infrastructure repo")
    : t("定位待补充", "Summary pending");
  return `<button class="product-entry" data-act="product" data-arg="${esc(p.name)}"><span class="product-glyph tone-${i % 4}" aria-hidden="true">${esc(p.name.slice(0, 1))}</span><span class="grow"><span class="product-name">${esc(p.name)} <small>${esc(badge || "")}</small></span><span class="description">${esc(p.summary || fallbackDesc)}</span>${p.nextStep ? `<span class="meta">${esc(t("下一步", "Next"))} · ${esc(p.nextStep)}</span>` : ""}</span><span class="arrow">›</span></button>`;
}
function renderCatalog() {
  const q = catalogQuery.toLowerCase(),
    items = productList().filter((p) =>
      [p.name, p.summary, p.shape, p.kind, ...p.repos].some((x) =>
        x?.toLowerCase().includes(q),
      ),
    );
  const core = items.filter((p) => !isSecondaryProduct(p));
  const secondary = items.filter((p) => isSecondaryProduct(p));
  const coreHtml = core.map((p, i) => renderProductRow(p, i)).join("");
  const secondaryHtml = secondary.length
    ? `<details class="region catalog-secondary"${q ? " open" : ""}><summary>${esc(t("基础设施与运维", "Infrastructure & Ops"))} · ${secondary.length}</summary>${secondary.map((p, i) => renderProductRow(p, core.length + i)).join("")}</details>`
    : "";
  $("#catalog-results").innerHTML =
    coreHtml || secondaryHtml
      ? (coreHtml ? region(t("核心产品", "Core Products"), coreHtml) : "") + secondaryHtml
      : quiet(t("没有匹配的产品", "No matching products"));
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
function normalizedResourceTier(g) {
  const v = (g?.tier || "").trim().toLowerCase();
  return v || "active";
}
function formatResourceMeta(g) {
  const parts = [];
  const prod = (g?.product || "").trim();
  if (prod) parts.push(prod);
  let shortPath = g?.path || "";
  if (prod) {
    const marker = "/" + prod + "/";
    const idx = shortPath.indexOf(marker);
    if (idx >= 0) shortPath = shortPath.slice(idx + marker.length);
    else if (shortPath.startsWith(prod + "/")) shortPath = shortPath.slice(prod.length + 1);
  }
  const segs = shortPath.split("/").filter(Boolean);
  if (segs.length > 3) shortPath = `${segs[0]}/…/${segs.slice(-2).join("/")}`;
  if (shortPath && shortPath !== g?.title) parts.push(shortPath);
  if (g?.updated && g.updated.length >= 10) parts.push(g.updated.slice(0, 10));
  const tier = normalizedResourceTier(g);
  if (tier === "snapshot") parts.push(t("快照", "Snapshot"));
  else if (tier === "archive") parts.push(t("归档", "Archive"));
  return parts.length ? parts.join(" · ") : g?.path || "";
}
function library() {
  const allDocs = catalog.resources || [];
  const activeCount = allDocs.filter((x) => normalizedResourceTier(x) === "active").length;
  const snapshotCount = allDocs.filter((x) => ["active", "snapshot"].includes(normalizedResourceTier(x))).length;
  const allCount = allDocs.length;
  const docsFiltered =
    libraryTierFilter === "all"
      ? allDocs
      : libraryTierFilter === "snapshot"
        ? allDocs.filter((x) => ["active", "snapshot"].includes(normalizedResourceTier(x)))
        : allDocs.filter((x) => normalizedResourceTier(x) === "active");
  const tierTabs = [
    ["active", `${t("主线", "Active")} · ${activeCount}`],
    ["snapshot", `${t("含快照", "+ Snapshots")} · ${snapshotCount}`],
    ["all", `${t("全部", "All")} · ${allCount}`],
  ]
    .map(
      ([v, label]) =>
        `<button type="button" class="subfilter-chip ${libraryTierFilter === v ? "active" : ""}" data-act="libtier" data-arg="${v}">${esc(label)}</button>`,
    )
    .join("");
  const groups = Map.groupBy
    ? Map.groupBy(docsFiltered, (x) => x.category)
    : docsFiltered.reduce(
        (m, x) => m.set(x.category, [...(m.get(x.category) || []), x]),
        new Map(),
      );
  return (
    heading(t("资料库", "Library"), btn(t("＋ 资源", "+ Resource"), "newresource", "", "secondary")) +
    `<div class="subfilter-bar">${tierTabs}</div>` +
    ([...groups]
      .map(([k, docs]) =>
        region(
          k,
          docs
            .map((g) => actionRow(g.title, formatResourceMeta(g), "guide", g.path, "▧"))
            .join(""),
        ),
      )
      .join("") || quiet(t("当前筛选下暂无文档", "No documents in this tier"))) +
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
      : page === "board"
        ? missionBoard()
        : page === "schedules"
          ? schedulesPage()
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
      `<div class="section"><label for="agent-note">消息</label><textarea id="agent-note" placeholder="讨论什么？"></textarea><label for="agent-host">对话宿主</label><select id="agent-host">${[...(bound?.url ? [["linked", "已关联对话"]] : []), ["cursor", "Cursor"], ["codex", "Codex 桌面端"], ["orca", "Orca Worktree"], ["t3code", "T3 Code"], ["claude", "Claude"], ["chatgpt", "ChatGPT"], ["gemini", "Gemini"]].map(([key, label]) => `<option value="${key}" ${key === host ? "selected" : ""}>${label}</option>`).join("")}</select><div class="actions">${btn("打开对话 ↗", "chat", name, "primary")}${btn("关联对话", "bindagent", name, "text-btn")}</div></div>` +
      (name === "coordinator" ? "" : section("上次检查任务池", bound?.lastPoll ? stamp(bound.lastPoll) : "尚无检查记录")),
  );
}
function defaultHost(name) {
  const n = String(name || "").trim().toLowerCase();
  if (n.includes("cursor")) return "cursor";
  if (n.includes("claude")) return "claude";
  if (n.includes("gemini")) return "gemini";
  if (n.includes("chatgpt") || n.includes("gpt")) return "chatgpt";
  if (n.includes("orca")) return "orca";
  if (n.includes("t3code") || n.includes("t3-code") || n.includes("t3 code")) return "t3code";
  return "codex";
}
function hostDisplayName(host) {
  return (
    {
      linked: "已关联对话",
      cursor: "Cursor",
      codex: "Codex",
      claude: "Claude",
      gemini: "Gemini",
      chatgpt: "ChatGPT",
      orca: "Orca Worktree",
      t3code: "T3 Code",
    }[host] || host
  );
}
function showSkills() {
  current = "";
  openDetail(
    modalHead(t("Skill 与工作流程", "Skills & Workflow"), t("协作", "Collaboration")) +
      btn(t("阅读工作流程", "Read Workflow"), "guide", "WorkDeck/workflow.md") +
      skillStates
        .map((s) => {
          const status = s.scope
            ? (s.matches ? t("已安装", "Installed") : t("已安装 · 版本不同", "Installed · Outdated")) +
              " · " +
              s.scope
            : t("未安装", "Not installed");
          const actions = [
            btn(t("阅读随包 Skill", "Read Bundled Skill"), "guide", "WorkDeck/skills/" + s.name + "/SKILL.md", "secondary small"),
          ];
          if (!s.scope) {
            actions.push(btn(t("安装到工作区根目录", "Install to Workspace Root"), "installroot", s.name, "primary small"));
            actions.push(btn(t("安装到数据目录", "Install to Data Dir"), "install", s.name, "secondary small"));
          } else {
            if (!s.matches && s.can_uninstall) {
              const mode = s.scope === "工作区根目录" ? "root:update" : "data:update";
              actions.push(btn(t("更新到最新版", "Update"), "updateskill", `${s.name}|${mode}`, "primary small"));
            }
            if (s.can_uninstall) {
              actions.push(btn(t("卸载", "Uninstall"), "uninstallskill", s.name, "secondary small"));
            }
          }
          return `<div class="skill-item"><h3>${esc(skillLabel(s.name))} <small>${esc(s.name)}</small></h3><p>${esc(status)}</p>${s.path ? `<small>${esc(s.path)}</small>` : ""}<div class="actions">${actions.join("")}</div></div>`;
        })
        .join(""),
  );
}
function memoryPreviewHtml() {
  if (!memoryPreview.loading && !memoryPreview.body && !memoryPreview.error && !memoryPreview.doctor && !(memoryPreview.items && memoryPreview.items.length)) {
    return "";
  }
  const headActions = [];
  if (memoryPreview.kind === "inbox" && Array.isArray(memoryPreview.items) && memoryPreview.items.length > 0) {
    headActions.push(btn(t("清空暂存箱", "Clear Inbox"), "meminboxclear", "", "text-btn"));
  }
  headActions.push(btn(t("收起预览", "Close Preview"), "mempreviewclose", "", "text-btn"));

  let innerHtml = "";
  if (memoryPreview.error) {
    innerHtml = `<p class="error" role="alert">${esc(memoryPreview.error)}</p>`;
  } else if (memoryPreview.kind === "doctor" && memoryPreview.doctor) {
    const doc = memoryPreview.doctor;
    const sum = doc.summary || {};
    const statusText = doc.healthy
      ? t("所有记忆链接均健康无异常", "All memory links are healthy")
      : t(`发现 ${sum.issue_count || 0} 项问题（错误 ${sum.error_count || 0} / 警告 ${sum.warning_count || 0}）`, `Found ${sum.issue_count || 0} issues (${sum.error_count || 0} errors, ${sum.warning_count || 0} warnings)`);
    const summaryLine = `<div class="memory-doctor-summary"><span class="pill">${esc(t("总计", "Total"))}: ${sum.total_links || 0}</span><span class="pill">${esc(t("健康", "Healthy"))}: ${sum.healthy_links || 0}</span><span class="pill">${esc(t("失效", "Broken"))}: ${sum.broken_links || 0}</span><span class="pill">${esc(t("暂存", "Inbox"))}: ${sum.inbox_count || 0}</span></div>`;
    const issuesHtml = Array.isArray(doc.issues) && doc.issues.length
      ? `<div class="memory-doctor-list">${doc.issues
          .map(
            (iss) =>
              `<div class="memory-doctor-item"><div class="section-head"><strong>${esc(iss.link_id || `#${(iss.index || 0) + 1}`)}</strong><span class="pill">${esc(iss.severity || "error")} · ${esc(iss.code || "")}</span></div><p class="sub">${esc(iss.message || "")}</p>${iss.suggestion ? `<small>${esc(iss.suggestion)}</small>` : ""}</div>`,
          )
          .join("")}</div>`
      : `<p class="sub">${esc(statusText)}</p>`;
    innerHtml = `${summaryLine}${Array.isArray(doc.issues) && doc.issues.length ? `<p class="sub">${esc(statusText)}</p>` : ""}${issuesHtml}`;
  } else if (memoryPreview.kind === "inbox") {
    const items = Array.isArray(memoryPreview.items) ? memoryPreview.items : [];
    const cardsHtml = items.length
      ? `<div class="memory-inbox-list">${items
          .map((it) => {
            const meta = [
              it.id,
              it.timestamp,
              it.actor ? `actor: ${it.actor}` : "",
              it.source ? `source: ${it.source}` : "",
            ]
              .filter(Boolean)
              .join(" · ");
            return `<div class="memory-inbox-item"><div class="section-head"><strong>${esc(it.title || it.id)}</strong><span class="pill">${esc(it.domain || "global")}</span></div><small>${esc(meta)}</small>${it.body ? `<p class="sub">${esc(it.body)}</p>` : ""}<div class="actions">${btn(t("升格为记忆", "Promote"), "mempromote", it.id, "primary small")}${btn(t("丢弃", "Drop"), "meminboxdrop", it.id, "text-btn")}</div></div>`;
          })
          .join("")}</div>`
      : "";
    const bodyText = memoryPreview.loading && !memoryPreview.body
      ? t("正在读取…", "Loading…")
      : memoryPreview.body || t("暂存箱为空", "Inbox is empty");
    innerHtml = `${cardsHtml}<pre class="memory-preview-body">${esc(bodyText)}</pre>`;
  } else {
    innerHtml = `<pre class="memory-preview-body">${esc(memoryPreview.loading && !memoryPreview.body ? t("正在读取…", "Loading…") : memoryPreview.body)}</pre>`;
  }
  return `<div class="memory-preview"><div class="memory-preview-head"><h3>${esc(memoryPreview.title || t("内容预览", "Preview"))}</h3><div class="memory-preview-actions">${headActions.join("")}</div></div>${innerHtml}</div>`;
}
function updateMemoryPreview() {
  const slot = $("#memory-preview");
  if (!slot) {
    showMemories();
    return;
  }
  slot.innerHTML = memoryPreviewHtml();
  const pre = slot.querySelector(".memory-preview-body");
  if (pre) pre.scrollTop = 0;
}
function memoryListRowsHtml() {
  const modeOpts = ["always", "on_demand", "manual", "off"];
  if (!memoryLinks.length) {
    const hasFilter = memoryDomainFilter !== "all" || memoryTagFilter || memorySearchQuery.trim() || memoryBrokenOnly;
    return quiet(
      hasFilter
        ? t("当前筛选条件下暂无匹配的记忆链接", "No memory links match current filters")
        : t("当前域下暂无记忆链接，点击「＋ 添加链接」登记", "No memory links in this domain"),
    );
  }
  return memoryLinks
    .map((m) => {
      const checked = memorySelected.has(m.id) ? "checked" : "";
      const selectHtml = `<select aria-label="inject_mode" data-mem-mode="${esc(m.id)}">${modeOpts
        .map((opt) => `<option value="${opt}" ${m.inject_mode === opt ? "selected" : ""}>${opt}</option>`)
        .join("")}</select>`;
      const warn = m.exists === false ? ` <span class="pill">${esc(t("文件缺失", "Missing"))}</span>` : "";
      const tagsHtml = Array.isArray(m.tags) && m.tags.length
        ? `<div class="memory-tag-list">${m.tags.map((tg) => `<span class="pill">${esc(tg)}</span>`).join("")}</div>`
        : "";
      const targetLoc = m.path || m.url || m.source_type || "";
      return `<div class="skill-item"><div class="section-head"><label class="memory-check-label"><input type="checkbox" data-mem-check="${esc(m.id)}" ${checked}><strong>${esc(m.title || m.id)}</strong><small>${esc(m.domain || "global")}</small>${warn}</label>${selectHtml}</div><small>${esc(targetLoc)}</small>${tagsHtml}${m.summary ? `<p class="sub">${esc(m.summary)}</p>` : ""}<div class="actions">${btn(t("预览内容", "Preview"), "memshow", m.id, "secondary small")}${btn(t("移除", "Remove"), "memremove", m.id, "text-btn")}</div></div>`;
    })
    .join("");
}
function updateMemoryList() {
  const slot = $("#memory-list");
  if (!slot) {
    showMemories();
    return;
  }
  slot.innerHTML = memoryListRowsHtml();
}
async function loadMemories({ refreshTags = false } = {}) {
  const epoch = ++memoryListEpoch;
  const params = {};
  if (memoryDomainFilter && memoryDomainFilter !== "all") params.target = memoryDomainFilter;
  if (memoryTagFilter) params.tag = memoryTagFilter;
  if (memorySearchQuery.trim()) params.query = memorySearchQuery.trim();
  if (memoryBrokenOnly) params.broken = true;
  const res = await api("memory.list", params);
  if (epoch !== memoryListEpoch) return;
  memoryLinks = Array.isArray(res?.links) ? res.links : [];
  memoryInboxCount = Number(res?.inbox_count || 0);
  if (refreshTags || (!memoryTagFilter && !memorySearchQuery.trim() && !memoryBrokenOnly && memoryDomainFilter === "all")) {
    const tagSet = new Set();
    for (const m of memoryLinks) {
      for (const tg of m.tags || []) {
        const clean = String(tg || "").trim();
        if (clean) tagSet.add(clean);
      }
    }
    memoryKnownTags = [...tagSet].sort((a, b) => a.localeCompare(b));
  }
}
function showMemories() {
  current = "";
  const domains = [
    ["all", t("全部域", "All")],
    ["global", "global"],
    ["open-source", "open-source"],
    ["personal", "personal"],
    ["work", "work"],
  ];
  const filterBar = `<div class="subfilter-bar">${domains
    .map(
      ([d, label]) =>
        `<button type="button" class="subfilter-chip ${memoryDomainFilter === d ? "active" : ""}" data-act="memdomain" data-arg="${esc(d)}">${esc(label)}</button>`,
    )
    .join("")}</div>`;
  const tagOpts = [...memoryKnownTags];
  if (memoryTagFilter && !tagOpts.includes(memoryTagFilter)) tagOpts.push(memoryTagFilter);
  const searchAndTagBar = `<div class="memory-filter-bar"><input type="search" id="memory-search-input" class="memory-search-input" value="${esc(memorySearchQuery)}" placeholder="${esc(t("搜索 ID、标题、路径、标签…", "Search id, title, path, tags…"))}" aria-label="${esc(t("搜索记忆链接", "Search memory links"))}"><select id="memory-tag-filter" class="memory-tag-select" aria-label="${esc(t("按标签筛选", "Filter by tag"))}"><option value="">${esc(t("全部标签", "All Tags"))}</option>${tagOpts
    .map((tg) => `<option value="${esc(tg)}" ${memoryTagFilter === tg ? "selected" : ""}>${esc(tg)}</option>`)
    .join("")}</select><button type="button" class="subfilter-chip ${memoryBrokenOnly ? "active" : ""}" data-act="membroken">${esc(t("仅看失效链接", "Broken Only"))}</button></div>`;
  const inboxLabel = memoryInboxCount > 0
    ? t(`查看暂存箱 (${memoryInboxCount})`, `View Inbox (${memoryInboxCount})`)
    : t("查看暂存箱 (_inbox.md)", "View Inbox");
  openDetail(
    modalHead(t("记忆工作台", "Memory Workbench"), t("指针式上下文管理 · 原文件只读", "Pointer-first Context · Read-only Originals")) +
      `<div class="actions">${btn(t("＋ 添加链接", "+ Add Link"), "memadd", "", "primary small")}${btn(t("复制选中上下文", "Copy Selected"), "memcopy", "", "secondary small")}${btn(inboxLabel, "meminbox", "", "secondary small")}${btn(t("健康检查", "Doctor"), "memdoctor", "", "secondary small")}${btn(t("刷新", "Refresh"), "memories", "", "text-btn")}</div>` +
      filterBar +
      searchAndTagBar +
      `<div id="memory-preview">${memoryPreviewHtml()}</div>` +
      `<div id="memory-list">${memoryListRowsHtml()}</div>`,
  );
}
function showSettings() {
  current = "";
  const lang = getLang();
  const daemonOk = Boolean(daemonStatus?.loaded);
  const hasEx = hasExampleRecords();
  openDetail(
    modalHead(t("设置", "Settings"), t("偏好与工作区配置", "Preferences & Workspace")) +
      `<div class="section"><h3>${esc(t("界面语言 / Language", "Language / 界面语言"))}</h3><div class="lang-toggle" role="group" aria-label="Language"><button type="button" class="${lang === "zh" ? "active" : ""}" data-act="setlang" data-arg="zh">简体中文</button><button type="button" class="${lang === "en" ? "active" : ""}" data-act="setlang" data-arg="en">English</button></div><p class="sub">${esc(t("切换后即时生效并记住你的偏好，不影响工作区原始记录内容。", "Applies immediately and persists locally without modifying workspace records."))}</p></div>` +
      `<div class="section"><h3>${esc(t("周期任务后台心跳 (launchd)", "Recurring Daemon (launchd)"))}</h3><p class="sub">${esc(daemonOk ? t("已运行 · com.aimake.workdeck.tick", "Running · com.aimake.workdeck.tick") : t("未运行 · 可随时手动或由任意 AI 触发，也可安装本机心跳", "Not running · manual & AI triggers still work, or install LaunchAgent"))}</p><div class="actions">${btn(t("复制安装命令", "Copy Install Command"), "schedule.daemon.copy", "", "secondary small")}${btn(t("刷新状态", "Refresh Status"), "schedule.daemon.refresh", "", "text-btn")}</div></div>` +
      `<div class="section"><h3>${esc(t("工作区同步", "Workspace Sync"))}</h3><p class="sub">${esc(syncState?.label || t("Git 远端同步", "Git Remote Sync"))}</p><div class="actions">${syncState?.available === false ? btn(t("原地开启同步", "Enable Git Sync"), "syncinit", "", "secondary small") : btn(t("一键同步", "Sync Now"), "sync", "auto", "secondary small")}</div></div>` +
      `<div class="section"><h3>${esc(t("AI 接入与演示数据", "AI Onboarding & Demo Data"))}</h3><div class="actions">${btn(t("复制 AI 接入指令", "Copy AI Prompt"), "copyai", "", "secondary small")}${btn(t("使用指南", "User Guide"), "userguide", "", "secondary small")}${hasEx ? btn(t("清空演示示例", "Clear Demo"), "clearExamples", "", "secondary small") : btn(t("载入演示示例", "Load Demo"), "seedExamples", "", "secondary small")}</div></div>`,
  );
}
async function deskAction(a, arg) {
  switch (a) {
    case "settings":
      showSettings();
      return true;
    case "setlang":
      setLang(arg);
      updateChromeI18n();
      render();
      if (!detail.hidden && sideView?.a === "settings") showSettings();
      else if (!detail.hidden && sideView?.a === "skills") showSkills();
      else if (!detail.hidden && sideView?.a === "memories") showMemories();
      else if (current && !detail.hidden) recordDetail(current);
      toast(arg === "en" ? "Switched to English" : "已切换为简体中文");
      return true;
    case "boardjump":
      page = "today";
      workflowStage = arg || "todo";
      mainFocusIndex = -1;
      render();
      return true;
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
    case "inboxproactive":
      inboxProactiveOnly = !inboxProactiveOnly;
      render();
      return true;
    case "inboxagent":
      inboxAgentFilter = arg || "all";
      render();
      return true;
    case "resetinbox":
      inboxKindFilter = "all";
      suggestionStateFilter = "all";
      inboxProactiveOnly = false;
      inboxAgentFilter = "all";
      render();
      return true;
    case "donefilter":
      doneTypeFilter = arg || "all";
      render();
      return true;
    case "doneactor":
      doneActorFilter = arg || "all";
      render();
      return true;
    case "resetdone":
      doneTypeFilter = "all";
      doneActorFilter = "all";
      render();
      return true;
    case "schedrunfilter":
      scheduleRunFilter = arg || "all";
      render();
      return true;
    case "schedstate":
      scheduleStateFilter = arg || "active";
      render();
      return true;
    case "schedmode":
      scheduleModeFilter = arg || "all";
      render();
      return true;
    case "libtier":
      libraryTierFilter = arg || "active";
      render();
      return true;
    case "schedule.daemon.refresh":
      await checkDaemonStatus();
      toast("已刷新本机心跳状态");
      return true;
    case "schedule.daemon.copy":
      await copyText(
        "workdeck schedule install-daemon --host HOST_TAG --with-sync",
        "已复制启动命令：workdeck schedule install-daemon --host HOST_TAG --with-sync",
      );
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
      const taskContext =
        !detail.hidden && sideView?.a === "show" ? current : undefined;
      const taskRecord = taskContext ? records.find((r) => r.id === taskContext) : null;
      const host = inAgentPanel
        ? $("#agent-host").value
        : taskRecord?.session_ref
          ? "session"
          : bound
            ? "linked"
            : defaultHost(arg);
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
      const label = hostDisplayName(result.host || host);
      toast(
        result.resumed
          ? result.copied
            ? `已回到 ${label} 原会话（上下文已复制到剪贴板）`
            : `已回到 ${label} 原会话`
          : result.copied
            ? `已打开 ${label}（上下文已同步复制到剪贴板）`
            : host === "linked"
              ? "已打开关联对话"
              : `已打开 ${label} 对话`,
      );
      return true;
    }
    case "skills":
      skillStates = await api("skills.status");
      showSkills();
      return true;
    case "install":
      skillStates = await api("skills.install", { title: arg, state: "data" });
      renderOverview();
      showSkills();
      toast(t("已安装到数据目录", "Installed to data dir"));
      return true;
    case "installroot":
      skillStates = await api("skills.install", { title: arg, state: "root" });
      renderOverview();
      showSkills();
      toast(t("已安装到工作区根目录", "Installed to workspace root"));
      return true;
    case "updateskill": {
      const [name, mode] = String(arg || "").split("|");
      skillStates = await api("skills.install", { title: name, state: mode || "update" });
      renderOverview();
      showSkills();
      toast(t("已更新到最新版", "Updated to latest version"));
      return true;
    }
    case "uninstallskill":
      skillStates = await api("skills.uninstall", { title: arg });
      renderOverview();
      showSkills();
      toast(t("已卸载 " + arg, "Uninstalled " + arg));
      return true;
    case "memories": {
      await loadMemories({ refreshTags: true });
      showMemories();
      return true;
    }
    case "memdomain":
      memoryDomainFilter = arg || "all";
      await loadMemories();
      showMemories();
      return true;
    case "membroken":
      memoryBrokenOnly = !memoryBrokenOnly;
      await loadMemories();
      showMemories();
      return true;
    case "mempreviewclose":
      memoryPreviewEpoch++;
      memoryPreview = { kind: "", title: "", body: "", items: [], doctor: null, loading: false, error: "" };
      updateMemoryPreview();
      return true;
    case "memshow": {
      const epoch = ++memoryPreviewEpoch;
      const existing = memoryLinks.find((m) => m.id === arg);
      memoryPreview = {
        kind: "show",
        title: existing ? `${existing.title || arg} (${existing.path || existing.url || ""})` : arg,
        body: "",
        items: [],
        doctor: null,
        loading: true,
        error: "",
      };
      updateMemoryPreview();
      try {
        const item = await api("memory.show", { id: arg });
        if (epoch !== memoryPreviewEpoch) return true;
        const meta = item?.link || {};
        memoryPreview = {
          kind: "show",
          title: `${meta.title || arg} (${meta.path || meta.url || ""})`,
          body: item?.body || t("（无内容或文件为空）", "(Empty)"),
          items: [],
          doctor: null,
          loading: false,
          error: "",
        };
      } catch (err) {
        if (epoch !== memoryPreviewEpoch) return true;
        memoryPreview = {
          kind: "show",
          title: existing?.title || arg,
          body: "",
          items: [],
          doctor: null,
          loading: false,
          error: err?.message || t("读取失败", "Failed to load"),
        };
      }
      updateMemoryPreview();
      return true;
    }
    case "meminbox": {
      const epoch = ++memoryPreviewEpoch;
      memoryPreview = {
        kind: "inbox",
        title: t("候选记忆暂存箱 (_inbox.md)", "Memory Staging Inbox (_inbox.md)"),
        body: "",
        items: [],
        doctor: null,
        loading: true,
        error: "",
      };
      updateMemoryPreview();
      try {
        const res = await api("memory.inbox");
        if (epoch !== memoryPreviewEpoch) return true;
        memoryInboxCount = Number(res?.inbox_count || 0);
        memoryPreview = {
          kind: "inbox",
          title: t("候选记忆暂存箱 (_inbox.md)", "Memory Staging Inbox (_inbox.md)"),
          body: res?.body || t("暂存箱为空", "Inbox is empty"),
          items: Array.isArray(res?.items) ? res.items : [],
          doctor: null,
          loading: false,
          error: "",
        };
      } catch (err) {
        if (epoch !== memoryPreviewEpoch) return true;
        memoryPreview = {
          kind: "inbox",
          title: t("候选记忆暂存箱 (_inbox.md)", "Memory Staging Inbox (_inbox.md)"),
          body: "",
          items: [],
          doctor: null,
          loading: false,
          error: err?.message || t("读取失败", "Failed to load"),
        };
      }
      updateMemoryPreview();
      return true;
    }
    case "mempromote": {
      const res = await api("memory.promote", { id: arg });
      memoryInboxCount = Number(res?.inbox_count || 0);
      memoryPreview = {
        kind: "inbox",
        title: t("候选记忆暂存箱 (_inbox.md)", "Memory Staging Inbox (_inbox.md)"),
        body: res?.body || t("暂存箱为空", "Inbox is empty"),
        items: Array.isArray(res?.items) ? res.items : [],
        doctor: null,
        loading: false,
        error: "",
      };
      await loadMemories({ refreshTags: true });
      showMemories();
      toast(t("已升格为记忆链接：" + (res?.id || arg), "Promoted to memory link: " + (res?.id || arg)));
      return true;
    }
    case "meminboxdrop": {
      const res = await api("memory.inbox.drop", { id: arg });
      memoryInboxCount = Number(res?.inbox_count || 0);
      memoryPreview = {
        kind: "inbox",
        title: t("候选记忆暂存箱 (_inbox.md)", "Memory Staging Inbox (_inbox.md)"),
        body: res?.body || t("暂存箱为空", "Inbox is empty"),
        items: Array.isArray(res?.items) ? res.items : [],
        doctor: null,
        loading: false,
        error: "",
      };
      showMemories();
      toast(t("已丢弃暂存条目：" + arg, "Dropped inbox item: " + arg));
      return true;
    }
    case "meminboxclear": {
      const res = await api("memory.inbox.clear");
      memoryInboxCount = 0;
      memoryPreview = {
        kind: "inbox",
        title: t("候选记忆暂存箱 (_inbox.md)", "Memory Staging Inbox (_inbox.md)"),
        body: res?.body || t("暂存箱为空", "Inbox is empty"),
        items: [],
        doctor: null,
        loading: false,
        error: "",
      };
      showMemories();
      toast(t("已清空暂存箱", "Cleared memory inbox"));
      return true;
    }
    case "memdoctor": {
      const epoch = ++memoryPreviewEpoch;
      memoryPreview = {
        kind: "doctor",
        title: t("记忆链接健康检查 (Doctor)", "Memory Doctor Diagnostics"),
        body: "",
        items: [],
        doctor: null,
        loading: true,
        error: "",
      };
      updateMemoryPreview();
      try {
        const res = await api("memory.doctor");
        if (epoch !== memoryPreviewEpoch) return true;
        memoryPreview = {
          kind: "doctor",
          title: t("记忆链接健康检查 (Doctor)", "Memory Doctor Diagnostics"),
          body: "",
          items: [],
          doctor: res,
          loading: false,
          error: "",
        };
      } catch (err) {
        if (epoch !== memoryPreviewEpoch) return true;
        memoryPreview = {
          kind: "doctor",
          title: t("记忆链接健康检查 (Doctor)", "Memory Doctor Diagnostics"),
          body: "",
          items: [],
          doctor: null,
          loading: false,
          error: err?.message || t("检查失败", "Doctor check failed"),
        };
      }
      updateMemoryPreview();
      return true;
    }
    case "memcopy": {
      const ids = [...memorySelected].join(",");
      const target = memoryDomainFilter === "all" ? "" : memoryDomainFilter;
      const res = await api("memory.assemble", { target, query: ids });
      const assembled = res?.text || "";
      if (!assembled) {
        toast(t("没有可装配的记忆内容（请先勾选链接或将 inject_mode 设为 always）", "No memory content to copy"));
        return true;
      }
      await copyText(assembled, t("已复制装配好的上下文，可直接粘贴给任意 AI", "Copied assembled context to clipboard"));
      return true;
    }
    case "memadd": {
      showEditor(
        t("添加记忆链接", "Add Memory Link"),
        field(t("标题", "Title"), "title") +
          `<label for="f-target">${esc(t("作用域 (Domain)", "Domain"))}</label><select id="f-target" name="target"><option value="global">global</option><option value="open-source">open-source</option><option value="personal">personal</option><option value="work">work</option></select>` +
          `<label for="f-state">${esc(t("注入模式 (Inject Mode)", "Inject Mode"))}</label><select id="f-state" name="state"><option value="on_demand">on_demand</option><option value="always">always</option><option value="manual">manual</option><option value="off">off</option></select>` +
          field(t("标签（逗号分隔，可选）", "Tags (comma-separated, optional)"), "tags", "text", "", false) +
          field(t("本地文件路径（支持 $WORKSPACE_ROOT/ 或 ~/，与链接二选一）", "Local Path ($WORKSPACE_ROOT/ or ~/)"), "path", "text", "", false) +
          field(t("外部文档链接（https://，可选）", "External URL (optional)"), "source_url", "url", "", false) +
          field(t("摘要说明（或 inline 内容）", "Summary or inline note"), "body", "area", "", false),
        async (f) => {
          const tags = String(f.tags || "")
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean);
          await api("memory.add", {
            title: f.title,
            target: f.target,
            state: f.state,
            tags,
            path: f.path,
            source_url: f.source_url,
            body: f.body,
          });
          await loadMemories({ refreshTags: true });
          showMemories();
          toast(t("已添加记忆链接（原文件保持只读）", "Added memory link"));
        },
        t("保存链接", "Save Link"),
      );
      return true;
    }
    case "memremove": {
      await api("memory.remove", { id: arg });
      memorySelected.delete(arg);
      await loadMemories({ refreshTags: true });
      showMemories();
      toast(t("已从登记表移除指针（原文件不受影响）", "Removed link pointer (original untouched)"));
      return true;
    }
    case "userguide":
      showUserGuide();
      return true;
    case "copyai":
      await copyText(aiOnboardingText(), "已复制 AI 接入指令，粘贴给你的 AI 即可");
      return true;
    case "seedExamples": {
      const res = await api("examples.seed");
      await refresh(true);
      if (!detail.hidden && sideView?.a === "userguide") showUserGuide();
      toast(res?.message || "已载入演示示例（星云笔记）");
      return true;
    }
    case "clearExamples": {
      const res = await api("examples.clear");
      await refresh(true);
      if (!detail.hidden && sideView?.a === "userguide") showUserGuide();
      toast(res?.message || "已清空演示示例，真实记录完好无损");
      return true;
    }
    case "syncinit": {
      const res = await api("sync", { state: "init" });
      await checkSyncStatus();
      syncProgress = {
        running: false,
        step: "",
        percent: 100,
        detail: "已初始化本地同步结构与校验钩子，绑定远端后即可一键同步",
        error: "",
      };
      renderOverview();
      toast(res?.message || "已原地开启同步结构，不影响任何已有记录");
      return true;
    }
    case "sync": {
      if (syncProgress.running) return true;
      const preview = await api("sync", { state: "preview" });
      if (!window.confirm(t("整批同步将提交协议文件并发送全部待推提交。请核对后确认。", "Commit workspace files and push all pending commits?") + "\n\n" + preview.preview)) return true;
      syncProgress = {
        running: true,
        step: "1/3 扫描工作区变更与附件体积…",
        percent: 25,
        detail: "",
        error: "",
      };
      renderOverview();
      try {
        await new Promise((r) => setTimeout(r, 140));
        syncProgress = {
          ...syncProgress,
          step: "2/3 提交本地记录、拉取并推送远端…",
          percent: 62,
        };
        renderOverview();
        const res = await api("sync", { state: arg || "auto", ticket: preview.token });
        syncProgress = {
          ...syncProgress,
          step: "3/3 校验并刷新工作区视图…",
          percent: 90,
        };
        renderOverview();
        await Promise.all([refresh(true), checkSyncStatus()]);
        const ops = [];
        if (res?.committed) ops.push("已提交：" + (res.summary || "工作区变更"));
        else ops.push("无本地新变更");
        if (res?.pulled) ops.push("已拉取远端");
        if (res?.pushed) ops.push("已推送远端");
        if (Array.isArray(res?.skipped_attachments) && res.skipped_attachments.length)
          ops.push(`跳过 ${res.skipped_attachments.length} 个超大/视频附件`);
        const now = new Date().toLocaleTimeString("zh-CN", { hour12: false });
        const summary = ops.join(" · ");
        syncProgress = {
          running: false,
          step: "",
          percent: 100,
          detail: now + " · " + (res?.message || summary),
          error: "",
        };
        renderOverview();
        toast(res?.message || summary);
      } catch (err) {
        syncProgress = {
          running: false,
          step: "",
          percent: 0,
          detail: "",
          error: err?.message || "同步失败",
        };
        renderOverview();
        throw err;
      }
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
  if (e.target.id === "memory-search-input") {
    memorySearchQuery = e.target.value;
    loadMemories().then(() => updateMemoryList()).catch(fail);
  }
});
document.addEventListener("change", async (e) => {
  if (e.target.id === "capture-kind") captureKind = e.target.value;
  if (e.target.id === "memory-tag-filter") {
    memoryTagFilter = e.target.value;
    try {
      await loadMemories();
      updateMemoryList();
    } catch (err) {
      fail(err);
    }
  }
  if (e.target.dataset?.memCheck) {
    const id = e.target.dataset.memCheck;
    if (e.target.checked) memorySelected.add(id);
    else memorySelected.delete(id);
  }
  if (e.target.dataset?.memMode) {
    const id = e.target.dataset.memMode;
    const mode = e.target.value;
    try {
      await api("memory.set", { id, state: mode });
      await loadMemories();
      updateMemoryList();
      toast(t(`已将 ${id} 切换为 ${mode}`, `Set ${id} to ${mode}`));
    } catch (err) {
      fail(err);
    }
  }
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
    const info = await api("sync", { state: "info" });
    const st = info.sync || {};
    const parts = [info.branch, (st.dirty || 0) + " 未提交"];
    if (info.has_upstream) {
      parts.push("↑" + (st.ahead || 0) + " ↓" + (st.behind || 0));
      if (st.ahead && st.behind) parts.push("已分叉");
      if (st.check_failed) parts.push("远端状态未知");
      parts.push(st.last_checked ? "上次联网 " + st.last_checked : "仅本地缓存");
      if (st.last_push_error) parts.push("发送失败，请检查待推提交");
    } else parts.push("无上游");
    syncState = { available: info.git, label: parts.filter(Boolean).join(" · ") };
  } catch {
    syncState = { available: true, label: "同步状态未知，请检查工作区" };
  }
  renderOverview();
}
async function checkDaemonStatus() {
  try {
    daemonStatus = await api("schedule.daemon-status");
  } catch {
    daemonStatus = null;
  }
  if (page === "schedules" && editor.hidden) render();
}
function initRailResizer() {
  const handle = $("#rail-resizer");
  if (!handle) return;
  const rootStyle = document.documentElement.style;
  const savedNormal = Number(localStorage.getItem("workdeck.railWidth"));
  const savedRead = Number(localStorage.getItem("workdeck.railReadWidth"));
  if (savedNormal >= 220 && savedNormal <= 900) rootStyle.setProperty("--rail-width", `${savedNormal}px`);
  if (savedRead >= 280 && savedRead <= 1100) rootStyle.setProperty("--rail-read-width", `${savedRead}px`);
  let active = false;
  handle.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    active = true;
    handle.classList.add("dragging");
    document.body.classList.add("resizing");
    handle.setPointerCapture(e.pointerId);
    e.preventDefault();
  });
  handle.addEventListener("pointermove", (e) => {
    if (!active) return;
    const reading = document.body.classList.contains("reading");
    const minRail = reading ? 300 : 230;
    const maxRail = Math.max(minRail, Math.min(window.innerWidth - 320, Math.round(window.innerWidth * 0.72)));
    const width = Math.round(Math.min(maxRail, Math.max(minRail, window.innerWidth - e.clientX)));
    rootStyle.setProperty(reading ? "--rail-read-width" : "--rail-width", `${width}px`);
  });
  const finish = (e) => {
    if (!active) return;
    active = false;
    handle.classList.remove("dragging");
    document.body.classList.remove("resizing");
    if (e && handle.hasPointerCapture(e.pointerId)) handle.releasePointerCapture(e.pointerId);
    const reading = document.body.classList.contains("reading");
    const val = parseInt(rootStyle.getPropertyValue(reading ? "--rail-read-width" : "--rail-width"), 10);
    if (Number.isFinite(val)) {
      localStorage.setItem(reading ? "workdeck.railReadWidth" : "workdeck.railWidth", String(val));
    }
  };
  handle.addEventListener("pointerup", finish);
  handle.addEventListener("pointercancel", finish);
  handle.addEventListener("dblclick", () => {
    const reading = document.body.classList.contains("reading");
    rootStyle.removeProperty(reading ? "--rail-read-width" : "--rail-width");
    localStorage.removeItem(reading ? "workdeck.railReadWidth" : "workdeck.railWidth");
    toast("已恢复默认分栏宽度");
  });
}
async function boot() {
  updateChromeI18n();
  try {
    if (!nativePanel) {
      initRailResizer();
      [catalog, skillStates] = await Promise.all([api("catalog"), api("skills.status")]);
      await refresh(true);
      checkSyncStatus();
      checkDaemonStatus();
      return;
    }
    const args = new URLSearchParams(location.search), action = args.get("panel"), id = args.get("arg") || "";
    if (["editproduct", "repo"].includes(action)) {
      const [directory, brief] = await Promise.all([api("catalog"), api("brief")]);
      catalog = directory;
      records = brief.records;
    } else if (action === "bindagent" || action === "registeragent") {
      records = (await api("brief")).records;
    } else if (["reopen", "delegate", "edit", "reclaim", "quickverify", "schedule.edit"].includes(action)) {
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
