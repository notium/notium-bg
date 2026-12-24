package gui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // Windows n'a pas de base des fuseaux horaires.

	"fyne.io/fyne/v2/test"

	"github.com/notium/notium-bg/internal/instance"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/tasks"
)

var paris, _ = time.LoadLocation("Europe/Paris")

func init() {
	now = func() time.Time { return time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC) }
	systemLanguage = func() Lang { return French } // Quel que soit le poste.
}

func sample() []tasks.Task {
	day := time.Date(2026, 12, 19, 14, 5, 0, 0, time.UTC)
	return []tasks.Task{
		{ID: "00000001", Voice: ".notium_voice/2026/12/19/20261219_090000_000001.ogg", Note: "Perso/Courses.md",
			Status: tasks.Done, Updated: day, Duration: 65 * time.Second, Language: "fr", Complete: true},
		{ID: "00000002", Voice: ".notium_voice/2026/12/19/20261219_100000_000002.ogg", Note: "Réunion.md",
			Status: tasks.Running, Duration: 60 * time.Second, Language: "en",
			Chunks: []tasks.Chunk{{End: 30 * 16000}}},
		{ID: "00000003", Voice: ".notium_voice/2026/12/18/20261218_080000_000003.ogg",
			Status: tasks.Failed, Reason: "décodage : format non reconnu", Attempts: 3},
		{ID: "00000004", Voice: ".notium_voice/2026/12/19/20261219_110000_000004.ogg", Note: "Idées.md",
			Status: tasks.Waiting, Reason: "note modifiée il y a moins de 10 minutes", Complete: true, Duration: 3 * time.Hour},
	}
}

func TestRowsOrderAndText(t *testing.T) {
	rows := Rows(French, []RepoTasks{{State: "taches.json", Tasks: sample()}}, paris)
	var titles []string
	for _, r := range rows {
		titles = append(titles, r.Title)
	}
	if got := strings.Join(titles, "|"); got != "Réunion|Idées|Note vocale|Courses" {
		t.Fatalf("ordre %s", got)
	}
	running := rows[0]
	if running.Progress != 0.5 || running.Detail != "19/12 à 11:00 · 1 min 00 s · anglais" {
		t.Errorf("en cours : %+v", running)
	}
	if rows[1].Progress != -1 || rows[1].State != "Transcrite, en attente : note modifiée il y a moins de 10 minutes" || !strings.Contains(rows[1].Detail, "3 h 00 min") {
		t.Errorf("en attente : %+v", rows[1])
	}
	if !rows[2].CanRetry || rows[2].State != "En échec : décodage : format non reconnu" {
		t.Errorf("en échec : %+v", rows[2])
	}
	if rows[3].State != "Terminée à 15:05" {
		t.Errorf("terminée : %+v", rows[3])
	}
}

func TestSummary(t *testing.T) {
	if got := Summary(French, sample()); got != "1 en cours · 1 en attente · 1 en échec · 1 terminée" {
		t.Errorf("%q", got)
	}
	if got := Summary(French, nil); !strings.HasPrefix(got, "Aucune") {
		t.Errorf("%q", got)
	}
}

func TestRecordedAtAndDuration(t *testing.T) {
	if _, ok := RecordedAt("autre.ogg"); ok {
		t.Error("nom sans date accepté")
	}
	if got, ok := RecordedAt(".notium_voice/2026/12/19/20261219_235959_000001.ogg"); !ok || got.In(paris).Day() != 20 {
		t.Errorf("heure %v", got)
	}
	for d, want := range map[time.Duration]string{5 * time.Second: "5 s", 61 * time.Second: "1 min 01 s", 2*time.Hour + 3*time.Minute: "2 h 03 min"} {
		if got := Duration(d); got != want {
			t.Errorf("%v : %q", d, got)
		}
	}
}

// La fenêtre montre l'état du service et les tâches, et la relance d'une
// tâche en échec dépose une demande pour le service.
func TestViewShowsTasksAndRequestsRetry(t *testing.T) {
	test.NewTempApp(t)
	dir := t.TempDir()
	paths := Paths{State: dir, Lock: filepath.Join(dir, "notium-bg.lock"), Journal: dir, Settings: filepath.Join(dir, "reglages.json")}
	if err := settings.Write(paths.Settings, settings.Settings{Repos: []string{testRepo}}); err != nil {
		t.Fatal(err)
	}
	repo := repos.DirOf(dir, testRepo)
	store, err := tasks.Open(repo.Tasks())
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range sample() {
		if err := store.Put(task, task.Updated); err != nil {
			t.Fatal(err)
		}
	}

	v := New(test.NewTempApp(t), paths)
	w := test.NewTempWindow(t, v.Content())
	w.Resize(w.Content().MinSize().AddWidthHeight(400, 400))
	v.Refresh()
	if h := v.homePage.shown; h.Status != "Service arrêté" || h.Command != "systemctl --user start notium-bg" || len(v.Rows()) != 4 || !v.empty.Hidden {
		t.Fatalf("accueil %+v, %d lignes", h, len(v.Rows()))
	}

	unlock, err := instance.Lock(paths.Lock)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	v.Refresh()
	if h := v.homePage.shown; h.Status != "Service actif" || h.Command != "" {
		t.Errorf("accueil %+v", h)
	}

	v.Retry(v.Rows()[2])
	if _, err := os.Stat(filepath.Join(string(repo), "relancer", "00000003")); err != nil {
		t.Errorf("demande de relance absente : %v", err)
	}
	if err := store.ApplyRetries(time.Now()); err != nil {
		t.Fatal(err)
	}
	if task, _ := store.Get(".notium_voice/2026/12/18/20261218_080000_000003.ogg"); task.Status != tasks.Todo {
		t.Errorf("tâche après relance : %+v", task)
	}
}

