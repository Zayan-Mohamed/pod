//go:build darwin

package platform

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Zayan-Mohamed/pod/internal/process"
)

const helperEnv = "POD_TEST_HELPER"

// TestMain lets the test binary act as a controlled helper process.
func TestMain(m *testing.M) {
	switch os.Getenv(helperEnv) {
	case "listen":
		runListenHelper()
		return
	case "exit":
		return
	}
	os.Exit(m.Run())
}

// runListenHelper serves HTTP on a dynamic loopback port, prints the port and
// exits when its stdin is closed, so it can never outlive the test.
func runListenHelper() {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	go func() { _ = http.Serve(ln, http.NotFoundHandler()) }() // exits with the process
	fmt.Println(ln.Addr().(*net.TCPAddr).Port)
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n') // block until stdin closes
}

type helper struct {
	cmd  *exec.Cmd
	port int
	dir  string
}

func startListenHelper(t *testing.T) helper {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$", "pod-helper-marker")
	cmd.Env = append(os.Environ(), helperEnv+"=listen")
	cmd.Dir = dir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close() // helper exits on EOF
		_ = cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("read helper port: %v", err)
	}
	port, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("parse helper port %q: %v", line, err)
	}
	return helper{cmd: cmd, port: port, dir: dir}
}

func newInspector(t *testing.T) Inspector {
	t.Helper()
	insp, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return insp
}

func TestProcessOfControlledHelper(t *testing.T) {
	h := startListenHelper(t)
	insp := newInspector(t)
	pid := h.cmd.Process.Pid

	p, err := insp.Process(pid)
	if err != nil {
		t.Fatalf("Process(%d): %v", pid, err)
	}
	if p.PID != pid {
		t.Errorf("PID = %d, want %d", p.PID, pid)
	}
	if p.PPID != os.Getpid() {
		t.Errorf("PPID = %d, want %d (the test process)", p.PPID, os.Getpid())
	}
	if p.WorkingDir != h.dir {
		t.Errorf("WorkingDir = %q, want %q (unavailable: %v)", p.WorkingDir, h.dir, p.Unavailable)
	}
	if want := []string{os.Args[0], "-test.run=^$", "pod-helper-marker"}; !reflect.DeepEqual(p.Args, want) {
		t.Errorf("Args = %q, want %q", p.Args, want)
	}
	if p.Executable == "" {
		t.Errorf("Executable empty (unavailable: %v)", p.Unavailable)
	}
	if !p.Has(process.FieldStartTime) || time.Since(p.StartTime) > time.Minute || time.Since(p.StartTime) < 0 {
		t.Errorf("StartTime = %v, want within the last minute", p.StartTime)
	}
	if p.UID != os.Getuid() {
		t.Errorf("UID = %d, want %d", p.UID, os.Getuid())
	}
	if !p.Has(process.FieldSessionID) || p.SessionID <= 0 {
		t.Errorf("SessionID = %d (unavailable: %v)", p.SessionID, p.Unavailable)
	}
	if p.Name == "" {
		t.Error("Name empty")
	}
}

func TestListeningPortsOfControlledHelper(t *testing.T) {
	h := startListenHelper(t)
	insp := newInspector(t)

	ports, err := insp.ListeningPorts(h.cmd.Process.Pid)
	if err != nil {
		t.Fatalf("ListeningPorts: %v", err)
	}
	want := process.ListeningPort{PID: h.cmd.Process.Pid, Protocol: "tcp4", Address: "127.0.0.1", Port: h.port}
	for _, p := range ports {
		if p == want {
			return
		}
	}
	t.Fatalf("ports = %+v, want to contain %+v", ports, want)
}

func TestListPIDsIncludesSelfAndHelper(t *testing.T) {
	h := startListenHelper(t)
	pids, err := newInspector(t).ListPIDs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := map[int]bool{}
	for _, p := range pids {
		found[p] = true
	}
	for _, want := range []int{os.Getpid(), h.cmd.Process.Pid, 1} {
		if !found[want] {
			t.Errorf("ListPIDs missing %d", want)
		}
	}
}

func TestListPIDsRespectsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newInspector(t).ListPIDs(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestExitedProcessIsNotFound(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), helperEnv+"=exit")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	insp := newInspector(t)
	pid := cmd.Process.Pid
	if _, err := insp.Process(pid); !errors.Is(err, process.ErrNotFound) {
		// PID reuse within milliseconds is possible but extraordinarily unlikely.
		t.Fatalf("Process(%d) err = %v, want ErrNotFound", pid, err)
	}
}

func TestOtherUsersProcessIsPartiallyInspectable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: no permission boundary to test")
	}
	insp := newInspector(t)
	// launchd (PID 1) is owned by root. Inspection is read-only.
	p, err := insp.Process(1)
	if err != nil {
		t.Fatalf("Process(1): %v", err)
	}
	if p.PPID != 0 || p.Name == "" {
		t.Errorf("unexpected identity for PID 1: ppid=%d name=%q", p.PPID, p.Name)
	}
	// Start time is the basis of PID-reuse protection, so it must be
	// available even when libproc refuses the full record.
	if !p.Has(process.FieldStartTime) || p.StartTime.IsZero() || p.StartTime.After(time.Now()) {
		t.Errorf("start time of PID 1 = %v (unavailable: %v)", p.StartTime, p.Unavailable)
	}
	if p.Has(process.FieldArgs) {
		t.Error("expected args of a root process to be unavailable to a non-root user")
	}
	if _, err := insp.ListeningPorts(1); !errors.Is(err, process.ErrPermission) {
		t.Errorf("ListeningPorts(1) err = %v, want ErrPermission", err)
	}
}

func TestParseProcArgs(t *testing.T) {
	build := func(argc int32, rest string) []byte {
		b := binary.NativeEndian.AppendUint32(nil, uint32(argc))
		return append(b, rest...)
	}
	tests := []struct {
		name    string
		buf     []byte
		want    []string
		wantErr bool
	}{
		{"normal with env ignored", build(2, "/bin/node\x00\x00\x00node\x00server.js\x00SECRET=x\x00"), []string{"node", "server.js"}, false},
		{"empty argument", build(2, "/bin/x\x00x\x00\x00"), []string{"x", ""}, false},
		{"zero args", build(0, "/bin/x\x00"), []string{}, false},
		{"truncated", build(3, "/bin/x\x00x\x00y"), nil, true},
		{"too short", []byte{1, 0}, nil, true},
		{"negative argc", build(-1, ""), nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseProcArgs(tt.buf)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
