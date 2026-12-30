"use strict";
const nativePanel = Boolean(
  window.webkit?.messageHandlers?.workdeckPanel &&
    new URLSearchParams(location.search).has("panel"),
);
document.documentElement.classList.toggle("native-panel", nativePanel);
const $ = (s, root = document) => root.querySelector(s);
const states = {
  todo: "个人待办",
  completed: "已完成",
  canceled: "已取消",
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
  active: "启用中",
  paused: "已暂停",
  archived: "已归档",
  open: "待处理",
  snoozed: "已静默",
  resolved: "已解决",
  promoted: "已升级",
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
  "auto-done": "免验完成",
  accept: "验收通过",
  cancel: "取消任务",
  block: "登记阻塞",
  reopen: "退回修改",
  release: "释放任务",
  organize: "整理想法",
  link: "关联想法",
  update: "调整安排",
  "todo.set": "更新状态",
  "todo.update": "更新待办",
  "inbox.adopt": "采纳建议",
  "inbox.decline": "不采纳建议",
  "schedule.add": "新建周期",
  "schedule.update": "调整周期",
  "schedule.set": "变更周期状态",
  "schedule.tick": "触发周期实例",
  "schedule.run": "立即运行周期",
  "schedule.complete": "周期实例闭环",
  "schedule.skip": "跳过过期窗口",
  "schedule.reconcile": "校准周期状态",
  "notice.open": "触发信号",
  "notice.seen": "复现信号",
  "notice.snooze": "静默信号",
  "notice.resolve": "解决信号",
  "notice.dismiss": "忽略信号",
  "notice.promote": "升级为待办",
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
  schedulesDue = [],
  openNotices = [],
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
    if (res.status === 401 || res.status === 403) {
      throw Error(
        !secret
          ? "缺少会话 token：请使用 workdeck serve 输出的带 #token 链接重新打开"
          : "会话 token 已失效：请使用当前 workdeck serve 输出的带 #token 链接重新打开",
      );
    }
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
      "inbox.adopt",
      "inbox.decline",
      "delegate",
      "reopen",
      "reclaim",
      "schedule.add",
      "schedule.update",
      "schedule.set",
      "schedule.tick",
      "schedule.run",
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
  suggestion: "建议",
};
const suggestionStateLabels = {
  pending: "待看",
  adopted: "已采纳",
  declined: "未采纳",
};
const kindBadge = (k) =>
  k && kindLabels[k]
    ? `<span class="kind-pill kind-${esc(k)}">${esc(kindLabels[k])}</span>`
    : "";
const suggestionStateBadge = (r) =>
  r?.kind === "suggestion" && r.suggestion_state && suggestionStateLabels[r.suggestion_state]
    ? `<span class="pill sug-${esc(r.suggestion_state)}">${esc(suggestionStateLabels[r.suggestion_state])}</span>`
    : "";
const discoveryModeLabels = { proactive: "✦ 主动发现", reactive: "被动触发", user: "用户提出" };
const discoveryModeBadge = (r) =>
  r?.discovery_mode && discoveryModeLabels[r.discovery_mode]
    ? `<span class="pill ${r.discovery_mode === "proactive" ? "sug-adopted" : ""}">${esc(discoveryModeLabels[r.discovery_mode])}</span>`
    : "";
const suggestedSummary = (r) =>
  [r?.suggested_harness, r?.suggested_model, r?.suggested_bot].filter(Boolean).join(" / ");
const suggestedSection = (r) => {
  const parts = [
    r?.suggested_harness ? `Harness: ${r.suggested_harness}` : "",
    r?.suggested_model ? `模型: ${r.suggested_model}` : "",
    r?.suggested_bot ? `Bot: ${r.suggested_bot}` : "",
  ].filter(Boolean);
  const modeBadge = discoveryModeBadge(r);
  if (!parts.length && !r?.suggest_reason && !modeBadge) return "";
  return `<div class="suggested-box"><div class="suggested-head"><strong>路由与来源</strong>${modeBadge}<small>建议分工仅供参考，不限制领取</small></div>${parts.length ? `<div class="suggested-tags">${parts.map((p) => `<span class="pill">${esc(p)}</span>`).join("")}</div>` : ""}${r?.suggest_reason ? `<p class="sub">${esc(r.suggest_reason)}</p>` : ""}</div>`;
};
const decisionBadge = (r) =>
  r?.need_decision
    ? '<span class="pill urgent-pill">需拍板</span>'
    : "";
