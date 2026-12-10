#!/usr/bin/env python3
"""
WorkDeck V3.3 GitHub Issue 单向协作脚本（零第三方依赖）

1. import: 将 GitHub Issue 事件 JSON 解析后调用 `workdeck add` 入库到 `.workdeck`，
   自动填充 kind / priority / product / reporter / source_channel=github-issue / issue_url。
2. close:  当任务进入 `done` 且包含 `issue_url` 时，调用 `gh issue comment` + `gh issue close`
   单向回写交付摘要并关闭对应 GitHub Issue（不做双向同步，避免状态冲突）。
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from pathlib import Path


def parse_issue_form(body: str) -> dict[str, str]:
    sections: dict[str, str] = {}
    current = ""
    buf: list[str] = []
    for line in (body or "").splitlines():
        m = re.match(r"^###\s+(.+?)\s*$", line)
        if m:
            if current:
                sections[current] = "\n".join(buf).strip()
            current = m.group(1)
            buf = []
        elif current:
            buf.append(line)
    if current:
        sections[current] = "\n".join(buf).strip()
    return sections


def clean_field(value: str) -> str:
    val = (value or "").strip()
    return "" if val in ("_No response_", "None", "") else val


def cmd_import(args: argparse.Namespace) -> int:
    payload = json.loads(Path(args.event).read_text(encoding="utf-8"))
    issue = payload.get("issue") or payload
    title = re.sub(r"^\[WorkDeck\]\s*", "", (issue.get("title") or "").strip())
    if not title:
        print("missing issue title", file=sys.stderr)
        return 1

    sections = parse_issue_form(issue.get("body") or "")
    kind = clean_field(sections.get("任务类型", "")) or "feature"
    priority = clean_field(sections.get("优先级", "")) or "P2"
    product = clean_field(sections.get("所属产品线（可选）", ""))
    desc = clean_field(sections.get("背景与目标", "")) or (issue.get("body") or "").strip() or title
    criteria_raw = clean_field(sections.get("验收标准（每行一条，可选）", ""))
    criteria = [line.lstrip("-* ").strip() for line in criteria_raw.splitlines() if line.strip()]
    if not criteria:
        criteria = ["完成 Issue 中描述的目标并附验证证据"]
    review_text = sections.get("评审选项", "")
    need_review = "[x]" in review_text.lower()

    reporter = (issue.get("user") or {}).get("login") or os.environ.get("GITHUB_ACTOR") or "github"
    issue_url = issue.get("html_url") or ""

    cmd = [
        args.bin,
        "--dir",
        args.dir,
        "add",
        "--title",
        title,
        "--body",
        desc,
        "--priority",
        priority,
        "--kind",
        kind,
        "--reporter",
        reporter,
        "--source-channel",
        "github-issue",
        "--actor",
        "workdeck-bot",
    ]
    if product:
        cmd += ["--product", product]
    if issue_url:
        cmd += ["--issue-url", issue_url]
    if need_review:
        cmd.append("--review")
    for c in criteria:
        cmd += ["--criterion", c]

    res = subprocess.run(cmd, capture_output=True, text=True)
    if res.returncode != 0:
        print(res.stderr or res.stdout, file=sys.stderr)
        return res.returncode
    print(res.stdout.strip())
    return 0


def cmd_close(args: argparse.Namespace) -> int:
    show = subprocess.run(
        [args.bin, "--dir", args.dir, "show", args.task_id],
        capture_output=True,
        text=True,
    )
    if show.returncode != 0:
        print(show.stderr or show.stdout, file=sys.stderr)
        return show.returncode
    rec = json.loads(show.stdout)
    issue_url = rec.get("issue_url") or ""
    if not issue_url:
        print(f"task {args.task_id} has no issue_url, skipping")
        return 0
    if rec.get("state") != "done" and not args.force:
        print(f"task {args.task_id} is in state '{rec.get('state')}', not 'done'", file=sys.stderr)
        return 1

    comment_lines = [
        f"WorkDeck 任务 `{rec['id']}` 已验收完成。",
        "",
        f"**交付摘要**：{rec.get('report') or '已完成并通过验收。'}",
    ]
    if rec.get("steps"):
        comment_lines += ["", f"**体验方式**：{rec['steps']}"]
    comment = "\n".join(comment_lines)

    if args.dry_run:
        print(f"[dry-run] gh issue comment {issue_url}\n{comment}\n[dry-run] gh issue close {issue_url}")
        return 0

    for gh_cmd in (
        ["gh", "issue", "comment", issue_url, "--body", comment],
        ["gh", "issue", "close", issue_url, "--reason", "completed"],
    ):
        r = subprocess.run(gh_cmd, capture_output=True, text=True)
        if r.returncode != 0:
            print(r.stderr or r.stdout, file=sys.stderr)
            return r.returncode
    print(f"closed {issue_url}")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="WorkDeck GitHub Issue 单向协作工具")
    parser.add_argument("--bin", default="workdeck", help="workdeck CLI 路径")
    parser.add_argument("--dir", required=True, help=".workdeck 工作区数据目录")
    sub = parser.add_subparsers(dest="command", required=True)

    p_imp = sub.add_parser("import", help="从 GitHub Issue JSON 导入到 .workdeck")
    p_imp.add_argument("--event", required=True, help="GitHub event JSON 文件路径")
    p_imp.set_defaults(func=cmd_import)

    p_cls = sub.add_parser("close", help="将已验收的 WorkDeck 任务单向回写并关闭 Issue")
    p_cls.add_argument("task_id", help="TASK-xxx 编号")
    p_cls.add_argument("--dry-run", action="store_true", help="仅预览命令不调用 gh")
    p_cls.add_argument("--force", action="store_true", help="即使任务非 done 也允许回写")
    p_cls.set_defaults(func=cmd_close)

    args = parser.parse_args()
    return args.func(args)


if __name__ == "__main__":
    raise SystemExit(main())
