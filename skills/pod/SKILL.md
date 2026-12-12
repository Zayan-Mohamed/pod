---
name: pod
description: Find which local processes hold which ports, which project each belongs to, and how they are related, using the read-only POD CLI on macOS. Use when a port is already in use (EADDRINUSE), when asked what dev servers are running, or to find processes left behind by a terminal or AI coding session.
when_to_use: Trigger phrases include "port 3000 is already in use", "what's running on port X", "which dev servers are running", "find leftover/orphaned/zombie dev servers", "what did the agent leave running", "what started this process".
---

# POD: Process Orphan Detector

POD is a read-only CLI. It lists processes holding listening TCP ports, groups
them by project (from each process's working directory), and explains their
ancestry. It never signals or kills anything.

## 1. Make sure POD is installed

```bash
command -v pod || ls ~/.local/bin/pod 2>/dev/null
```

If it's missing, and the user agrees to install it, run these commands.
They need macOS, use no sudo, verify the checksum and install to `~/.local/bin`:

```bash
ARCH=$(uname -m); [ "$ARCH" = "x86_64" ] && ARCH=amd64
TMP=$(mktemp -d) && cd "$TMP"
curl -fsSLO "https://github.com/Zayan-Mohamed/pod/releases/latest/download/pod_darwin_${ARCH}.tar.gz"
curl -fsSLO "https://github.com/Zayan-Mohamed/pod/releases/latest/download/checksums.txt"
shasum -a 256 -c checksums.txt --ignore-missing
tar -xzf "pod_darwin_${ARCH}.tar.gz" pod
mkdir -p ~/.local/bin && install -m 0755 pod ~/.local/bin/pod
cd - >/dev/null && rm -rf "$TMP"
~/.local/bin/pod version
```

Stop if the checksum line doesn't say `OK`. If `~/.local/bin` isn't on `PATH`,
call `~/.local/bin/pod` directly and tell the user. If Go is available,
`go install github.com/Zayan-Mohamed/pod/cmd/pod@latest` works too (it needs
the Xcode Command Line Tools).

POD supports macOS only for now. On Linux it prints "not yet supported". Say so
and fall back to whatever the user prefers.

## 2. Gather facts. Always prefer `--json`.

| Need | Command |
|---|---|
| Everything with a listening port | `pod scan --json` |
| Only the project you're working in | `pod scan --here --json` (or `--project <dir>`) |
| Human summary to show the user | `pod scan` (add `-v` for commands, cwd, ancestry) |
| Full detail on one process | `pod inspect <pid> --json` |

**Which scan to use:**
- For a **port conflict** ("EADDRINUSE", "port 3000 is taken"), use the full
  `pod scan`. The holder is often a server from a *different* project.
- For **"what is this project running?"** or cleanup after your own session in a
  repo, use `pod scan --here`.
- `--here` and `--project` need POD 0.1.1 or later. Check with `pod version`.
  If they're missing, filter the full scan with the `jq` recipe below.

`--here` fails with an error (exit 1) if the current directory isn't inside a
project. Fall back to the full scan.

Useful `jq` recipes:

```bash
# Who holds port 3000?
pod scan --json | jq '.entries[] | select(any(.ports[]; .port == 3000))
  | {pid: .process.pid, name: .process.name, args: .process.args,
     cwd: .process.working_dir, project: .project.name}'

# Listeners in the current project (0.1.1+), summarised
pod scan --here --json | jq '{project: .scope.name, others: .entries_outside_scope,
  entries: [.entries[] | {pid: .process.pid, name: .process.name, ports: [.ports[].port]}]}'

# Same on POD 0.1.0 (no --here)
pod scan --json | jq --arg root "$(git rev-parse --show-toplevel 2>/dev/null || pwd)" \
  '.entries[] | select(.project.root == $root)
  | {pid: .process.pid, name: .process.name, ports: [.ports[].port]}'

# Listeners whose parent chain stops early (parent gone, reused or unreadable)
pod scan --json | jq '.entries[] | select(.ancestry.end != "root")
  | {pid: .process.pid, name: .process.name, end: .ancestry.end}'
```

## 3. Read the output correctly

- `schema_version` is `1`. If it's higher, check the field names before
  relying on them.
- If a process field (`args`, `working_dir`, `start_time`, …) is missing, it was
  **unavailable**. The reason is in `process.unavailable`. Never treat a missing
  field as evidence of anything.
- `project` is `null` when the working directory isn't inside a recognisable
  project. That doesn't make a process abandoned.
- In a scoped scan (`scope` isn't `null`), `entries_outside_scope` counts
  listeners in other projects. `entries_scope_undetermined` counts listeners
  whose working directory couldn't be read. If either is non-zero and you're
  chasing a port, run the full scan before concluding nothing holds it.
- `ancestry.chain[0]` is the process itself. `ancestry.end` values:
  - `root`: the full chain was observed.
  - `parent_missing`: the parent exited.
  - `parent_inaccessible`: the parent couldn't be read.
  - `parent_pid_reused`: the parent PID now belongs to a newer process.
  - `cycle`: the process table changed during the scan.
- A parent of `launchd (1)` is normal for daemons and for processes whose
  terminal closed. On its own it doesn't mean "orphaned and safe to kill".
- `ports_unavailable` lists processes (usually other users' or system ones)
  whose sockets POD couldn't read without root. A port can be held by one of
  these. If `pod` shows no holder for a busy port, say that it's probably a
  system or other-user process. Don't suggest `sudo` unless the user asks.

## 4. Safety rules (mandatory)

POD only observes. Whether a process should stop is the **user's** decision.

1. **Never kill, signal or restart a process just because it holds a port** or
   looks orphaned, idle or old. Long-running and detached processes are often
   intentional (databases, other projects' servers, the user's own work).
2. Report what you found, with evidence: PID, command, project, ports, uptime
   and ancestry. Then ask the user what they want. Freeing a port can also be
   done by choosing another port.
3. If the user explicitly asks you to stop a **specific** process:
   - Re-run `pod inspect <pid> --json` right before acting. Confirm that
     `process.start_time` and `process.args` still match what you showed them.
     If they differ, the PID was reused: stop and report it.
   - Send `kill -TERM <pid>` to that single PID only. Never kill a process
     group (`kill -- -PGID`), `pkill`/`killall` by name, or a whole tree.
   - Wait a few seconds and confirm it exited (`pod inspect <pid>` reports
     "not found").
   - Use `kill -KILL` only if the user confirms again after SIGTERM failed.
4. Never act on PID 1, on processes owned by another user, or on anything whose
   identity you couldn't verify.
5. Command lines may contain secrets. Don't paste full `args` into commits,
   issues or messages beyond the current conversation.
