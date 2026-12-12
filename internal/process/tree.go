package process

import "sort"

// AncestryEnd explains why an ancestry walk stopped.
type AncestryEnd string

const (
	// EndRoot: the walk reached a process with no parent (PPID 0).
	EndRoot AncestryEnd = "root"
	// EndParentMissing: the recorded parent PID was not present in the snapshot.
	EndParentMissing AncestryEnd = "parent_missing"
	// EndParentInaccessible: the parent exists but could not be inspected.
	EndParentInaccessible AncestryEnd = "parent_inaccessible"
	// EndParentReused: the process at the parent PID started after the child,
	// so it cannot be the original parent (the PID was reused).
	EndParentReused AncestryEnd = "parent_pid_reused"
	// EndCycle: the PPID chain looped, which indicates the snapshot changed while it was taken.
	EndCycle AncestryEnd = "cycle"
)

// Ancestry is the observed parent chain of a process.
type Ancestry struct {
	// Chain starts with the process itself, followed by its parent, grandparent, ...
	Chain []Process
	End   AncestryEnd
	// UnresolvedPPID is the parent PID the walk could not follow (End != EndRoot).
	UnresolvedPPID int
}

// Index is a snapshot of processes keyed by PID, used to resolve relationships.
type Index struct {
	byPID        map[int]Process
	children     map[int][]int
	inaccessible map[int]bool
}

// NewIndex builds an index from observed processes. inaccessible lists PIDs
// known to exist but which could not be inspected.
func NewIndex(procs []Process, inaccessible []int) *Index {
	ix := &Index{
		byPID:        make(map[int]Process, len(procs)),
		children:     make(map[int][]int),
		inaccessible: make(map[int]bool, len(inaccessible)),
	}
	for _, p := range procs {
		ix.byPID[p.PID] = p
	}
	for _, p := range procs {
		if p.PID != p.PPID {
			ix.children[p.PPID] = append(ix.children[p.PPID], p.PID)
		}
	}
	for _, c := range ix.children {
		sort.Ints(c)
	}
	for _, pid := range inaccessible {
		ix.inaccessible[pid] = true
	}
	return ix
}

// Get returns the process with the given PID, if observed.
func (ix *Index) Get(pid int) (Process, bool) {
	p, ok := ix.byPID[pid]
	return p, ok
}

// Children returns the direct children of pid, ordered by PID.
// A child whose start time precedes pid's start time is excluded: it was
// started by an earlier process that held the same PID.
func (ix *Index) Children(pid int) []Process {
	parent, hasParent := ix.byPID[pid]
	var out []Process
	for _, cpid := range ix.children[pid] {
		child := ix.byPID[cpid]
		if hasParent && startedBefore(child, parent) {
			continue
		}
		out = append(out, child)
	}
	return out
}

// Ancestry walks the PPID chain of pid using only observed relationships.
// It returns false if pid itself is not in the index.
func (ix *Index) Ancestry(pid int) (Ancestry, bool) {
	cur, ok := ix.byPID[pid]
	if !ok {
		return Ancestry{}, false
	}
	a := Ancestry{Chain: []Process{cur}}
	seen := map[int]bool{cur.PID: true}
	for {
		if cur.PPID == 0 || cur.PID == cur.PPID {
			a.End = EndRoot
			return a, true
		}
		parent, ok := ix.byPID[cur.PPID]
		switch {
		case !ok && ix.inaccessible[cur.PPID]:
			a.End = EndParentInaccessible
		case !ok:
			a.End = EndParentMissing
		case seen[parent.PID]:
			a.End = EndCycle
		case startedBefore(cur, parent):
			a.End = EndParentReused
		}
		if a.End != "" {
			a.UnresolvedPPID = cur.PPID
			return a, true
		}
		a.Chain = append(a.Chain, parent)
		seen[parent.PID] = true
		cur = parent
	}
}

// startedBefore reports whether a is known to have started strictly before b.
// Unknown start times never produce a positive answer.
func startedBefore(a, b Process) bool {
	if !a.Has(FieldStartTime) || !b.Has(FieldStartTime) || a.StartTime.IsZero() || b.StartTime.IsZero() {
		return false
	}
	return a.StartTime.Before(b.StartTime)
}
