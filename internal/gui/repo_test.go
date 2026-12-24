package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/instance"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/settings"
)

func repoView(t *testing.T) (*View, Paths) {
	test.NewTempApp(t)
	dir := t.TempDir()
	paths := Paths{
		State: dir, Lock: filepath.Join(dir, "notium-bg.lock"), Journal: dir,
		Settings: filepath.Join(dir, "config", "reglages.json"),
	}
	v := New(test.NewTempApp(t), paths)
	test.NewTempWindow(t, v.Content())
	return v, paths
}

// associate associe [urls], comme la fenêtre.
func associate(t *testing.T, paths Paths, urls ...string) {
	t.Helper()
	if err := settings.Write(paths.Settings, settings.Settings{Repos: urls}); err != nil {
		t.Fatal(err)
	}
}

// writeStatus écrit l'état d'un dépôt, comme le service.
func writeStatus(t *testing.T, paths Paths, s settings.Status) {
	t.Helper()
	if err := settings.WriteStatus(repos.DirOf(paths.State, s.Repo).Status(), s); err != nil {
		t.Fatal(err)
	}
}

func associated(t *testing.T, paths Paths) []string {
	t.Helper()
	s, err := settings.Read(paths.Settings)
	if err != nil {
		t.Fatal(err)
	}
	return s.Repos
}

