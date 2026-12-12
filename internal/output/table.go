package output

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Zayan-Mohamed/pod/internal/discovery"
	"github.com/Zayan-Mohamed/pod/internal/process"
)

const header = "POD - Process Orphan Detector"

// errWriter remembers the first write error so rendering code stays linear.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) printf(format string, args ...any) {
	if e.err == nil {
		_, e.err = fmt.Fprintf(e.w, format, args...)
	}
}

// Scan writes a human-readable scan report.
func Scan(w io.Writer, r discovery.ScanReport, verbose bool, now time.Time) error {
	ew := &errWriter{w: w}
	ew.printf("%s\n\n", header)
	where := ""
	if r.Scope != nil {
		ew.printf("SCOPE: %s  (%s)\n\n", r.Scope.Name, r.Scope.Root)
		where = " in this project"
	}

	if len(r.Entries) == 0 {
		ew.printf("No accessible processes with listening TCP ports were found%s.\n", where)
		if r.Scope != nil {
			ew.printf("\n")
		}
	}
	for i := 0; i < len(r.Entries); {
		j := i
		for j < len(r.Entries) && sameProject(r.Entries[i], r.Entries[j]) {
			j++
		}
		writeGroup(ew, r.Entries[i:j], verbose, now)
		i = j
	}

	n := len(r.Entries)
	ew.printf("%d %s with listening ports%s (%d processes observed).\n", n, plural(n, "process", "processes"), where, r.ProcessesObserved)
	if r.OutsideScope > 0 {
		ew.printf("%d more in other projects or outside any project (run `pod scan` to see them).\n", r.OutsideScope)
	}
	if r.ScopeUndetermined > 0 {
		ew.printf("%d not shown because %s working %s could not be read.\n", r.ScopeUndetermined,
			plural(r.ScopeUndetermined, "its", "their"), plural(r.ScopeUndetermined, "directory", "directories"))
	}
	writeLimitations(ew, r)
	return ew.err
}

func sameProject(a, b discovery.Entry) bool {
	if a.Project == nil || b.Project == nil {
		return a.Project == b.Project
	}
	return a.Project.Root == b.Project.Root
}

func writeGroup(ew *errWriter, entries []discovery.Entry, verbose bool, now time.Time) {
	if p := entries[0].Project; p != nil {
		ew.printf("PROJECT: %s  (%s)\n\n", p.Name, p.Root)
	} else {
		ew.printf("NO PROJECT DETECTED\n\n")
	}

	rows := [][]string{{"PID", "PROCESS", "PORTS", "UPTIME"}}
	for _, e := range entries {
		rows = append(rows, []string{strconv.Itoa(e.Process.PID), e.Process.Name, portNumbers(e.Ports), age(e.Process, now)})
	}
	widths := columnWidths(rows)
	for i, row := range rows {
		ew.printf("%s\n", formatRow(row, widths))
		if verbose && i > 0 {
			writeDetails(ew, entries[i-1], widths[0]+2)
		}
	}
	if !verbose { // verbose details already end with a blank line
		ew.printf("\n")
	}
}

func writeDetails(ew *errWriter, e discovery.Entry, indent int) {
	pad := strings.Repeat(" ", indent)
	p := e.Process
	ew.printf("%scommand:   %s\n", pad, command(p))
	ew.printf("%scwd:       %s\n", pad, workingDir(p))
	sockets := make([]string, len(e.Ports))
	for i, lp := range e.Ports {
		sockets[i] = socket(lp)
	}
	ew.printf("%slistening: %s\n", pad, strings.Join(sockets, ", "))
	links := make([]string, len(e.Ancestry.Chain))
	for i, a := range e.Ancestry.Chain {
		links[i] = label(a)
	}
	line := strings.Join(links, " ← ")
	if end := ancestryEnd(e.Ancestry); end != "" {
		line += " ← [" + end + "]"
	}
	ew.printf("%sancestry:  %s\n", pad, line)
	ew.printf("%sppid %d · pgid %d · sid %s · tty %s · uid %d\n\n", pad, p.PPID, p.ProcessGroup, sessionID(p), terminal(p), p.UID)
}

