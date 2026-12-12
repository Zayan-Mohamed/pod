## What and why

<!-- What does this change, and what problem does it solve? Link the issue: Fixes #123 -->

## How it was tested

<!-- Tests added or updated, plus any manual checks (e.g. `pod scan` output). -->

## Checklist

- [ ] `make check` passes (gofmt, vet, tests, race detector, macOS and Linux builds)
- [ ] Read-only commands stay read-only. Tests only signal processes they started themselves.
- [ ] Missing information is reported as unavailable, never filled with a default
- [ ] README updated for user-visible changes
- [ ] CHANGELOG `[Unreleased]` entry added
- [ ] JSON changes are additive, or `SchemaVersion` was bumped
