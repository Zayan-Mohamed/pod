# Contributing to POD

Thanks for helping. POD can eventually terminate real processes on people's
machines, so we care more about correctness and safety than about speed of
feature delivery. This guide explains how to contribute without surprises.

## Before you start

1. Read [AGENT.md](AGENT.md). It is the source of truth for POD's product
   principles, architecture and safety rules, for humans and AI coding agents
   alike.
2. For anything bigger than a small fix, **open an issue first** so we can agree
   on the approach. Features that contradict AGENT.md (for example automatic
   termination, telemetry, or wrapping `ps`/`lsof`) won't be accepted.
3. Check the [roadmap](README.md#roadmap). Please don't implement a later phase
   (cleanup, watch mode) before the earlier ones are solid.

## Development setup

Requirements:

- macOS (Linux support is planned; the code compiles there but inspection is
  not implemented yet)
- Go, at the version in [`go.mod`](go.mod)
- Xcode Command Line Tools (`xcode-select --install`) for cgo

```bash
git clone https://github.com/Zayan-Mohamed/pod.git
cd pod
make build && ./bin/pod scan
```

## Running checks

Run the full suite before opening a pull request. CI runs the same checks:

```bash
make check
```

That runs `gofmt`, `go vet`, `go test`, `go test -race`, and builds for both
macOS and Linux.

## Project layout

```text
cmd/pod/              entry point
internal/cli/         Cobra commands: parse input, render output
internal/discovery/   use cases: scan and inspect (read-only)
internal/process/     domain model, ancestry and children
internal/project/     working directory → project association
internal/platform/    OS-specific inspection (darwin.go, ports_darwin.go)
internal/output/      human-readable and JSON rendering
docs/decisions/       Architecture Decision Records
skills/pod/SKILL.md   instructions for AI agents using POD; keep in sync with CLI/JSON changes
```

Dependencies point downward: `cli → discovery → platform`. The platform layer
never imports CLI or output code.

## Rules for changes

### Safety

- Scanning and inspection must stay **read-only**.
- Never kill or signal a process in tests other than a helper process the test
  started itself. Use dynamically allocated ports (`127.0.0.1:0`), never fixed
  ones.
- Never fill in missing information with a default. Record it with
  `Process.MarkUnavailable` and a reason.
- Never execute process command strings through a shell, and never read process
  environment variables.

### Code

- Follow standard Go style. `gofmt` is enforced.
- Wrap errors with context: `fmt.Errorf("inspect process %d: %w", pid, err)`.
  Don't discard errors without a comment explaining why.
- Keep platform-specific code behind build tags in `internal/platform`.
- Add a dependency only when it clearly earns its place, and say why in the PR.
- Keep changes focused. Don't reformat or refactor unrelated code.

### Tests

- New behaviour needs tests, including the important failure cases.
- Use synthetic data (see `fakeInspector` in `internal/discovery`) for logic,
  and controlled helper processes (see `internal/platform/darwin_test.go`) for
  OS integration.

### JSON output

The JSON format is a public interface. Adding a field is fine. Removing,
renaming or changing the meaning of one requires bumping `SchemaVersion` in
`internal/output/json.go` and a CHANGELOG entry.

### Documentation

Update the README for any user-visible change (commands, flags, output) and add
an entry under `[Unreleased]` in [CHANGELOG.md](CHANGELOG.md). Record
significant design trade-offs as a new ADR in `docs/decisions/`.

## Commits and pull requests

Use [Conventional Commits](https://www.conventionalcommits.org/):

```text
feat: identify listening UDP sockets
fix: handle processes that exit during inspection
docs: document JSON ancestry fields
test: cover PID reuse in ancestry
```

Pull requests should explain *what* changed and *why*, link the issue, and
confirm that `make check` passes. Fill in the PR template checklist.

## Releasing (maintainers)

1. Move the `[Unreleased]` entries in CHANGELOG.md under a new version heading
   and update the compare links.
2. Update `Version` in `internal/version/version.go`.
3. Tag and push: `git tag -a v0.2.0 -m "v0.2.0" && git push origin v0.2.0`.
4. The release workflow builds the macOS binaries with GoReleaser and publishes
   the GitHub Release with checksums. The release notes are that version's
   section of CHANGELOG.md, so write it for users: what changed, how to use it,
   and whether anything breaks. The release fails if the section is missing.

## Code of Conduct

This project follows our [Code of Conduct](CODE_OF_CONDUCT.md). By taking part,
you agree to follow it.
