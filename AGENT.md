# AGENT.md

# POD — Process Orphan Detector

> **Find what's running. Understand why. Clean up safely.**

**Document Type:** Product & Engineering Source of Truth  
**Project Name:** POD  
**Full Name:** Process Orphan Detector  
**Current Version:** 0.1.0  
**Primary Language:** Go  
**Initial Platform:** macOS  
**Future Platform:** Linux  
**Project Type:** Local-first developer CLI utility

---

# 1. Purpose of This Document

This document is the primary source of truth for POD's product vision, engineering principles, architecture, development standards, safety requirements, and implementation direction.

Every developer and AI coding agent working on this repository MUST read and follow this document before making changes.

The purpose is to ensure that:

- The original problem and product vision remain consistent.
- Architectural decisions are deliberate and documented.
- Safety is never sacrificed for convenience.
- Features solve actual developer problems.
- The implementation remains maintainable and extensible.
- AI coding agents do not introduce unnecessary complexity or make assumptions about product behavior.

When implementation decisions are unclear, refer to this document first.

Do not independently redefine the product or introduce features that contradict its core principles.

## 1.1 Document Authority

Use the following order of authority when making decisions:

1. `AGENT.md` — Product vision, engineering principles, safety rules and development expectations.
2. `README.md` — Public-facing project overview, installation and usage documentation.
3. `docs/architecture/` — Detailed architectural decisions and technical specifications.
4. `docs/decisions/` — Accepted Architecture Decision Records (ADRs).
5. Source code — The actual implemented behavior.
6. Tests — Executable verification of expected behavior.

If source code, documentation and tests contradict this document, do not silently assume that the existing implementation is correct.

Identify the inconsistency, investigate it and propose a correction.

Accepted architectural decisions may refine this document. Any fundamental change to the product vision or safety model must be explicitly documented.

---

# 2. Product Vision

POD is a local-first command-line utility that helps developers understand and manage development processes running on their machines.

It discovers running processes, identifies listening ports, investigates process relationships, detects potentially abandoned development servers and provides safe, controlled cleanup.

POD should work independently of any particular IDE, terminal emulator or AI coding agent.

It should eventually support developers using:

- Claude Code
- Cursor
- GitHub Copilot
- VS Code
- Zed
- Traditional terminal workflows
- Other AI-assisted development environments

POD must not require any of these applications to function.

## 2.1 The Problem We Are Solving

Modern development workflows frequently involve multiple processes running simultaneously.

A developer might start a frontend and backend using separate terminal sessions:

```bash
pnpm dev
pnpm start:dev
```

For example:

- Frontend: `localhost:5173`
- Backend: `localhost:3000`
- Database: `localhost:5432`

AI coding agents frequently execute development commands and start background processes while testing applications.

However, the processes may outlive the original agent session.

This creates several problems:

1. Background development servers remain running after the task is complete.
2. Child processes can become orphaned when their original parent exits.
3. Multiple instances of the same development server may accumulate.
4. Ports remain occupied unexpectedly.
5. Developers cannot easily determine which project owns a process.
6. Stale terminal sessions and detached processes become difficult to distinguish from intentionally running applications.
7. Developers waste time manually investigating processes and terminating them.

Existing system utilities can identify processes and occupied ports, but developers still need to investigate the relationships and determine which processes are safe to terminate.

POD aims to make that investigation easier.

## 2.2 Core Product Principle

**A process occupying a port is not automatically a problem. An orphaned process is not automatically stale.**

POD must investigate before recommending cleanup.

The utility must distinguish between:

- Running processes.
- Detached processes.
- Orphaned processes.
- Suspicious processes.
- Confirmed stale processes.
- Unknown processes.

These classifications must be based on observable evidence, not assumptions.

---

# 3. Product Principles

Every feature must follow these principles.

## 3.1 Safety First

Never terminate a process simply because it occupies a particular port.

Before recommending or performing termination, POD must gather sufficient information about the process and evaluate the available evidence.

