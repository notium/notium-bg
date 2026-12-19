package atomicfile

import (
	"os"
	"path/filepath"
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
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Errorf("droits %v", info.Mode().Perm())
	}
}
