package gui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/notium/notium-bg/internal/settings"
)

func repoView(t *testing.T) (*View, Paths) {
	test.NewTempApp(t)
	dir := t.TempDir()
	paths := Paths{
		State: filepath.Join(dir, "taches.json"), Lock: filepath.Join(dir, "notium-bg.lock"), Journal: dir,
		Settings: filepath.Join(dir, "config", "reglages.json"), Status: filepath.Join(dir, "service.json"),
	}
	v := New(test.NewTempApp(t), paths)
	test.NewTempWindow(t, v.Content())
	return v, paths
}

func TestAssociateChecksAccessBeforeSaving(t *testing.T) {
	v, paths := repoView(t)
	v.Refresh()
	if v.repo.url.Text != "Aucun dépôt associé" || !v.repo.dissolve.Disabled() {
		t.Errorf("sans dépôt : %q", v.repo.url.Text)
	}

	v.check = func(context.Context, string) error { return errors.New("git ls-remote : code 128") }
	if err := v.Associate(context.Background(), "git@github.com:moi/notes.git"); err == nil || !strings.Contains(err.Error(), "code 128") {
		t.Errorf("accès refusé : %v", err)
	}
	if s, _ := settings.Read(paths.Settings); s.Repo != "" {
		t.Errorf("dépôt enregistré malgré l'échec : %q", s.Repo)
	}
	if err := v.Associate(context.Background(), "  "); err == nil {
		t.Error("adresse vide acceptée")
	}

	var checked string
	v.check = func(_ context.Context, url string) error { checked = url; return nil }
	if err := v.Associate(context.Background(), " git@github.com:moi/notes.git\n"); err != nil {
		t.Fatal(err)
	}
	if s, _ := settings.Read(paths.Settings); s.Repo != "git@github.com:moi/notes.git" || checked != s.Repo {
		t.Errorf("réglages %q, vérifié %q", s.Repo, checked)
	}
	v.Refresh()
	if v.repo.url.Text != "git@github.com:moi/notes.git" || v.repo.dissolve.Disabled() || !strings.HasPrefix(v.repo.sync.Text, "En attente du service") {
		t.Errorf("après association : %q, %q", v.repo.url.Text, v.repo.sync.Text)
	}
}

func TestRepoPanelShowsTheServiceStatus(t *testing.T) {
	v, paths := repoView(t)
	repo := "git@github.com:moi/notes.git"
	settings.Write(paths.Settings, settings.Settings{Repo: repo})
	now := time.Now()

	settings.WriteStatus(paths.Status, settings.Status{Repo: repo, Checked: now, Synced: now})
	v.Refresh()
	if !strings.HasPrefix(v.repo.sync.Text, "Synchronisé à ") {
		t.Errorf("synchronisé : %q", v.repo.sync.Text)
	}

	settings.WriteStatus(paths.Status, settings.Status{Repo: repo, Checked: now, Error: "clonage : git clone : code 128 : Permission denied (publickey)."})
	v.Refresh()
	if !strings.Contains(v.repo.sync.Text, "en échec : clonage") || !strings.Contains(v.repo.sync.Text, "publickey") {
		t.Errorf("échec : %q", v.repo.sync.Text)
	}
}

func TestDissociateClearsTheSettings(t *testing.T) {
	v, paths := repoView(t)
	settings.Write(paths.Settings, settings.Settings{Repo: "git@github.com:moi/notes.git"})
	if err := v.Dissociate(); err != nil {
		t.Fatal(err)
	}
	if s, _ := settings.Read(paths.Settings); s.Repo != "" {
		t.Errorf("dépôt gardé : %q", s.Repo)
	}
	v.Refresh()
	if v.repo.url.Text != "Aucun dépôt associé" {
		t.Errorf("%q", v.repo.url.Text)
	}
}
