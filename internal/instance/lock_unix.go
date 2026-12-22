//go:build !windows

package instance

import (
	"errors"
	"os"
	"syscall"
)

// tryLock prend le verrou de [f] sans attendre, exclusif ou partagé.
func tryLock(f *os.File, exclusive bool) error {
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return errHeld
	}
	return err
}
