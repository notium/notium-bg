package gui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/instance"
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

// Bug signalé le 20/12/2026 : ce test échouait tout jour autre que le
// 19/12, et bloquait install.sh. Il datait la synchronisation de l'heure
// réelle, mais la fenêtre la comparait à l'horloge figée des tests (le
// 19/12 à 15:00 UTC) : « Synchronisé le 20/12 » au lieu de « Synchronisé
// à ». L'horloge est maintenant figée deux jours plus tard, et la
// synchronisation datée de cette même horloge.
func TestBug20261220RepoPanelShowsTheServiceStatusAnyDay(t *testing.T) {
	old := now
	frozen := time.Now().Add(48 * time.Hour)
	now = func() time.Time { return frozen }
	t.Cleanup(func() { now = old })

	v, paths := repoView(t)
	repo := "git@github.com:moi/notes.git"
	settings.Write(paths.Settings, settings.Settings{Repo: repo})
	now := frozen

	settings.WriteStatus(paths.Status, settings.Status{Repo: repo, Checked: now, Synced: now})
	v.Refresh()
	if !strings.HasPrefix(v.repo.sync.Text, "Synchronisé à ") {
		t.Errorf("synchronisé : %q", v.repo.sync.Text)
	}

	settings.WriteStatus(paths.Status, settings.Status{Repo: repo, Checked: now, Error: "clonage : git clone : code 128 : Permission denied (publickey)."})
	v.Refresh()
	if !strings.Contains(v.repo.sync.Text, "en échec, jamais synchronisé") {
		t.Errorf("échec : %q", v.repo.sync.Text)
	}
	if a := v.Alert(); !strings.Contains(a, "clonage") || !strings.Contains(a, "publickey") {
		t.Errorf("bandeau : %q", a)
	}
}

// Bug signalé le 19/12/2026 : une erreur git du service (clonage,
// synchronisation, envoi) ne se voyait que dans le journal, et la fenêtre
// disait « Service actif ». Elle s'affiche désormais en bandeau, en haut.
func TestBug20261219GitFailureShownInBanner(t *testing.T) {
	v, paths := repoView(t)
	repo := "git@github.com:moi/notes.git"
	settings.Write(paths.Settings, settings.Settings{Repo: repo})
	start := time.Now().Add(-10 * time.Minute)
	settings.WriteStatus(paths.Status, settings.Status{Repo: repo, Checked: time.Now(), Synced: start,
		Error:    "synchronisation : git fetch : code 128 (clé SSH refusée ou indisponible) : git@github.com: Permission denied (publickey).",
		Failures: 3, FailingSince: start})
	v.Refresh()
	a := v.Alert()
	for _, want := range []string{"git fetch : code 128", "Permission denied", "3 passages en échec à la suite", "clé dédiée", "réessaie"} {
		if !strings.Contains(a, want) {
			t.Errorf("bandeau sans %q : %q", want, a)
		}
	}
	if !v.alert.Visible() || v.service.Importance != widget.DangerImportance || !strings.HasPrefix(v.service.Text, "Service arrêté après un échec") {
		t.Errorf("en-tête : %q", v.service.Text)
	}

	settings.WriteStatus(paths.Status, settings.Status{Repo: repo, Checked: time.Now(), Synced: time.Now()})
	v.Refresh()
	if v.Alert() != "" || v.alert.Visible() || v.service.Importance == widget.DangerImportance {
		t.Errorf("bandeau après un passage réussi : %q, %q", v.Alert(), v.service.Text)
	}
}

// Un échec sur l'ancien dépôt ne compte pas, même écrit après le changement de
// dépôt par un passage qui finissait ; un échec sur le dépôt associé, si.
func TestBannerIgnoresAnOldRepository(t *testing.T) {
	v, paths := repoView(t)
	settings.WriteStatus(paths.Status, settings.Status{Repo: "git@github.com:moi/ancien.git", Checked: time.Now().Add(time.Second), Error: "clonage : git clone : code 128"})
	settings.Write(paths.Settings, settings.Settings{Repo: "git@github.com:moi/notes.git"})
	v.Refresh()
	if v.Alert() != "" {
		t.Errorf("bandeau pour l'ancien dépôt : %q", v.Alert())
	}
	settings.WriteStatus(paths.Status, settings.Status{Repo: "git@github.com:moi/notes.git", Checked: time.Now().Add(time.Second), Error: "clonage : git clone : code 128"})
	v.Refresh()
	if !strings.Contains(v.Alert(), "git clone") {
		t.Errorf("bandeau absent pour le dépôt associé : %q", v.Alert())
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

// Bug signalé le 22/12/2026 : juste après la dissociation, la fenêtre disait
// que le service suivait un autre dépôt, fixé par NOTIUM_BG_REPO. C'était
// l'état du dernier passage, d'avant la dissociation.
func TestBug20261222DissociationShowsNoOtherRepository(t *testing.T) {
	v, paths := repoView(t)
	repo := "git@github.com:moi/notes.git"
	settings.Write(paths.Settings, settings.Settings{Repo: repo})
	settings.WriteStatus(paths.Status, settings.Status{Repo: repo, Checked: time.Now(), Synced: time.Now()})
	unlock, err := instance.Lock(paths.Lock) // service actif
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := v.Dissociate(); err != nil {
		t.Fatal(err)
	}
	v.Refresh()
	if got := v.repo.sync.Text; strings.Contains(got, repo) || strings.Contains(got, "NOTIUM_BG_REPO") || !strings.HasPrefix(got, "Dissociation en cours") {
		t.Errorf("juste après la dissociation : %q", got)
	}
	settings.WriteStatus(paths.Status, settings.Status{Checked: time.Now()})
	v.Refresh()
	if got := v.repo.sync.Text; !strings.HasPrefix(got, "Associez le dépôt") {
		t.Errorf("une fois le service passé : %q", got)
	}
}

// Demande de Bertrand du 22/12/2026 : l'installateur Windows crée la clé SSH,
// et la fenêtre la donne à copier dans GitHub.
func TestAssociationShowsTheKeyOfNotiumBG(t *testing.T) {
	v, _ := repoView(t)
	v.PublicKey = "ssh-ed25519 AAAA notium-bg"
	content := v.keyContent()
	w := test.NewTempWindow(t, content)
	w.Resize(fyne.NewSize(500, 200))
	var copyKey *widget.Button
	for _, o := range test.LaidOutObjects(content) {
		if b, ok := o.(*widget.Button); ok && b.Text == "Copier la clé" {
			copyKey = b
		}
	}
	if copyKey == nil {
		t.Fatal("bouton « Copier la clé » absent")
	}
	test.Tap(copyKey)
	if got := v.app.Clipboard().Content(); got != v.PublicKey {
		t.Errorf("presse-papiers %q", got)
	}

	refused := "git fetch : code 128 (clé SSH refusée ou indisponible)"
	if got := hint(refused, true); got != addKeyHint {
		t.Errorf("conseil avec la clé de Notium BG : %q", got)
	}
	if got := hint(refused, false); !strings.Contains(got, "~/.ssh/config") {
		t.Errorf("conseil sans clé de Notium BG : %q", got)
	}
}