const stateLabel = (state) => {
  const en = {
    todo: "TODO",
    completed: "Completed",
    canceled: "Canceled",
    inbox: "Inbox",
    organized: "Organized",
    backlog: "Backlog",
    ready: "Ready",
    doing: "In Progress",
    review: "Plan Review",
    verify: "Verify",
    blocked: "Blocked",
    done: "Done",
    product: "Product",
    resource: "Resource",
    active: "Active",
    paused: "Paused",
    archived: "Archived",
    open: "Open",
    snoozed: "Snoozed",
    resolved: "Resolved",
    promoted: "Promoted",
  };
  return getLang() === "en" ? en[state] || state : states[state] || state;
};
const scheduleModeLabel = (m) => {
  const map =
    getLang() === "en"
      ? { fixed: "Fixed", after_completion: "After Done", flexible: "Flexible" }
      : { fixed: "固定日历", after_completion: "完成后顺延", flexible: "弹性周期" };
  return map[m] || m || "";
};
const scheduleModeBadge = (m) =>
  m && scheduleModeLabel(m)
    ? `<span class="kind-pill sched-mode-${esc(m)}">${esc(scheduleModeLabel(m))}</span>`
    : "";
const scheduleRuntime = (r) => {
  const inst = r?.active_instance_id
    ? records.find((x) => x.id === r.active_instance_id)
    : null;
  const open = Boolean(inst && !["completed", "canceled", "done"].includes(inst.state));
  const agent = open ? inst.owner || inst.assignee || "" : "";
  const isExecuting = Boolean(
    open &&
      (["doing", "review", "verify"].includes(inst.state) ||
        (inst.id.startsWith("TODO-") && Boolean(inst.owner))),
  );
  let badgeHtml = "";
  let statusText = t("未运行 · 等待下次触发", "Idle · waiting for next run");
  if (open && agent) {
    if (isExecuting) {
      badgeHtml = `<span class="pill sched-running"><i></i>${esc(t("运行中 · ", "Running · ") + agent)}</span>`;
      statusText = t(`运行中（Agent: ${agent}）`, `Running (Agent: ${agent})`);
    } else {
      badgeHtml = `<span class="pill sched-claimed">${esc(t("Agent 认领 · ", "Claimed · ") + agent)}</span>`;
      statusText = t(`已认领（Agent: ${agent}）`, `Claimed (Agent: ${agent})`);
    }
  } else if (open) {
    const lbl = inst.id.startsWith("TASK-")
      ? t("运行中 · 待认领", "Open · Unclaimed")
      : t("运行中 · 待办", "Open TODO");
    badgeHtml = `<span class="pill sched-open">${esc(lbl)}</span>`;
    statusText = lbl;
  } else if (r?.state === "active") {
    badgeHtml = `<span class="pill sched-idle">${esc(t("未运行", "Idle"))}</span>`;
  } else if (r?.state === "paused") {
    statusText = t("已暂停", "Paused");
  } else if (r?.state === "archived") {
    statusText = t("已归档", "Archived");
  }
  return { open, isExecuting, agent, inst: open ? inst : null, badgeHtml, statusText };
};
const pill = (state) =>
  `<span class="pill ${esc(state)}">${esc(stateLabel(state))}</span>`;
const priority = (p) =>
  p ? `<span class="prio ${esc(p)}">${esc(p)}</span>` : "";
