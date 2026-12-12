// Package process defines POD's platform-independent process domain model.
package process

import (
	"errors"
	"time"
)

// Sentinel errors returned by platform inspectors. Callers use errors.Is.
var (
	// ErrNotFound means the process does not exist (it may have exited).
	ErrNotFound = errors.New("process not found")
	// ErrPermission means the operating system refused to disclose the information.
	ErrPermission = errors.New("permission denied")
)

// Field names a piece of process metadata that may be unavailable.
type Field string

// Fields that can be individually unavailable. PID, PPID, process group and
// name are always present on a returned Process: if they cannot be read, the
// process is reported as inaccessible instead.
const (
	FieldExecutable Field = "executable"
	FieldArgs       Field = "args"
	FieldWorkingDir Field = "working_dir"
	FieldStartTime  Field = "start_time"
	FieldSessionID  Field = "session_id"
	FieldTerminal   Field = "terminal"
	FieldUID        Field = "uid"
)

// Process is a point-in-time observation of one operating system process.
//
// Optional fields carry their zero value when unavailable; Unavailable records
// which ones and why, so a zero value is never mistaken for an observation.
type Process struct {
	PID          int
	PPID         int
	ProcessGroup int
	Name         string

	UID        int
	Executable string
	Args       []string
	WorkingDir string
	StartTime  time.Time
	SessionID  int
	// Terminal is the controlling terminal device name (e.g. "ttys003").
	// Empty with no Unavailable entry means the process has no controlling terminal.
	Terminal string

	Unavailable map[Field]string
}

// MarkUnavailable records that field could not be read, with a short reason.
func (p *Process) MarkUnavailable(f Field, reason string) {
	if p.Unavailable == nil {
		p.Unavailable = make(map[Field]string)
	}
	p.Unavailable[f] = reason
}

// Has reports whether field was successfully observed.
func (p Process) Has(f Field) bool {
	_, missing := p.Unavailable[f]
	return !missing
}

// ListeningPort is a socket in the listening state owned by a process.
type ListeningPort struct {
	PID      int
	Protocol string // "tcp4", "tcp6" or "tcp46" (dual-stack)
	Address  string // local address, e.g. "127.0.0.1", "::", "0.0.0.0"
	Port     int
}
