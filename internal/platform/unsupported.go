//go:build !darwin

package platform

import (
	"errors"
	"runtime"
)

// New returns the inspector for the current platform.
func New() (Inspector, error) {
	return nil, errors.New("process inspection is not yet supported on " + runtime.GOOS + " (supported: darwin)")
}
