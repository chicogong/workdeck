"use strict";
const names = { board: "大盘", today: "工作台", schedules: "周期任务", products: "产品", resources: "资料库" };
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
  scheduleStateFilter = "active",
  scheduleModeFilter = "all",
  daemonStatus = null;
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
  const syncBtn = syncProgress.running
    ? `<button type="button" class="secondary small" disabled>同步中…</button>`
    : btn(syncProgress.error ? "重试同步" : "一键同步", "sync", "auto", "secondary small");
  const syncProgressHtml = syncProgress.running
    ? `<div class="sync-progress" role="progressbar" aria-valuenow="${syncProgress.percent}" aria-valuemin="0" aria-valuemax="100"><div class="sync-track"><i class="sync-bar" style="width:${syncProgress.percent}%"></i></div><small class="sync-step">${esc(syncProgress.step)}</small></div>`
    : syncProgress.error
      ? `<div class="sync-detail is-error">同步失败：${esc(syncProgress.error)}</div>`
      : syncProgress.detail
        ? `<div class="sync-detail">${esc(syncProgress.detail)}</div>`
        : "";
  const syncBlock =
    syncState?.available === false
      ? `<div class="sync-card"><div class="sync-head"><span>当前仅本机保存</span>${btn("原地开启同步", "syncinit", "", "secondary small")}</div><div class="sync-detail">可随时升级为独立 Git 同步目录，只补不盖，绝不影响已有记录。</div><div class="sync-actions">${btn("复制给 AI 帮我配", "copyai", "", "text-btn")}<a class="text-btn" href="https://github.com/chicogong/workdeck-workspace-template" target="_blank" rel="noreferrer noopener">工作区模板 ↗</a></div></div>`
      : `<div class="sync-card"><div class="sync-head"><span>${esc(syncState?.label || "Git 远端同步")}</span>${syncBtn}</div>${syncProgressHtml}</div>`;
  const quickGuide = `<div class="guide-card"><div class="sync-actions">${btn("使用指南", "userguide", "", "secondary small")}${btn("复制 AI 接入指令", "copyai", "", "text-btn")}</div></div>`;
  $("#overview").innerHTML =
    `<div class="lead-card"><div class="person-title"><span class="avatar-wrap">${avatar("主", true)}<i class="status-dot online" aria-hidden="true"></i></span><div><h3>WorkDeck Bot</h3><small>工作区指挥官 · 在线</small></div>${btn("设置", "agent", "coordinator", "text-btn")}</div><button type="button" class="lead-button" data-act="chat" data-arg="coordinator">发起对话 ↗ <kbd class="kbd-pill">⌘J</kbd></button></div>` +
    region("工作区同步", syncBlock) +
    region("上手与 AI 接入", quickGuide) +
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
  if (r.id.startsWith("TASK-")) return states[r.state] || "任务";
  return "记录";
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
    const ownerTag = !doneBy && r.owner ? `已领: ${r.owner}` : "";
    const meta = [tag, r.schedule_id ? "↻ 周期" : "", doneBy || ownerTag || sourceActor(r), r.doc ? "关联文档" : "", relTime(r.created)]
      .filter(Boolean)
      .join(" · ");
    return `<div data-todo="${esc(r.id)}" draggable="${r.state === "todo"}" class="todo-line ${r.state === "completed" ? "finished" : ""}"><button class="check" role="checkbox" aria-checked="${r.state === "completed"}" aria-label="${esc(title)}" data-act="toggle" data-arg="${esc(r.id)}">${r.state === "completed" ? "✓" : ""}</button><button type="button" class="grow todo-open" data-act="show" data-arg="${esc(r.id)}"><span>${freshBadge(r)}${esc(title)}</span>${meta ? `<small>${esc(meta)}</small>` : ""}</button>${priority(prio)}${meta ? "" : "<small>个人</small>"}</div>`;
  }
  return `<button class="todo-line" data-act="show" data-arg="${esc(r.id)}"><i class="task-symbol ${esc(r.state)}"></i>${freshBadge(r)}${priority(r.priority)}${kindBadge(r.kind)}<span class="grow">${esc(r.title)}<small>${esc([r.product, r.schedule_id ? "↻ 周期" : "", completedActor(r) ? "✓ " + completedActor(r) : r.owner || r.assignee, relTime(r.updated || r.created)].filter(Boolean).join(" · "))}</small></span>${decisionBadge(r)}${pill(r.state)}</button>`;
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

  const kpis = `<div class="board-kpis" role="region" aria-label="全局状态总览">
    <button type="button" class="kpi-card ${doingTasks.length ? "is-live" : ""}" data-act="boardjump" data-arg="active">
      <span class="kpi-label"><i></i>运行中</span>
      <strong class="kpi-value">${doingTasks.length}</strong>
      <small>${activeAgents.length ? `${activeAgents.length} 个 Agent 正在推进` : "当前无进行中任务"}</small>
    </button>
    <button type="button" class="kpi-card ${needHumanCount ? "is-alert" : "is-ok"}" data-act="boardjump" data-arg="confirm">
      <span class="kpi-label">待我拍板 / 验收</span>
      <strong class="kpi-value">${needHumanCount}</strong>
      <small>${needHumanCount ? `${waitingTasks.length} 项任务 · ${pendingSugs.length} 条新建议` : "全部已清空"}</small>
    </button>
    <button type="button" class="kpi-card" data-act="boardjump" data-arg="todo">
      <span class="kpi-label">活跃待办</span>
      <strong class="kpi-value">${openTodos.length}</strong>
      <small>其中 P0/P1 重点 ${p01Todos.length} 项</small>
    </button>
    <button type="button" class="kpi-card ${fresh24.length ? "is-fresh" : ""}" data-act="boardjump" data-arg="inbox">
      <span class="kpi-label">24h 新接入</span>
      <strong class="kpi-value">${fresh24.length}</strong>
      <small>${fresh24.length ? "刚由 Agent 或本机写入" : "近 24 小时暂无新增"}</small>
    </button>
  </div>`;

  const recentItems = allWork
    .filter((r) => !["canceled"].includes(r.state))
    .sort((a, b) => (b.created || "").localeCompare(a.created || ""))
    .slice(0, 10);
  const freshFeed = recentItems.length
    ? `<div class="board-feed">${recentItems
        .map((r) => {
          const { prio, tag, title } = parseBracketMeta(r);
          const who = r.reporter || sourceActor(r) || r.owner || "human";
          const done = ["done", "completed"].includes(r.state);
          return `<button type="button" class="feed-row ${done ? "is-done" : ""}" data-act="show" data-arg="${esc(r.id)}">
            <span class="feed-left">${freshBadge(r)}<span class="feed-kind">${esc(recordKindLabel(r))}</span><strong class="feed-title">${esc(title || r.title)}</strong></span>
            <span class="feed-meta">${tag ? `<span class="feed-tag">${esc(tag)}</span>` : ""}${priority(prio)}<span class="feed-actor">${esc(who)}</span><time class="feed-time" title="${esc(stamp(r.created))}">${esc(relTime(r.created))}</time></span>
          </button>`;
        })
        .join("")}</div>`
    : quiet("暂无近期动态");

  const humanQueue = needHumanCount
    ? `<div class="board-stack">${waitingTasks.slice(0, 4).map((r) => {
        const { title } = parseBracketMeta(r);
        return `<button type="button" class="entry" data-act="show" data-arg="${esc(r.id)}"><span class="entry-mark">●</span>${freshBadge(r)}${priority(r.priority)}<span class="grow"><strong>${esc(title)}</strong><small>${esc([states[r.state], r.product, relTime(r.updated)].filter(Boolean).join(" · "))}</small></span><span class="arrow">›</span></button>`;
      }).join("")}${pendingSugs.slice(0, 4).map((r) => ideaRow(r)).join("")}</div>`
    : '<div class="empty empty-ok">✓ 暂无需要人工拍板或验收的事项，安心观测即可</div>';

  const prodStats = new Map();
  for (const r of allWork) {
    if (r.state === "canceled") continue;
    const { tag } = parseBracketMeta(r);
    const name = (tag || r.product || "未归类").trim();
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
      return `<div class="prod-bar-row"><div class="prod-bar-head"><strong>${esc(p.name)}${p.fresh ? ` <span class="badge-new">+${p.fresh}新</span>` : ""}</strong><small>待推进 ${open} · 已完成 ${p.done}/${p.total} (${pct}%)</small></div><div class="prod-track"><i style="width:${pct}%"></i></div></div>`;
    })
    .join("") || quiet("暂无产品进度数据");

  const liveAgents = agentActivity().slice(0, 6);
  const agentPulse = liveAgents.length
    ? liveAgents
        .map((a) => {
          const busy = a.ongoing.length > 0;
          const last = a.events[0];
          const desc = busy
            ? `正在执行 · ${a.ongoing[0].title}`
            : last
              ? `${eventNames[last.action] || last.action} · ${last.task.title}`
              : "待命中";
          return `<button type="button" class="entry" data-act="agent" data-arg="${esc(a.name)}"><span class="status-dot ${busy ? "busy" : "idle"}" style="position:static;flex:none"></span><span class="grow"><strong>${esc(a.name)}</strong><small>${esc(desc)}${last ? " · " + relTime(last.at) : ""}</small></span><span class="arrow">›</span></button>`;
        })
        .join("")
    : quiet("暂无活跃 Agent 记录");

  const activeSchedules = schedules().filter((r) => r.state === "active");
  const schedSummary = activeSchedules.length
    ? `<div class="board-feed">${(schedulesDue.length ? schedulesDue : activeSchedules.slice(0, 4))
        .slice(0, 4)
        .map((s) => {
          const rec = records.find((x) => x.id === s.id) || s;
          const isOverdue = Boolean(s.overdue || schedulesDue.some((d) => d.id === rec.id));
          return `<button type="button" class="feed-row" data-act="show" data-arg="${esc(rec.id)}">
            <span class="feed-left">${isOverdue ? '<span class="pill sched-overdue">已到期</span>' : scheduleModeBadge(rec.schedule_mode)}<strong class="feed-title">${esc(rec.title)}</strong></span>
            <span class="feed-meta"><span class="feed-tag">${esc(rec.schedule_spec || "")}</span><time class="feed-time">${esc(rec.next_run_at ? stamp(rec.next_run_at) : "待完成顺延")}</time></span>
          </button>`;
        })
        .join("")}</div>`
    : quiet("暂无启用中的周期任务，可在「周期任务」页新建固定或顺延计划");

  const exampleToggle = hasExamples
    ? btn("清空示例", "clearExamples", "", "secondary small")
    : btn("体验示例", "seedExamples", "", "secondary small");
  return (
    heading(
      "全局大盘",
      `<div class="head-buttons">${deliveryWeek()}${btn("使用指南", "userguide", "", "secondary small")}${exampleToggle}</div>`,
      "只读观测视图 · 聚焦最新接入、运行进度与最后一公里验收",
    ) +
    exampleBanner +
    kpis +
    region("刚接入动态", freshFeed, `<small>按创建时间倒序 · 最近 ${recentItems.length} 项</small>`) +
    region(
      "周期性任务",
      schedSummary,
      `<div class="head-buttons"><small>${activeSchedules.length} 项启用 · ${schedulesDue.length} 项到期</small>${schedulesDue.length ? btn("立即触发到期", "schedule.tick", "", "primary small") : ""}${btn("管理周期 ›", "nav", "schedules", "text-btn")}</div>`,
    ) +
    region("待我最后一步验收 / 拍板", humanQueue, `<small>${needHumanCount} 项需关注</small>`) +
    `<div class="board-grid">` +
    region("Agent 运行态", agentPulse) +
    region("各产品进度", `<div class="prod-bars">${prodBars}</div>`) +
    `</div>`
  );
}
function scheduleRow(r) {
  const isDue = schedulesDue.some((d) => d.id === r.id);
  const targetLabel = r.schedule_target === "task" ? "任务" : "待办";
  const nextLabel = r.next_run_at
    ? (isDue ? "已到期 · " : "下次 ") + stamp(r.next_run_at)
    : r.active_instance_id
      ? "等待当前实例完成"
      : "待触发";
  const meta = [
    r.schedule_spec,
    `派生:${targetLabel}`,
    r.product,
    r.host_tag && r.host_tag !== "any" ? `设备:${r.host_tag}` : "",
    nextLabel,
  ]
    .filter(Boolean)
    .join(" · ");
  return `<button type="button" class="entry" data-act="show" data-arg="${esc(r.id)}"><span class="entry-mark">↻</span>${isDue ? '<span class="pill sched-overdue">已到期</span>' : ""}${scheduleModeBadge(r.schedule_mode)}<span class="grow"><strong>${esc(r.title)}</strong><small>${esc(meta)}</small></span>${priority(r.priority)}${pill(r.state)}<span class="arrow">›</span></button>`;
}
function schedulesPage() {
  const all = schedules();
  const stateTabs = [
    ["active", "启用中"],
    ["all", "全部"],
    ["paused", "已暂停"],
    ["archived", "已归档"],
  ]
    .map(
      ([v, label]) =>
        `<button type="button" class="subfilter-chip ${scheduleStateFilter === v ? "active" : ""}" data-act="schedstate" data-arg="${v}">${label}</button>`,
    )
    .join("");
  const modeTabs = [
    ["all", "全部模式"],
    ["fixed", "固定日历"],
    ["after_completion", "完成后顺延"],
    ["flexible", "弹性周期"],
  ]
    .map(
      ([v, label]) =>
        `<button type="button" class="subfilter-chip ${scheduleModeFilter === v ? "active" : ""}" data-act="schedmode" data-arg="${v}">${label}</button>`,
    )
    .join("");
  let list = all;
  if (scheduleStateFilter !== "all") {
    list = list.filter((r) => r.state === scheduleStateFilter);
  }
  if (scheduleModeFilter !== "all") {
    list = list.filter((r) => r.schedule_mode === scheduleModeFilter);
  }
  list = list.slice().sort((a, b) => {
    const aDue = schedulesDue.some((d) => d.id === a.id) ? 0 : 1;
    const bDue = schedulesDue.some((d) => d.id === b.id) ? 0 : 1;
    if (aDue !== bDue) return aDue - bDue;
    return (a.next_run_at || "9999").localeCompare(b.next_run_at || "9999") || a.id.localeCompare(b.id);
  });
  const daemonOk = Boolean(daemonStatus?.loaded);
  const daemonText = daemonStatus
    ? daemonOk
      ? `本机单心跳已运行（${daemonStatus.label || "com.aimake.workdeck.tick"}）`
      : daemonStatus.installed
        ? "LaunchAgent 已写入但尚未加载"
        : "尚未启用本机后台心跳（任意 AI 与手动触发仍可随时使用）"
    : "本机 macOS 单心跳状态（com.aimake.workdeck.tick）";
  const daemonCard = `<div class="daemon-bar ${daemonOk ? "is-ok" : ""}"><div class="grow"><strong>${esc(daemonText)}</strong><small>所有周期模板存于 .workdeck/schedules/ 随 Git 跨电脑同步；换电脑只需运行一次 <code>workdeck schedule install-daemon</code>。</small></div><div class="head-buttons">${btn("复制启用命令", "schedule.daemon.copy", "", "secondary small")}${btn("刷新状态", "schedule.daemon.refresh", "", "text-btn")}</div></div>`;
  const filterBar = `<div class="subfilter-bar">${stateTabs}<span class="subfilter-sep">|</span>${modeTabs}</div>`;
  const rowsHtml = list.length
    ? list.map(scheduleRow).join("")
    : quiet(
        all.length
          ? "当前筛选条件下没有周期任务"
          : "还没有周期任务，点击右上角「＋ 新建周期」创建固定日历、完成后顺延或弹性周期模板",
      );
  return (
    heading(
      "周期任务",
      `<div class="head-buttons">${btn("检查到期 (Tick)", "schedule.tick", "", "secondary small")}${btn("＋ 新建周期", "newschedule", "", "primary small")}</div>`,
      "Git 同步的跨设备周期模板 · 任意 AI 可通过 CLI / MCP 查看与触发",
    ) +
    daemonCard +
    region(
      "周期模板",
      filterBar + rowsHtml,
      `<small>${list.length} 项 · ${schedulesDue.length} 项已到期</small>`,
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
      `<div class="section"><label for="agent-note">消息</label><textarea id="agent-note" placeholder="讨论什么？"></textarea><label for="agent-host">对话宿主</label><select id="agent-host">${[...(bound?.url ? [["linked", "已关联对话"]] : []), ["codex", "Codex 桌面端"], ["orca", "Orca Worktree"], ["t3code", "T3 Code"], ["claude", "Claude"], ["chatgpt", "ChatGPT"], ["gemini", "Gemini"]].map(([key, label]) => `<option value="${key}" ${key === host ? "selected" : ""}>${label}</option>`).join("")}</select><div class="actions">${btn("打开对话 ↗", "chat", name, "primary")}${btn("关联对话", "bindagent", name, "text-btn")}</div></div>` +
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
    case "schedstate":
      scheduleStateFilter = arg || "active";
      render();
      return true;
    case "schedmode":
      scheduleModeFilter = arg || "all";
      render();
      return true;
    case "schedule.daemon.refresh":
      await checkDaemonStatus();
      toast("已刷新本机心跳状态");
      return true;
    case "schedule.daemon.copy":
      await copyText(
        "workdeck schedule install-daemon",
        "已复制启动命令：workdeck schedule install-daemon",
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
        const res = await api("sync", { state: arg || "auto" });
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
          detail: `${now} 完成 · ${summary}`,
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
async function checkDaemonStatus() {
  try {
    daemonStatus = await api("schedule.daemon-status");
  } catch {
    daemonStatus = null;
  }
  if (page === "schedules") render();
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
