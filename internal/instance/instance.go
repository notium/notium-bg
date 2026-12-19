// Package instance garantit qu'un seul service Notium BG travaille sur un
// dossier, et permet à l'interface de suivi de savoir s'il tourne.
package instance

import (
	"errors"
	"os"
	"syscall"
)

// ErrBusy signale qu'un autre service tient déjà le verrou.
var ErrBusy = errors.New("un autre notium-bg utilise déjà ce dossier")

// Lock prend le verrou [path] ; le verrou est rendu par la fonction rendue,
// ou à l'arrêt du processus, même brutal.
func Lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}

// Running dit si un service tient le verrou [path].
func Running(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}
