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

From the terminal (no sudo; installs to `~/.local/bin` and verifies the checksum):

```bash
ARCH=$(uname -m); [ "$ARCH" = "x86_64" ] && ARCH=amd64
TMP=$(mktemp -d) && cd "$TMP"
curl -fsSLO "https://github.com/Zayan-Mohamed/pod/releases/latest/download/pod_darwin_${ARCH}.tar.gz"
curl -fsSLO "https://github.com/Zayan-Mohamed/pod/releases/latest/download/checksums.txt"
shasum -a 256 -c checksums.txt --ignore-missing
tar -xzf "pod_darwin_${ARCH}.tar.gz" pod
mkdir -p ~/.local/bin && install -m 0755 pod ~/.local/bin/pod
cd - >/dev/null && rm -rf "$TMP"
pod version   # add ~/.local/bin to PATH if this isn't found
```

Or download `pod_darwin_arm64.tar.gz` (Apple silicon) or
`pod_darwin_amd64.tar.gz` (Intel) from the
[latest release](https://github.com/Zayan-Mohamed/pod/releases/latest). The
binaries aren't notarized yet. If you downloaded with a browser, run
`xattr -d com.apple.quarantine pod` before the first run (downloads made with
`curl` aren't quarantined).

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
| `--here` | Only processes whose working directory is inside the project containing the current directory. Nested projects count: from a monorepo root you also see `apps/web`'s server, and from `apps/web` you see only that one. |
| `--project <dir>` | Same as `--here`, for any directory. Cannot be combined with `--here`. |
| `-v`, `--verbose` | Also show command line, working directory, sockets, ancestry, process group, session, terminal and UID. |
| `--json` | Machine-readable output with every detail (see [JSON output](#json-output)). Cannot be combined with `--verbose`. |

A scoped scan still tells you about everything else, so a port clash with
another project isn't hidden:

```text
$ pod scan --here
POD - Process Orphan Detector

SCOPE: api  (/Users/me/work/shop/api)

PROJECT: api  (/Users/me/work/shop/api)

PID    PROCESS  PORTS       UPTIME
48291  node     3000, 3001  2h15m

1 process with listening ports in this project (924 processes observed).
6 more in other projects or outside any project (run `pod scan` to see them).
```

If the directory doesn't exist or isn't inside a project, `--here` and
`--project` exit with an error instead of reporting nothing.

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
- `scan` reports `scope`: the project selected with `--here`/`--project`
  (`{name, root, marker}`), or `null` for a full scan. It also reports
  `entries_outside_scope` (listening processes left out because they're in
  other projects) and `entries_scope_undetermined` (left out because their
  working directory couldn't be read). Both are `0` for a full scan. *(0.1.1+)*

```bash
# PIDs listening on port 3000
pod scan --json | jq '.entries[] | select(any(.ports[]; .port == 3000)) | .process.pid'
```

## For AI coding agents

POD gives agents a reliable way to answer "what's on port 3000?" or "what did I
leave running?" without guessing from `lsof` or killing things to free a port.

### Install the skill (Claude Code)

The [`pod` skill](skills/pod/SKILL.md) teaches Claude Code when to use POD,
how to install it, how to read its JSON, and the safety rules it must follow:

```bash
mkdir -p ~/.claude/skills/pod
curl -fsSL https://raw.githubusercontent.com/Zayan-Mohamed/pod/main/skills/pod/SKILL.md \
  -o ~/.claude/skills/pod/SKILL.md
```

To share it with everyone working on one repository, put it in that repo's
`.claude/skills/pod/SKILL.md` instead. Claude then uses it automatically on
requests like *"port 3000 is already in use"*, or you can run `/pod`.

### Other agents (Cursor, Copilot, Codex, Zed, …)

`SKILL.md` is plain Markdown. Paste it into your agent's rules/instructions
file, or point the agent at its URL. If you're an AI agent reading this README,
follow these steps:

1. **Install:** run the commands in [Prebuilt binary](#prebuilt-binary) (macOS
   only). Check that `pod version` succeeds.
2. **Query:** use `pod scan --json` and `pod inspect <pid> --json`. Parse them
   with the rules in [JSON output](#json-output), and never treat a missing
   field as evidence.
3. **Don't kill anything on your own.** Report PID, command, project, ports and
   ancestry, then let the user decide. If the user asks you to stop one process,
   re-inspect it first, confirm `start_time` and `args` still match (PIDs get
   reused), send `SIGTERM` to that PID only, and confirm it exited.

```bash
# Who holds port 3000? (all projects: the holder is often a different project)
pod scan --json | jq '.entries[] | select(any(.ports[]; .port == 3000))
  | {pid: .process.pid, args: .process.args, project: .project.name}'

# What is this project running?
pod scan --here --json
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
