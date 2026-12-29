# WorkDeck

[简体中文](README.md) · English

[![CI](https://github.com/chicogong/workdeck/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/chicogong/workdeck/actions/workflows/check.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-146554)](LICENSE)
[![Release](https://img.shields.io/badge/release-v1.9.3-146554)](https://github.com/chicogong/workdeck/releases/tag/v1.9.3)
[![Mac app](https://img.shields.io/badge/Mac_app-Apple_Silicon-333333)](https://github.com/chicogong/workdeck/releases)
[![CLI](https://img.shields.io/badge/CLI-macOS_%7C_Linux-29495a)](packaging/npm/README.md)

Give an idea to an agent today. When you come back to your Mac, see who took it, what they delivered, and how to try it. WorkDeck keeps that trail in local Markdown files.

![WorkDeck Mission Board showing live KPIs, agent status, priority to-dos, and pending approvals](docs/images/dashboard-v1.png)

*Nebula Notes shown above is the built-in one-click demo dataset, which can be cleared anytime without touching real records.*

## Zero-Friction Setup: Let Your AI Install It

Hand [`INSTALL_BY_AI.md`](INSTALL_BY_AI.md) to **Cursor, Claude Code, Codex, Gemini, or OpenCode** and ask it to install and configure WorkDeck for you.

- 1-page quick guide: [`docs/guide.md`](docs/guide.md)
- [Remote capture from a phone, tablet, computer, or cloud session](docs/remote-and-agents-guide.md) (in Chinese)
- Orchestrator integration (T3 Code / Orca / MCP): [`docs/orchestrator-integration.md`](docs/orchestrator-integration.md)
- AI-native extensibility & contribution guide: [`docs/extension-architecture.md`](docs/extension-architecture.md) · [`CONTRIBUTING_FOR_AI.md`](CONTRIBUTING_FOR_AI.md)

## Why build it?

A chat is a good place to explore an idea. A repository is a good place to keep the implementation. When several tools work on the same product, the decision, the person who claimed it and the instructions for trying the result often wind up in different places. WorkDeck keeps those handoffs together.

| What gets lost | How WorkDeck handles it |
| --- | --- |
| A casual idea turns into a queue of unwanted tasks | Capture the original words. A coordinator proposes tasks. Review the proposal and open only the items you want someone to take. |
| Two agents start the same task | Workers poll the same CLI. On one machine, a directory lock makes picking a task and recording its owner one operation. A worker that already holds a task skips the next tick. |
| A “done” message leaves you guessing how to try the change | Workers submit a result, evidence and hands-on steps. Accept the delivery, return it for revision or delegate a separate verification task. |
| A new tool needs the product context all over again | Product cards link the blueprint, repositories and related work. A new worker can pick up the same files and IDs. |

## From an idea to an accepted delivery

Capture → triage → open for work → claim → review a plan when required → deliver evidence → accept. Personal to-dos can be checked off directly.

People decide what is worth doing and whether the result works. The Mac coordinator streams a conversation from the selected local Codex or OpenCode CLI. Workers use their existing execution environments and schedulers. Two skills describe the coordinator and worker roles. The Go CLI enforces task transitions for both the Mac app and local browser interface. Git or ZIP supports handoff between machines with one active machine at a time.

![WorkDeck live completion timeline with Git commits, colored Bot attribution, and proactive discovery stats](docs/images/timeline-v1.9.png)

![WorkDeck delivery review pane showing summary, acceptance checklist, verification steps, and visual activity timeline](docs/images/review-v1.png)

![WorkDeck built-in user guide with one-click AI setup copy and demo data controls](docs/images/guide-v1.png)

## Get v1.9.3

[Codex workers](docs/codex-worker.md) can pick up assigned tasks by product and priority. Coding runs use isolated Git worktrees in locally authorized repositories and submit evidence for independent review.

- **Mac app.** Download and unzip WorkDeck.app for Apple Silicon running macOS 13 or later. The development build is ad-hoc signed and has not been notarized by Apple. The CLI is included. [Download v1.9.3](https://github.com/chicogong/workdeck/releases/tag/v1.9.3)
- **CLI.** Run `npm install -g workdeck@latest` to install the stable release from the public npm registry, then check `workdeck --version`. The package includes native executables for macOS and Linux on arm64 and x86_64. For offline installation, run `npm pack workdeck@latest` while online to download the npm tarball `workdeck-<version>.tgz`, then run `npm install -g ./workdeck-<version>.tgz` on the offline machine (the GitHub Release currently ships only the Mac app ZIP and its checksum, not a `.tgz`). [Public npm package](https://www.npmjs.com/package/workdeck) · [Package guide](packaging/npm/README.md)

Try the CLI with fictional data in a temporary directory:

```sh
demo=$(mktemp -d)
workdeck --dir "$demo" init
workdeck --dir "$demo" inbox add --body 'Let a reader save a coastal walk offline.'
workdeck --dir "$demo" brief
```

## Use the Mac workspace

The work tray puts pending decisions first. Type an idea and press Return, or drag in text, a link or a file reference. Drag an idea into personal to-dos to keep a link to its source. Drag to reorder to-dos and use the checkbox to complete them. ⌘N focuses capture and ⌘F searches the current list.

Select a product to read its purpose, blueprint, next step and associated repositories. The library opens Markdown in the detail pane. Open **Assistant** in the sidebar for a two-tab experience: **Briefing** combines a 0ms local Blocked Radar with an async BYOA **AI Briefing** (`focus_priority`, `risk_alert`, and cross-agent `delegate_review`, powered by local `opencode run --archived` or `.workdeck/triage-config.json` without polluting chat history — see [`docs/triage-engine-byoa-rfc.md`](docs/triage-engine-byoa-rfc.md)), while **Chat** runs isolated Codex or OpenCode conversations with streaming, interruption, and session persistence. Select a worker to inspect its queue. New Codex chats use a read-only sandbox and appear under the workspace root in the standard layout; after the first message, search Codex for `WorkDeck ·` or select **在 Codex 打开** to continue on this Mac. Other hosts remain available in the conversation menu. Finder and host-opening actions require macOS.

The default root is `~/Github`. Working records live in `~/Github/.workdeck/`. Use Workspace Settings (⌘,) or `workdeck workspace.paths` to see both paths. `workdeck workspace.use --path /path/to/root` changes the shared selection. `--dir` or `WORKDECK_HOME` selects an explicit data directory. Catalog overrides use `--catalog-root` or `WORKDECK_CATALOG`. On upgrade, stop older workers and the older app before opening the default root. The first migration retains the original store.

## Connect a worker

Here **Super Agent** means the coordinator role. It turns your intent into scoped tasks and acceptance criteria. Workers use their own hosts and schedules, and you decide whether to accept a delivery. Read the workflow and both bundled role skills under Workspace Settings → Skills and workflow, or run `workdeck workflow` and `workdeck skills.show --title workspace-worker`. Once the CLI is installed, use `workdeck` in your terminal. The Mac app includes a matching executable for standalone use. [Workflow and design references (Chinese)](docs/agent-workflow.md) · [Coordinator skill](skills/workspace-coordinator/SKILL.md) · [Worker skill](skills/workspace-worker/SKILL.md)

In Workspace Settings, view the installed status and file location of each skill. Installing a bundled skill from the app writes the chosen skill into the data directory’s `.agents/skills/`. Choose a worker and copy the polling instruction into its host scheduler. Each invocation of `poll` records a check-in. Start work on `claimed`; stop the tick on `idle` or `busy`.

```sh
workdeck inbox prompt IDEA_ID
workdeck inbox preview IDEA_ID --file proposal.json
workdeck inbox apply IDEA_ID --file proposal.json --actor coordinator
workdeck ready TASK_ID --actor coordinator
workdeck poll --actor finch
workdeck show TASK_ID
workdeck check TASK_ID --actor finch --index 1
workdeck report TASK_ID --actor finch --note 'Saved route opens offline' --evidence 'Offline check passed' --steps 'Save a route, disconnect, then reopen it.'
```

Substitute the IDs WorkDeck returns. P0–P3 are eligible for normal polling. Add `--idle` to include open P4 work. Use `progress`, `block` or `release` as needed. After confirming a stopped worker, use `reclaim` with the current revision and a reason. See `workdeck help` for all commands.

## Recurring schedules (`SCHED-*` · Multi-device & Multi-AI)

Recurring rules live as Git-synced Markdown templates in `.workdeck/schedules/SCHED-*.md` so any AI client (CLI or MCP) on any machine can inspect due schedules via `workdeck brief` (`schedules_due`) or `workdeck schedule list`:

- **Fixed calendar (`fixed`)**: 5-field cron or readable shorthands (`daily@09:00`, `weekdays@09:00`, `weekly@mon 09:00`, `monthly@1 09:00`, `hourly`) with `miss_policy` (`catch_up_once` | `skip`).
- **After completion (`after_completion`)**: rolling intervals (`12h`, `7d`, `2w`, `1m`) that automatically roll `next_run_at` forward when the materialized `TODO-*` or `TASK-*` is closed.
- **Flexible period (`flexible`)**: period buckets (`daily`, `weekly`, `biweekly`, `monthly`, `quarterly`).
- **Runtime controls & Agent claim badges**: Both the Web UI and macOS native app highlight active runs and which Agent claimed them (e.g. `● Running · claude-code`), filter by `Running` / `Idle`, and let you trigger idle schedules on demand (`Run Now` / `workdeck schedule run` / MCP `workdeck_run_schedule`), pause, or edit inline.
- **Bilingual Settings (ZH / EN)**: Switch between Simplified Chinese and English live in Web Settings (`⚙`) or macOS App Settings; preference is stored locally without modifying workspace records.

```sh
workdeck schedule add --title 'Weekly dependency audit' --body 'Run security & build checks' --mode fixed --spec 'weekly@mon 09:00' --target todo
workdeck schedule add --title 'Clean build caches' --body 'Repeat 14 days after completion' --mode after_completion --spec 14d --target todo
workdeck schedule run SCHED_ID     # Materialize an idle schedule immediately
workdeck schedule tick --dry-run
workdeck schedule install-daemon   # Single macOS launchd heartbeat (com.aimake.workdeck.tick)
```

See [`docs/recurring-schedules-rfc.md`](docs/recurring-schedules-rfc.md) for the full design.

## Notices & local Notifier (`NOTICE-*`)

High-frequency health checks and transient alerts stay separate from actionable `TODO` / `TASK` records, keeping Git history quiet on healthy ticks while alerting on real transitions:

- **Zero Git noise on healthy heartbeats**: `status=ok` only updates local `.runtime/probes.json` (excluded from Git via `.git/info/exclude`, or `.gitignore` on `syncInit`).
- **Deduplication & threshold debouncing**: `status=fail` aggregates by `key` and writes `notices/NOTICE-<16-hex>.md` only after consecutive failures hit `--threshold`. When open notices exist, the Web UI shows a compact top banner with one-click **Promote to TODO**, **Snooze 24h**, and **Dismiss**.
- **Local multi-channel delivery**: Channel secrets live outside Git in `~/.config/workdeck/notifiers.yaml` (override with `WORKDECK_NOTIFIERS_CONFIG`), supporting **Bark**, **Webhook**, and **macOS notifications** with quiet hours and optional `critical` bypass.
- **Internal task hooks**: `report` (entering `verify`) and `block` (`blocked` / `need_decision`) dispatch lightweight edge notifications directly without writing `NOTICE-*.md` files (disable with `WORKDECK_DISABLE_INTERNAL_NOTICES=1`).

```sh
workdeck notice report --key site:example --status fail --severity critical --title 'example HTTP 502' --threshold 2
workdeck notice report --key site:example --status ok    # Auto-resolves and sends recovery notification
workdeck notice list --state open
workdeck notice promote NOTICE_ID --target todo --priority P1
workdeck notifier status
workdeck notifier test --channel bark --severity info
```

See [`docs/notice-and-notifiers-rfc.md`](docs/notice-and-notifiers-rfc.md) for the full RFC and sample config.

## Storage, backup and sync

`inbox/`, `todos/`, `tasks/`, `schedules/`, `notices/` and `catalog/` hold one Markdown file per record. Front matter stores identity, revision, owner and events. The body holds the idea, plan, checklist and delivery. WorkDeck replays interrupted write batches under the shared directory lock. Preserve section markers when editing Markdown by hand.

Use `workdeck export --path backup.zip`, initialize a new empty store, then run `workdeck --dir /path/to/new-store import --path backup.zip`. The archive contains protocol records. Product code, referenced files and Git history stay in their own locations. Active tasks are restored as blocked so ownership can be checked.

To capture a TODO remotely, connect to an agent session on an awake computer or select a cloud environment with the WorkDeck CLI and an authorized copy of your data. Try asking it to “Check for duplicates, add one P2 TODO to review the PDF export, sync just that entry, and return the ID and remote commit. Do not start the task.” If the agent can only view a screen or read the repository, it can prepare a draft.

WorkDeck refreshes local files automatically and supports optional fast-forward auto-pull in the desktop app settings (skipped when the checkout is dirty or diverged). For manual sync across machines, keep the data directory in a private Git repository. Review any workflows included with the optional [workspace template](https://github.com/chicogong/workdeck-workspace-template). Everyday capture works without Issues or GitHub Actions. Check `workdeck workspace.paths` and the upstream branch. Run `workdeck sync pull` on a clean checkout. Review all changes before `workdeck --json sync auto`, which can commit multiple records. Verify `pushed` and the remote commit, then pull on the other machine and look up the ID. A checkout without an upstream may only commit locally.

## Build and verify

The native app build requires Go 1.25 or later and the macOS Swift toolchain.

```sh
./scripts/build.sh
open build/WorkDeck.app
go test -race ./...
go vet ./...
python3 scripts/test_flow.py
WORKDECK_TEST_OPENCODE="$(command -v opencode)" swift test
NODE_PATH="$(npm root -g)" node scripts/test_ui.cjs
WORKDECK_TEST_OPENCODE="$(command -v opencode)" swift scripts/test_desktop.swift
```

The OpenCode integration runs the installed CLI (2.4.3 in CI) against a loopback model in a temporary account. Omit `WORKDECK_TEST_OPENCODE` to run the Codex fixture and other regressions on their own.

The web test uses Playwright and Chrome. The desktop test needs Accessibility permission for the test host. Both run against temporary records. Use `./scripts/package-dev.sh` for the Mac ZIP and `./scripts/package-npm.sh` for the standalone CLI package. The release version comes from `VERSION`. [Product blueprint (Chinese)](BLUEPRINT.md) · [Design review (Chinese)](DESIGN.md)

## Catalog and license

On first initialization, WorkDeck indexes local repositories and their Markdown documents. Run `workdeck catalog.scan` to refresh. The optional `.workdeck/catalog.json` preserves curated sources separately. [Catalog configuration](docs/catalog.md)

WorkDeck code, documentation and bundled artwork are licensed under the [MIT License](LICENSE). Identify the publisher when using the WorkDeck name or logo. Both the Mac and npm distributions include third-party notices.
