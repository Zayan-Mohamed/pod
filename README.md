# POD — Process Orphan Detector

> **Find what's running. Understand why. Clean up safely.**

[![CI](https://github.com/Zayan-Mohamed/pod/actions/workflows/ci.yml/badge.svg)](https://github.com/Zayan-Mohamed/pod/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zayan-Mohamed/pod?sort=semver)](https://github.com/Zayan-Mohamed/pod/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/Zayan-Mohamed/pod.svg)](https://pkg.go.dev/github.com/Zayan-Mohamed/pod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

POD is a local-first CLI that shows you which development processes are running
on your machine, which ports they hold, which project they belong to, and how
they are related.

You started `pnpm dev` in one terminal, `pnpm start:dev` in another, and an AI
coding agent started three more servers while testing. A day later port 3000 is
taken and you don't know by what. `pod scan` tells you, with evidence.

```text
$ pod scan
POD - Process Orphan Detector

PROJECT: api  (/Users/me/work/shop/api)

PID    PROCESS  PORTS       UPTIME
48291  node     3000, 3001  2h15m

PROJECT: web  (/Users/me/work/shop/web)

PID    PROCESS  PORTS  UPTIME
48301  node     5173   2h14m

3 processes with listening ports (920 processes observed).
Sockets of 334 processes could not be inspected (permission denied); their ports are not shown.
```

**POD 0.1 is read-only.** It discovers and explains. It never signals or
terminates a process. Staleness classification, safe cleanup and watch mode
are on the [roadmap](#roadmap).

- **No shelling out.** POD reads process and socket data from the macOS kernel
  interfaces directly (libproc, sysctl). It does not wrap `ps` or `lsof`.
- **No guessing.** If something can't be read, POD says *unavailable* and why,
  and never fills in a default.
- **No network, no telemetry, no account.** Everything stays on your machine.
- **No root required.**

## Install

**Platform:** macOS 11+ on Apple silicon or Intel. Linux support is planned.

### Prebuilt binary

Download the archive for your Mac from the
[latest release](https://github.com/Zayan-Mohamed/pod/releases/latest), then:

```bash
tar -xzf pod_*_darwin_*.tar.gz
xattr -d com.apple.quarantine pod   # binaries are not yet notarized
sudo mv pod /usr/local/bin/
pod version
```

Verify the download against `checksums.txt` from the same release:

```bash
shasum -a 256 -c checksums.txt --ignore-missing
```

### With Go

Requires Go and the Xcode Command Line Tools (`xcode-select --install`),
because POD uses cgo to call libproc.

```bash
go install github.com/Zayan-Mohamed/pod/cmd/pod@latest
```

### From source

```bash
git clone https://github.com/Zayan-Mohamed/pod.git
cd pod
make build        # produces ./bin/pod
```

## Usage

### `pod scan`

Lists every accessible process holding a listening TCP port, grouped by project.

| Flag | Meaning |
|---|---|
| `-v`, `--verbose` | Also show command line, working directory, sockets, ancestry, process group, session, terminal and UID. |
| `--json` | Machine-readable output with every detail (see [JSON output](#json-output)). Cannot be combined with `--verbose`. |

```text
$ pod scan -v
...
PID    PROCESS  PORTS  UPTIME
46949  node     3000   4d9h
       command:   "next-server (v16.2.4)"
       cwd:       /Users/me/work/shop/web
       listening: tcp46 [::]:3000
       ancestry:  node (46949) ← node (46948) ← node (46930) ← launchd (1)
       ppid 46948 · pgid 46922 · sid 46922 · tty none · uid 501
```

### `pod inspect <pid>`

Shows everything POD can observe about one process: identity, start time,
executable, command line, working directory, project, listening sockets, full
ancestry and direct children. Supports `--json`.

```text
$ pod inspect 8996
...
Ancestry
  launchd (1)
  └─ iTerm2 (29341)
     └─ login (69839)
        └─ zsh (69840)
           └─ zsh (8996)  ← this process
```

### `pod version`

Prints version, commit, build date, Go version and platform.

### Exit codes

`0` on success. `1` on any error (invalid arguments, unknown PID, unsupported platform).

## How POD decides things

- **Project.** POD walks up from the process's *working directory* to the
  nearest folder that contains a project marker (`.git`, `go.mod`,
  `package.json`, `Cargo.toml`, `pyproject.toml`, `Gemfile`, …). Your home
  directory is never treated as a project. Process names are never used.
- **Ancestry.** POD follows the parent PIDs it actually observed. The chain
  stops, and says why, when a parent no longer exists, can't be inspected, or
  when its PID now belongs to a process that started *after* the child (the PID
  was reused).
- **Missing information** is reported as unavailable, with a reason.

## Permissions and limitations

Without root, macOS limits what other users' processes reveal:

- POD can't read the listening sockets of other users' processes (most system
  daemons). It reports how many processes this affects.
- Command lines and working directories of other users' processes are usually
  unavailable. PID, parent, process group, session, start time and terminal are
  still available.
- Only TCP sockets in the `LISTEN` state are reported. UDP is not covered yet.
- Some processes rewrite their own argument list (for example `next-server`).
  POD shows what the kernel reports.
- Command lines can contain sensitive values passed as arguments, so they appear
  only in `--verbose`, `inspect` and `--json` output. POD never reads
  environment variables.

## JSON output

`pod scan --json` and `pod inspect --json` produce a document with
`"schema_version": 1`. The version goes up on any incompatible change, so
scripts can rely on it.

- An optional process field (`uid`, `executable`, `args`, `working_dir`,
  `start_time`, `session_id`) is left out **only** when it is listed in that
  process's `unavailable` object, which maps the field name to a reason.
- `terminal` is left out when the process has no controlling terminal. If it
  couldn't be read, it is listed in `unavailable`.
- `project` is `null` when no project was detected.
- `ancestry.chain` starts with the process itself. `ancestry.end` is one of
  `root`, `parent_missing`, `parent_inaccessible`, `parent_pid_reused`, `cycle`.
- `scan` also lists `inaccessible` (metadata unreadable) and `ports_unavailable`
  (sockets unreadable) as `{pid, reason}` entries, plus `vanished_during_scan`.

```bash
# PIDs listening on port 3000
pod scan --json | jq '.entries[] | select(any(.ports[]; .port == 3000)) | .process.pid'
```

## Roadmap

| Phase | Status |
|---|---|
| 1. Process and port discovery (`scan`, `inspect`) | ✅ 0.1.0 |
| 2. Process relationship analysis | Partly done (ancestry, children, PID-reuse detection) |
| 3. Evidence-based staleness classification | Planned |
| 4. Safe, confirmed cleanup (`pod clean`, `--dry-run`) | Planned |
| 5. Watch mode (`pod watch`) | Planned |
| 6. Optional AI coding agent integrations (e.g. Claude Code hooks) | Planned |
| Linux support | Planned |

The guiding rule: *an orphaned process is not automatically stale.* POD will
always investigate and explain before it recommends cleanup, and will never
terminate anything without explicit confirmation.

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first, and
[AGENT.md](AGENT.md) for the product principles and safety rules every change
must follow. Architecture decisions are recorded in
[docs/decisions/](docs/decisions/).

Found a security issue? See [SECURITY.md](SECURITY.md). Please don't open a
public issue.

## License

[MIT](LICENSE) © 2026 Zayan Mohamed
