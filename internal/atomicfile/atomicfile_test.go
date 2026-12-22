package atomicfile

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteReplacesWithoutLeftovers(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sous", "note.md")
	if err := Write(p, []byte("un"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(p, []byte("deux"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if string(data) != "deux" {
		t.Errorf("contenu %q", data)
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Errorf("fichiers temporaires restés : %v", entries)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 && runtime.GOOS != "windows" { // Windows n'a pas ces droits.
		t.Errorf("droits %v", info.Mode().Perm())
	}
}

// La fenêtre de suivi lit ses fichiers pendant que le service les remplace :
// sous Windows, un fichier ouvert refuse de l'être.
func TestWriteWhileReading(t *testing.T) {
	p := filepath.Join(t.TempDir(), "etat.json")
	if err := Write(p, []byte("0"), 0o600); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	failed := make(chan error, 1)
	go func() {
		defer close(failed)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if data, err := Read(p); err != nil || len(data) != 1 {
				failed <- fmt.Errorf("lecture %q : %w", data, err)
				return
			}
		}
	}()
	for i := range 200 {
		if err := Write(p, []byte{byte('0' + i%10)}, 0o600); err != nil {
			t.Errorf("écriture %d : %v", i, err)
			break
		}
	}
	close(stop)
	if err := <-failed; err != nil {
		t.Error(err)
	}
}
