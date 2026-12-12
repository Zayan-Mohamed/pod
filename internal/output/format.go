// Package output renders discovery reports for humans and for machines.
package output

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Zayan-Mohamed/pod/internal/process"
)

const unknown = "unknown"

// unavailable renders a missing field with its reason.
func unavailable(p process.Process, f process.Field) string {
	return "unavailable (" + p.Unavailable[f] + ")"
}

// age renders how long ago t was, e.g. "3d4h", "2h15m", "45s".
func age(p process.Process, now time.Time) string {
	if !p.Has(process.FieldStartTime) {
		return unknown
	}
	d := now.Sub(p.StartTime)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
	}
}

// command renders argv as a single line, quoting arguments that need it.
// It is for display only and is never passed to a shell.
func command(p process.Process) string {
	if !p.Has(process.FieldArgs) {
		return unavailable(p, process.FieldArgs)
	}
	parts := make([]string, len(p.Args))
	for i, a := range p.Args {
		if a == "" || strings.ContainsAny(a, " \t\n\"'\\") {
			a = strconv.Quote(a)
		}
		parts[i] = a
	}
	return strings.Join(parts, " ")
}

func workingDir(p process.Process) string {
	if !p.Has(process.FieldWorkingDir) {
		return unavailable(p, process.FieldWorkingDir)
	}
	return p.WorkingDir
}

func terminal(p process.Process) string {
	switch {
	case !p.Has(process.FieldTerminal):
		return unavailable(p, process.FieldTerminal)
	case p.Terminal == "":
		return "none"
	}
	return p.Terminal
}

func sessionID(p process.Process) string {
	if !p.Has(process.FieldSessionID) {
		return unavailable(p, process.FieldSessionID)
	}
	return strconv.Itoa(p.SessionID)
}

func portNumbers(ports []process.ListeningPort) string {
	seen := map[int]bool{}
	var out []string
	for _, lp := range ports {
		if !seen[lp.Port] {
			seen[lp.Port] = true
			out = append(out, strconv.Itoa(lp.Port))
		}
	}
	return strings.Join(out, ", ")
}

func socket(lp process.ListeningPort) string {
	return lp.Protocol + " " + net.JoinHostPort(lp.Address, strconv.Itoa(lp.Port))
}

func label(p process.Process) string {
	return fmt.Sprintf("%s (%d)", p.Name, p.PID)
}

// ancestryEnd explains, in words, why an ancestry chain stops.
func ancestryEnd(a process.Ancestry) string {
	switch a.End {
	case process.EndParentMissing:
		return fmt.Sprintf("parent PID %d no longer exists", a.UnresolvedPPID)
	case process.EndParentInaccessible:
		return fmt.Sprintf("parent PID %d could not be inspected", a.UnresolvedPPID)
	case process.EndParentReused:
		return fmt.Sprintf("parent PID %d now belongs to a newer process; the original parent exited", a.UnresolvedPPID)
	case process.EndCycle:
		return "process table changed during the scan; ancestry is incomplete"
	}
	return ""
}
