# Changelog

All notable changes to POD are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
The JSON output has its own `schema_version`, which changes only on
incompatible changes to that format.

## [Unreleased]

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

[Unreleased]: https://github.com/Zayan-Mohamed/pod/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/Zayan-Mohamed/pod/releases/tag/v0.1.0