func TestViewWithoutTasks(t *testing.T) {
	test.NewTempApp(t)
	dir := t.TempDir()
	v := New(test.NewTempApp(t), Paths{State: dir, Lock: filepath.Join(dir, "l"), Journal: dir})
	test.NewTempWindow(t, v.Content())
	v.Refresh()
	if v.empty.Hidden || !strings.HasPrefix(v.summary.Text, "Aucune") {
		t.Errorf("vue vide : %q", v.summary.Text)
	}
}

// Notium BG dev : la fenêtre indique son propre service, pas celui de
// Notium BG (demande de Bertrand du 19/12/2026).
func TestViewNamesTheServiceOfItsEdition(t *testing.T) {
	dir := t.TempDir()
	paths := Paths{State: dir, Lock: filepath.Join(dir, "notium-bg-dev.lock"), Journal: dir, Settings: filepath.Join(dir, "reglages.json")}
	v := New(test.NewTempApp(t), paths)
	v.Name, v.Unit = "Notium BG dev", "notium-bg-dev"
	test.NewTempWindow(t, v.Content())
	associate(t, paths, testRepo)
	v.Refresh()
	if h := v.homePage.shown; h.Command != "systemctl --user start notium-bg-dev" || !v.homePage.command.Visible() {
		t.Errorf("accueil %+v", h)
	}
}

// Sous Windows, sans systemd, la fenêtre propose un bouton « Démarrer » tant
// que le service est arrêté.
func TestViewStartsTheServiceWithoutSystemd(t *testing.T) {
	dir := t.TempDir()
	paths := Paths{State: dir, Lock: filepath.Join(dir, "notium-bg.lock"), Journal: dir, Settings: filepath.Join(dir, "reglages.json")}
	v := New(test.NewTempApp(t), paths)
	test.NewTempWindow(t, v.Content())
	associate(t, paths, testRepo)
	v.Refresh()
	if v.homePage.start.Visible() {
		t.Error("bouton « Démarrer » montré avec systemd")
	}

	started := false
	v.Start = func() error { started = true; return nil }
	after := make(chan func())
	v.do = func(f func()) { after <- f }
	v.Refresh()
	if v.homePage.shown.Command != "" || !v.homePage.start.Visible() {
		t.Errorf("commande %q, bouton visible : %v", v.homePage.shown.Command, v.homePage.start.Visible())
	}
	test.Tap(v.homePage.start)
	(<-after)() // La suite se passe dans le fil de l'interface, ici celui du test.
	if !started || v.homePage.start.Disabled() {
		t.Errorf("démarré : %v, bouton désactivé : %v", started, v.homePage.start.Disabled())
	}

	unlock, err := instance.Lock(paths.Lock)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	v.Refresh()
	if v.homePage.start.Visible() {
		t.Error("bouton « Démarrer » montré alors que le service tourne")
	}
}

func TestFileURL(t *testing.T) {
	if got := fileURL("/home/moi/journal").String(); got != "file:///home/moi/journal" {
		t.Error(got)
	}
	if runtime.GOOS == "windows" {
		if got := fileURL(`C:\Users\Zoé\journal`).String(); got != "file:///C:/Users/Zo%C3%A9/journal" {
			t.Error(got)
		}
	}
}

// Plusieurs dépôts (demande de Bertrand du 22/12/2026) : les notes vocales
// sont dans une seule liste, chacune avec le nom de son dépôt, et la relance
// ne vise que le bon dépôt même si les deux ont la même tâche.
func TestRowsNameTheirRepository(t *testing.T) {
	rows := Rows(French, []RepoTasks{{Name: "notes", State: "a", Tasks: sample()}, {Name: "travail", State: "b", Tasks: sample()}}, paris)
	if len(rows) != 8 || rows[0].Status != tasks.Running || rows[1].Status != tasks.Running {
		t.Fatalf("lignes %+v", rows)
	}
	if !strings.HasPrefix(rows[0].Detail, "notes · 19/12 à") || !strings.HasPrefix(rows[1].Detail, "travail · 19/12 à") {
		t.Errorf("%q, %q", rows[0].Detail, rows[1].Detail)
	}
	if rows[0].TaskFile != "a" || rows[1].TaskFile != "b" {
		t.Errorf("fichiers %q, %q", rows[0].TaskFile, rows[1].TaskFile)
	}
}