func TestAssociateChecksAccessBeforeSaving(t *testing.T) {
	v, paths := repoView(t)
	v.Refresh()
	if !strings.HasPrefix(v.repos.info.Text, "Aucun dépôt associé") || len(v.repos.rows) != 0 {
		t.Errorf("sans dépôt : %q", v.repos.info.Text)
	}

	v.check = func(context.Context, string) error { return errors.New("git ls-remote : code 128") }
	if err := v.Associate(context.Background(), French, "git@github.com:moi/notes.git"); err == nil || !strings.Contains(err.Error(), "code 128") {
		t.Errorf("accès refusé : %v", err)
	}
	if got := associated(t, paths); len(got) != 0 {
		t.Errorf("dépôt enregistré malgré l'échec : %q", got)
	}
	if err := v.Associate(context.Background(), French, "  "); err == nil {
		t.Error("adresse vide acceptée")
	}

	var checked string
	v.check = func(_ context.Context, url string) error { checked = url; return nil }
	if err := v.Associate(context.Background(), French, " git@github.com:moi/notes.git\n"); err != nil {
		t.Fatal(err)
	}
	if got := associated(t, paths); !slices.Equal(got, []string{testRepo}) || checked != testRepo {
		t.Errorf("réglages %q, vérifié %q", got, checked)
	}
	v.Refresh()
	if len(v.repos.rows) != 1 || v.repos.rows[0].name.Text != "notes" || !strings.HasPrefix(v.repos.rows[0].sync.Text, "En attente du service") || v.repos.info.Visible() {
		t.Errorf("après association : %+v, %q", v.repos.rows, v.repos.info.Text)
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
	associate(t, paths, repo)
	now := frozen

	writeStatus(t, paths, settings.Status{Repo: repo, Checked: now, Synced: now})
	v.Refresh()
	if !strings.HasPrefix(v.repos.rows[0].sync.Text, "Synchronisé à ") {
		t.Errorf("synchronisé : %q", v.repos.rows[0].sync.Text)
	}

	writeStatus(t, paths, settings.Status{Repo: repo, Checked: now, Error: "clonage : git clone : code 128 : Permission denied (publickey)."})
	v.Refresh()
	if !strings.Contains(v.repos.rows[0].sync.Text, "jamais synchronisé") {
		t.Errorf("échec : %q", v.repos.rows[0].sync.Text)
	}
	if a := v.Alert(); !strings.Contains(a, "clonage") || !strings.Contains(a, "publickey") {
		t.Errorf("détails : %q", a)
	}
}

// Bug signalé le 19/12/2026 : une erreur git du service (clonage,
// synchronisation, envoi) ne se voyait que dans le journal, et la fenêtre
// disait « Service actif ». Elle prend désormais la
// place principale de la page d'accueil, et « Détails » la donne en entier.
func TestBug20261219GitFailureShownInBanner(t *testing.T) {
	v, paths := repoView(t)
	repo := "git@github.com:moi/notes.git"
	associate(t, paths, repo)
	start := time.Now().Add(-10 * time.Minute)
	writeStatus(t, paths, settings.Status{Repo: repo, Checked: time.Now(), Synced: start,
		Error:    "synchronisation : git fetch : code 128 (clé SSH refusée ou indisponible) : git@github.com: Permission denied (publickey).",
		Failures: 3, FailingSince: start})
	v.Refresh()
	a := v.Alert()
	for _, want := range []string{"git fetch : code 128", "Permission denied", "3 passages en échec à la suite", "clé dédiée", "réessaie"} {
		if !strings.Contains(a, want) {
			t.Errorf("détails sans %q : %q", want, a)
		}
	}
	if h := v.homePage.shown; h.Mood != MoodStopped || h.Title != "Service arrêté après un échec" || !strings.HasPrefix(h.Text, "Clé SSH refusée") || !v.homePage.details.Visible() {
		t.Errorf("accueil, service arrêté : %+v", h)
	}
	unlock, err := instance.Lock(paths.Lock)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	v.Refresh()
	if h := v.homePage.shown; h.Mood != MoodFailed || !strings.HasPrefix(h.Title, "Clé SSH refusée") || !strings.Contains(h.Text, "3 passages en échec") || !v.homePage.details.Visible() {
		t.Errorf("accueil, service actif : %+v", h)
	}

	writeStatus(t, paths, settings.Status{Repo: repo, Checked: time.Now(), Synced: time.Now()})
	v.Refresh()
	if v.Alert() != "" || v.homePage.shown.Mood == MoodFailed || v.homePage.details.Visible() {
		t.Errorf("après un passage réussi : %q, %+v", v.Alert(), v.homePage.shown)
	}
}

// Un échec sur un dépôt dissocié ne compte pas, même écrit après la
// dissociation par un passage qui finissait.
func TestBannerIgnoresADissociatedRepository(t *testing.T) {
	v, paths := repoView(t)
	writeStatus(t, paths, settings.Status{Repo: "git@github.com:moi/ancien.git", Checked: time.Now(), Error: "clonage : git clone : code 128"})
	associate(t, paths, testRepo)
	v.Refresh()
	if v.Alert() != "" {
		t.Errorf("échec montré pour l'ancien dépôt : %q", v.Alert())
	}
}

// Plusieurs dépôts (demande de Bertrand du 22/12/2026) : la fenêtre les liste
// tous, et dit lequel échoue sans mettre tout le service en échec.
func TestOneFailingRepositoryAmongSeveral(t *testing.T) {
	v, paths := repoView(t)
	work := "git@github.com:moi/travail.git"
	associate(t, paths, testRepo, work)
	unlock, err := instance.Lock(paths.Lock)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	writeStatus(t, paths, settings.Status{Repo: testRepo, Checked: time.Now(), Synced: time.Now()})
	failed := settings.Status{Repo: work, Checked: time.Now(), Error: "clonage : git clone : code 128 (dépôt introuvable)"}
	writeStatus(t, paths, failed)
	v.Refresh()
	if len(v.repos.rows) != 2 || !strings.HasPrefix(v.repos.rows[0].sync.Text, "Synchronisé") || !strings.Contains(v.repos.rows[1].sync.Text, "En échec") {
		t.Errorf("lignes %+v", v.repos.rows)
	}
	if a := v.Alert(); !strings.Contains(a, "Dépôt « travail »") || strings.Contains(a, "« notes »") || !strings.Contains(a, "Vérifiez l'adresse") {
		t.Errorf("détails : %q", a)
	}
	if v.homePage.shown.Status != "Service actif, 1 dépôt sur 2 en échec" {
		t.Errorf("en-tête : %q", v.homePage.shown.Status)
	}
	if h := v.homePage.shown; h.Title != "Dépôt « travail » introuvable" || !h.SeeRepos {
		t.Errorf("accueil : %+v", h)
	}
	failed.Repo = testRepo
	writeStatus(t, paths, failed)
	v.Refresh()
	if !strings.HasPrefix(v.homePage.shown.Status, "Service en échec") {
		t.Errorf("en-tête, tous en échec : %q", v.homePage.shown.Status)
	}
}

// Le même dépôt sous une autre adresse serait transcrit deux fois.
func TestAssociateRefusesARepositoryAlreadyInTheList(t *testing.T) {
	v, paths := repoView(t)
	associate(t, paths, testRepo)
	v.check = func(context.Context, string) error { t.Error("accès vérifié pour un doublon"); return nil }
	if err := v.Associate(context.Background(), French, "https://github.com/Moi/notes"); err == nil || !strings.Contains(err.Error(), "déjà dans la liste") {
		t.Errorf("doublon : %v", err)
	}
	v.check = func(context.Context, string) error { return nil }
	if err := v.Associate(context.Background(), French, "git@github.com:toi/notes.git"); err != nil {
		t.Fatal(err)
	}
	v.Refresh()
	if len(v.repos.rows) != 2 || v.repos.rows[0].name.Text != "moi/notes" || v.repos.rows[1].name.Text != "toi/notes" {
		t.Errorf("lignes %+v, réglages %q", v.repos.rows, associated(t, paths))
	}
}

func TestDissociateKeepsTheOtherRepositories(t *testing.T) {
	v, paths := repoView(t)
	work := "git@github.com:moi/travail.git"
	associate(t, paths, testRepo, work)
	v.Refresh()
	if err := v.Dissociate(testRepo); err != nil {
		t.Fatal(err)
	}
	if got := associated(t, paths); !slices.Equal(got, []string{work}) {
		t.Errorf("réglages %q", got)
	}
	v.Refresh()
	if len(v.repos.rows) != 1 || v.repos.rows[0].url != work {
		t.Errorf("lignes %+v", v.repos.rows)
	}
}

// Des réglages illisibles ne sont pas remplacés : les autres dépôts associés
// seraient oubliés.
func TestAssociateDoesNotReplaceUnreadableSettings(t *testing.T) {
	v, paths := repoView(t)
	associate(t, paths, testRepo)
	os.WriteFile(paths.Settings, []byte("{abîmé"), 0o600)
	v.check = func(context.Context, string) error { return nil }
	if err := v.Associate(context.Background(), French, "git@github.com:moi/travail.git"); err == nil {
		t.Error("dépôt ajouté")
	}
	if data, _ := os.ReadFile(paths.Settings); string(data) != "{abîmé" {
		t.Errorf("réglages remplacés : %q", data)
	}
}

// Bug signalé le 22/12/2026 : juste après la dissociation, la fenêtre disait
// que le service suivait un autre dépôt, fixé par NOTIUM_BG_REPO. C'était
// l'état du dernier passage, d'avant la dissociation.
func TestBug20261222DissociationShowsNoOtherRepository(t *testing.T) {
	v, paths := repoView(t)
	associate(t, paths, testRepo)
	writeStatus(t, paths, settings.Status{Repo: testRepo, Checked: time.Now(), Synced: time.Now()})
	unlock, err := instance.Lock(paths.Lock) // service actif
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := v.Dissociate(testRepo); err != nil {
		t.Fatal(err)
	}
	v.Refresh()
	if got := v.repos.info.Text; len(v.repos.rows) != 0 || !strings.HasPrefix(got, "Dissociation en cours") {
		t.Errorf("juste après la dissociation : %q", got)
	}
	os.RemoveAll(string(repos.DirOf(paths.State, testRepo))) // ce que fait le service
	v.Refresh()
	if got := v.repos.info.Text; !strings.HasPrefix(got, "Aucun dépôt associé") {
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
	if got := hint(French, refused, true); got != addKeyHint(French) {
		t.Errorf("conseil avec la clé de Notium BG : %q", got)
	}
	// GitHub dit « introuvable » quand la clé est sur un autre compte.
	if got := hint(French, "git clone : code 128 (dépôt introuvable)", true); !strings.Contains(got, "invitez ce compte") {
		t.Errorf("conseil pour un dépôt d'un autre compte : %q", got)
	}
	if got := hint(French, refused, false); !strings.Contains(got, "~/.ssh/config") {
		t.Errorf("conseil sans clé de Notium BG : %q", got)
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
