# 0002 — macOS process discovery through libproc and sysctl (cgo)

Status: Accepted (2026-12-13)

## Context

AGENT.md §4.4 requires POD to own its discovery logic rather than wrap `ps`,
`lsof` or `netstat`. On macOS:

- The Go standard library cannot enumerate processes or map sockets to PIDs.
- `golang.org/x/sys/unix` exposes `kinfo_proc` via sysctl but not libproc's
  per-descriptor socket information.
- gopsutil's darwin implementation of network connections executes `lsof`,
  which would make POD a shell wrapper for its most important feature.

## Decision

Call the native interfaces directly through cgo, in `internal/platform`
(darwin build tag only):

| Information | Interface |
|---|---|
| PID list | `proc_listpids(PROC_ALL_PIDS)` |
| PPID, PGID, UID, name, start time, controlling terminal | `proc_pidinfo(PROC_PIDTBSDINFO)`; if refused, `sysctl(KERN_PROC_PID)` (`kinfo_proc`) |
| Executable path | `proc_pidpath` |
| Working directory | `proc_pidinfo(PROC_PIDVNODEPATHINFO)` |
| Arguments | `sysctl(KERN_PROCARGS2)` — only argv is parsed; the environment that follows is never read |
| Session ID | `getsid` |
| Listening sockets | `proc_pidinfo(PROC_PIDLISTFDS)` + `proc_pidfdinfo(PROC_PIDFDSOCKETINFO)`, keeping TCP sockets in `TSI_S_LISTEN` |

C union access (socket addresses, `p_starttime`) is done in small C helpers so
Go code never depends on raw byte offsets.

Business logic sees only the `platform.Inspector` interface and the types in
`internal/process`. Non-darwin builds compile and return an "unsupported
platform" error; a Linux implementation will use `/proc`.

## Why `kinfo_proc` as the fallback

libproc refuses `PROC_PIDTBSDINFO` for many root-owned processes. Start time
is POD's main defence against PID reuse (later needed for safe cleanup), so it
must be available whenever the OS discloses it. `kinfo_proc` is what `ps(1)`
reads and is disclosed for every user's processes.

## Consequences

- Building requires cgo and the Xcode command line tools; cross-compiling the
  darwin binary from another OS is not supported.
- Without root, sockets, arguments and working directories of other users'
  processes are unavailable. POD reports these limitations instead of hiding
  them, and does not ask for elevated privileges by default.
- Only TCP listeners are reported in v0.1.0.
