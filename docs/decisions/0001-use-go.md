# 0001 — Use Go with Cobra

Status: Accepted (2026-12-13)

## Context

AGENT.md §4 selects Go: strong OS integration, native binaries, simple
distribution. The CLI needs subcommands, flags and argument validation.

## Decision

- Go, single module, binary built from `cmd/pod`.
- Cobra for command routing and flag parsing.
- Plain `fmt`-based rendering for terminal output in v0.1.0. Lipgloss and Huh
  (listed in AGENT.md's stack) are not yet added: v0.1.0 has no interactive
  prompts and its tables need no styling, so they would add dependencies
  without clear value. They should be revisited with `pod clean`, which needs
  confirmation prompts.

## Consequences

The only third-party dependency is Cobra (with pflag and mousetrap). Output
code is small and fully covered by tests.
