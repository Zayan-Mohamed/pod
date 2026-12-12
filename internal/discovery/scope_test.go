package discovery

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zayan-Mohamed/pod/internal/process"
)

func entryPIDs(r ScanReport) []int {
	out := []int{}
	for _, e := range r.Entries {
		out = append(out, e.Process.PID)
	}
	return out
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestScanScopedToProject(t *testing.T) {
	f, api, _ := newFake(t)
	scope, err := ResolveScope(api)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Scan(context.Background(), f, ScanOptions{Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	if got := entryPIDs(r); !sameInts(got, []int{20}) {
		t.Errorf("entries = %v, want [20]", got)
	}
	if r.OutsideScope != 2 { // web's 21 and postgres 30
		t.Errorf("OutsideScope = %d, want 2", r.OutsideScope)
	}
	if r.Scope == nil || r.Scope.Root != scope.Root {
		t.Errorf("Scope = %+v", r.Scope)
	}
	// Limitations are still reported in full: a port in this project may be
	// held by a process whose sockets could not be read.
	if len(r.PortsUnavailable) != 1 {
		t.Errorf("PortsUnavailable = %v", r.PortsUnavailable)
	}
}

func TestScanScopeIncludesNestedProjectsOnlyFromAbove(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mono := mkProject(t, base, "mono", ".git")
	web := mkProject(t, mono, "apps/web", "package.json")
	sibling := mkProject(t, base, "mono-v2", "package.json") // shares a name prefix
	if err := os.MkdirAll(filepath.Join(web, "src"), 0o755); err != nil {
		t.Fatal(err)
	}

	port := func(pid int) []process.ListeningPort {
		return []process.ListeningPort{{PID: pid, Protocol: "tcp4", Address: "127.0.0.1", Port: 3000 + pid}}
	}
	unreadable := process.Process{PID: 40, PPID: 1, Name: "hidden"}
	unreadable.MarkUnavailable(process.FieldWorkingDir, "permission denied")
	f := &fakeInspector{
		pids: []int{10, 20, 30, 40},
		procs: map[int]process.Process{
			10: {PID: 10, PPID: 1, Name: "api", WorkingDir: mono},
			20: {PID: 20, PPID: 1, Name: "web", WorkingDir: filepath.Join(web, "src")},
			30: {PID: 30, PPID: 1, Name: "sibling", WorkingDir: sibling},
			40: unreadable,
		},
		ports: map[int][]process.ListeningPort{10: port(10), 20: port(20), 30: port(30), 40: port(40)},
	}

	tests := []struct {
		dir          string
		want         []int
		outside      int
		undetermined int
	}{
		{mono, []int{10, 20}, 1, 1}, // monorepo root includes the nested package
		{web, []int{20}, 2, 1},      // a nested package excludes its parent
		{sibling, []int{30}, 2, 1},  // "mono-v2" is not inside "mono"
		{filepath.Join(web, "src"), []int{20}, 2, 1},
	}
	for _, tt := range tests {
		scope, err := ResolveScope(tt.dir)
		if err != nil {
			t.Fatal(err)
		}
		r, err := Scan(context.Background(), f, ScanOptions{Scope: scope})
		if err != nil {
			t.Fatal(err)
		}
		got := entryPIDs(r)
		if !sameInts(got, tt.want) || r.OutsideScope != tt.outside || r.ScopeUndetermined != tt.undetermined {
			t.Errorf("scope %s: entries=%v outside=%d undetermined=%d, want %v %d %d",
				tt.dir, got, r.OutsideScope, r.ScopeUndetermined, tt.want, tt.outside, tt.undetermined)
		}
	}
}

func TestFullScanHasNoScopeCounts(t *testing.T) {
	f, _, _ := newFake(t)
	r, err := Scan(context.Background(), f, ScanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Scope != nil || r.OutsideScope != 0 || r.ScopeUndetermined != 0 {
		t.Errorf("unscoped report has scope data: %+v %d %d", r.Scope, r.OutsideScope, r.ScopeUndetermined)
	}
}

func TestResolveScope(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj := mkProject(t, base, "app", "go.mod")
	sub := filepath.Join(proj, "cmd")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(proj, link); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(proj, "go.mod")
	plain := filepath.Join(base, "plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{proj, sub, link} {
		got, err := ResolveScope(dir)
		if err != nil || got.Root != proj {
			t.Errorf("ResolveScope(%s) = %+v, %v; want root %s", dir, got, err, proj)
		}
	}

	for _, tt := range []struct{ dir, wantErr string }{
		{filepath.Join(base, "missing"), "no such file"},
		{file, "not a directory"},
		{plain, "not inside a project"},
	} {
		if _, err := ResolveScope(tt.dir); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("ResolveScope(%s) err = %v, want %q", tt.dir, err, tt.wantErr)
		}
	}
}

func TestWithin(t *testing.T) {
	for _, tt := range []struct {
		path, root string
		want       bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b/c", "/a/b", true},
		{"/a/bc", "/a/b", false},
		{"/a", "/a/b", false},
	} {
		if got := within(tt.path, tt.root); got != tt.want {
			t.Errorf("within(%q, %q) = %v", tt.path, tt.root, got)
		}
	}
}

func mkProject(t *testing.T, parent, rel, marker string) string {
	t.Helper()
	dir := filepath.Join(parent, rel)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	m := filepath.Join(dir, marker)
	var err error
	if marker == ".git" {
		err = os.Mkdir(m, 0o755)
	} else {
		err = os.WriteFile(m, nil, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
