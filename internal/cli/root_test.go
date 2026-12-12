package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zayan-Mohamed/pod/internal/platform"
	"github.com/Zayan-Mohamed/pod/internal/process"
	"github.com/Zayan-Mohamed/pod/internal/version"
)

type stubInspector struct{}

func (stubInspector) ListPIDs(context.Context) ([]int, error) { return []int{1, 42}, nil }

func (stubInspector) Process(pid int) (process.Process, error) {
	switch pid {
	case 1:
		return process.Process{PID: 1, Name: "launchd"}, nil
	case 42:
		return process.Process{PID: 42, PPID: 1, Name: "node"}, nil
	}
	return process.Process{}, process.ErrNotFound
}

func (stubInspector) ListeningPorts(pid int) ([]process.ListeningPort, error) {
	if pid == 42 {
		return []process.ListeningPort{{PID: 42, Protocol: "tcp4", Address: "127.0.0.1", Port: 3000}}, nil
	}
	return nil, nil
}

func run(t *testing.T, factory InspectorFactory, args ...string) (string, error) {
	t.Helper()
	cmd := NewRootCommand(factory)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return out.String(), err
}

func stub() (platform.Inspector, error) { return stubInspector{}, nil }

func TestParsePID(t *testing.T) {
	for _, s := range []string{"0", "-1", "abc", "1.5", "", "4294967296", "99999999999999999999"} {
		if _, err := parsePID(s); err == nil {
			t.Errorf("parsePID(%q) accepted", s)
		}
	}
	if pid, err := parsePID("48291"); err != nil || pid != 48291 {
		t.Errorf("parsePID(48291) = %d, %v", pid, err)
	}
}

func TestScanCommand(t *testing.T) {
	out, err := run(t, stub, "scan")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "42") || !strings.Contains(out, "3000") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestScanJSONAndVerboseAreExclusive(t *testing.T) {
	if _, err := run(t, stub, "scan", "--json", "--verbose"); err == nil {
		t.Fatal("expected an error for --json with --verbose")
	}
}

func TestInspectCommand(t *testing.T) {
	out, err := run(t, stub, "inspect", "42", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"schema_version": 1`) || !strings.Contains(out, `"port": 3000`) {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestInspectValidatesBeforeInspecting(t *testing.T) {
	called := false
	factory := func() (platform.Inspector, error) { called = true; return stubInspector{}, nil }
	if _, err := run(t, factory, "inspect", "-5"); err == nil {
		t.Fatal("expected invalid PID error")
	}
	if _, err := run(t, factory, "inspect"); err == nil {
		t.Fatal("expected missing argument error")
	}
	if called {
		t.Error("inspector must not be created for invalid input")
	}
}

func TestInspectUnknownPID(t *testing.T) {
	_, err := run(t, stub, "inspect", "777")
	if !errors.Is(err, process.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestVersionWorksWithoutInspector(t *testing.T) {
	factory := func() (platform.Inspector, error) { return nil, errors.New("unsupported") }
	out, err := run(t, factory, "version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "pod "+version.Version+"\n") {
		t.Errorf("unexpected output: %q", out)
	}
}

func tempProject(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestScanHere(t *testing.T) {
	dir := tempProject(t)
	t.Chdir(dir)
	out, err := run(t, stub, "scan", "--here")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"SCOPE: " + filepath.Base(dir) + "  (" + dir + ")",
		"found in this project.",
		"1 more in other projects", // the stub's node on :3000 has no working dir in this project
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
}

func TestScanProjectJSON(t *testing.T) {
	dir := tempProject(t)
	out, err := run(t, stub, "scan", "--project", dir, "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"root": "`+dir+`"`) || !strings.Contains(out, `"entries_outside_scope": 1`) {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestScanScopeErrorsBeforeInspecting(t *testing.T) {
	called := false
	factory := func() (platform.Inspector, error) { called = true; return stubInspector{}, nil }
	notProject, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"scan", "--project", filepath.Join(notProject, "missing")},
		{"scan", "--project", notProject},
		{"scan", "--project", ""},
		{"scan", "--here", "--project", notProject},
	} {
		if _, err := run(t, factory, args...); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
	if called {
		t.Error("inspector must not be created when the scope is invalid")
	}
}
