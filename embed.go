package workdeck

import "embed"

// Embedded repository-level assets. Go's //go:embed directive cannot traverse
// parent directories, so these assets live in a thin root package imported by
// internal packages.

//go:embed VERSION
var Version string

//go:embed BLUEPRINT.md
var Blueprint string

//go:embed docs/agent-workflow.md
var AgentWorkflow string

//go:embed ui/*
var UI embed.FS

//go:embed skills/*/SKILL.md
var Skills embed.FS