Examples of information to investigate:

- PID.
- Parent PID.
- Process start time.
- Executable name.
- Full command line, where available.
- Working directory.
- Process group ID.
- Session ID.
- Controlling terminal.
- Listening ports and associated sockets.
- Parent process existence.
- Project association.
- Whether the process is managed by POD.

Never assume that a process is safe to terminate merely because its parent has exited.

## 3.2 Local First

POD must work entirely on the local machine.

Do not introduce:

- Mandatory cloud services.
- User accounts.
- Remote process monitoring.
- External telemetry.
- Mandatory AI integrations.
- Network dependencies for normal operation.

Local configuration and optional process history must remain under the user's control.

## 3.3 Developer Focused

POD should solve developer workflow problems.

It is not intended to become a general-purpose operating system process manager.

Prioritize:

- Development servers.
- Frontend and backend processes.
- Build tools.
- Test runners.
- Local development services.
- Processes started through development terminals and AI coding agents.

Avoid expanding into unrelated system administration functionality.

## 3.4 Transparency

POD must explain why it classifies a process in a particular way.

Do not present unexplained classifications.

For example:

Bad:

```text
PID 48291: STALE
```

Good:

```text
PID 48291: SUSPECTED ORPHAN

Evidence:
- Parent process no longer exists.
- Process is listening on port 3000.
- Command matches a development server.
- Original terminal association is unavailable.

Recommendation:
Inspect before termination.
```

## 3.5 Non-Invasive by Default

Scanning must never modify running processes.

The default commands should be read-only.

Termination, signaling and other potentially destructive operations must require explicit user intent.

---

# 4. Technology Decisions

## 4.1 Primary Language: Go

Go is the selected implementation language.

Reasons:

- Excellent operating system integration.
- Strong standard library.
- Straightforward concurrency.
- Native executable compilation.
- Simple cross-platform build process.
- Good support for system signals.
- Suitable for long-running monitoring utilities.

Do not introduce another implementation language without an explicitly accepted architectural decision.

## 4.2 Technology Stack

| Area | Technology |
|---|---|
| Language | Go |
| CLI framework | Cobra |
| Terminal UI | Charmbracelet ecosystem |
| Interactive prompts | Huh |
| Terminal styling | Lipgloss |
| Testing | Go testing |
| Assertions | Standard testing unless additional libraries are justified |
| Build | Go toolchain |
| Distribution | GitHub Releases |
| Package distribution | Homebrew |

Use dependencies only when they provide clear value.

Do not introduce a package simply because it is popular.

## 4.3 Operating System Support

Initial implementation:

- macOS.

Future implementation:

- Linux.

Windows support is outside the initial scope.

The architecture must allow OS-specific implementations without contaminating platform-independent business logic.

Use Go build constraints where appropriate.

Examples:

```text
internal/platform/
    process_darwin.go
    process_linux.go
    ports_darwin.go
    ports_linux.go
```

These files are illustrative. Adjust the final structure based on the actual implementation.

## 4.4 Native Operating System Inspection

Prefer reliable native operating system interfaces where practical.

Do not build POD as a thin wrapper around shell commands.

Avoid making these commands the foundation of the application:

```bash
ps
lsof
netstat
kill
```

They may be useful for diagnostics, development and carefully justified fallbacks, but POD should own its process discovery and analysis logic.

Evaluate platform-specific APIs and maintained Go libraries before implementing low-level operating system functionality.

Do not assume that the Go standard library can enumerate every process or map every listening socket to its owning process.

Document platform limitations honestly.

---

# 5. Functional Scope

POD should evolve incrementally.

The following roadmap defines the intended product direction.

## Phase 1: Process Discovery

The first milestone is reliable process discovery.

POD must identify:

- Running processes.
- Process IDs.
- Parent process IDs.
- Executable names.
- Command arguments.
- Process start times.
- Working directories, where accessible.
- Process groups.
- Session information.
- Listening network ports.
- Process-to-port relationships.

