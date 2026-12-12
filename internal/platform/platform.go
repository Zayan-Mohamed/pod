// Package platform contains operating-system-specific process inspection.
//
// Everything above this package works with the platform-independent types in
// internal/process. Implementations must be read-only.
package platform

import (
	"context"

	"github.com/Zayan-Mohamed/pod/internal/process"
)

// Inspector reads process and socket information from the operating system.
//
// Errors wrap process.ErrNotFound when the process does not exist (or exited)
// and process.ErrPermission when the OS refused access.
type Inspector interface {
	// ListPIDs returns the PIDs of all processes currently visible.
	ListPIDs(ctx context.Context) ([]int, error)
	// Process returns metadata for pid. Fields that cannot be read are
	// recorded in Process.Unavailable rather than failing the call.
	Process(pid int) (process.Process, error)
	// ListeningPorts returns the listening TCP sockets held by pid.
	ListeningPorts(pid int) ([]process.ListeningPort, error)
}
