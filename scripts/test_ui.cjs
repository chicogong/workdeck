// Run against a built CLI and the locally installed Chrome with Playwright.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { execFileSync, spawn } = require("node:child_process");
const { once } = require("node:events");
const root = path.resolve(__dirname, "..");
const cli = path.join(root, "build/workdeck");
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "workdeck-ui-"));
const dir = path.join(tmp, "data");
const run = (...args) =>
  JSON.parse(execFileSync(cli, ["--dir", dir, ...args], { encoding: "utf8" }));
const env = {
  ...process.env,
  HOME: tmp,
  CODEX_HOME: path.join(tmp, ".codex"),
  WORKDECK_HOME: dir,
  WORKDECK_CATALOG: tmp,
};
const fixture = path.join(tmp, "catalog");
fs.mkdirSync(path.join(tmp, ".workdeck"), { recursive: true });
fs.writeFileSync(path.join(tmp, ".workdeck/catalog.json"), JSON.stringify({
  manifest: "catalog/repos.tsv", productsDir: "products",
  guides: [{title: "开发工作台", path: "catalog/WORKBENCH.md", category: "工作看板"}],
}));
fs.mkdirSync(fixture, { recursive: true });
fs.writeFileSync(
  path.join(fixture, "WORKBENCH.md"),
  "# 开发工作台\n\n| 名称 | 入口 |\n| --- | --- |\n| 测试项目 | 工作台 |",
);
fs.writeFileSync(
  path.join(tmp, "catalog/repos.tsv"),
  "products/demo\thttps://github.com/example/demo.git\tmanaged\tproducts\n",
);
const server = spawn(cli, ["serve", "--parent"], {
  env,
  stdio: ["pipe", "pipe", "inherit"],
});
async function main() {
  const [line] = await once(server.stdout, "data");
  const url = line.toString().trim();
  const browser = await chromium.launch({ channel: "chrome", headless: true });
  try {
    const page = await browser.newPage({
      viewport: { width: 1170, height: 780 },
    });
    const errors = [];
    const cspErrors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    page.on("console", (msg) => {
      if (msg.type() === "error" && /Content Security Policy|CSP/i.test(msg.text())) {
        cspErrors.push(msg.text());
      }
    });
    page.setDefaultTimeout(6500);
    const press = (act, scope = page) =>
      scope
        .locator('[data-act="' + act + '"]:visible')
        .first()
        .click();
    const detail = page.locator("#detail");
    const editor = page.locator("#editor");
    const form = page.locator("#ef");
    const nav = (arg) => page.locator('nav [data-arg="' + arg + '"]').click();
    await page.goto(url);
    await page.getByRole("heading", { name: "工作台" }).waitFor();
    assert.equal(
      (
        await page.request.post(new URL("/api", url).href, {
          data: { action: "brief" },
        })
      ).status(),
      403,
    );
    assert.equal(await page.locator("nav button").count(), 5);
    assert.equal(await page.locator("dialog").count(), 0);
    // Exercise the new Recurring Schedules tab end-to-end in the real browser UI.
    await nav("schedules");
    await page.getByRole("heading", { name: "周期任务", exact: true }).waitFor();
    await press("newschedule");
    await form.locator('[name="title"]').fill("每周依赖安全巡检");
    await form.locator('[name="body"]').fill("检查依赖漏洞并记录结果");
    await form.locator('[name="schedule_mode"]').selectOption("after_completion");
    await form.locator('[name="schedule_spec"]').fill("7d");
    await form.locator('[type="submit"]').click();
    await detail.getByRole("heading", { name: "每周依赖安全巡检" }).waitFor();
    await press("schedule.run", detail);
    await detail.getByRole("heading", { name: "当前运行中实例" }).waitFor();
    await detail.getByRole("heading", { name: "已派生实例" }).waitFor();
    await page.screenshot({ path: path.join(root, "build/ui-schedules.png") });
    await press("schedule.pause", detail);
    await detail.getByText("已暂停").first().waitFor();
    await press("schedule.resume", detail);
    await detail.getByText("启用中").first().waitFor();
    await press("close", detail);
    await page.locator("#settings-button").click();
    await detail.getByRole("button", { name: "English" }).click();
    await page.getByRole("heading", { name: "Schedules", exact: true }).waitFor();
    await detail.getByRole("button", { name: "简体中文" }).click();
    await page.getByRole("heading", { name: "周期任务", exact: true }).waitFor();
    await press("close", detail);
    await nav("board");
    await page.getByRole("heading", { name: "周期性任务" }).waitFor();
    await page.screenshot({ path: path.join(root, "build/ui-board.png") });
    await nav("today");
    await page.locator("#capture-kind").selectOption("todo");
    await page.locator("#capture-text").fill("检查新图标");
    await page.locator("#capture-form button").click();
    await page.getByRole("checkbox", { name: "检查新图标" }).click();
    await page.locator('[data-act="stage"][data-arg="done"]').click();
    await page.locator("main .row").filter({ hasText: "检查新图标" }).filter({ hasText: "✓ human" }).waitFor();
    await page.locator("#capture-kind").selectOption("inbox");
    await page.locator("#capture-text").fill("先验证重复领取，再整理下一步。");
    await page.locator("#capture-form button").click();
    await page
      .getByRole("button", { name: /先验证重复领取，再整理下一步/ })
      .click();
    await detail.getByRole("heading", { name: "原始想法" }).waitFor();
    const idea = run("inbox", "list")[0].id;
    const pack = {
      idea,
      tasks: [
        {
          title: "验证重复领取",
          body: "同一任务并发领取",
          priority: "P1",
          product: "WorkDeck",
          criteria: ["恰有一个领取成功"],
          review: true,
        },
      ],
    };
    await press("triage", detail);
    await form.locator("[name=pack]").fill(JSON.stringify(pack));
    await press("preview", editor);
    await press("apply", editor);
    await detail
      .locator('[data-act="show"]')
      .filter({ hasText: "验证重复领取" })
      .first()
      .click();
    await press("ready", detail);
    const task = run("list")[0].id;
    const worker = (cmd, ...args) =>
      run(cmd, task, "--actor", "tester", ...args);
    worker("claim");
    worker("plan", "--note", "24 个进程竞争");
    await page.reload();
    await page.locator('[data-act="stage"][data-arg="confirm"]').click();
    await page.getByText("24 个进程竞争", { exact: true }).waitFor();
    await press("approve", page.locator("main"));
    await page.locator('[data-act="stage"][data-arg="active"]').click();
    await page
      .locator("main .row")
      .filter({ hasText: "待领取" })
      .waitFor();
    worker("claim");
    worker("check", "--index", "1");
    await page.reload();
    await page.locator('[data-act="stage"][data-arg="active"]').click();
    await page.locator("main .row").filter({ hasText: "验证重复领取" }).first().click();
    await detail.getByRole("button", {name: "复制催交内容"}).waitFor();
    assert.equal(await detail.locator('[data-act="quickverify"]').count(), 1);
    assert.equal(run("show", task).owner, "tester");
    await press("close", detail);
    worker(
      "report",
      "--note",
      "并发领取通过",
      "--evidence",
      "23 次冲突，1 次成功",
      "--steps",
      "打开任务并检查操作记录",
    );
    await page.reload();
    await page.getByRole("heading", { name: "工作台" }).waitFor();
    await page.locator('[data-act="stage"][data-arg="confirm"]').click();
    await press("show", page.locator(".decision"));
    await detail.getByRole("heading", { name: "如何体验" }).waitFor();
    await press("delegate", detail);
    await form.locator('[name="assignee"]').fill("qa");
    await form.locator("[type=submit]").click();
    await detail
      .getByRole("heading", { name: "独立验收 · 验证重复领取" })
      .waitFor();
    await press("close", detail);
    await press("accept", page.locator(".decision"));
    await page.locator(".decision").waitFor({ state: "hidden" });
    assert.equal(run("show", task).state, "done");
    const delivery = run("add", "--title", "真实交付", "--body", "结果", "--criterion", "核对", "--ready", "--actor", "human", "--no-verify");
    run("claim", delivery.id, "--actor", "human");
    run("check", delivery.id, "--actor", "human", "--index", "1");
    const panel = new URL(url);
    panel.searchParams.set("panel", "quickverify");
    panel.searchParams.set("arg", delivery.id);
    await page.addInitScript(() => {
      if (new URLSearchParams(location.search).has("panel")) {
        window.webkit = { messageHandlers: { workdeckPanel: {
          postMessage: (message) => { window.lastPanelEvent = message; },
        } } };
      }
    });
    await page.goto(panel.href);
    for (const name of ["note", "evidence", "steps"]) {
      const input = form.locator("[name=" + name + "]");
      await input.waitFor();
      assert.equal(await input.inputValue(), "");
      await input.fill("UI test " + name);
    }
    await form.locator("[type=submit]").click();
    await page.waitForFunction(() => window.lastPanelEvent?.event === "saved");
    assert.equal(run("show", delivery.id).state, "done");
    await page.goto(url);
    await nav("resources");
    await press("guide");
    await detail.locator("table").waitFor();
    await press("close", detail);
    await nav("products");
    await page.locator('[data-act="product"][data-arg="demo"]').click();
    await press("repo", detail);
    await detail.getByRole("link", { name: /GitHub/ }).waitFor();
    await press("close", detail);
    await page.locator("#search-button").click();
    await page.locator("#search-q").fill("验证重复领取");
    await press("show", editor);
    await detail
      .getByRole("heading", { name: /验证重复领取/ })
      .first()
      .waitFor();
    await press("close", detail);
    await nav("today");
    run("todo.add", "--body", "优先拖动");
    run("todo.add", "--body", "第二项");
    await page.reload();
    await page.locator("[data-drop-todos]").waitFor();
    const source = page.locator("[data-todo]").filter({ hasText: "优先拖动" });
    const destination = page
      .locator("[data-todo]")
      .filter({ hasText: "第二项" });
    await source.dragTo(destination);
    await page.waitForFunction(() => {
      const rows = [...document.querySelectorAll("[data-todo]")];
      return (
        rows.findIndex((x) => x.textContent.includes("优先拖动")) <
        rows.findIndex((x) => x.textContent.includes("第二项"))
      );
    });
    const afterDrag = run("brief").records;
    assert(
      afterDrag.find((x) => x.title === "优先拖动").order <
        afterDrag.find((x) => x.title === "第二项").order,
    );
    await press("skills");
    await detail.getByText("未安装", { exact: true }).first().waitFor();
    await press("install", detail);
    await detail.getByText("已安装 · 当前工作区", { exact: true }).first().waitFor();
    await press("uninstallskill", detail);
    await detail.getByText("未安装", { exact: true }).first().waitFor();
    await press("close", detail);
    // Memory Workbench: add 2 links, rapidly click Preview multiple times + inbox + close, assert no CSP or horizontal overflow.
    fs.writeFileSync(
      path.join(tmp, "MEM_LONG.md"),
      "# Long Line Memory\n\n" + "A".repeat(400) + "\n" + Array.from({ length: 40 }, (_, i) => `line-${i + 1}: pointer memory content`).join("\n"),
    );
    fs.writeFileSync(path.join(tmp, "MEM_SHORT.md"), "# Short Memory\n\nSecond file body.");
    run("memory", "add", "--title", "长行记忆", "--domain", "global", "--path", "$WORKSPACE_ROOT/MEM_LONG.md", "--tags", "long,core");
    run("memory", "add", "--title", "短记忆", "--domain", "open-source", "--path", "$WORKSPACE_ROOT/MEM_SHORT.md", "--tags", "short");
    run("memory", "add", "--title", "失效指针", "--domain", "open-source", "--path", "$WORKSPACE_ROOT/NO_SUCH_FILE.md", "--tags", "stale");
    run("memory", "propose", "--title", "测试候选", "--note", "这是一条暂存箱测试记录");
    run("memory", "propose", "--title", "待丢弃候选", "--note", "这条记录会被丢弃");
    await press("memories");
    await detail.getByText("长行记忆").waitFor();
    const previewBtns = detail.locator('[data-act="memshow"]');
    for (let round = 0; round < 3; round++) {
      await previewBtns.nth(0).click();
      await detail.locator(".memory-preview-body").filter({ hasText: "Long Line Memory" }).waitFor();
      await previewBtns.nth(1).click();
      await detail.locator(".memory-preview-body").filter({ hasText: "Second file body." }).waitFor();
      await press("meminbox", detail);
      await detail.locator(".memory-preview-body").filter({ hasText: "这是一条暂存箱测试记录" }).waitFor();
    }
    await previewBtns.nth(0).click();
    await detail.locator(".memory-preview-body").filter({ hasText: "Long Line Memory" }).waitFor();
    const previewMetrics = await page.evaluate(() => {
      const pre = document.querySelector(".memory-preview-body");
      const rail = document.querySelector("#rail");
      const cs = getComputedStyle(pre);
      return {
        whiteSpace: cs.whiteSpace,
        overflowY: cs.overflowY,
        railOverflow: rail.scrollWidth - rail.clientWidth,
      };
    });
    assert.equal(previewMetrics.whiteSpace, "pre-wrap");
    assert.equal(previewMetrics.overflowY, "auto");
    assert(previewMetrics.railOverflow <= 2, `unexpected horizontal overflow in #rail: ${previewMetrics.railOverflow}`);
    await page.screenshot({ path: path.join(root, "build/ui-memories.png") });
    await press("mempreviewclose", detail);
    assert.equal(await detail.locator(".memory-preview").count(), 0);
    // Memory Workbench v2: tag filter, search query, broken-only toggle, doctor diagnostics, and inbox promote/drop.
    await detail.locator("#memory-tag-filter").selectOption("short");
    await detail.locator("#memory-list").getByText("长行记忆").waitFor({ state: "hidden" });
    await detail.locator("#memory-list").getByText("短记忆").waitFor();
    assert.equal(await detail.locator("#memory-list .skill-item").count(), 1);
    await detail.locator("#memory-tag-filter").selectOption("");
    await detail.locator("#memory-list").getByText("长行记忆").waitFor();
    await detail.locator("#memory-search-input").fill("MEM_LONG");
    await detail.locator("#memory-list").getByText("短记忆").waitFor({ state: "hidden" });
    await detail.locator("#memory-list").getByText("长行记忆").waitFor();
    assert.equal(await detail.locator("#memory-list .skill-item").count(), 1);
    await detail.locator("#memory-search-input").fill("");
    await detail.locator("#memory-list").getByText("失效指针").waitFor();
    await press("membroken", detail);
    await detail.locator("#memory-list").getByText("长行记忆").waitFor({ state: "hidden" });
    await detail.locator("#memory-list").getByText("失效指针").waitFor();
    assert.equal(await detail.locator("#memory-list .skill-item").count(), 1);
    await press("membroken", detail);
    await detail.locator("#memory-list").getByText("长行记忆").waitFor();
    await press("memdoctor", detail);
    await detail.locator(".memory-doctor-item").filter({ hasText: "missing_file" }).waitFor();
    await press("meminbox", detail);
    await detail.locator(".memory-inbox-item").filter({ hasText: "测试候选" }).waitFor();
    await detail.locator(".memory-inbox-item").filter({ hasText: "测试候选" }).locator('[data-act="mempromote"]').click();
    await detail.locator("#memory-list").getByText("测试候选").waitFor();
    await detail.locator(".memory-inbox-item").filter({ hasText: "待丢弃候选" }).locator('[data-act="meminboxdrop"]').click();
    await detail.locator(".memory-inbox-item").filter({ hasText: "待丢弃候选" }).waitFor({ state: "hidden" });
    assert.equal(await detail.locator(".memory-inbox-item").count(), 0);
    await press("mempreviewclose", detail);
    await press("close", detail);
    await nav("products");
    await press("agent");
    await page.locator("main").getByRole("heading", {name:"主 Agent"}).waitFor();
    assert.equal(await page.locator("main .product-entry").count(), 0);
    await detail.locator("#agent-host").selectOption("claude");
    let handoff;
    await page.route("**/api", async (route) => {
      const data = route.request().postDataJSON();
      if (data.action === "agent.open") {
        handoff = data;
        return route.fulfill({ json: { opened: true, copied: true } });
      }
      return route.continue();
    });
    await press("chat", detail);
    assert.equal(handoff.state, "claude");
    await press("close", detail);
    await nav("products");
    await page.locator('[data-act="product"][data-arg="WorkDeck"]').click();
    await press("guide", detail);
    await detail.getByRole("heading", { name: "本轮交付" }).waitFor();
    await nav("today");
    await page.screenshot({ path: path.join(root, "build/ui-smoke.png") });
    assert.deepEqual(errors, []);
    assert.deepEqual(cspErrors, []);
    console.log(
      "PASS · UI capture, pack preview, publication, plan approval, independent verification, acceptance, catalog, dashboard table, search, API access check.",
    );
  } finally {
    await browser.close();
  }
}
main()
  .catch((e) => {
    console.error(e);
    process.exitCode = 1;
  })
  .finally(async () => {
    const ended = once(server, "exit");
    server.stdin.end();
    await ended;
    fs.rmSync(tmp, { recursive: true, force: true });
  });
