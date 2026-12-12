// Package discovery implements POD's read-only use cases: scanning for
// processes with listening ports and inspecting a single process.
//
// It combines platform observations into reports and never modifies processes.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Zayan-Mohamed/pod/internal/platform"
	"github.com/Zayan-Mohamed/pod/internal/process"
	"github.com/Zayan-Mohamed/pod/internal/project"
)

// Entry is one process holding at least one listening port.
type Entry struct {
	Process  process.Process
	Ports    []process.ListeningPort
	Project  *project.Project // nil when no project could be associated
	Ancestry process.Ancestry
}

// ScanReport is the result of a scan.
type ScanReport struct {
	TakenAt time.Time
	// ProcessesObserved counts processes whose metadata was read.
	ProcessesObserved int
	// Entries are processes with listening ports, ordered by project then PID.
	Entries []Entry
	// Inaccessible maps PIDs whose metadata could not be read to the reason.
	Inaccessible map[int]string
	// PortsUnavailable maps PIDs whose sockets could not be read to the reason.
	PortsUnavailable map[int]string
	// Vanished counts processes that exited while the scan was running.
	Vanished int
	// Scope is the project the scan was limited to, or nil for a full scan.
	Scope *project.Project
	// OutsideScope counts listening processes left out because they are
	// outside Scope. Always 0 for a full scan.
	OutsideScope int
	// ScopeUndetermined counts listening processes left out of a scoped scan
	// because their working directory could not be read, so membership is unknown.
	ScopeUndetermined int
}

// ScanOptions controls a scan.
type ScanOptions struct {
	// Scope limits results to processes whose working directory is inside
	// this project's root (nested projects included). Nil scans everything.
	Scope *project.Project
}

// ResolveScope returns the project that contains dir. It fails if dir does
// not exist, is not a directory, or is not inside any project, so that a
// scoped scan never silently reports "nothing found" for a wrong path.
func ResolveScope(dir string) (*project.Project, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", dir, err)
	}
	// Processes report physical paths (e.g. /private/tmp, not /tmp).
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", dir, err)
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", real)
	}
	p := project.NewResolver().Detect(real)
	if p == nil {
		return nil, fmt.Errorf("%s is not inside a project (no %s found in it or its parents, below the home directory)",
			real, strings.Join(project.Markers, ", "))
	}
	return p, nil
}

// within reports whether path is root or lies below it.
func within(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+string(filepath.Separator))
}

// InspectReport is the detailed view of a single process.
type InspectReport struct {
	TakenAt  time.Time
	Process  process.Process
	Project  *project.Project
	Ancestry process.Ancestry
	Children []process.Process
	Ports    []process.ListeningPort
	// PortsUnavailable explains why sockets could not be read ("" if they were).
	PortsUnavailable string
}

type snapshot struct {
	takenAt      time.Time
	procs        []process.Process
	inaccessible map[int]string
	vanished     int
	index        *process.Index
}

func takeSnapshot(ctx context.Context, insp platform.Inspector) (snapshot, error) {
	s := snapshot{takenAt: time.Now(), inaccessible: make(map[int]string)}
	pids, err := insp.ListPIDs(ctx)
	if err != nil {
		return s, fmt.Errorf("enumerate processes: %w", err)
	}
	for _, pid := range pids {
		if err := ctx.Err(); err != nil {
			return s, err
		}
		p, err := insp.Process(pid)
		switch {
		case err == nil:
			s.procs = append(s.procs, p)
		case errors.Is(err, process.ErrNotFound):
			s.vanished++
		default:
			s.inaccessible[pid] = reason(err)
		}
	}
	inaccessible := make([]int, 0, len(s.inaccessible))
	for pid := range s.inaccessible {
		inaccessible = append(inaccessible, pid)
	}
	s.index = process.NewIndex(s.procs, inaccessible)
	return s, nil
}

// Scan finds every observable process holding a listening TCP port,
// optionally limited to one project.
func Scan(ctx context.Context, insp platform.Inspector, opts ScanOptions) (ScanReport, error) {
	s, err := takeSnapshot(ctx, insp)
	if err != nil {
		return ScanReport{}, err
	}
	r := ScanReport{
		TakenAt:           s.takenAt,
		ProcessesObserved: len(s.procs),
		Inaccessible:      s.inaccessible,
		PortsUnavailable:  make(map[int]string),
		Vanished:          s.vanished,
		Scope:             opts.Scope,
	}
	projects := project.NewResolver()
	for _, p := range s.procs {
		if err := ctx.Err(); err != nil {
			return ScanReport{}, err
		}
		ports, err := insp.ListeningPorts(p.PID)
		switch {
		case errors.Is(err, process.ErrNotFound):
			r.Vanished++
			continue
		case err != nil:
			r.PortsUnavailable[p.PID] = reason(err)
			continue
		case len(ports) == 0:
			continue
		}
		if opts.Scope != nil {
			switch {
			case !p.Has(process.FieldWorkingDir):
				r.ScopeUndetermined++
				continue
			case !within(p.WorkingDir, opts.Scope.Root):
				r.OutsideScope++
				continue
			}
		}
		sortPorts(ports)
		anc, _ := s.index.Ancestry(p.PID) // p is in the index by construction
		r.Entries = append(r.Entries, Entry{
			Process:  p,
			Ports:    ports,
			Project:  projects.Detect(p.WorkingDir),
			Ancestry: anc,
		})
	}
	sort.SliceStable(r.Entries, func(i, j int) bool {
		a, b := projectKey(r.Entries[i].Project), projectKey(r.Entries[j].Project)
		if a != b {
			return a < b
		}
		return r.Entries[i].Process.PID < r.Entries[j].Process.PID
	})
	return r, nil
}

// Inspect reports everything POD can observe about pid.
func Inspect(ctx context.Context, insp platform.Inspector, pid int) (InspectReport, error) {
	s, err := takeSnapshot(ctx, insp)
	if err != nil {
		return InspectReport{}, err
	}
	p, ok := s.index.Get(pid)
	if !ok {
		if why, denied := s.inaccessible[pid]; denied {
			return InspectReport{}, fmt.Errorf("process %d exists but could not be inspected (%s): %w", pid, why, process.ErrPermission)
		}
		return InspectReport{}, fmt.Errorf("process %d: %w (it may have exited)", pid, process.ErrNotFound)
	}
	anc, _ := s.index.Ancestry(pid)
	r := InspectReport{
		TakenAt:  s.takenAt,
		Process:  p,
		Project:  project.NewResolver().Detect(p.WorkingDir),
		Ancestry: anc,
		Children: s.index.Children(pid),
	}
	ports, err := insp.ListeningPorts(pid)
	if err != nil {
		r.PortsUnavailable = reason(err)
	} else {
		sortPorts(ports)
		r.Ports = ports
	}
	return r, nil
}

func sortPorts(ports []process.ListeningPort) {
	sort.Slice(ports, func(i, j int) bool {
		if ports[i].Port != ports[j].Port {
			return ports[i].Port < ports[j].Port
		}
		return ports[i].Address < ports[j].Address
	})
}

// projectKey orders entries without a project last.
func projectKey(p *project.Project) string {
	if p == nil {
		return "\xff"
	}
	return p.Name + "\x00" + p.Root
}

func reason(err error) string {
	switch {
	case errors.Is(err, process.ErrPermission):
		return "permission denied"
	case errors.Is(err, process.ErrNotFound):
		return "process exited"
	}
	return err.Error()
}
