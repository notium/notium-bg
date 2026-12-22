// Package instance garantit qu'un seul service Notium BG travaille sur un
// dossier, et permet à l'interface de suivi de savoir s'il tourne.
package instance

import (
	"errors"
	"os"
)

// ErrBusy signale qu'un autre service tient déjà le verrou.
var ErrBusy = errors.New("un autre notium-bg utilise déjà ce dossier")

// errHeld est rendue par tryLock quand un autre tient le verrou.
var errHeld = errors.New("verrou tenu")

// Lock prend le verrou [path] ; le verrou est rendu par la fonction rendue,
// ou à l'arrêt du processus, même brutal.
func Lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f, true); err != nil {
		f.Close()
		if errors.Is(err, errHeld) {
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
	defer f.Close() // Rend aussi le verrou pris pour l'essai.
	return errors.Is(tryLock(f, false), errHeld)
}