const tasks = () => records.filter((r) => r.id.startsWith("TASK-"));
const schedules = () => records.filter((r) => r.id.startsWith("SCHED-"));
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
function completedActor(r) {
  if (!["completed", "done"].includes(r?.state)) return "";
  const hist = r.history || [];
  for (let i = hist.length - 1; i >= 0; i--) {
    const h = hist[i];
    if (
      h.actor &&
      (h.action === "accept" ||
        h.action === "complete" ||
        (h.action === "todo.set" && String(h.note || "").startsWith("completed")))
    ) {
      return h.actor;
    }
  }
  return r.reportBy || hist[hist.length - 1]?.actor || "";
}
function rows(items, empty = "这里还没有记录") {
  return items.length
    ? items
        .map((r) => {
          const { prio, tag, title } = parseBracketMeta(r);
          const doneBy = completedActor(r) ? `✓ ${completedActor(r)}` : "";
          const sug = suggestedSummary(r);
          return `<button class="row" data-act="show" data-arg="${esc(r.id)}">${priority(prio)}${kindBadge(r.kind)}<span class="grow"><span class="title">${esc(title)}</span><small class="meta line">${esc([tag, doneBy || r.owner || r.assignee, !doneBy && r.reporter ? "提报:" + r.reporter : "", sug ? "建议:" + sug : "", stamp(r.updated)].filter(Boolean).join(" · "))}</small></span>${suggestionStateBadge(r)}${decisionBadge(r)}${pill(r.state)}</button>`;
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
  schedulesDue = Array.isArray(data.schedules_due) ? data.schedules_due : [];
  openNotices = Array.isArray(data.open_notices) ? data.open_notices : [];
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
  `<div class="modal-head"><div><small>${esc(sub)}</small><h2>${esc(title)}</h2></div><div class="head-buttons">${sideTrail.length ? btn(t("返回", "Back"), "back", "", "close") : ""}${btn(t("关闭", "Close"), "close", "", "close")}</div></div>`;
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
  const doneBy = completedActor(r) ? `✓ ${completedActor(r)}` : "";
  let body =
    modalHead(title, r.id) +
    `<div class="actions">${pill(r.state)} ${suggestionStateBadge(r)} ${decisionBadge(r)} ${priority(prio)} ${kindBadge(r.kind)} <small>${esc([tag, doneBy || r.owner || r.assignee].filter(Boolean).join(" · "))}</small></div>`;
  if (metaParts.length || r.issue_url || (r.id.startsWith("IDEA-") && r.url)) {
    body += `<div class="meta-strip">${metaParts.map((m) => `<span>${esc(m)}</span>`).join("")}${r.issue_url ? link("关联 Issue", r.issue_url) : ""}${r.id.startsWith("IDEA-") && r.url ? link("来源链接", r.url) : ""}</div>`;
  }
  if (r.id.startsWith("IDEA-")) {
    const isSug = r.kind === "suggestion";
    body +=
      suggestedSection(r) +
      (r.decision_reason ? `<div class="section"><h3>决策说明</h3><div class="bodytext">${esc(r.decision_reason)}</div></div>` : "") +
      markdownSection(isSug ? "建议原文" : "原始想法", r.body) +
      `<div class="actions">${isSug ? btn("采纳为待办", "adopt.todo", id, "primary") + btn("采纳为任务", "adopt.task", id) + btn("不采纳", "decline.suggestion", id) : btn("与主 Agent 对话 ↗", "chat", "coordinator", "primary")}${btn("整理为任务", "triage", id)}${isSug ? btn("与主 Agent 对话 ↗", "chat", "coordinator") : ""}</div>`;
    if (r.converted_to?.length) {
      const convChips = r.converted_to
        .map((cid) => btn(records.find((y) => y.id === cid)?.title || cid, "show", cid, "chip"))
        .join("");
      body += `<div class="section"><h3>已转化记录</h3><div class="actions">${convChips}</div></div>`;
    }
    body += panel(
      "关联任务",
      rows(
        tasks().filter((t) => t.source?.includes(id)),
        "整理后选中的任务会关联到这条原文。",
      ),
    );
  } else if (r.id.startsWith("SCHED-")) {
    const rt = scheduleRuntime(r);
    const modeText = scheduleModeLabel(r.schedule_mode) || t("固定日历", "Fixed");
    const targetText = r.schedule_target === "task" ? t("Agent 任务", "Agent Task") : t("个人待办", "Personal TODO");
    const missText = r.miss_policy === "skip" ? t("错过即跳过", "Skip missed") : t("合并补发一次", "Catch up once");
    const isDue = schedulesDue.some((d) => d.id === r.id);
    const schedMeta = [
      `${t("运行状态", "Runtime")}: ${rt.statusText}`,
      rt.agent ? `${t("当前执行 Agent", "Claimed Agent")}: ${rt.agent}` : "",
      `${t("模式", "Mode")}: ${modeText}`,
      `${t("表达式", "Spec")}: ${r.schedule_spec || "—"}`,
      `${t("时区", "Timezone")}: ${r.timezone || "Local"}`,
      `${t("派生目标", "Target")}: ${targetText}`,
      `${t("执行设备", "Host")}: ${r.host_tag || "any"}`,
      r.schedule_mode === "fixed" ? `${t("错过策略", "Miss Policy")}: ${missText}` : "",
      r.schedule_target === "task" ? `${t("自动开放领取", "Auto Ready")}: ${r.auto_ready ? t("是", "Yes") : t("否", "No")}` : "",
      `${t("下次到期", "Next Run")}: ${r.next_run_at ? stamp(r.next_run_at) : t("等待当前实例完成", "Waiting for active run")}`,
      r.last_run_at ? `${t("上次触发", "Last Run")}: ${stamp(r.last_run_at)}` : t("尚未触发", "Never run"),
    ].filter(Boolean);
    const acts = [];
    if (r.state === "active") {
      if (rt.open && rt.inst) {
        acts.push(btn(t("查看当前实例", "View Active Run"), "show", rt.inst.id, "primary"));
      } else {
        acts.push(btn(t("立即运行一次", "Run Now"), "schedule.run", r.id, "primary"));
      }
      acts.push(btn(t("暂停周期", "Pause"), "schedule.pause", r.id));
      acts.push(btn(t("编辑周期", "Edit"), "schedule.edit", r.id));
      acts.push(btn(t("归档", "Archive"), "schedule.archive", r.id));
    } else if (r.state === "paused") {
      acts.push(btn(t("恢复启用", "Resume"), "schedule.resume", r.id, "primary"));
      if (!rt.open) acts.push(btn(t("立即运行一次", "Run Now"), "schedule.run", r.id));
      acts.push(btn(t("编辑周期", "Edit"), "schedule.edit", r.id));
      acts.push(btn(t("归档", "Archive"), "schedule.archive", r.id));
    } else {
      acts.push(btn(t("恢复启用", "Resume"), "schedule.resume", r.id, "primary"));
    }
    body +=
      `<div class="actions detail-action-bar">${rt.badgeHtml}${scheduleModeBadge(r.schedule_mode)}${isDue ? `<span class="pill sched-overdue">${esc(t("已到期", "Due"))}</span>` : ""}${acts.join("")}</div>` +
      `<div class="meta-strip">${schedMeta.map((m) => `<span>${esc(m)}</span>`).join("")}</div>` +
      suggestedSection(r);
    if (rt.open && rt.inst) {
      const instLabel = `${rt.inst.title} (${stateLabel(rt.inst.state)}${rt.agent ? ` · Agent: ${rt.agent}` : ""})`;
      body += `<div class="section"><h3>${esc(t("当前运行中实例", "Active Instance"))}</h3><div class="actions">${btn(instLabel, "show", rt.inst.id, "chip")}</div></div>`;
    }
    body += markdownSection(t("周期模板内容", "Schedule Template"), r.body);
    if (r.checks?.length) {
      body += `<div class="section"><h3>${esc(t("派生任务验收标准", "Acceptance Criteria"))}</h3>${r.checks.map((c) => `<div class="minirow">☐　${esc(c.text)}</div>`).join("")}</div>`;
    }
    const instances = records
      .filter((x) => x.schedule_id === r.id)
      .sort((a, b) => (b.created || "").localeCompare(a.created || ""));
    body += panel(t("已派生实例", "Derived Runs"), rows(instances, t("尚未触发生成实例。", "No runs created yet.")));
  } else if (r.id.startsWith("NOTICE-")) {
    const noticeMeta = [
      r.notice_key ? `Key: ${r.notice_key}` : "",
      r.severity ? `${t("级别", "Severity")}: ${r.severity}` : "",
      r.source_kind ? `${t("来源", "Source")}: ${r.source_kind}` : "",
      r.occurrences ? `${t("累计触发", "Occurrences")}: ${r.occurrences} 次` : "",
      r.first_seen_at ? `${t("首次发现", "First seen")}: ${stamp(r.first_seen_at)}` : "",
      r.last_seen_at ? `${t("最近复现", "Last seen")}: ${stamp(r.last_seen_at)}` : "",
      r.snoozed_until ? `${t("静默至", "Snoozed until")}: ${stamp(r.snoozed_until)}` : "",
    ].filter(Boolean);
    const acts = [];
    if (r.state === "open" || r.state === "snoozed") {
      acts.push(btn(t("转为待办", "Promote to TODO"), "notice.promote", r.id, "primary"));
      if (r.state === "open") acts.push(btn(t("静默 24h", "Snooze 24h"), "notice.snooze", r.id));
      acts.push(btn(t("标记已解决", "Resolve"), "notice.resolve", r.id));
      acts.push(btn(t("忽略", "Dismiss"), "notice.dismiss", r.id));
    }
    body +=
      `<div class="actions detail-action-bar"><span class="pill sev-${esc(r.severity || "info")}">${esc((r.severity || "info").toUpperCase())}</span>${acts.join("")}</div>` +
      `<div class="meta-strip">${noticeMeta.map((m) => `<span>${esc(m)}</span>`).join("")}</div>` +
      markdownSection(t("信号详情", "Signal Details"), r.body);
    if (r.converted_to?.length) {
      const convChips = r.converted_to
        .map((cid) => btn(records.find((y) => y.id === cid)?.title || cid, "show", cid, "chip"))
        .join("");
      body += `<div class="section"><h3>${esc(t("已升级记录", "Promoted Records"))}</h3><div class="actions">${convChips}</div></div>`;
    }
  } else if (r.id.startsWith("TODO-")) {
    const exp = experienceBar(r);
    const docInExp = r.doc && exp.includes(`data-arg="${esc(r.doc)}"`);
    const parentSched = r.schedule_id
      ? `<div class="actions">${btn("↻ 查看所属周期模板" + (r.period_key ? " · " + r.period_key : ""), "show", r.schedule_id, "chip")}</div>`
      : "";
    body +=
      parentSched +
      exp +
      markdownSection("待办内容", r.body) +
      (r.doc && !docInExp ? actionRow("阅读关联文档", r.doc, "guide", r.doc, "▧") : "") +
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
    const allChecksDone =
      r.state === "doing" &&
      Array.isArray(r.checks) &&
      r.checks.length > 0 &&
      r.checks.every((c) => c.done) &&
      !(r.review && !r.approved);
    if (r.state === "blocked" || r.need_decision) {
      body += `<div class="urgent-banner"><strong>${r.need_decision ? "需要你拍板决策" : "任务当前已阻塞"}</strong><p>${esc(r.issues || "确认结论或协调资源后，点击下方按钮即可恢复执行。")}</p><div class="actions">${btn("拍板并开放领取", "ready", id, "primary small")}${btn("与 Bot 讨论 ↗", "chat", "coordinator", "secondary small")}</div></div>`;
    }
    if (allChecksDone) {
      const verifyDesc = r.verify
        ? "该任务所有验收标准均已勾选，可直接提交交付并转入待验收（verify）。"
        : "该任务所有验收标准均已勾选，可直接提交交付并自动完结（done）。";
      const verifyBtn = r.verify ? "一键转入验收" : "一键提交并完成";
      body += `<div class="ready-verify-banner"><strong>全部验收项已完成（${r.checks.length}/${r.checks.length}）</strong><p>${verifyDesc}</p><div class="actions">${btn(verifyBtn, "quickverify", id, "primary small")}</div></div>`;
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
    if (r.state === "doing") {
      if (allChecksDone) acts.push(btn(r.verify ? "一键转入验收" : "一键提交并完成", "quickverify", id, "primary"));
      acts.push(btn("收回领取", "reclaim", id));
    }
    if (r.state === "done" || r.state === "canceled") acts.push(btn("重新打开", "reopen", id));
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
    const parentSched = r.schedule_id
      ? `<div class="actions">${btn("↻ 查看所属周期模板" + (r.period_key ? " · " + r.period_key : ""), "show", r.schedule_id, "chip")}</div>`
      : "";
    body +=
      `<div class="actions detail-action-bar">${acts.join("")}</div>` +
      parentSched +
      suggestedSection(r) +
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
  const historyTone = (action) => {
    if (["accept", "complete", "done"].includes(action)) return "ok";
    if (["report", "verify", "review"].includes(action)) return "warn";
    if (["reopen", "block", "cancel"].includes(action)) return "danger";
    return "info";
  };
  const historyItems = (r.history || [])
    .slice()
    .reverse()
    .map((h) => {
      const actor = h.actor || "system";
      const initial = Array.from(actor.trim())[0]?.toUpperCase() || "A";
      const tone = historyTone(h.action);
      const label = eventNames[h.action] || h.action;
      return `<li class="ht-item tone-${tone}"><span class="ht-dot" aria-hidden="true">${esc(initial)}</span><div class="ht-body"><div class="ht-head"><span class="ht-actor">${esc(actor)}</span><span class="ht-action tone-${tone}">${esc(label)}</span><span class="ht-time">${esc(stamp(h.at))}</span></div>${h.note ? `<p class="ht-note">${esc(h.note)}</p>` : ""}</div></li>`;
    })
    .join("");
  body += `<details class="section" open><summary>流转时间线 · ${r.history?.length || 0}</summary>${historyItems ? `<ul class="history-timeline">${historyItems}</ul>` : '<div class="empty">暂无流转记录</div>'}</details>`;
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
  await refresh(true);
  if (r?.id) {
    if (!records.some((x) => x.id === r.id)) records = [r, ...records];
    sideView = { a: "show", arg: r.id };
    recordDetail(r.id);
  } else {
    sideVisibility(sideView ? "detail" : "");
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
      field("建议 Harness（可选，不限制领取）", "suggested_harness", "text", "", false) +
      field("建议模型（可选）", "suggested_model", "text", "", false) +
      field("建议 Bot（可选）", "suggested_bot", "text", "", false) +
      field("建议理由（可选）", "suggest_reason", "text", "", false) +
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
function scheduleForm(existing = null) {
  const r = existing || {};
  const mode = r.schedule_mode || "fixed";
  const target = r.schedule_target || "todo";
  const miss = r.miss_policy || "catch_up_once";
  const html =
    field("周期任务标题", "title", "text", r.title || "") +
    field("模板内容（每次触发复制到派生待办/任务）", "body", "area", r.body || "") +
    `<label for="f-schedule_mode">周期模式</label><select id="f-schedule_mode" name="schedule_mode">${[
      ["fixed", "固定日历（Cron / daily@09:00 / weekly@mon 09:00）"],
      ["after_completion", "完成后顺延（12h / 7d / 2w / 1m）"],
      ["flexible", "弹性周期窗口（daily / weekly / biweekly / monthly / quarterly）"],
    ]
      .map(([v, l]) => `<option value="${v}" ${v === mode ? "selected" : ""}>${l}</option>`)
      .join("")}</select>` +
    field("周期表达式（如 weekly@mon 09:00、7d、monthly）", "schedule_spec", "text", r.schedule_spec || "weekly@mon 09:00") +
    `<label for="f-target">派生目标</label><select id="f-target" name="target">${[
      ["todo", "个人待办（TODO）"],
      ["task", "Agent 任务（TASK）"],
    ]
      .map(([v, l]) => `<option value="${v}" ${v === target ? "selected" : ""}>${l}</option>`)
      .join("")}</select>` +
    `<label for="f-miss_policy">固定模式错过策略</label><select id="f-miss_policy" name="miss_policy">${[
      ["catch_up_once", "合并补发一次（推荐）"],
      ["skip", "错过即跳过"],
    ]
      .map(([v, l]) => `<option value="${v}" ${v === miss ? "selected" : ""}>${l}</option>`)
      .join("")}</select>` +
    field("时区（IANA 时区或 Local）", "timezone", "text", r.timezone || "Local", false) +
    priorities(r.priority || "P2") +
    field("所属产品（可选）", "product", "text", r.product || "", false) +
    field("目标设备标签（默认 any，可填 macbook 等）", "host_tag", "text", r.host_tag || "any", false) +
    field("建议执行 Bot（可选，不限制领取）", "suggested_bot", "text", r.suggested_bot || "", false) +
    field(
      "验收标准（派生为 Agent 任务时生效，每行一项）",
      "criteria",
      "area",
      (r.checks || []).map((c) => c.text).join("\n"),
      false,
    ) +
    `<label><input type="checkbox" name="auto_ready" ${r.auto_ready ? "checked" : ""}>派生为 Agent 任务时自动开放领取（ready）</label>`;
  showEditor(
    existing ? "编辑周期任务" : "新建周期任务",
    html,
    async (f) => {
      const payload = {
        title: f.title,
        body: f.body,
        schedule_mode: f.schedule_mode,
        schedule_spec: f.schedule_spec,
        target: f.target,
        miss_policy: f.miss_policy,
        timezone: f.timezone || "Local",
        priority: f.priority,
        product: f.product,
        host_tag: f.host_tag || "any",
        suggested_bot: f.suggested_bot,
        auto_ready: f.auto_ready === "on",
        criteria: (f.criteria || "")
          .split("\n")
          .map((x) => x.trim())
          .filter(Boolean),
        actor: "human",
      };
      if (existing) {
        const updated = await api("schedule.update", {
          ...payload,
          id: existing.id,
          revision: existing.revision,
        });
        await saved(updated);
        toast("周期任务已更新");
      } else {
        const created = await api("schedule.add", payload);
        await saved(created);
        toast("已创建周期任务");
      }
    },
    existing ? "保存修改" : "创建周期任务",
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
      .map((m, i) => {
        const sug = suggestedSummary(m.proposal);
        return `<div class="proposal"><label><input type="checkbox" data-index="${i}" checked>${esc(m.proposal.title)} · ${esc(m.proposal.priority)}</label><p class="sub">${esc(m.proposal.body)}</p><p class="sub">${esc(m.proposal.criteria.join(" / "))}</p>${sug ? `<p class="sub">建议分工：${esc(sug)}${m.proposal.suggest_reason ? "（" + esc(m.proposal.suggest_reason) + "）" : ""}</p>` : ""}<p class="sub">${{ create: "加入待办储备", link: "关联已有同名任务", exists: "已关联" }[m.mode]} · ${m.proposal.review ? "先评审方案" : "可直接执行"}</p></div>`;
      })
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
      [
        r.id,
        r.title,
        r.body,
        r.product,
        r.kind,
        r.reporter,
        r.suggestion_state,
        r.decision_reason,
        r.suggested_harness,
        r.suggested_model,
        r.suggested_bot,
        r.suggest_reason,
        r.schedule_mode,
        r.schedule_spec,
        r.host_tag,
        r.period_key,
        r.plan,
        r.evidence,
        r.steps,
      ].some((v) => v?.toLowerCase().includes(q)),
    );
  const totalMatches = result.length;
  const shownResult = result.slice(0, 40);
  const repo = q
    ? catalog.repos.filter((r) => r.path.toLowerCase().includes(q)).slice(0, 8)
    : [];
  const totalCount = totalMatches + repo.length;
  const metaText =
    totalMatches > shownResult.length
      ? `找到 ${totalCount} 项匹配（显示前 ${shownResult.length} 条记录）`
      : `找到 ${totalCount} 项匹配`;
  $("#search-results").innerHTML =
    (q ? `<p class="search-meta">${metaText}</p>` : "") +
    rows(shownResult, repo.length ? "没有匹配的工作记录。" : "没有匹配的记录。") +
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
  if (["show", "guide", "repo", "product", "agent", "skills", "memories", "userguide", "settings"].includes(a)) {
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
    case "newschedule":
      scheduleForm(null);
      return;
    case "schedule.edit": {
      const target = records.find((x) => x.id === arg);
      if (!target) throw Error("周期任务不存在，请刷新");
      scheduleForm(target);
      return;
    }
    case "schedule.pause":
    case "schedule.resume":
    case "schedule.archive": {
      const target = records.find((x) => x.id === arg);
      if (!target) throw Error("周期任务不存在，请刷新");
      const nextState =
        a === "schedule.pause"
          ? "paused"
          : a === "schedule.resume"
            ? "active"
            : "archived";
      await api("schedule.set", {
        id: arg,
        state: nextState,
        revision: target.revision,
        actor: "human",
      });
      await refresh(true);
      toast(
        nextState === "paused"
          ? "已暂停周期任务"
          : nextState === "active"
            ? "已恢复启用周期任务"
            : "已归档周期任务",
      );
      return;
    }
    case "schedule.tick": {
      const info = await api("sync", { state: "info" });
      const host = info.git ? window.prompt(t("输入本机调度标签，将联网确认本次派发", "Enter the local scheduler tag to confirm the batch online")) : "";
      if (host === null) return;
      const res = await api("schedule.tick", { actor: "human", host_tag: host.trim(), with_sync: !!info.git });
      if (res.sync_error) throw Error(res.sync_error);
      if (res.host_skipped?.length) {
        await refresh(true);
        toast("本次生成 " + res.triggered + " 项，主机不匹配或待绑定 " + res.host_skipped.length + " 项");
        return;
      }
      await refresh(true);
      const count = res?.created?.length || 0;
      toast(
        count > 0
          ? t(`已触发生成 ${count} 项到期实例`, `Triggered ${count} due schedule(s)`)
          : t(
              `已检查 ${res?.checked || 0} 项启用周期，当前无新到期项`,
              `Checked ${res?.checked || 0} active schedules; none due`,
            ),
      );
      return;
    }
    case "schedule.run": {
      const target = records.find((x) => x.id === arg);
      if (!target) throw Error(t("周期任务不存在，请刷新", "Schedule not found; please refresh"));
      const info = await api("sync", { state: "info" });
      const host = info.git ? window.prompt(t("输入本机调度标签并联网确认", "Enter your scheduler tag to confirm online")) : "";
      if (host === null) return;
      const inst = await api("schedule.run", {
        host_tag: host.trim(),
        id: arg,
        revision: target.revision,
        actor: "human",
      });
      await refresh(true);
      if (current === arg && !detail.hidden) recordDetail(arg);
      toast(
        t(
          `已立即运行并派生：${inst?.title || arg}`,
          `Started run: ${inst?.title || arg}`,
        ),
      );
      return;
    }
    case "notice.promote": {
      const target = records.find((x) => x.id === arg) || openNotices.find((x) => x.id === arg);
      const created = await api("notice.promote", {
        id: arg,
        target: "todo",
        priority: target?.severity === "critical" ? "P1" : "P2",
        revision: target?.revision || 0,
        actor: "human",
      });
      await saved(created);
      toast(t("已升级为个人待办", "Promoted notice to TODO"));
      return;
    }
    case "notice.snooze": {
      const target = records.find((x) => x.id === arg) || openNotices.find((x) => x.id === arg);
      await api("notice.snooze", {
        id: arg,
        for: "24h",
        revision: target?.revision || 0,
        actor: "human",
      });
      await refresh(true);
      if (current === arg && !detail.hidden) recordDetail(arg);
      toast(t("已静默该信号 24 小时", "Snoozed notice for 24h"));
      return;
    }
    case "notice.resolve":
    case "notice.dismiss": {
      const target = records.find((x) => x.id === arg) || openNotices.find((x) => x.id === arg);
      await api(a, {
        id: arg,
        revision: target?.revision || 0,
        actor: "human",
      });
      await refresh(true);
      if (current === arg && !detail.hidden) recordDetail(arg);
      toast(a === "notice.resolve" ? t("已标记信号已解决", "Notice resolved") : t("已忽略该信号", "Notice dismissed"));
      return;
    }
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
    case "copy.code": {
      const text = el?.closest(".code-block")?.querySelector("pre")?.textContent || "";
      if (!text) return;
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
      if (el) {
        const prev = el.textContent;
        el.textContent = "已复制";
        setTimeout(() => {
          if (el.isConnected) el.textContent = prev;
        }, 1500);
      }
      toast("已复制命令");
      return;
    }
    case "zoom.image": {
      let box = $("#image-lightbox");
      if (!box) {
        box = document.createElement("div");
        box.id = "image-lightbox";
        box.className = "lightbox-backdrop";
        box.addEventListener("click", (ev) => {
          if (ev.target === box || ev.target.closest("[data-close-lightbox]")) box.remove();
        });
        document.body.appendChild(box);
      }
      const caption = el?.dataset?.caption || "";
      box.innerHTML =
        '<div class="lightbox-card" role="dialog" aria-modal="true">' +
        '<div class="lightbox-head"><span>' +
        esc(caption || "验收截图预览") +
        '</span><button type="button" class="close" data-close-lightbox>关闭</button></div>' +
        `<img src="${esc(arg)}" alt="${esc(caption)}">` +
        "</div>";
      return;
    }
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
      let g;
      try {
        g = await api("resource", { path: arg });
      } catch (err) {
        if (request !== sideEpoch) return;
        openDetail(
          modalHead("文档加载失败", arg) +
            `<p class="error" role="alert">${esc(err?.message || "无法读取该文档")}</p>` +
            `<div class="actions">${btn("重试加载", "guide", arg, "secondary")}${btn("关闭", "close")}</div>`,
        );
        return;
      }
      if (request !== sideEpoch) return;
      current = "";
      openDetail(
        modalHead(g.title, arg) +
          (g.bundled
            ? ""
            : `<div class="actions">${btn("打开原文件", "open.guide", arg)}</div><div id="doc-pr-panel" data-doc="${esc(arg)}"></div>`) +
          guideMarkup(
            String(g.body || "").replace(/^# ([^\n]+)\n/, (line, title) =>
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
  if (a === "adopt.todo" || a === "adopt.task") {
    const target = a === "adopt.task" ? "task" : "todo";
    const created = await api("inbox.adopt", { ...base, target });
    await saved(created);
    toast(target === "task" ? "已采纳为待办储备任务" : "已采纳为个人待办");
    return;
  }
  if (a === "decline.suggestion") {
    showEditor(
      "不采纳建议",
      field("不采纳原因（必填，原文会保留）", "note", "area"),
      async (f) => {
        const updated = await api("inbox.decline", { ...base, note: f.note });
        await saved(updated);
        toast("已标记为不采纳并保留原文");
      },
      "确认不采纳",
    );
    return;
  }
  if (a === "quickverify") {
    const lastProgress = [...(r.history || [])]
      .reverse()
      .find((h) => h.action === "progress" && h.note)?.note;
    const doneCount = (r.checks || []).length;
    showEditor(
      "提交交付并转入验收",
      field("交付结果", "note", "area", r.report || lastProgress || `全部 ${doneCount} 项验收标准已完成，转入待验收`) +
        field("验证证据", "evidence", "area", r.evidence || `验收清单 ${doneCount}/${doneCount} 已全部勾选完成`) +
        field("如何体验", "steps", "area", r.steps || "请按验收清单逐项核验并确认") +
        field("遗留问题（可选）", "issues", "area", r.issues || "", false),
      async (f) =>
        saved(
          await api("report", {
            id,
            revision: r.revision,
            actor: r.owner || "human",
            ...f,
          }),
        ),
      "确认转入验收",
    );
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
        field("建议 Harness（留空可清空）", "suggested_harness", "text", r.suggested_harness || "", false) +
        field("建议模型（留空可清空）", "suggested_model", "text", r.suggested_model || "", false) +
        field("建议 Bot（留空可清空）", "suggested_bot", "text", r.suggested_bot || "", false) +
        field("建议理由（留空可清空）", "suggest_reason", "text", r.suggest_reason || "", false) +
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
  if (e.key === "Escape" && $("#image-lightbox")) {
    e.preventDefault();
    $("#image-lightbox").remove();
    return;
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