Example:

```bash
pod scan
```

Expected output:

```text
POD - Process Orphan Detector

Scanning local development processes...

PROJECT: shop-backend

PID      PROCESS       PORT      STATUS
48291    node          3000      RUNNING
48292    node          3001      RUNNING

PROJECT: shop-mobile

PID      PROCESS       PORT      STATUS
48301    expo          8081      RUNNING

3 processes discovered.
```

The output above is illustrative. Never fabricate process information.

## Phase 2: Process Relationship Analysis

POD must understand how processes relate to each other.

Example:

```text
Claude Code
  └── zsh
       └── pnpm dev
            └── node vite
                 └── TCP :5173
```

POD should investigate:

- Parent-child relationships.
- Process ancestry.
- Detached processes.
- Process groups.
- Session membership.
- Terminal association.
- Processes that outlive their original parent.
- Processes started under different terminal sessions.

A process tree must represent actual observed relationships.

Do not infer relationships from matching command names alone.

## Phase 3: Staleness Classification

Implement a dedicated analysis engine.

Each process should receive a classification based on available evidence.

Initial classifications:

| Classification | Meaning |
|---|---|
| ACTIVE | Appears to be a normally operating process |
| ORPHANED | Original parent process no longer exists or has been replaced |
| SUSPICIOUS | Available evidence suggests an abandoned process |
| STALE | Sufficient evidence supports that the process is no longer needed |
| UNKNOWN | Insufficient information to classify reliably |

Classification must be evidence-driven.

A process should not become STALE solely because:

- Its parent PID is 1.
- Its terminal is unavailable.
- Its original shell has exited.
- It has been running for a long time.
- It is listening on an unexpected port.
- It is running in the background.

Idle processes may be intentional.

Long-running services may be intentional.

Detached processes may be intentional.

Unknown cases must remain UNKNOWN rather than being forcefully classified.

Each classification should include:

- Classification.
- Confidence or certainty level, if implemented.
- Supporting evidence.
- Missing information.
- Recommended action.

Avoid false precision. Do not assign arbitrary confidence percentages.

## Phase 4: Safe Cleanup

Cleanup must be implemented only after process discovery and classification are reliable.

Expected commands:

```bash
pod clean
pod clean --dry-run
```

Example:

```text
POD CLEANUP

Potentially stale processes:

[1] PID 48291
    Command: node dist/main.js
    Port: 3000
    Project: shop-backend
    Classification: STALE

    Evidence:
    - Associated managed session has ended.
    - Process identity matches the recorded session.
    - No active owner was detected.

Terminate this process? [y/N]
```

Cleanup requirements:

1. Show the exact process before termination.
2. Explain why cleanup is recommended.
3. Require explicit confirmation.
4. Revalidate process identity immediately before signaling.
5. Use SIGTERM first.
6. Wait for a reasonable termination period.
7. Verify whether the process exited.
8. Offer SIGKILL only when appropriate and explicitly confirmed.
9. Report failures clearly.

Never terminate PID 1 or protected operating system processes.

Never kill an entire process tree blindly.

A child process may be intentionally shared or used by another application.

Prefer individual process termination unless a complete managed process group can be safely identified.

Always account for PID reuse. A PID observed during scanning may refer to a different process by the time cleanup is requested.

Use process start time and other available identity information to revalidate the target.

If identity cannot be verified, refuse termination.

## Phase 5: Watch Mode

Expected command:

```bash
pod watch
```

POD should monitor process and port changes.

Potential capabilities:

- Detect newly started development servers.
- Detect processes that disappear.
- Detect unexpected duplicate servers.
- Detect managed processes that outlive their session.
- Report suspicious lifecycle changes.

Watch mode must not automatically terminate processes.

## Phase 6: AI Coding Agent Integration

Future integrations may include:

- Claude Code hooks.
- Cursor integrations.
- Other agent lifecycle hooks.

Potential workflow:

