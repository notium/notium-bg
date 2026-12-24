package gui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/notium/notium-bg/internal/instance"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/tasks"
)

// activeView rend une vue dont le service tourne, avec un dépôt synchronisé et
// les tâches [list].
func activeView(t *testing.T, list ...tasks.Task) (*View, Paths) {
	t.Helper()
	v, paths := repoView(t)
	v.loc = paris
	associate(t, paths, testRepo)
	writeStatus(t, paths, settings.Status{Repo: testRepo, Checked: now(), Synced: now()})
	store, err := tasks.Open(repos.DirOf(paths.State, testRepo).Tasks())
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range list {
		if err := store.Put(task, task.Updated); err != nil {
			t.Fatal(err)
		}
	}
	unlock, err := instance.Lock(paths.Lock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unlock() })
	v.Refresh()
	return v, paths
}

func titles(rows []Row) string {
	var list []string
	for _, r := range rows {
		list = append(list, r.Title)
	}
	return strings.Join(list, "|")
}

// Demande de Bertrand du 23/12/2026 : la page d'accueil montre en grand la
// transcription en cours, puis ce qui demande une action.
func TestHomeShowsTheRunningTranscription(t *testing.T) {
	v, _ := activeView(t, sample()...)
	h := v.homePage.shown
	if h.Mood != MoodRunning || h.Title != "Réunion" || h.Progress != 0.5 || !strings.Contains(h.Text, "anglais") {
		t.Errorf("accueil %+v", h)
	}
	if v.homePage.ring.percent.Text != "50 %" || v.homePage.ring.arc.EndAngle != 180 {
		t.Errorf("cercle %q, %v°", v.homePage.ring.percent.Text, v.homePage.ring.arc.EndAngle)
	}
	if got := titles(h.Rows); got != "Note vocale|Idées" {
		t.Errorf("lignes %q", got)
	}
	if h.Rows[0].Brief != "Décodage : format non reconnu" || !v.homePage.rows[0].retry.Visible() || v.homePage.rows[1].retry.Visible() || v.homePage.rows[2].content.Visible() {
		t.Errorf("lignes %+v", h.Rows)
	}
	if h.Footer != "1 terminée, la dernière à 15:05" || h.Status != "Service actif, espace synchronisé à 16:00" {
		t.Errorf("bas %q, haut %q", h.Footer, h.Status)
	}
	test.Tap(v.homePage.rows[0].retry)
	if v.homePage.rows[0].retry.Visible() || v.homePage.rows[0].brief.Text != "Relance demandée" {
		t.Errorf("après relance : %q", v.homePage.rows[0].brief.Text)
	}
}

func TestHomeWithoutWorkInProgress(t *testing.T) {
	s := sample()
	done, failed, waiting := s[0], s[2], s[3]
	for _, c := range []struct {
		name  string
		tasks []tasks.Task
		mood  Mood
		title string
		rows  string
	}{
		{"rien", nil, MoodDone, "Aucune note vocale", ""},
		{"tout fini", []tasks.Task{done}, MoodDone, "Tout est transcrit", "Courses"},
		{"en attente", []tasks.Task{done, waiting}, MoodWaiting, "1 transcription en attente", "Idées"},
		{"en échec", []tasks.Task{done, failed}, MoodFailed, "1 transcription en échec", "Note vocale"},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, _ := activeView(t, c.tasks...)
			if h := v.homePage.shown; h.Mood != c.mood || h.Title != c.title || titles(h.Rows) != c.rows || h.All != (len(c.tasks) > 0) {
				t.Errorf("accueil %+v", h)
			}
		})
	}
}

// Au-delà de trois lignes, la page d'accueil dit combien elle en cache.
func TestHomeCountsWhatItHides(t *testing.T) {
	var list []tasks.Task
	for _, id := range []string{"1", "2", "3", "4", "5", "6"} {
		list = append(list, tasks.Task{ID: "0000000" + id, Voice: "20261219_09000" + id + "_000001.ogg", Note: "Note " + id + ".md", Status: tasks.Todo})
	}
	v, _ := activeView(t, list...)
	if h := v.homePage.shown; h.Title != "Note 1" || titles(h.Rows) != "Note 2|Note 3|Note 4" || h.Footer != "Et 2 autres à venir" {
		t.Errorf("accueil %+v", h)
	}
}

func TestHomeWithoutRepositoryAsksForOne(t *testing.T) {
	v, _ := repoView(t)
	v.Refresh()
	if h := v.homePage.shown; h.Mood != MoodSetup || !v.homePage.add.Visible() || v.homePage.card.Visible() {
		t.Errorf("accueil %+v", h)
	}
}

