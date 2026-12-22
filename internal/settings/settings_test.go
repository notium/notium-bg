package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "reglages.json")
	if s, err := Read(path); err != nil || s.Repo != "" {
		t.Fatalf("réglages absents : %+v, %v", s, err)
	}
	if err := Write(path, Settings{Repo: "  git@github.com:moi/notes.git \n"}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || (info.Mode().Perm() != 0o600 && runtime.GOOS != "windows") { // Windows n'a pas ces droits.
		t.Fatalf("fichier : %v, %v", info, err)
	}
	if s, err := Read(path); err != nil || s.Repo != "git@github.com:moi/notes.git" {
		t.Errorf("relu %+v, %v", s, err)
	}
}

func TestStatusRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "service.json")
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	if err := WriteStatus(path, Status{Repo: "r", Checked: at, Error: "accès refusé"}); err != nil {
		t.Fatal(err)
	}
	s, err := ReadStatus(path)
	if err != nil || s.Repo != "r" || !s.Checked.Equal(at) || !s.Synced.IsZero() || s.Error != "accès refusé" {
		t.Errorf("relu %+v, %v", s, err)
	}
}

// Demande de Bertrand du 22/12/2026 (CA-BG-4) : 1, 5 ou 10 minutes ; tout
// autre contenu du fichier vaut 10 minutes, le délai le plus prudent.
func TestCABG4Calm(t *testing.T) {
	for minutes, want := range map[int]time.Duration{
		0: 10 * time.Minute, 1: time.Minute, 5: 5 * time.Minute, 10: 10 * time.Minute, -1: 10 * time.Minute, 3: 10 * time.Minute,
	} {
		if got := (Settings{CalmMinutes: minutes}).Calm(); got != want {
			t.Errorf("%d : %v, attendu %v", minutes, got, want)
		}
	}
}