1. An AI coding agent starts a development server.
2. POD observes or records the process.
3. The agent finishes its task.
4. POD receives a session lifecycle event.
5. POD checks whether associated processes remain active.
6. POD reports potential leftovers.
7. The developer decides whether cleanup is appropriate.

Do not make POD dependent on Claude Code.

Integrations should be optional adapters around the core process management functionality.

---

# 6. CLI Design

Commands should be predictable, concise and consistent.

Proposed command interface:

```bash
pod scan
pod status
pod inspect <pid>
pod clean
pod clean --dry-run
pod watch
pod version
```

## Command Responsibilities

### pod scan

Discover processes, ports and relationships.

Must be read-only.

### pod status

Display a concise overview of relevant development processes.

### pod inspect

Provide detailed information about an individual process.

Example:

```bash
pod inspect 48291
```

### pod clean

Identify candidates for cleanup and interactively request confirmation.

### pod clean --dry-run

Display proposed cleanup actions without modifying processes.

### pod watch

Monitor process lifecycle changes.

### pod version

Display the installed version and build information.

## CLI Design Guidelines

- Keep commands intuitive.
- Use meaningful error messages.
- Provide useful exit codes.
- Support non-interactive environments where practical.
- Do not require a graphical interface.
- Avoid unnecessary animations.
- Keep machine-readable output separate from human-readable output.
- Consider JSON output for automation:

```bash
pod scan --json
```

The JSON schema should be versioned once introduced.

Do not break machine-readable output casually.

---

# 7. Architecture Guidelines

Maintain a clear separation between operating system inspection, business logic and user interaction.

Suggested architecture:

```text
pod/
├── cmd/
│   └── pod/
│       └── main.go
│
├── internal/
│   ├── cli/
│   │   ├── root.go
│   │   └── commands/
│   │
│   ├── discovery/
│   │   ├── processes.go
│   │   └── ports.go
│   │
│   ├── process/
│   │   ├── model.go
│   │   ├── tree.go
│   │   └── metadata.go
│   │
│   ├── analyzer/
│   │   ├── classifier.go
│   │   ├── evidence.go
│   │   └── staleness.go
│   │
│   ├── cleanup/
│   │   ├── terminate.go
│   │   └── verify.go
│   │
│   ├── platform/
│   │   ├── platform.go
│   │   └── platform-specific implementations
│   │
│   └── output/
│       ├── table.go
│       └── json.go
│
├── docs/
│   ├── architecture/
│   └── decisions/
│
├── tests/
│
├── go.mod
├── go.sum
├── Makefile
├── AGENT.md
├── README.md
└── LICENSE
```

This is an initial architectural direction, not a requirement to create every directory immediately.

Create packages only when they have a clear responsibility.

Avoid unnecessary abstractions and excessive fragmentation.

## 7.1 Dependency Direction

The intended dependency direction is:

```text
CLI
 |
 v
Application / Use Cases
 |
 +----> Discovery
 |
 +----> Process Analysis
 |
 +----> Cleanup
 |
 v
Platform Interfaces
 |
 v
Operating System
```

The staleness engine must not depend on terminal rendering.

The process discovery layer must not depend on CLI command implementations.

The cleanup layer must not directly depend on interactive prompts.

This allows the core functionality to be tested independently.

## 7.2 Interfaces

Use interfaces when they provide a meaningful boundary.

For example:

```go
type ProcessInspector interface {
    ListProcesses(ctx context.Context) ([]Process, error)
    GetProcess(ctx context.Context, pid int) (Process, error)
}

type PortInspector interface {
    ListListeningPorts(ctx context.Context) ([]ListeningPort, error)
}
```

These are illustrative contracts.

Refine them based on actual operating system requirements.

Do not create interfaces for every struct or function.

Prefer simple concrete implementations until multiple implementations or test isolation justify an abstraction.

---

# 8. Data Models

Use explicit domain models.

Initial conceptual model:

