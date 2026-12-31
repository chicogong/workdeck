# Workspace Onboarding Guide

WorkDeck works out of the box on any multi-repository folder with zero private hardcoding. When you want cleaner product grouping (separating core products from infra/ops repos) and noise-free library tiers (`active` / `snapshot` / `archive`), you can either let your AI coding agent configure it automatically or copy the templates below.

## One-Step AI Agent Setup (Claude Code / Codex / Cursor / Gemini CLI / OpenCode)

Install the bundled onboarding skill into your workspace root:

```bash
workdeck skills.install --title workspace-onboarding --state root
```

Or read it directly from any agent without installing:

```bash
workdeck skills.show --title workspace-onboarding
```

Then ask your agent:

> Inspect this workspace with `workdeck init --plan --json`, propose `.workdeck/workspace.yaml` and any needed `.workdeck.yaml` files, and verify the result with `workdeck doctor --repos --json`.

## Workspace Config Template (`.workdeck/workspace.yaml`)

```yaml
version: 1
groups:
  - match:
      - products/**
    kind: product
    tier: active
  - match:
      - infra/**
    kind: infra
    tier: active
  - match:
      - experiments/**
    kind: experiment
    tier: archive
ignore:
  - "**/node_modules/**"
  - "**/dist/**"
overrides:
  shared-infra:
    kind: infra
    shape: Infra
    summary: Shared deployment scripts and environment config.
```

## Per-Repository Template (`.workdeck.yaml`)

Only add this to repositories whose `README.md` or folder name needs explicit metadata or custom doc tiers:

```yaml
name: WorkDeck
kind: product          # product | infra | ops | experiment | archive
shape: Desktop & CLI
summary: Local-first task, catalog, and multi-agent workspace hub.
docs:
  primary:
    - README.md
    - docs/guide.md
  ignore:
    - docs/generated/**
```

## Verification Commands

```bash
workdeck init --plan --json          # Dry-run workspace classification plan
workdeck catalog --json              # Inspect products, infra repos, and docs
workdeck docs list --tier active     # Verify mainlined (noise-free) docs
workdeck doctor --repos --json       # Audit missing summaries or broken metadata
```
