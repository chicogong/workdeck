# WorkDeck

[简体中文](README.md) · English

[![CI](https://github.com/chicogong/workdeck/actions/workflows/check.yml/badge.svg?branch=develop)](https://github.com/chicogong/workdeck/actions/workflows/check.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-146554)](LICENSE)
[![Preview](https://img.shields.io/badge/preview-0.5.0--dev.1-146554)](https://github.com/chicogong/workdeck/releases/tag/v0.5.0-dev.1)
[![Mac app](https://img.shields.io/badge/Mac_app-Apple_Silicon-333333)](https://github.com/chicogong/workdeck/releases)
[![CLI](https://img.shields.io/badge/CLI-macOS_%7C_Linux-29495a)](packaging/npm/README.md)

Give an idea to an agent today. When you come back to your Mac, see who took it, what they delivered, and how to try it. WorkDeck keeps that trail in local Markdown files.

![The native Mac inbox shows a coastal observation card ready for review, its acceptance checklist and steps to try it](docs/images/review.png)

*Tide Notes, Atlas and Finch are fictional examples in a temporary workspace. The preview interface is in Chinese.*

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

![The Mac coordinator turns a fictional offline-route idea into a task and two acceptance criteria. The conversation is mock data.](docs/images/coordinator.png)

![The worker view shows the task Atlas owns and the controls for opening its host conversation](docs/images/worker.png)

## Get the preview

- **Mac app.** Download and unzip WorkDeck.app for Apple Silicon running macOS 13 or later. The development build is ad-hoc signed and has not been notarized by Apple. The CLI is included. [Download the preview](https://github.com/chicogong/workdeck/releases/tag/v0.5.0-dev.1)
- **CLI.** Run `npm install -g workdeck@dev` to install the preview from the public npm registry, then check `workdeck --version`. The package includes native executables for macOS and Linux on arm64 and x86_64. For offline installation, use the `.tgz` from the same release. [Public npm package](https://www.npmjs.com/package/workdeck) · [Package guide](packaging/npm/README.md)

Try the CLI with fictional data in a temporary directory:

```sh
demo=$(mktemp -d)
workdeck --dir "$demo" init
workdeck --dir "$demo" inbox add --body 'Let a reader save a coastal walk offline.'
workdeck --dir "$demo" brief
```

## Use the Mac workspace

The work tray puts pending decisions first. Type an idea and press Return, or drag in text, a link or a file reference. Drag an idea into personal to-dos to keep a link to its source. Drag to reorder to-dos and use the checkbox to complete them. ⌘N focuses capture and ⌘F searches the current list.

Select a product to read its purpose, blueprint, next step and associated repositories. The library opens Markdown in the detail pane. Select the coordinator or a worker to see its queue or start a conversation. Use the picker in the coordinator pane to select Codex or OpenCode. Install the chosen CLI and configure its model or account first. Each provider restores its own conversation. Stream replies, interrupt a turn, and review command, file and permission requests in the detail pane. New Codex chats use a read-only sandbox and appear under the workspace root in the standard layout. After the first message, search Codex for `WorkDeck ·` and words from that message, or select **在 Codex 打开** after the reply to continue the same chat on this Mac. WorkDeck keeps the thread ID. Other hosts remain available in the conversation menu. Finder and host-opening actions require macOS.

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

## Storage, backup and sync

`inbox/`, `todos/`, `tasks/` and `catalog/` hold one Markdown file per record. Front matter stores identity, revision, owner and events. The body holds the idea, plan, checklist and delivery. WorkDeck replays interrupted write batches under the shared directory lock. Preserve section markers when editing Markdown by hand.

Use `workdeck export --path backup.zip`, initialize a new empty store, then run `workdeck --dir /path/to/new-store import --path backup.zip`. The archive contains protocol records. Product code, referenced files and Git history stay in their own locations. Active tasks are restored as blocked so ownership can be checked.

For a **Local-First + GitHub-Backed** setup, start from the public **[workdeck-workspace-template](https://github.com/chicogong/workdeck-workspace-template)** repository (**Use this template** → create a private repo). It ships with `AGENTS.md`, CI schema validation (`validate.yml`), and mobile GitHub Issue capture (`issue-to-workdeck.yml`) so cloud agents (ChatGPT, Claude, Copilot) and local tools share one Git-backed store. Use `workdeck sync status|pull|push` for explicit handoff, or `workdeck sync auto` to stage protocol records, auto-commit, rebase-pull (with automatic abort on conflict), and push. Local MCP clients can connect directly via `workdeck mcp` (`stdio` by default, or optional `--http 127.0.0.1:8787 --token ...`). See [docs/github-backed-workspace.md](docs/github-backed-workspace.md) for the full architecture.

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
