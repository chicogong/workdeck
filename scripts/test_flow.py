#!/usr/bin/env python3
"""Exercise the compiled CLI, multiple real workers, imports, and transfer."""

import concurrent.futures
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
import unittest
import zipfile

CLI = Path(__file__).resolve().parents[1] / "build/workdeck"


def desktop_env():
    # Legacy migration and first-run fixtures simulate a new local desktop.
    env = dict(os.environ)
    for key in ("CODEX_ENVIRONMENT_ID", "CODESPACES", "GITPOD_WORKSPACE_ID", "WORKDECK_CLOUD"):
        env.pop(key, None)
    return env


class Flow(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = Path(self.tmp.name)
        self.data = self.base / "data"
        self.cli("init")

    def cli(self, *args, ok=True, dest=None):
        env = dict(os.environ)
        env["WORKDECK_DISABLE_NOTIFIERS"] = "1"
        env["WORKDECK_NOTIFIERS_CONFIG"] = str(self.base / "notifiers.yaml")
        p = subprocess.run(
            [CLI, "--dir", dest or self.data, *args], text=True, capture_output=True, env=env
        )
        if not ok:
            self.assertNotEqual(p.returncode, 0, args)
            return p.stderr
        self.assertEqual(p.returncode, 0, p.stderr)
        try:
            return json.loads(p.stdout)
        except ValueError:
            return p.stdout.strip()

    def test_opt_in_commit_hook(self):
        bare = self.base / "upstream.git"
        env = dict(os.environ, PATH=str(CLI.parent) + os.pathsep + os.environ["PATH"],
                   WORKDECK_PUSH_COOLDOWN_SEC="0", GIT_ALLOW_PROTOCOL="file")

        def git(*args, authorize=False):
            return subprocess.check_output(
                ["git", *args], cwd=self.data, text=True,
                env=dict(env, WORKDECK_AUTHORIZE_PUSH=str(int(authorize))),
                stderr=subprocess.STDOUT).strip()

        git("init", "-b", "main")
        git("config", "user.name", "Test")
        git("config", "user.email", "test@example.invalid")
        git("init", "--bare", "-b", "main", str(bare))
        git("remote", "add", "origin", str(bare))
        git("add", "workdeck.version")
        git("commit", "-m", "init")
        git("push", "-u", "origin", "main")
        self.assertTrue(self.cli("sync", "hooks-install")["installed"])
        item = self.cli("todo", "add", "--body", "approved")
        git("add", "todos")
        git("commit", "-m", "approved", authorize=True)
        stamp = self.data / ".git/workdeck-push-success"
        for _ in range(100):
            if stamp.exists():
                break
            time.sleep(0.1)
        self.assertTrue(stamp.exists(), self.cli("sync", "hooks-status"))
        peer = self.base / "peer"
        git("clone", str(bare), str(peer))
        self.assertEqual(self.cli("show", item["id"], dest=peer)["revision"], item["revision"])
        self.cli("todo", "add", "--body", "local")
        git("add", "todos")
        git("commit", "-m", "no opt-in")
        self.assertEqual(self.cli("sync", "info")["ahead"], 1)
        self.assertFalse((self.data / ".git/workdeck-push-pending").exists())

    def test_cloud_requires_existing_checkout(self):
        root = self.base / "empty"
        for args in (["init"], ["sync", "init"], ["open"], ["serve"], ["setup"]):
            result = subprocess.run([CLI, "--catalog-root", root, *args],
                                    capture_output=True, text=True, timeout=5,
                                    env=dict(desktop_env(), CODEX_ENVIRONMENT_ID="fixture", WORKDECK_HOME=""))
            self.assertNotEqual(result.returncode, 0, args)
            self.assertIn("workspace.paths", result.stderr)
            self.assertFalse((root / ".workdeck").exists())

    def test_first_library_and_rescan(self):
        root = self.base / "library"
        for rel in ["group/tide/.git", "group/tide/docs", "private/.git", "personal/notes/.git", "ignored/.git"]:
            (root / rel).mkdir(parents=True)
        (root / ".ignore").write_text("/private/\n")
        (root / ".gitignore").write_text("ignored/\n")
        repo = root / "group/tide"
        (repo / "README.md").write_text("# Tide Example")
        (repo / "BLUEPRINT.md").write_text("# Tide blueprint")
        (repo / "docs/route.md").write_text("Mock route")
        (repo / ".gitignore").write_text("docs/skip.md\n")
        (repo / "docs/skip.md").write_text("ignored")
        (repo / "docs/link.md").symlink_to(repo / "docs/skip.md")
        args = [str(CLI), "--catalog-root", str(root)]
        subprocess.run([*args,"init"],check=True,capture_output=True,env=desktop_env())
        index = root / ".workdeck/catalog-index.json"
        first = index.read_bytes()
        self.assertEqual(json.loads(first)["repos"], ["group/tide"])
        self.assertEqual({g["path"] for g in json.loads(first)["guides"]},
                         {"group/tide/BLUEPRINT.md","group/tide/README.md","group/tide/docs/route.md"})
        config = root / ".workdeck/catalog.json"
        custom = '{"guides":[{"title":"Pinned","category":"Manual","path":"group/tide/README.md"}]}'
        config.write_text(custom)
        (repo / "docs/route.md").unlink()
        (repo / "docs/second.md").write_text("Second")
        subprocess.run([*args,"init"],check=True,capture_output=True,env=desktop_env())
        self.assertEqual(index.read_bytes(), first)
        subprocess.run([*args,"catalog.scan"],check=True,capture_output=True)
        self.assertEqual(config.read_text(), custom)
        catalog = json.loads(subprocess.check_output([*args,"catalog"]))
        self.assertTrue(any(p["name"] == "Tide Example" for p in catalog["products"]))
        self.assertEqual([r["title"] for r in catalog["resources"] if r["path"].endswith("README.md")], ["Pinned"])
        paths = [r["path"] for r in catalog["resources"]]
        self.assertNotIn("group/tide/docs/route.md",paths)
        self.assertIn("group/tide/docs/second.md",paths)
        self.assertEqual(len(paths),len(set(paths)))
        res=json.loads(subprocess.check_output([*args,"resource","--path","group/tide/docs/second.md"]))
        self.assertEqual(res["body"],"Second")

    def test_host_polls_claim_once_and_record_idle_check(self):
        high = self.add("--priority", "P1")
        low = self.add("--priority", "P4")
        for task in [high, low]:
            self.cli("ready", task, "--actor", "human")
        with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
            results = list(pool.map(lambda _: self.cli("poll", "--actor", "worker"), range(8)))
        self.assertCountEqual([r["status"] for r in results], ["claimed"] + 7 * ["busy"])
        self.assertEqual(next(r["task"]["id"] for r in results if "task" in r), high)
        self.assertEqual(self.cli("poll", "--actor", "second")["status"], "idle")
        self.assertEqual(self.cli("poll", "--actor", "second", "--idle")["task"]["id"], low)
        cards = [r for r in self.cli("brief")["records"] if r["state"] == "agent"]
        self.assertCountEqual([r["title"] for r in cards], ["worker", "second"])
        self.assertTrue(all(r["lastPoll"] and not r.get("history") for r in cards))

    def test_shared_root_and_legacy_upgrade(self):
        home = self.base / "home"
        config = home / ("Library/Application Support" if os.uname().sysname == "Darwin" else ".config")
        env = dict(desktop_env(), HOME=str(home), XDG_CONFIG_HOME=str(config))
        for k in ["WORKDECK_CATALOG", "WORKDECK_HOME"]:
            env.pop(k, None)
        def run(*args):
            return subprocess.check_output([CLI, *args], env=env, text=True)
        root = home / "Github"
        root.mkdir(parents=True)
        (root / "untouched.md").write_text("existing product")
        legacy = config / "WorkDeck/Workspace"
        run("--dir", legacy, "init")
        idea = json.loads(run("--dir", legacy, "inbox", "add", "--body", "迁移和重试"))
        run("init")
        paths = json.loads(run("workspace.paths"))
        self.assertEqual(paths, {"root": str(root), "data": str(root / ".workdeck")})
        self.assertEqual(json.loads(run("show", idea["id"])), idea)
        self.assertEqual(json.loads(run("--dir", legacy, "show", idea["id"])), idea)
        run("inbox", "add", "--body", "新目录独有")
        run("init")
        self.assertEqual(len(json.loads(run("brief"))["records"]), 2)
        self.assertEqual((root / "untouched.md").read_text(), "existing product")
        other = home / "second"
        self.assertEqual(json.loads(run("workspace.use", "--path", other))["root"], str(other))
        self.assertEqual(json.loads(run("workspace.paths"))["data"], str(other / ".workdeck"))
        self.assertEqual(json.loads(run("brief"))["records"], [])
        # A redirected data directory cannot escape the chosen root.
        bad = home / "redirected"
        bad.mkdir()
        (bad / ".workdeck").symlink_to(other / ".workdeck", target_is_directory=True)
        self.assertNotEqual(subprocess.run([CLI, "workspace.use", "--path", bad], env=env,
                                           capture_output=True).returncode, 0)
        self.assertEqual(json.loads(run("workspace.paths"))["root"], str(other))

    def add(self, *extra):
        return self.cli(
            "add",
            "--title",
            "交付",
            "--body",
            "目标",
            "--criterion",
            "验证构建",
            *extra,
        )["id"]

    def test_plan_gate_rework_and_independent_verification(self):
        task = self.add("--review", "--assignee", "worker")

        def act(cmd, actor, *args, ok=True):
            return self.cli(cmd, task, "--actor", actor, *args, ok=ok)

        act("ready", "human")
        self.assertEqual([], self.cli("next", "--agent", "other"))
        act("claim", "other", ok=False)
        act("claim", "worker")
        act("check", "worker", "--index", "1", ok=False)
        act("plan", "worker", "--note", "验收 CLI")
        act("approve", "worker", ok=False)
        act("approve", "human")
        act("claim", "worker")
        act("check", "other", "--index", "1", ok=False)
        act("report", "worker", "--note", "完成", ok=False)
        act("check", "worker", "--index", "1")
        act("report", "worker", "--note", "完成", ok=False)
        report = ("--note", "完成", "--evidence", "用例通过", "--steps", "打开工作台")
        act("report", "worker", *report)
        child = act("delegate", "human")
        self.assertEqual(child["id"], act("delegate", "human")["id"])
        self.cli("claim", child["id"], "--actor", "worker", ok=False)
        self.cli("claim", child["id"], "--actor", "qa")
        act("accept", "worker", ok=False)
        act("reopen", "human", "--note", "体验入口须修改")
        act("claim", "worker")
        act("check", "worker", "--index", "1")
        act("report", "worker", *report)
        self.assertNotEqual(child["id"], act("delegate", "human")["id"])
        self.assertEqual("done", act("accept", "human")["state"])

    def test_concurrent_claim(self):
        t = self.add()
        self.cli("ready", t, "--actor", "human")

        def claim(i):
            return subprocess.run(
                [CLI, "--dir", self.data, "claim", t, "--actor", str(i)],
                capture_output=True,
            ).returncode

        with concurrent.futures.ThreadPoolExecutor(max_workers=12) as pool:
            codes = list(pool.map(claim, range(24)))
        self.assertEqual(1, codes.count(0))
        task = self.cli("show", t)
        self.assertEqual("doing", task["state"])
        self.assertEqual(1, sum(e["action"] == "claim" for e in task["history"]))

    def test_pack_dedup_retry_recovery_and_export(self):
        idea = self.cli("inbox", "add", "--body", "先保留我的原话")["id"]
        pack = self.base / "pack.json"
        proposal = {
            "title": "整理事项",
            "body": "范围",
            "criteria": ["可核验"],
            "priority": "P2",
        }
        pack.write_text(json.dumps({"idea": idea, "tasks": [proposal]}))
        self.assertEqual(
            "create", self.cli("inbox", "preview", idea, "--file", pack)[0]["mode"]
        )
        self.cli("inbox", "apply", idea, "--file", pack)
        self.assertEqual(
            "exists", self.cli("inbox", "apply", idea, "--file", pack)[0]["mode"]
        )
        t = self.cli("list")[0]["id"]
        other = self.cli("inbox", "add", "--body", "再提一次")["id"]
        pack.write_text(json.dumps({"idea": other, "tasks": [proposal]}))
        self.assertEqual(
            "link", self.cli("inbox", "apply", other, "--file", pack)[0]["mode"]
        )
        self.assertEqual({idea, other}, set(self.cli("show", t)["source"]))
        self.cli("ready", t, "--actor", "human")
        active = self.cli("claim", t, "--actor", "worker")
        # Emulate interruption after journal fsync, before record rename.
        (self.data / ".workdeck-pending.json").write_text(json.dumps([active]))
        self.assertEqual("doing", self.cli("show", t)["state"])
        self.assertFalse((self.data / ".workdeck-pending.json").exists())
        (self.data / ".env").write_text("fixture only")
        archive = self.base / "copy.zip"
        self.cli("export", "--path", archive)
        with zipfile.ZipFile(archive) as z:
            self.assertEqual(4, len(z.namelist()))
            self.assertNotIn(".env", z.namelist())
        dest = self.base / "copy"
        self.cli("init", dest=dest)
        self.assertEqual(
            3, self.cli("import", "--path", archive, dest=dest)["restored"]
        )
        restored = self.cli("show", t, dest=dest)
        self.assertEqual("blocked", restored["state"])
        self.assertFalse(restored.get("owner"))
        self.cli("import", "--path", archive, dest=dest, ok=False)

    def test_invalid_pack_is_atomic_and_stale_ui_fails(self):
        idea = self.cli("inbox", "add", "--body", "原文")["id"]
        pack = self.base / "bad.json"
        pack.write_text(
            json.dumps(
                {
                    "idea": idea,
                    "tasks": [
                        {"title": "A", "body": "B", "criteria": ["C"]},
                        {"title": "错"},
                    ],
                }
            )
        )
        self.cli("inbox", "apply", idea, "--file", pack, ok=False)
        self.assertEqual([], self.cli("list"))
        self.assertEqual("inbox", self.cli("show", idea)["state"])
        t = self.add("--priority", "P4", "--assignee", "agent")
        self.cli("update", t, "--priority", "P4", "--actor", "human")
        self.assertEqual("agent", self.cli("show", t)["assignee"])
        self.cli("ready", t, "--revision", "1", "--actor", "human", ok=False)
        self.cli("ready", t, "--actor", "human")
        self.assertEqual([], self.cli("next", "--actor", "agent"))
        self.assertEqual(t, self.cli("next", "--actor", "agent", "--idle")[0]["id"])

    def test_storage_boundaries(self):
        name = self.base / "personal/notes"
        self.cli("init", dest=name, ok=False)
        self.assertFalse(name.exists())
        trash = self.base / "invalid.zip"
        with zipfile.ZipFile(trash, "w") as z:
            z.writestr("../intruder", "outside")
        self.cli("import", "--path", trash, ok=False)
        self.assertFalse((self.base / "intruder").exists())
        outside = self.base / "outside"
        outside.mkdir()
        (self.data / "tasks").rmdir()
        (self.data / "tasks").symlink_to(outside)
        self.cli("brief", ok=False)
        self.assertEqual([], list(outside.iterdir()))

    def test_git_sync_private_fixture(self):
        def git(*args, cwd=None):
            subprocess.run(["git", *args], cwd=cwd, check=True, capture_output=True)

        remote = self.base / "upstream.git"
        git("init", "--bare", "-b", "main", remote)
        git("init", "-b", "main", self.data)
        git("remote", "add", "origin", remote, cwd=self.data)
        self.add()
        self.cli("sync", "pull", ok=False)
        git("add", ".", cwd=self.data)
        git(
            "-c",
            "user.name=WorkDeck Test",
            "-c",
            "user.email=test@example.invalid",
            "commit",
            "-m",
            "fixture",
            cwd=self.data,
        )
        git("push", "-u", "origin", "main", cwd=self.data)
        peer = self.base / "peer"
        git("clone", remote, peer)
        self.cli("inbox", "add", "--body", "另一台机器的想法", dest=peer)
        git("add", ".", cwd=peer)
        git(
            "-c",
            "user.name=WorkDeck Test",
            "-c",
            "user.email=test@example.invalid",
            "commit",
            "-m",
            "handoff",
            cwd=peer,
        )
        self.cli("sync", "push", dest=peer)
        self.cli("sync", "pull")
        self.assertEqual(1, len(self.cli("inbox", "list")))

    def test_recurring_schedules_cli_and_sync(self):
        fixed = self.cli(
            "schedule",
            "add",
            "--title",
            "每日站点健康检查",
            "--body",
            "核对线上站点与工作流状态",
            "--mode",
            "fixed",
            "--spec",
            "daily@09:00",
            "--tz",
            "UTC",
            "--target",
            "todo",
            "--priority",
            "P1",
            "--product",
            "workdeck",
            "--actor",
            "human",
        )
        self.assertTrue(fixed["id"].startswith("SCHED-"))
        self.assertEqual("active", fixed["state"])

        rolling = self.cli(
            "schedule",
            "add",
            "--title",
            "依赖清理与升级",
            "--body",
            "完成后 7 天再提醒",
            "--mode",
            "after_completion",
            "--spec",
            "7d",
            "--tz",
            "UTC",
            "--target",
            "todo",
            "--actor",
            "human",
        )
        self.assertEqual("after_completion", rolling["schedule_mode"])

        # Dry-run tick in the future previews due schedules without writing.
        preview = self.cli("schedule", "tick", "--now", "2099-01-10T10:00:00Z", "--dry-run")
        self.assertEqual(2, len(preview["due"]))
        self.assertEqual(0, len(preview.get("created") or []))

        # Real tick materializes both instances once; second tick is idempotent.
        first = self.cli("schedule", "tick", "--now", "2099-01-10T10:00:00Z")
        self.assertEqual(2, len(first["created"]))
        second = self.cli("schedule", "tick", "--now", "2099-01-10T10:05:00Z")
        self.assertEqual(0, len(second.get("created") or []))

        # Completing the after_completion TODO rolls next_run_at forward automatically.
        rolling_todo = next(
            r for r in first["created"] if r.get("schedule_id") == rolling["id"]
        )
        self.cli("todo", "set", rolling_todo["id"], "--state", "completed", "--actor", "human")
        updated_rolling = self.cli("show", rolling["id"])
        self.assertEqual("", updated_rolling.get("active_instance_id", ""))
        self.assertTrue(updated_rolling.get("next_run_at"))

        # LaunchAgent dry-run renders valid plist without touching ~/Library/LaunchAgents.
        daemon = self.cli("schedule", "install-daemon", "--interval", "600", "--dry-run")
        self.assertIn("com.aimake.workdeck.tick", daemon["plist_xml"])
        self.assertEqual(600, daemon["interval"])

        # Export & import preserves SCHED-* records cleanly.
        archive = self.base / "schedules-backup.zip"
        self.cli("export", "--path", archive)
        dest = self.base / "schedules-restored"
        self.cli("init", dest=dest)
        self.cli("import", "--path", archive, dest=dest)
        restored_schedules = self.cli("schedule", "list", dest=dest)
        self.assertEqual(2, len(restored_schedules))

    def test_notice_and_notifier_cli(self):
        # 1. OK heartbeat writes zero notice markdown files.
        ok_res = self.cli(
            "notice",
            "report",
            "--key",
            "site:aimake.cc",
            "--status",
            "ok",
            "--title",
            "aimake.cc healthy",
            "--actor",
            "site-monitor",
        )
        self.assertEqual("heartbeat_ok", ok_res["action"])
        self.assertEqual([], list((self.data / "notices").glob("NOTICE-*.md")))

        # 2. Failure debounce: threshold=2 stays debounced on 1st fail, opens NOTICE on 2nd fail.
        f1 = self.cli(
            "notice",
            "report",
            "--key",
            "site:blog.aimake.cc",
            "--status",
            "fail",
            "--severity",
            "warning",
            "--title",
            "blog.aimake.cc HTTP 502",
            "--body",
            "Edge timeout",
            "--product",
            "blog",
            "--threshold",
            "2",
            "--actor",
            "site-monitor",
        )
        self.assertEqual("debounced", f1["action"])
        self.assertEqual([], list((self.data / "notices").glob("NOTICE-*.md")))

        f2 = self.cli(
            "notice",
            "report",
            "--key",
            "site:blog.aimake.cc",
            "--status",
            "fail",
            "--severity",
            "warning",
            "--title",
            "blog.aimake.cc HTTP 502",
            "--body",
            "Edge timeout x2",
            "--product",
            "blog",
            "--threshold",
            "2",
            "--actor",
            "site-monitor",
        )
        self.assertEqual("opened", f2["action"])
        notice_id = f2["notice"]["id"]
        self.assertTrue(notice_id.startswith("NOTICE-"))

        # 3. List, snooze, and promote to TODO.
        listed = self.cli("notice", "list", "--state", "open")
        self.assertEqual([notice_id], [r["id"] for r in listed])

        snoozed = self.cli("notice", "snooze", notice_id, "--for", "24h", "--actor", "human")
        self.assertEqual("snoozed", snoozed["state"])

        promoted = self.cli(
            "notice", "promote", notice_id, "--target", "todo", "--priority", "P1", "--actor", "human"
        )
        self.assertTrue(promoted["id"].startswith("TODO-"))
        self.assertEqual("promoted", self.cli("show", notice_id)["state"])

        # 4. Notifier status gracefully reports missing local config.
        st = self.cli("notifier", "status")
        self.assertIn("config_path", st)

    def test_memory_workbench_v2_cli(self):
        root = self.base / "mem-ws"
        data = root / ".workdeck"
        root.mkdir(parents=True)
        (root / "RULES.md").write_text("# Rules\nStrictly read-only.\n")
        def mcli(*args, ok=True):
            p = subprocess.run(
                [CLI, "--catalog-root", str(root), "--dir", str(data), *args],
                env=desktop_env(),
                text=True,
                capture_output=True,
            )
            if not ok:
                self.assertNotEqual(p.returncode, 0, args)
                return p.stderr
            self.assertEqual(p.returncode, 0, p.stderr)
            return json.loads(p.stdout) if p.stdout.strip().startswith(("{", "[")) else p.stdout.strip()

        mcli("init")
        mcli(
            "memory", "add",
            "--id", "ws-rules",
            "--title", "Workspace Rules",
            "--path", "$WORKSPACE_ROOT/RULES.md",
            "--domain", "global",
            "--mode", "always",
            "--tags", "go,rules",
        )
        mcli(
            "memory", "add",
            "--id", "broken-ref",
            "--title", "Broken Ref",
            "--path", "$WORKSPACE_ROOT/MISSING.md",
            "--domain", "open-source",
            "--tags", "legacy",
        )

        by_tag = mcli("memory", "list", "--tag", "rules")
        self.assertEqual(["ws-rules"], [x["id"] for x in by_tag["links"]])

        by_q = mcli("memory", "list", "--q", "MISSING.md")
        self.assertEqual(["broken-ref"], [x["id"] for x in by_q["links"]])

        by_broken = mcli("memory", "list", "--broken")
        self.assertEqual(["broken-ref"], [x["id"] for x in by_broken["links"]])

        doc = mcli("memory", "doctor")
        self.assertFalse(doc["healthy"])
        self.assertEqual(1, doc["summary"]["missing_files"])

        p1 = mcli("memory", "propose", "--title", "Keep tests fast", "--note", "Use t.TempDir()", "--domain", "open-source", "--actor", "cursor")
        p2 = mcli("memory", "propose", "--title", "Discard me", "--note", "Temporary", "--domain", "global", "--actor", "cursor")
        inbox = mcli("memory", "inbox")
        self.assertEqual(2, inbox["inbox_count"])
        self.assertEqual(2, len(inbox["items"]))

        prom = mcli("memory", "promote", p1["inbox_id"], "--id", "fast-tests", "--mode", "on_demand", "--tags", "testing,go")
        self.assertEqual("fast-tests", prom["id"])
        self.assertEqual(1, prom["inbox_count"])

        dropped = mcli("memory", "inbox.drop", p2["inbox_id"])
        self.assertEqual(0, dropped["inbox_count"])

        mcli("memory", "propose", "--title", "Temp clear", "--note", "Clear me")
        cleared = mcli("memory", "inbox.clear")
        self.assertEqual(1, cleared["cleared"])
        self.assertEqual(0, cleared["inbox_count"])
        self.assertEqual("# Rules\nStrictly read-only.\n", (root / "RULES.md").read_text())


if __name__ == "__main__":
    unittest.main(verbosity=2)