```go
type Process struct {
    PID         int
    PPID        int
    Name        string
    Command     string
    Executable  string
    WorkingDir  string
    StartTime   time.Time
    ProcessGroup int
    SessionID   int
    Terminal    string
}

type ListeningPort struct {
    PID      int
    Protocol string
    Address  string
    Port     int
}

type ProcessAssessment struct {
    PID          int
    Status       ProcessStatus
    Evidence     []Evidence
    Recommendation string
}
```

These are conceptual examples, not final API contracts.

Consider unavailable and permission-restricted fields explicitly.

Do not replace missing information with fabricated defaults.

Use pointers, optional fields or explicit availability metadata where appropriate.

Avoid exposing platform-specific implementation details unnecessarily in shared domain models.

---

# 9. macOS and Linux Considerations

Operating system behavior differs significantly.

Do not assume that process inspection works identically across platforms.

## macOS

Investigate appropriate native interfaces for:

- Process enumeration.
- Process metadata.
- Process ancestry.
- Process start times.
- Working directories.
- Process groups and sessions.
- Socket ownership.
- Listening ports.
- Signal delivery.

Evaluate interfaces such as:

- `sysctl`.
- `libproc`.
- `proc_pidinfo`.
- `proc_pidpath`.
- Native socket and kernel interfaces.

Do not assume every field is available for every process.

macOS permissions and security restrictions must be handled gracefully.

## Linux

Investigate:

- `/proc` process metadata.
- `/proc/<pid>/stat`.
- `/proc/<pid>/cmdline`.
- `/proc/<pid>/cwd`.
- Process groups and session information.
- Network socket information.
- Socket inode ownership.
- Appropriate system interfaces for signaling processes.

Do not assume `/proc` exists on macOS.

Keep platform-specific logic behind platform implementations.

## Permission Handling

Permission restrictions are normal operating system behavior.

If POD cannot inspect a process:

- Report the limitation.
- Identify which information is unavailable.
- Continue inspecting other accessible processes.
- Never silently interpret missing information as evidence of staleness.

Do not require running the entire application as root or with elevated privileges by default.

---

# 10. Engineering Best Practices

All contributors and AI coding agents must follow these standards.

## 10.1 Go Standards

- Follow standard Go formatting.
- Run `gofmt` on modified Go files.
- Use idiomatic Go naming.
- Keep exported APIs minimal.
- Use explicit error handling.
- Wrap errors with useful context.
- Avoid unnecessary global mutable state.
- Avoid `panic` for normal application errors.
- Use `context.Context` for operations that may block or need cancellation.
- Close resources properly.
- Avoid unnecessary goroutines.
- Prevent goroutine leaks.
- Respect cancellation signals.
- Avoid data races.

## 10.2 Error Handling

Never ignore errors without a documented reason.

Bad:

```go
process, _ := inspector.GetProcess(ctx, pid)
```

Good:

```go
process, err := inspector.GetProcess(ctx, pid)
if err != nil {
    return fmt.Errorf("inspect process %d: %w", pid, err)
}
```

Errors should explain:

- What operation failed.
- Which resource was involved.
- Whether the operation can be retried.
- Whether the failure is permission-related.

Do not expose unnecessary internal implementation details to end users.

## 10.3 Concurrency

POD may inspect multiple processes concurrently.

However:

- Limit concurrency.
- Avoid excessive system calls.
- Avoid spawning large numbers of goroutines.
- Protect shared state.
- Respect cancellation.
- Test concurrent operations.
- Do not sacrifice accuracy for scanning speed.

## 10.4 Resource Usage

POD should be lightweight.

It must not:

- Consume excessive CPU during normal scans.
- Continuously poll aggressively.
- Leave background processes behind.
- Create unnecessary files.
- Start a persistent daemon without explicit user intent.

Watch mode should use reasonable polling intervals or operating system event mechanisms where practical.

## 10.5 Security

