package instance

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestOnlyOneServicePerFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notium-bg.lock")
	if Running(path) {
		t.Error("service vu sans verrou")
	}
	unlock, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if !Running(path) {
		t.Error("service tenant le verrou non vu")
	}
	if _, err := Lock(path); !errors.Is(err, ErrBusy) {
		t.Errorf("deuxième verrou : %v", err)
	}
	unlock()
	if Running(path) {
		t.Error("verrou non rendu")
	}
	again, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	again()
}
