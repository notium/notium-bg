package settings

import (
	"os"
	"path/filepath"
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
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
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
