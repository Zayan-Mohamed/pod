package process

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func proc(pid, ppid int, started time.Duration) Process {
	return Process{PID: pid, PPID: ppid, Name: "p", StartTime: t0.Add(started)}
}

func pids(ps []Process) []int {
	out := make([]int, len(ps))
	for i, p := range ps {
		out[i] = p.PID
	}
	return out
}

func equalInts(a, b []int) bool {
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

func TestAncestry(t *testing.T) {
	tests := []struct {
		name         string
		procs        []Process
		inaccessible []int
		pid          int
		wantChain    []int
		wantEnd      AncestryEnd
		wantPPID     int
	}{
		{
			name:      "full chain to root",
			procs:     []Process{proc(1, 0, 0), proc(100, 1, time.Minute), proc(200, 100, 2*time.Minute)},
			pid:       200,
			wantChain: []int{200, 100, 1},
			wantEnd:   EndRoot,
		},
		{
			name:      "parent missing from snapshot",
			procs:     []Process{proc(1, 0, 0), proc(200, 150, time.Minute)},
			pid:       200,
			wantChain: []int{200},
			wantEnd:   EndParentMissing,
			wantPPID:  150,
		},
		{
			name:         "parent exists but is inaccessible",
			procs:        []Process{proc(200, 150, time.Minute)},
			inaccessible: []int{150},
			pid:          200,
			wantChain:    []int{200},
			wantEnd:      EndParentInaccessible,
			wantPPID:     150,
		},
		{
			name:      "parent PID reused by a newer process",
			procs:     []Process{proc(1, 0, 0), proc(150, 1, 10*time.Minute), proc(200, 150, time.Minute)},
			pid:       200,
			wantChain: []int{200},
			wantEnd:   EndParentReused,
			wantPPID:  150,
		},
		{
			name:      "cycle from inconsistent snapshot",
			procs:     []Process{{PID: 10, PPID: 20}, {PID: 20, PPID: 10}},
			pid:       10,
			wantChain: []int{10, 20},
			wantEnd:   EndCycle,
			wantPPID:  10,
		},
		{
			name:      "unknown start times do not imply reuse",
			procs:     []Process{{PID: 1, PPID: 0}, {PID: 150, PPID: 1}, proc(200, 150, time.Minute)},
			pid:       200,
			wantChain: []int{200, 150, 1},
			wantEnd:   EndRoot,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ix := NewIndex(tt.procs, tt.inaccessible)
			a, ok := ix.Ancestry(tt.pid)
			if !ok {
				t.Fatalf("Ancestry(%d) not found", tt.pid)
			}
			if got := pids(a.Chain); !equalInts(got, tt.wantChain) {
				t.Errorf("chain = %v, want %v", got, tt.wantChain)
			}
			if a.End != tt.wantEnd {
				t.Errorf("end = %q, want %q", a.End, tt.wantEnd)
			}
			if a.UnresolvedPPID != tt.wantPPID {
				t.Errorf("unresolved ppid = %d, want %d", a.UnresolvedPPID, tt.wantPPID)
			}
		})
	}
}

func TestAncestryUnknownPID(t *testing.T) {
	ix := NewIndex(nil, nil)
	if _, ok := ix.Ancestry(42); ok {
		t.Fatal("expected not found")
	}
}

func TestChildrenExcludesOlderChildrenOfReusedPID(t *testing.T) {
	ix := NewIndex([]Process{
		proc(100, 1, 10*time.Minute), // current holder of PID 100
		proc(201, 100, 11*time.Minute),
		proc(202, 100, time.Minute), // started before 100: child of a previous PID-100 process
		proc(203, 100, 12*time.Minute),
	}, nil)
	if got := pids(ix.Children(100)); !equalInts(got, []int{201, 203}) {
		t.Errorf("children = %v, want [201 203]", got)
	}
}

func TestUnavailableTracking(t *testing.T) {
	var p Process
	if !p.Has(FieldWorkingDir) {
		t.Fatal("field should be present by default")
	}
	p.MarkUnavailable(FieldWorkingDir, "permission denied")
	if p.Has(FieldWorkingDir) {
		t.Fatal("field should be unavailable")
	}
}
