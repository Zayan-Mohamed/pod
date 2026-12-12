package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Zayan-Mohamed/pod/internal/discovery"
	"github.com/Zayan-Mohamed/pod/internal/process"
	"github.com/Zayan-Mohamed/pod/internal/project"
)

var now = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func sampleScan() discovery.ScanReport {
	node := process.Process{
		PID: 48291, PPID: 48200, ProcessGroup: 48291, Name: "node", UID: 501,
		Executable: "/usr/local/bin/node", Args: []string{"node", "dist/main.js", "--name=a b"},
		WorkingDir: "/src/api", StartTime: now.Add(-2*time.Hour - 15*time.Minute), SessionID: 48100, Terminal: "ttys003",
	}
	shell := process.Process{PID: 48200, PPID: 1, Name: "zsh", StartTime: now.Add(-3 * time.Hour)}
	restricted := process.Process{PID: 700, PPID: 1, Name: "svc", StartTime: now.Add(-50 * time.Hour)}
	restricted.MarkUnavailable(process.FieldArgs, "permission denied")
	restricted.MarkUnavailable(process.FieldWorkingDir, "permission denied")

	return discovery.ScanReport{
		TakenAt:           now,
		ProcessesObserved: 500,
		Entries: []discovery.Entry{
			{
				Process:  node,
				Project:  &project.Project{Name: "api", Root: "/src/api", Marker: "package.json"},
				Ports:    []process.ListeningPort{{PID: 48291, Protocol: "tcp4", Address: "127.0.0.1", Port: 3000}, {PID: 48291, Protocol: "tcp6", Address: "::1", Port: 3000}},
				Ancestry: process.Ancestry{Chain: []process.Process{node, shell}, End: process.EndParentMissing, UnresolvedPPID: 1},
			},
			{
				Process:  restricted,
				Ports:    []process.ListeningPort{{PID: 700, Protocol: "tcp46", Address: "::", Port: 8080}},
				Ancestry: process.Ancestry{Chain: []process.Process{restricted}, End: process.EndRoot},
			},
		},
		Inaccessible:     map[int]string{5: "permission denied"},
		PortsUnavailable: map[int]string{6: "permission denied", 7: "permission denied"},
		Vanished:         1,
	}
}

func TestScanTable(t *testing.T) {
	var buf bytes.Buffer
	if err := Scan(&buf, sampleScan(), false, now); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"PROJECT: api  (/src/api)",
		"48291  node     3000   2h15m",
		"NO PROJECT DETECTED",
		"700  svc      8080   2d2h",
		"2 processes with listening ports (500 processes observed).",
		"1 process exited while scanning.",
		"Metadata of 1 process could not be read (permission denied).",
		"Sockets of 2 processes could not be inspected (permission denied)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "dist/main.js") {
		t.Error("non-verbose output should not include command lines")
	}
}

func TestScanTableVerbose(t *testing.T) {
	var buf bytes.Buffer
	if err := Scan(&buf, sampleScan(), true, now); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		`command:   node dist/main.js "--name=a b"`,
		"listening: tcp4 127.0.0.1:3000, tcp6 [::1]:3000",
		"ancestry:  node (48291) ← zsh (48200) ← [parent PID 1 no longer exists]",
		"sid 48100 · tty ttys003",
		"command:   unavailable (permission denied)",
		"cwd:       unavailable (permission denied)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("verbose output missing %q\n%s", want, out)
		}
	}
}

func TestScanTableEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := Scan(&buf, discovery.ScanReport{ProcessesObserved: 3}, false, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "No accessible processes with listening TCP ports were found.") {
		t.Errorf("unexpected output:\n%s", buf.String())
	}
}

func TestScanJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := ScanJSON(&buf, sampleScan()); err != nil {
		t.Fatal(err)
	}
	var got struct {
		SchemaVersion int `json:"schema_version"`
		Entries       []struct {
			Process map[string]any `json:"process"`
			Project *struct {
				Name string `json:"name"`
			} `json:"project"`
			Ports    []map[string]any `json:"ports"`
			Ancestry struct {
				End            string `json:"end"`
				UnresolvedPPID int    `json:"unresolved_ppid"`
			} `json:"ancestry"`
		} `json:"entries"`
		Inaccessible     []map[string]any `json:"inaccessible"`
		PortsUnavailable []map[string]any `json:"ports_unavailable"`
		Vanished         int              `json:"vanished_during_scan"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	if got.SchemaVersion != SchemaVersion || len(got.Entries) != 2 || got.Vanished != 1 {
		t.Fatalf("unexpected document: %+v", got)
	}
	first := got.Entries[0]
	if first.Project == nil || first.Project.Name != "api" || first.Ancestry.End != "parent_missing" || first.Ancestry.UnresolvedPPID != 1 {
		t.Errorf("first entry = %+v", first)
	}
	if first.Process["terminal"] != "ttys003" || first.Process["working_dir"] != "/src/api" {
		t.Errorf("first process = %v", first.Process)
	}

	// Unavailable fields are omitted and explained, never zero-filled.
	second := got.Entries[1].Process
	if _, present := second["args"]; present {
		t.Error("unavailable args must be omitted")
	}
	if _, present := second["working_dir"]; present {
		t.Error("unavailable working_dir must be omitted")
	}
	if u, _ := second["unavailable"].(map[string]any); u["args"] != "permission denied" {
		t.Errorf("unavailable = %v", second["unavailable"])
	}
	if got.Entries[1].Project != nil {
		t.Error("project should be null")
	}
	if len(got.Inaccessible) != 1 || len(got.PortsUnavailable) != 2 {
		t.Errorf("limitations = %v / %v", got.Inaccessible, got.PortsUnavailable)
	}
}

func TestInspectTable(t *testing.T) {
	r := sampleScan()
	e := r.Entries[0]
	var buf bytes.Buffer
	err := Inspect(&buf, discovery.InspectReport{
		TakenAt: now, Process: e.Process, Project: e.Project, Ancestry: e.Ancestry, Ports: e.Ports,
		Children: []process.Process{{PID: 48300, Name: "esbuild"}},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"PID 48291 — node",
		"Session        48100",
		"Project        api (/src/api, marker package.json)",
		"  tcp4 127.0.0.1:3000",
		"  [parent PID 1 no longer exists]\n  └─ zsh (48200)\n     └─ node (48291)  ← this process",
		"  esbuild (48300)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("inspect output missing %q\n%s", want, out)
		}
	}
}

func TestInspectJSONPortsUnavailable(t *testing.T) {
	var buf bytes.Buffer
	err := InspectJSON(&buf, discovery.InspectReport{
		Process:          process.Process{PID: 1, Name: "launchd"},
		Ancestry:         process.Ancestry{Chain: []process.Process{{PID: 1, Name: "launchd"}}, End: process.EndRoot},
		PortsUnavailable: "permission denied",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["ports_unavailable"] != "permission denied" {
		t.Errorf("ports_unavailable = %v", got["ports_unavailable"])
	}
	if ports, ok := got["ports"].([]any); !ok || len(ports) != 0 {
		t.Errorf("ports = %v, want empty array", got["ports"])
	}
	if children, ok := got["children"].([]any); !ok || len(children) != 0 {
		t.Errorf("children = %v, want empty array", got["children"])
	}
}

func TestScanTableScoped(t *testing.T) {
	r := sampleScan()
	r.Entries = r.Entries[:1]
	r.Scope = &project.Project{Name: "api", Root: "/src/api", Marker: "package.json"}
	r.OutsideScope = 6
	r.ScopeUndetermined = 1
	var buf bytes.Buffer
	if err := Scan(&buf, r, false, now); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"SCOPE: api  (/src/api)",
		"1 process with listening ports in this project (500 processes observed).",
		"6 more in other projects or outside any project (run `pod scan` to see them).",
		"1 not shown because its working directory could not be read.",
		"Sockets of 2 processes could not be inspected", // limitations still shown
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
}

func TestScanTableScopedEmpty(t *testing.T) {
	r := discovery.ScanReport{
		ProcessesObserved: 10,
		Scope:             &project.Project{Name: "api", Root: "/src/api"},
		OutsideScope:      3,
	}
	var buf bytes.Buffer
	if err := Scan(&buf, r, false, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "No accessible processes with listening TCP ports were found in this project.") {
		t.Errorf("unexpected output:\n%s", buf.String())
	}
}

func TestScanJSONScope(t *testing.T) {
	decode := func(r discovery.ScanReport) map[string]any {
		var buf bytes.Buffer
		if err := ScanJSON(&buf, r); err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	full := decode(sampleScan())
	if v, ok := full["scope"]; !ok || v != nil {
		t.Errorf("full scan: scope = %v (present %v), want null", v, ok)
	}
	if full["entries_outside_scope"] != 0.0 || full["entries_scope_undetermined"] != 0.0 {
		t.Errorf("full scan counts = %v / %v", full["entries_outside_scope"], full["entries_scope_undetermined"])
	}

	r := sampleScan()
	r.Scope = &project.Project{Name: "api", Root: "/src/api", Marker: "package.json"}
	r.OutsideScope, r.ScopeUndetermined = 4, 2
	scoped := decode(r)
	scope, _ := scoped["scope"].(map[string]any)
	if scope["root"] != "/src/api" || scoped["entries_outside_scope"] != 4.0 || scoped["entries_scope_undetermined"] != 2.0 {
		t.Errorf("scoped = %v", scoped)
	}
	if scoped["schema_version"] != 1.0 {
		t.Errorf("schema_version = %v, want 1 (additive change)", scoped["schema_version"])
	}
}