- Never execute discovered process command strings through a shell.
- Never interpolate untrusted process arguments into shell commands.
- Never log secrets or environment variable contents.
- Never collect unrelated sensitive process information unnecessarily.
- Validate all user-provided PIDs.
- Revalidate process identity before termination.
- Avoid privilege escalation.
- Do not weaken operating system protections.

---

# 11. Testing Strategy

Testing is a core requirement, particularly because POD can terminate real processes.

## 11.1 Unit Tests

Test:

- Process classification.
- Process ancestry construction.
- Missing parent handling.
- PID reuse protection.
- Port association.
- Evidence evaluation.
- Cleanup eligibility.
- Error handling.

The staleness engine should be testable using synthetic process data without requiring real system processes.

## 11.2 Integration Tests

Create controlled test processes.

Examples:

- Start a temporary HTTP server.
- Discover its listening port.
- Inspect its process metadata.
- Create parent-child relationships.
- Terminate a test process.
- Verify termination.

Integration tests must never target unrelated user processes.

Use dynamically allocated ports rather than assuming fixed ports are free.

## 11.3 Safety Tests

Mandatory scenarios:

1. A normal development server must not be classified as stale simply because it is idle.
2. A detached process must not automatically be terminated.
3. A process with an unavailable parent must not automatically be terminated.
4. A process whose PID has been reused must not be signaled.
5. An inaccessible process must remain unverified.
6. An unknown process must not be eligible for automatic cleanup.
7. A process that exits during inspection must be handled safely.
8. A process that ignores SIGTERM must not automatically receive SIGKILL without the required confirmation.
9. A shared service must not be terminated because one project no longer needs it.

## 11.4 Race Conditions

Process discovery and termination are inherently time-sensitive.

Always account for:

- Processes disappearing during inspection.
- PIDs being reused.
- Ports changing ownership.
- Parent processes exiting during analysis.
- Process metadata changing between scan and cleanup.

A previous scan is not sufficient authorization to terminate a process later.

---

# 12. Performance and User Experience

POD should produce useful results quickly.

Guidelines:

- Avoid unnecessary full-system scans.
- Collect only information required by the current command.
- Cache only when correctness can be maintained.
- Do not reuse stale process identity information for termination.
- Provide progress feedback for expensive operations.
- Keep default output concise.
- Offer detailed inspection when needed.

Example:

```bash
pod scan
pod inspect 48291
pod scan --verbose
```

Human-readable output should prioritize:

1. Project association.
2. PID.
3. Process name.
4. Listening ports.
5. Classification.
6. Reason for classification.

Avoid overwhelming users with operating system internals unless they request detailed output.

---

# 13. Documentation Standards

Documentation must be maintained as functionality evolves.

Every user-facing command must be documented.

Update documentation when changing:

- CLI commands.
- Flags.
- Output formats.
- Configuration.
- Process classifications.
- Cleanup behavior.
- Supported platforms.
- Installation instructions.

Technical documentation should explain why a design decision exists, not merely describe the implementation.

Architecture decisions with significant trade-offs should be recorded in:

```text
docs/decisions/
```

Use numbered Architecture Decision Records where appropriate.

Example:

```text
docs/decisions/
    0001-use-go.md
    0002-process-discovery-strategy.md
    0003-staleness-classification.md
    0004-safe-process-termination.md
```

---

# 14. Git and Contribution Standards

Keep changes focused and reviewable.

Commit messages should be descriptive.

Examples:

```text
feat: add process discovery
feat: identify listening development ports
feat: add process ancestry inspection
feat: introduce staleness classification

fix: handle inaccessible process metadata
fix: prevent PID reuse during cleanup

test: add process discovery integration tests
docs: document process classification rules
```

Avoid:

- Large unrelated commits.
- Unnecessary refactoring.
- Unreviewed generated files.
- Committing local process data.
- Committing secrets.
- Adding dependencies without justification.

---

# 15. Rules for AI Coding Agents

Any AI agent operating in this repository must follow these instructions.

## Before Making Changes

