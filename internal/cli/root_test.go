package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Zayan-Mohamed/pod/internal/platform"
	"github.com/Zayan-Mohamed/pod/internal/process"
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
	if !strings.HasPrefix(out, "pod 0.1.0\n") {
		t.Errorf("unexpected output: %q", out)
	}
}
