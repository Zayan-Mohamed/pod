package output

import (
	"encoding/json"
	"io"
	"sort"
	"time"

	"github.com/Zayan-Mohamed/pod/internal/discovery"
	"github.com/Zayan-Mohamed/pod/internal/process"
	"github.com/Zayan-Mohamed/pod/internal/project"
)

// SchemaVersion identifies the JSON output format. Increment it on any
// incompatible change (removed or renamed fields, changed meaning).
const SchemaVersion = 1

type jsonProcess struct {
	PID          int        `json:"pid"`
	PPID         int        `json:"ppid"`
	ProcessGroup int        `json:"pgid"`
	Name         string     `json:"name"`
	UID          *int       `json:"uid,omitempty"`
	Executable   *string    `json:"executable,omitempty"`
	Args         []string   `json:"args,omitempty"`
	WorkingDir   *string    `json:"working_dir,omitempty"`
	StartTime    *time.Time `json:"start_time,omitempty"`
	SessionID    *int       `json:"session_id,omitempty"`
	// Terminal is omitted when the process has no controlling terminal; if it
	// could not be read, "terminal" is listed in Unavailable instead.
	// Every other optional field is omitted only when listed in Unavailable.
	Terminal    *string                  `json:"terminal,omitempty"`
	Unavailable map[process.Field]string `json:"unavailable,omitempty"`
}

type jsonPort struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
}

type jsonProject struct {
	Name   string `json:"name"`
	Root   string `json:"root"`
	Marker string `json:"marker"`
}

type jsonRef struct {
	PID  int    `json:"pid"`
	Name string `json:"name"`
}

type jsonAncestry struct {
	// Chain starts with the process itself and walks up to its ancestors.
	Chain          []jsonRef           `json:"chain"`
	End            process.AncestryEnd `json:"end"`
	UnresolvedPPID int                 `json:"unresolved_ppid,omitempty"`
}

type jsonEntry struct {
	Process  jsonProcess  `json:"process"`
	Project  *jsonProject `json:"project"`
	Ports    []jsonPort   `json:"ports"`
	Ancestry jsonAncestry `json:"ancestry"`
}

type jsonPIDReason struct {
	PID    int    `json:"pid"`
	Reason string `json:"reason"`
}

type jsonScan struct {
	SchemaVersion     int             `json:"schema_version"`
	TakenAt           time.Time       `json:"taken_at"`
	ProcessesObserved int             `json:"processes_observed"`
	Vanished          int             `json:"vanished_during_scan"`
	Entries           []jsonEntry     `json:"entries"`
	Inaccessible      []jsonPIDReason `json:"inaccessible"`
	PortsUnavailable  []jsonPIDReason `json:"ports_unavailable"`
	// Scope is the project the scan was limited to (--here / --project), or null.
	Scope *jsonProject `json:"scope"`
	// Listening processes left out of a scoped scan: outside the project, or
	// with an unreadable working directory. Both are 0 for a full scan.
	OutsideScope      int `json:"entries_outside_scope"`
	ScopeUndetermined int `json:"entries_scope_undetermined"`
}

type jsonInspect struct {
	SchemaVersion    int          `json:"schema_version"`
	TakenAt          time.Time    `json:"taken_at"`
	Process          jsonProcess  `json:"process"`
	Project          *jsonProject `json:"project"`
	Ports            []jsonPort   `json:"ports"`
	PortsUnavailable string       `json:"ports_unavailable,omitempty"`
	Ancestry         jsonAncestry `json:"ancestry"`
	Children         []jsonRef    `json:"children"`
}

// ScanJSON writes a scan report as JSON.
func ScanJSON(w io.Writer, r discovery.ScanReport) error {
	out := jsonScan{
		SchemaVersion:     SchemaVersion,
		TakenAt:           r.TakenAt,
		ProcessesObserved: r.ProcessesObserved,
		Vanished:          r.Vanished,
		Entries:           make([]jsonEntry, 0, len(r.Entries)),
		Inaccessible:      pidReasons(r.Inaccessible),
		PortsUnavailable:  pidReasons(r.PortsUnavailable),
		Scope:             toJSONProject(r.Scope),
		OutsideScope:      r.OutsideScope,
		ScopeUndetermined: r.ScopeUndetermined,
	}
	for _, e := range r.Entries {
		out.Entries = append(out.Entries, jsonEntry{
			Process:  toJSONProcess(e.Process),
			Project:  toJSONProject(e.Project),
			Ports:    toJSONPorts(e.Ports),
			Ancestry: toJSONAncestry(e.Ancestry),
		})
	}
	return encode(w, out)
}

// InspectJSON writes an inspect report as JSON.
func InspectJSON(w io.Writer, r discovery.InspectReport) error {
	out := jsonInspect{
		SchemaVersion:    SchemaVersion,
		TakenAt:          r.TakenAt,
		Process:          toJSONProcess(r.Process),
		Project:          toJSONProject(r.Project),
		Ports:            toJSONPorts(r.Ports),
		PortsUnavailable: r.PortsUnavailable,
		Ancestry:         toJSONAncestry(r.Ancestry),
		Children:         make([]jsonRef, 0, len(r.Children)),
	}
	for _, c := range r.Children {
		out.Children = append(out.Children, jsonRef{PID: c.PID, Name: c.Name})
	}
	return encode(w, out)
}

func encode(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func toJSONProcess(p process.Process) jsonProcess {
	j := jsonProcess{
		PID:          p.PID,
		PPID:         p.PPID,
		ProcessGroup: p.ProcessGroup,
		Name:         p.Name,
		Unavailable:  p.Unavailable,
	}
	if p.Has(process.FieldUID) {
		j.UID = &p.UID
	}
	if p.Has(process.FieldExecutable) {
		j.Executable = &p.Executable
	}
	if p.Has(process.FieldArgs) {
		j.Args = p.Args
		if j.Args == nil {
			j.Args = []string{}
		}
	}
	if p.Has(process.FieldWorkingDir) {
		j.WorkingDir = &p.WorkingDir
	}
	if p.Has(process.FieldStartTime) {
		j.StartTime = &p.StartTime
	}
	if p.Has(process.FieldSessionID) {
		j.SessionID = &p.SessionID
	}
	if p.Has(process.FieldTerminal) && p.Terminal != "" {
		j.Terminal = &p.Terminal
	}
	return j
}

func toJSONProject(p *project.Project) *jsonProject {
	if p == nil {
		return nil
	}
	return &jsonProject{Name: p.Name, Root: p.Root, Marker: p.Marker}
}

func toJSONPorts(ports []process.ListeningPort) []jsonPort {
	out := make([]jsonPort, 0, len(ports))
	for _, lp := range ports {
		out = append(out, jsonPort{Protocol: lp.Protocol, Address: lp.Address, Port: lp.Port})
	}
	return out
}

func toJSONAncestry(a process.Ancestry) jsonAncestry {
	j := jsonAncestry{Chain: make([]jsonRef, 0, len(a.Chain)), End: a.End, UnresolvedPPID: a.UnresolvedPPID}
	for _, p := range a.Chain {
		j.Chain = append(j.Chain, jsonRef{PID: p.PID, Name: p.Name})
	}
	return j
}

func pidReasons(m map[int]string) []jsonPIDReason {
	out := make([]jsonPIDReason, 0, len(m))
	for pid, why := range m {
		out = append(out, jsonPIDReason{PID: pid, Reason: why})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	return out
}
