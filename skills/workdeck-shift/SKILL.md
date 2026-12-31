---
name: workdeck-shift
description: Run a stratified WorkDeck agent shift on demand when an agent has idle quota. Claims and completes 1-3 quick self-contained ready tasks end-to-end, surfaces blocked or decision-required tasks with clear options, audits pending verify and stale doing items, and delivers concise project-level strategic recommendations. Trigger on "/workdeck-shift", "值班", "认领任务", "帮我刷一遍 WorkDeck", "看看今天能做什么任务", or "triage WorkDeck".
---

# WorkDeck Shift (Stratified Agent Dispatch)

Run a single, self-contained WorkDeck shift so the user never has to repeat daily triage and dispatch instructions. Support three optional modes parsed from the user prompt:

- `mixed` (default): Execute all 4 layers (quick wins, hard/decision triage, hygiene audit, strategic advice).
- `quick`: Focus on Layer 1 only (claim and ship 1-3 quick verifiable tasks, then report).
- `analyze`: Read-only mode. Skip Layer 1 claiming and code edits; deliver Layers 2, 3, and 4 only.

## Step 0: Workspace Snapshot and Identity

1. Identify your agent handle (for example: `gemini`, `claude`, `codex`, `cursor`, `opencode`, `agy`).
2. Inspect the live WorkDeck workspace (`--dir ~/Github/.workdeck`) in read-only mode first:

```bash
actor=codex  # Set to the actual executor.
wd() { workdeck --dir "$HOME/Github/.workdeck" "$@"; }
wd status
wd list --state verify
wd list --state blocked
wd todo list --state todo --priority P1
wd next --actor "$actor"
```

3. Read the catalog or recent ship log when strategic context is needed (`wd catalog`, `wd sync history --limit 15`).

## Layer 1: Quick Wins (Claim and Ship 1-3 Tasks)

Skip this layer if the user asked for `analyze` mode.

Select 1 to 3 `ready` tasks or open TODOs that satisfy ALL of these criteria:

- Clear, unambiguous acceptance criteria with no product or UX trade-off requiring human approval.
- Small, self-contained blast radius (docs, tests, small bug fixes, lint/CI cleanup, localized refactors, or clearly scoped polish).
- Verifiable locally without missing credentials, paid APIs, or blocked host permissions.

For each selected task:

1. Read the latest ID and revision. Claim only authorized work. In a shared workspace, stop on pending_claim and wait for confirmed=true on the executing host.

```bash
wd claim "$task_id" --actor "$actor" --revision "$revision"
```

2. Execute in an isolated git worktree (never edit a repo's clean `main` checkout directly):

```bash
git -C <repo> worktree add /tmp/<repo>-<short-slug> -b <type>/<short-slug>
```

3. Implement the fix, run unit tests and typechecks, and verify the diff is clean.
4. Record progress and handoff cleanly in WorkDeck:

```bash
wd check "$task_id" --actor "$actor" --index "$index"
wd report "$task_id" --actor "$actor" --note "$outcome" --steps "$steps" --evidence "$evidence"
```

5. Never push to remote, merge to `main`, publish packages, or trigger destructive actions unless the user explicitly authorized it in the current session. If host-only push or build is needed, leave the worktree commit SHA in the task report or assign a handoff note to `grok-bot`.

## Layer 2: Hard, Blocked, or Decision-Required Items

Scan remaining `ready`, `doing`, `blocked`, and high-priority `inbox` items for tasks that cannot be solved autonomously because they involve:

- Product, UX, or architectural trade-offs that require the user to decide.
- Technical blockers, missing credentials, environment limits, or external dependencies.
- Underspecified or conflicting requirements.

Do NOT guess or write speculative code for these. For each item (cap at top 5 highest-impact items), report:

- Record ID, product, and title.
- Exact blocker or open question.
- 2 to 3 concrete options with one recommended default.
- The exact yes/no or A/B decision needed from the user to unblock it.

## Layer 3: Hygiene, Pending Verify, and Stale Doing Audit

Inspect operational health across the workspace:

- Pending `verify`: List tasks already completed by agents that are waiting for user review or acceptance (`workdeck task accept <ID>`).
- Stale `doing`: Flag tasks stuck in `doing` for more than 24 hours without updates, and suggest whether to resume, hand off, or release back to `ready`.
- Duplicate or obsolete items: Flag obvious duplicates or superseded TODOs that can be closed.

## Layer 4: Strategic and Project-Level Recommendations

Step back from individual tickets and provide a concise, opinionated executive brief grounded in the current workspace state:

- Focus next: Identify the 1 to 2 products or workstreams with the highest leverage right now and explain why.
- Pause or converge: Point out scattered low-ROI tasks, over-engineered side tracks, or parallel WIP that should be deferred or merged.
- Next-shift plan: Suggest 1 to 2 concrete follow-up shifts or tasks to queue once the user makes the Layer 2 decisions.

## Final Shift Report Format

Deliver a concise, scannable report in the user's language (default Chinese) structured into these 4 sections:

1. **已完成（Layer 1）**: Task ID, outcome, commit/worktree, and verification result (or note `analyze` mode / no safe quick wins found).
2. **需要你拍板 / 疑难阻塞（Layer 2）**: Numbered list of decisions with recommended options so the user can reply with short codes (for example: "1选A，2先搁置").
3. **待验收与积压清理（Layer 3）**: Compact bullets for `verify` items and stale `doing` items.
4. **项目与战略建议（Layer 4）**: 3 to 5 crisp bullets on what to push, what to pause, and the recommended next move.
