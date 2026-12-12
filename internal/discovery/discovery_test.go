package discovery

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zayan-Mohamed/pod/internal/process"
)

// fakeInspector serves synthetic process data. Errors are keyed by PID.
type fakeInspector struct {
	pids     []int
	procs    map[int]process.Process
	procErr  map[int]error
	ports    map[int][]process.ListeningPort
	portsErr map[int]error
}

func (f *fakeInspector) ListPIDs(ctx context.Context) ([]int, error) {
	return f.pids, ctx.Err()
}

func (f *fakeInspector) Process(pid int) (process.Process, error) {
	if err := f.procErr[pid]; err != nil {
		return process.Process{}, err
	}
	p, ok := f.procs[pid]
	if !ok {
		return process.Process{}, process.ErrNotFound
	}
	return p, nil
}

func (f *fakeInspector) ListeningPorts(pid int) ([]process.ListeningPort, error) {
	if err := f.portsErr[pid]; err != nil {
		return nil, err
	}
	return f.ports[pid], nil
}

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func newFake(t *testing.T) (*fakeInspector, string, string) {
	t.Helper()
	// Use the physical path, as real processes report (/private/var, not /var).
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	api := filepath.Join(base, "api")
	web := filepath.Join(base, "web")
	for _, d := range []string{api, web} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "package.json"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := func(pid, ppid int, name, cwd string) process.Process {
		return process.Process{PID: pid, PPID: ppid, Name: name, WorkingDir: cwd, StartTime: t0.Add(time.Duration(pid) * time.Second)}
	}
	port := func(pid, n int) process.ListeningPort {
		return process.ListeningPort{PID: pid, Protocol: "tcp4", Address: "127.0.0.1", Port: n}
	}
	f := &fakeInspector{
		pids: []int{1, 10, 20, 21, 30, 40, 50, 60, 70},
		procs: map[int]process.Process{
			1:  p(1, 0, "launchd", "/"),
			10: p(10, 1, "zsh", api),
			20: p(20, 10, "node", api),
			21: p(21, 10, "node", web),
			30: p(30, 1, "postgres", "/"),
			40: p(40, 1, "idle-tool", api),
			// 50 vanishes between ListPIDs and Process.
			60: p(60, 1, "exits-before-ports", api),
			70: p(70, 1, "other-user", "/"),
		},
		procErr: map[int]error{50: process.ErrNotFound},
		ports: map[int][]process.ListeningPort{
			20: {port(20, 3001), port(20, 3000)},
			21: {port(21, 5173)},
			30: {port(30, 5432)},
		},
		portsErr: map[int]error{60: process.ErrNotFound, 70: process.ErrPermission},
	}
	return f, api, web
}

func TestScan(t *testing.T) {
	f, api, web := newFake(t)
	r, err := Scan(context.Background(), f, ScanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.ProcessesObserved != 8 {
		t.Errorf("ProcessesObserved = %d, want 8", r.ProcessesObserved)
	}
	if r.Vanished != 2 {
		t.Errorf("Vanished = %d, want 2 (one before metadata, one before ports)", r.Vanished)
	}
	if r.PortsUnavailable[70] != "permission denied" || len(r.PortsUnavailable) != 1 {
		t.Errorf("PortsUnavailable = %v", r.PortsUnavailable)
	}

	// Ordered by project name (api, web), then no-project last.
	wantPIDs := []int{20, 21, 30}
	if len(r.Entries) != len(wantPIDs) {
		t.Fatalf("entries = %d, want %d", len(r.Entries), len(wantPIDs))
	}
	for i, want := range wantPIDs {
		if got := r.Entries[i].Process.PID; got != want {
			t.Errorf("entry %d pid = %d, want %d", i, got, want)
		}
	}
	e := r.Entries[0]
	if e.Project == nil || e.Project.Root != api {
		t.Errorf("project = %+v, want root %s", e.Project, api)
	}
	if e.Ports[0].Port != 3000 || e.Ports[1].Port != 3001 {
		t.Errorf("ports not sorted: %+v", e.Ports)
	}
	if got := len(e.Ancestry.Chain); got != 3 || e.Ancestry.End != process.EndRoot {
		t.Errorf("ancestry = %d links ending %q, want 3 ending root", got, e.Ancestry.End)
	}
	if r.Entries[1].Project == nil || r.Entries[1].Project.Root != web {
		t.Errorf("second project = %+v, want %s", r.Entries[1].Project, web)
	}
	if r.Entries[2].Project != nil {
		t.Errorf("postgres in / should have no project, got %+v", r.Entries[2].Project)
	}
}

func TestScanRecordsInaccessibleProcesses(t *testing.T) {
	f, _, _ := newFake(t)
	f.procErr[10] = process.ErrPermission
	r, err := Scan(context.Background(), f, ScanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Inaccessible[10] != "permission denied" {
		t.Errorf("Inaccessible = %v", r.Inaccessible)
	}
	// The child of an inaccessible parent is still reported; its ancestry
	// stops honestly at the parent rather than claiming the parent exited.
	for _, e := range r.Entries {
		if e.Process.PID == 20 {
			if e.Ancestry.End != process.EndParentInaccessible || e.Ancestry.UnresolvedPPID != 10 {
				t.Errorf("ancestry end = %q ppid %d", e.Ancestry.End, e.Ancestry.UnresolvedPPID)
			}
			return
		}
	}
	t.Fatal("pid 20 missing from entries")
}

func TestScanCancelled(t *testing.T) {
	f, _, _ := newFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, f, ScanOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestInspect(t *testing.T) {
	f, api, _ := newFake(t)
	r, err := Inspect(context.Background(), f, 10)
	if err != nil {
		t.Fatal(err)
	}
	if r.Process.Name != "zsh" || r.Project == nil || r.Project.Root != api {
		t.Errorf("unexpected report: %+v", r)
	}
	if len(r.Children) != 2 || r.Children[0].PID != 20 || r.Children[1].PID != 21 {
		t.Errorf("children = %+v", r.Children)
	}
	if len(r.Ports) != 0 || r.PortsUnavailable != "" {
		t.Errorf("ports = %+v / %q", r.Ports, r.PortsUnavailable)
	}
}

func TestInspectPortsUnavailable(t *testing.T) {
	f, _, _ := newFake(t)
	r, err := Inspect(context.Background(), f, 70)
	if err != nil {
		t.Fatal(err)
	}
	if r.PortsUnavailable != "permission denied" {
		t.Errorf("PortsUnavailable = %q", r.PortsUnavailable)
	}
}

func TestInspectErrors(t *testing.T) {
	f, _, _ := newFake(t)
	f.procErr[40] = process.ErrPermission
	if _, err := Inspect(context.Background(), f, 40); !errors.Is(err, process.ErrPermission) {
		t.Errorf("inaccessible: err = %v, want ErrPermission", err)
	}
	if _, err := Inspect(context.Background(), f, 50); !errors.Is(err, process.ErrNotFound) {
		t.Errorf("vanished: err = %v, want ErrNotFound", err)
	}
	if _, err := Inspect(context.Background(), f, 9999); !errors.Is(err, process.ErrNotFound) {
		t.Errorf("unknown: err = %v, want ErrNotFound", err)
	}
}
