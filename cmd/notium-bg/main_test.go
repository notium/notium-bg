package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"-version"}, &out, &out); code != 0 {
		t.Fatalf("code %d", code)
	}
	if got := out.String(); got != "notium-bg dev\n" {
		t.Errorf("sortie %q", got)
	}
}

func TestStartWritesTheJournal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	var out bytes.Buffer
	if code := run([]string{"-journal", dir}, &out, &out); code != 0 {
		t.Fatalf("code %d : %s", code, out.String())
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 || !strings.HasSuffix(files[0].Name(), ".jsonl") {
		t.Fatalf("journal attendu, trouvé %v", files)
	}
}

func TestJournalDirFollowsXDG(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/srv/etat")
	if got := defaultJournalDir(); got != "/srv/etat/notium-bg/journal" {
		t.Errorf("got %q", got)
	}
	t.Setenv("XDG_STATE_HOME", "relatif") // Ignoré : XDG exige un chemin absolu.
	if got := defaultJournalDir(); !strings.HasSuffix(got, ".local/state/notium-bg/journal") {
		t.Errorf("got %q", got)
	}
}