func writeLimitations(ew *errWriter, r discovery.ScanReport) {
	if r.Vanished > 0 {
		ew.printf("%d %s exited while scanning.\n", r.Vanished, plural(r.Vanished, "process", "processes"))
	}
	for _, c := range countReasons(r.Inaccessible) {
		ew.printf("Metadata of %d %s could not be read (%s).\n", c.n, plural(c.n, "process", "processes"), c.reason)
	}
	for _, c := range countReasons(r.PortsUnavailable) {
		ew.printf("Sockets of %d %s could not be inspected (%s); their ports are not shown.\n", c.n, plural(c.n, "process", "processes"), c.reason)
	}
}

type reasonCount struct {
	reason string
	n      int
}

func countReasons(m map[int]string) []reasonCount {
	counts := map[string]int{}
	for _, why := range m {
		counts[why]++
	}
	out := make([]reasonCount, 0, len(counts))
	for why, n := range counts {
		out = append(out, reasonCount{why, n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].reason < out[j].reason })
	return out
}

// Inspect writes a human-readable report for one process.
func Inspect(w io.Writer, r discovery.InspectReport, now time.Time) error {
	ew := &errWriter{w: w}
	p := r.Process
	ew.printf("%s\n\n", header)
	ew.printf("PID %d — %s\n\n", p.PID, p.Name)

	started := unavailable(p, process.FieldStartTime)
	if p.Has(process.FieldStartTime) {
		started = fmt.Sprintf("%s (%s ago)", p.StartTime.Local().Format("2006-01-02 15:04:05"), age(p, now))
	}
	exe := p.Executable
	if !p.Has(process.FieldExecutable) {
		exe = unavailable(p, process.FieldExecutable)
	}
	proj := "none detected"
	if r.Project != nil {
		proj = fmt.Sprintf("%s (%s, marker %s)", r.Project.Name, r.Project.Root, r.Project.Marker)
	}

	section(ew, "Identity", [][2]string{
		{"Parent PID", strconv.Itoa(p.PPID)},
		{"Started", started},
		{"User ID", strconv.Itoa(p.UID)},
		{"Process group", strconv.Itoa(p.ProcessGroup)},
		{"Session", sessionID(p)},
		{"Terminal", terminal(p)},
	})
	section(ew, "Program", [][2]string{
		{"Executable", exe},
		{"Command", command(p)},
		{"Working dir", workingDir(p)},
		{"Project", proj},
	})

	ew.printf("Listening ports\n")
	switch {
	case r.PortsUnavailable != "":
		ew.printf("  unavailable (%s)\n", r.PortsUnavailable)
	case len(r.Ports) == 0:
		ew.printf("  none\n")
	}
	for _, lp := range r.Ports {
		ew.printf("  %s\n", socket(lp))
	}
	ew.printf("\n")

	ew.printf("Ancestry\n")
	chain := r.Ancestry.Chain
	depth := 0
	if end := ancestryEnd(r.Ancestry); end != "" {
		ew.printf("  [%s]\n", end)
		depth = 1
	}
	for i := len(chain) - 1; i >= 0; i-- {
		prefix := ""
		if depth > 0 {
			prefix = strings.Repeat("   ", depth-1) + "└─ "
		}
		marker := ""
		if i == 0 {
			marker = "  ← this process"
		}
		ew.printf("  %s%s%s\n", prefix, label(chain[i]), marker)
		depth++
	}
	ew.printf("\n")

	ew.printf("Children\n")
	if len(r.Children) == 0 {
		ew.printf("  none\n")
	}
	for _, c := range r.Children {
		ew.printf("  %s\n", label(c))
	}
	return ew.err
}

func section(ew *errWriter, title string, rows [][2]string) {
	ew.printf("%s\n", title)
	for _, r := range rows {
		ew.printf("  %-14s %s\n", r[0], r[1])
	}
	ew.printf("\n")
}

func columnWidths(rows [][]string) []int {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], len([]rune(cell)))
		}
	}
	return widths
}

func formatRow(row []string, widths []int) string {
	var b strings.Builder
	for i, cell := range row {
		b.WriteString(cell)
		if i < len(row)-1 {
			b.WriteString(strings.Repeat(" ", widths[i]-len([]rune(cell))+2))
		}
	}
	return b.String()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