1. Read `AGENT.md`.
2. Inspect the existing project structure.
3. Read relevant source files.
4. Understand existing interfaces and conventions.
5. Identify the actual scope of the requested change.
6. Check existing tests before implementing anything.

Do not assume that an empty-looking module does not have an intended responsibility.

## During Implementation

- Make the smallest reasonable change.
- Follow established architecture.
- Reuse existing functionality.
- Avoid duplicating logic.
- Do not introduce unnecessary dependencies.
- Do not rewrite unrelated files.
- Do not silently change public interfaces.
- Do not invent functionality that was not requested.
- Do not implement future roadmap features prematurely.
- Do not hide failures behind fallback behavior.
- Do not make destructive operations automatic.

If an architectural change is necessary, explain why before introducing it.

## After Implementation

Run relevant checks:

```bash
gofmt -w .
go vet ./...
go test ./...
go test -race ./...
go build ./...
```

Only report checks that were actually executed.

If a command fails, investigate and report the failure.

Do not claim that implementation is complete merely because the code compiles.

## Working With Processes

AI agents must NEVER:

- Kill processes simply to free a port.
- Kill unknown processes during testing.
- Terminate unrelated developer sessions.
- Assume a process belongs to the current project because its name matches.
- Modify the user's system configuration without explicit approval.
- Start persistent background services without explicit approval.

Use isolated, controlled test processes.

---

# 16. Explicit Non-Goals

POD is not intended to become:

- A general-purpose task manager.
- A replacement for Activity Monitor.
- A replacement for `htop`.
- A complete container orchestration tool.
- A replacement for Docker.
- A cloud process monitoring service.
- An AI coding agent.
- A terminal emulator.
- An automatic system optimization utility.

Do not introduce these responsibilities into the core product.

---

# 17. Initial Development Milestone

The immediate development objective is v0.1.0.

The first release should focus exclusively on accurate process and port discovery.

### Required capabilities

- Enumerate accessible processes.
- Retrieve process identifiers.
- Retrieve parent process identifiers.
- Retrieve command information.
- Retrieve process start times where available.
- Retrieve working directories where available.
- Build process ancestry relationships.
- Discover listening network ports.
- Associate ports with owning processes where possible.
- Handle permission restrictions.
- Display a clear terminal report.

### Initial CLI

```bash
pod scan
pod scan --verbose
pod scan --json
pod inspect <pid>
pod version
```

### Explicitly excluded from v0.1.0

- Automatic process termination.
- Automatic stale-process cleanup.
- Persistent background monitoring.
- AI agent integrations.
- Cloud functionality.
- Complex configuration systems.

The foundation must be reliable before destructive functionality is introduced.

---

# 18. Definition of Done

A feature is complete only when:

- Its purpose is clearly defined.
- It follows the established architecture.
- Relevant edge cases are considered.
- Errors are handled appropriately.
- Tests cover expected behavior.
- Tests cover important failure conditions.
- Documentation is updated.
- No unrelated behavior has been modified.
- Relevant Go checks pass.
- Safety requirements remain satisfied.

A successful build alone does not constitute completion.

---

# 19. Long-Term Product Direction

POD should eventually become a trusted utility developers can install and run without thinking twice about it.

A developer should be able to enter any project directory and execute:

```bash
pod scan
```

Within seconds, they should understand:

- What development processes are running.
- Which ports they occupy.
- Which projects they belong to.
- How those processes are related.
- Whether any processes appear abandoned.
- Which processes require further investigation.
- Which processes can be safely cleaned up.

The tool should remain lightweight, predictable, transparent and safe.

The ultimate goal is not to kill more processes.

It is to give developers confidence and visibility over the processes running on their machines.

---

# Final Engineering Principle

**Never confuse process detection with process ownership, and never confuse an orphaned process with a stale process.**

POD must investigate first, explain its findings, and only perform destructive actions when the target has been verified and the developer has explicitly authorized the operation.

This principle takes priority over convenience, speed and aggressive cleanup.

**POD: Find what's running. Understand why. Clean up safely.**
