# Security Policy

POD inspects processes on developers' machines, and future versions will
terminate processes. Security reports are taken seriously.

## Supported versions

Only the latest release gets security fixes while POD is pre-1.0.

## Reporting a vulnerability

**Please don't open a public issue.** Report vulnerabilities privately through
[GitHub private vulnerability reporting](https://github.com/Zayan-Mohamed/pod/security/advisories/new).

Include:

- the POD version (`pod version`) and macOS version
- steps to reproduce
- the impact you believe it has

You can expect an acknowledgement within 7 days. Once a fix is ready, we'll
coordinate disclosure with you and credit you in the release notes unless you'd
rather stay anonymous.

## In scope

Examples of issues we want to hear about:

- POD modifying, signalling or terminating a process in any read-only command
- process command strings or arguments reaching a shell
- POD reading or exposing environment variables or other unrelated secrets
- a future cleanup path that could act on the wrong process (PID reuse,
  missing identity checks)
- privilege escalation, or POD weakening OS protections

Some limits are expected OS behaviour and not vulnerabilities, for example not
being able to read other users' processes without root.
