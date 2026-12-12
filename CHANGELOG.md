# Changelog

All notable changes to POD are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
The JSON output has its own `schema_version`, which changes only on
incompatible changes to that format.

## [Unreleased]

## [0.1.1] - 2026-12-13

Scan a single project instead of the whole machine.

### Added

- **`pod scan --here`** lists only processes whose working directory is inside
  the project containing your current directory.
- **`pod scan --project <dir>`** does the same for any directory, e.g.
  `pod scan --project ~/work/shop/api`.
- Nested projects are included: from a monorepo root you also see servers
  started in `apps/web`, and from `apps/web` you see only that package.
  Projects that merely share a name prefix (`shop` vs `shop-v2`) aren't mixed.
- A scoped scan ends with a count of listening processes in *other* projects
  ("6 more in other projects or outside any project"), so a port clash with
  another project is never hidden. Processes whose working directory can't be
  read are counted separately instead of being guessed.
- JSON output (`pod scan --json`) has three new fields:
  - `scope`: the selected project (`{name, root, marker}`), or `null` for a
    full scan
  - `entries_outside_scope`
  - `entries_scope_undetermined`

  This change only adds fields, so `schema_version` stays `1` and existing
  scripts keep working.
- The `pod` AI agent skill now uses `--here` for project questions and
  keeps the full scan for port conflicts.

### Notes

- `pod scan` with no flags behaves exactly as in 0.1.0: every project.
- `--here` and `--project` exit with an error (status 1) when the directory
  doesn't exist, isn't a directory, or isn't inside a project. A wrong path
  never quietly shows "nothing found".
- `--here` and `--project` can't be used together. Both work with `--verbose`
  and `--json`.

## [0.1.0] - 2026-12-13

First release: read-only process and port discovery on macOS.

### Added

- `pod scan` lists processes holding listening TCP ports, grouped by the
  project that contains their working directory.
- `pod scan --verbose` adds command line, working directory, sockets, ancestry,
  process group, session, terminal and UID.
- `pod scan --json` and `pod inspect --json` produce machine-readable output,
  JSON schema version 1.
- `pod inspect <pid>` shows full metadata, ancestry tree, children and sockets
  for one process.
- `pod version` shows version, commit, build date and platform.
- Native macOS discovery through libproc and sysctl, with no `ps`/`lsof`
  wrapping. Start times are available for every user's processes.
- Ancestry detects missing parents, inaccessible parents and reused parent PIDs.
- Permission limits are reported explicitly instead of being hidden.
- `pod` skill for Claude Code and other AI agents (`skills/pod/SKILL.md`):
  installing, querying, reading JSON, and safety rules.
- Release archives have version-free names (`pod_darwin_arm64.tar.gz`), so
  `releases/latest/download/...` URLs work for scripted installs.

[Unreleased]: https://github.com/Zayan-Mohamed/pod/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/Zayan-Mohamed/pod/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/Zayan-Mohamed/pod/releases/tag/v0.1.0