// Un dépôt qui refuse la clé mène à la clé, dans les réglages.
func TestHomeLeadsToTheKey(t *testing.T) {
	v, paths := activeView(t)
	v.PublicKey = "ssh-ed25519 AAAA notium-bg"
	writeStatus(t, paths, settings.Status{Repo: testRepo, Checked: now(), Error: "clonage : git clone : code 128 (clé SSH refusée ou indisponible)"})
	v.Refresh()
	if h := v.homePage.shown; !h.SeeKey || h.SeeRepos || !strings.Contains(h.Text, "Ajoutez la clé SSH") {
		t.Fatalf("accueil %+v", h)
	}
	test.Tap(v.homePage.key)
	if v.page != pageSettings || !v.pages[pageSettings].Visible() || v.pages[pageHome].Visible() {
		t.Errorf("page %v", v.page)
	}
}

// Des réglages illisibles se voient dès l'accueil.
func TestHomeShowsUnreadableSettings(t *testing.T) {
	v, paths := activeView(t)
	writeFile(t, paths.Settings, "{abîmé")
	v.Refresh()
	if h := v.homePage.shown; h.Mood != MoodFailed || h.Title != "Réglages illisibles" {
		t.Errorf("accueil %+v", h)
	}
}

func TestTranscriptionsAreGroupedByState(t *testing.T) {
	var got []string
	for _, e := range entriesOf(French, Rows(French, []RepoTasks{{Tasks: sample()}}, paris)) {
		got = append(got, e.title+e.row.Title)
	}
	if s := strings.Join(got, "|"); s != "En cours et à venir (2)|Réunion|Idées|En échec (1)|Note vocale|Terminées (1)|Courses" {
		t.Errorf("lignes %s", s)
	}
}

// Bug signalé le 23/12/2026 : sous Windows, la fenêtre était sur fond blanc,
// car elle suivait le thème clair du système.
func TestBug20261223WindowIsAlwaysDark(t *testing.T) {
	a := test.NewTempApp(t)
	New(a, Paths{})
	th := a.Settings().Theme()
	for _, name := range []fyne.ThemeColorName{theme.ColorNameBackground, theme.ColorNameInputBackground, theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground, theme.ColorNameButton} {
		if r, g, b, _ := th.Color(name, theme.VariantLight).RGBA(); max(r, g, b) > 0x4000 {
			t.Errorf("%s clair avec le thème clair du système", name)
		}
	}
	if r, _, _, _ := th.Color(theme.ColorNameForeground, theme.VariantLight).RGBA(); r < 0xc000 {
		t.Error("texte sombre sur fond sombre")
	}
}

func TestFailureTitle(t *testing.T) {
	for _, c := range []struct{ name, err, want string }{
		{"", "clonage : git clone : code 128 (dépôt introuvable) : ERROR", "Espace introuvable"},
		{"maison", "clonage : git clone : code 128 (dépôt introuvable)", "Espace « maison » introuvable"},
		{"", "synchronisation : git fetch : code 128 (serveur injoignable)", "Serveur injoignable"},
		{"maison", "synchronisation : git fetch : code 128 (serveur injoignable)", "Espace « maison » : serveur injoignable"},
		{"", "envoi : git push : code 1", "Le dernier passage a échoué"},
		{"maison", "envoi : git push : code 1", "Espace « maison » en échec"},
	} {
		if got := failureTitle(French, Failure{Name: c.name, Status: settings.Status{Error: c.err}}); got != c.want {
			t.Errorf("%q : %q", c.err, got)
		}
	}
	// Une cause inconnue reste visible sur l'accueil.
	if got := failureText(French, Failure{Status: settings.Status{Checked: time.Now(), Error: "envoi : git push : code 1"}}, paris, true); !strings.Contains(got, "git push : code 1") {
		t.Errorf("texte %q", got)
	}
}

// Un texte plus long que le précédent n'est pas coupé dans sa ligne.
func TestRowsFollowTheLengthOfTheirTexts(t *testing.T) {
	v, _ := activeView(t, sample()...)
	w := test.NewTempWindow(t, v.Content())
	w.Resize(fyne.NewSize(720, 600))
	it := v.newItem().(*item)
	it.Resize(fyne.NewSize(700, 60))
	v.fill(1, it)
	need := fyne.MeasureText(it.detail.Text, theme.CaptionTextSize(), it.detail.TextStyle).Width
	if it.detail.Text == "" || it.detail.Size().Width < need {
		t.Errorf("détail %q : %v pour %v", it.detail.Text, it.detail.Size().Width, need)
	}
	if r := v.homePage.rows[1]; r.brief.Size().Width < fyne.MeasureText(r.brief.Text, theme.TextSize(), r.brief.TextStyle).Width {
		t.Errorf("accueil : %q coupé", r.brief.Text)
	}
}
