package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/gitrepo/gittest"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/service"
	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/tasks"
	"github.com/notium/notium-bg/internal/transcribe"
)

const voice = ".notium_voice/2026/12/19/20261219_090000_000001.ogg"

type engine struct{}

func (engine) Name() string { return "faux moteur" }
func (engine) Close() error { return nil }
func (engine) Transcribe(context.Context, []float32, transcribe.Options) (transcribe.Result, error) {
	return transcribe.Result{Language: "fr", LanguageConfidence: 1,
		Segments: []transcribe.Segment{{End: time.Second, Text: "Bonjour."}}}, nil
}

// logger garde les événements, précédés du nom de leur dépôt.
type logger struct {
	events *[]string
	repo   string
}

func (l logger) Info(event, _ string)        { *l.events = append(*l.events, l.repo+event) }
func (l logger) Error(event string, _ error) { *l.events = append(*l.events, l.repo+event) }

type env struct {
	t      *testing.T
	dir    string
	runner *Runner
	events []string
}

func newEnv(t *testing.T) *env {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	e := &env{t: t, dir: t.TempDir()}
	e.runner = New(Config{
		Settings: filepath.Join(e.dir, "reglages.json"),
		State:    e.dir,
		Log:      logger{events: &e.events},
		RepoLog:  func(name string) service.Logger { return logger{&e.events, name + ":"} },
		Service: service.Config{
			OpenEngine: func() (transcribe.Engine, error) { return engine{}, nil },
			Load:       func(string) ([]float32, error) { return make([]float32, 16000), nil },
			Now:        func() time.Time { return time.Now().Add(time.Hour) },
		},
	})
	return e
}

func (e *env) associate(urls ...string) {
	if err := settings.Write(filepath.Join(e.dir, "reglages.json"), settings.Settings{Repos: urls}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) status(url string) settings.Status {
	s, err := settings.ReadStatus(repos.DirOf(e.dir, url).Status())
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) tasks(url string) []tasks.Task {
	list, err := tasks.Read(repos.DirOf(e.dir, url).Tasks())
	if err != nil {
		e.t.Fatal(err)
	}
	return list
}

// kept dit s'il reste quelque chose du dépôt [url].
func (e *env) kept(url string) bool {
	_, err := os.Stat(string(repos.DirOf(e.dir, url)))
	return err == nil
}

func notes() map[string]string {
	return map[string]string{
		"Note.md": "{{Voice}}({{notium_voice}}/2026/12/19/20261219_090000_000001.ogg)\n",
		voice:     "audio",
	}
}

func TestWithoutRepositoryTheServiceWaits(t *testing.T) {
	e := newEnv(t)
	if err := e.runner.Pass(context.Background()); !errors.Is(err, ErrNoRepo) {
		t.Fatalf("passage : %v", err)
	}
}

func TestAssociatedRepositoryIsClonedAndTranscribed(t *testing.T) {
	e := newEnv(t)
	remote, phone := gittest.NewRemote(t, notes())
	e.associate(remote)
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := e.status(remote); s.Repo != remote || s.Synced.IsZero() || s.Error != "" {
		t.Errorf("état %+v", s)
	}
	phone.Pull()
	if !strings.Contains(phone.Read("Note.md"), "> Bonjour.") {
		t.Error("citation absente")
	}
}

func TestDissociationRemovesTheCloneAndTasks(t *testing.T) {
	e := newEnv(t)
	remote, _ := gittest.NewRemote(t, notes())
	other, _ := gittest.NewRemote(t, notes())
	e.associate(remote, other)
	e.runner.Pass(context.Background())
	if len(e.tasks(remote)) != 1 || len(e.tasks(other)) != 1 {
		t.Fatalf("tâches %v, %v", e.tasks(remote), e.tasks(other))
	}

	e.associate(other)
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.kept(remote) || len(e.tasks(other)) != 1 {
		t.Errorf("dépôt dissocié gardé : %v ; tâches de l'autre : %v", e.kept(remote), e.tasks(other))
	}
	e.associate()
	if err := e.runner.Pass(context.Background()); !errors.Is(err, ErrNoRepo) {
		t.Fatalf("passage : %v", err)
	}
	if e.kept(other) {
		t.Error("clone ou tâches gardés après dissociation")
	}
	if got := e.events[len(e.events)-1]; !strings.HasSuffix(got, ":dissociation") {
		t.Errorf("journal %v", e.events)
	}
}

// voices rend les notes d'un dépôt avec un enregistrement par date.
func voices(dates ...string) map[string]string {
	files := map[string]string{}
	for _, d := range dates {
		files["Note "+d+".md"] = "{{Voice}}({{notium_voice}}/2026/12/19/" + d + ".ogg)\n"
		files[".notium_voice/2026/12/19/"+d+".ogg"] = "audio"
	}
	return files
}

// Plusieurs dépôts (demande de Bertrand du 22/12/2026) : un enregistrement à
// la fois, le plus ancien d'abord, tous dépôts confondus, avec un seul
// chargement du moteur.
func TestOldestRecordingFirstAcrossRepositories(t *testing.T) {
	e := newEnv(t)
	first, _ := gittest.NewRemote(t, voices("20261219_090000_000001", "20261219_120000_000001"))
	second, phone := gittest.NewRemote(t, voices("20261219_080000_000001", "20261219_100000_000001"))
	var order []string
	opened := 0
	e.runner.cfg.Service.OpenEngine = func() (transcribe.Engine, error) { opened++; return engine{}, nil }
	e.runner.cfg.Service.Load = func(path string) ([]float32, error) {
		order = append(order, filepath.Base(path)[9:11])
		return make([]float32, 16000), nil
	}
	e.associate(first, second)
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, ","); got != "08,09,10,12" || opened != 1 {
		t.Errorf("ordre %s, moteur chargé %d fois", got, opened)
	}
	phone.Pull()
	if !strings.Contains(phone.Read("Note 20261219_100000_000001.md"), "> Bonjour.") {
		t.Error("citation absente du second dépôt")
	}
}

// Plusieurs dépôts : la panne de l'un n'arrête pas les autres, et ne se voit
// que dans son état et son journal.
func TestAFailingRepositoryDoesNotStopTheOthers(t *testing.T) {
	e := newEnv(t)
	absent := filepath.Join(t.TempDir(), "absent.git")
	remote, phone := gittest.NewRemote(t, notes())
	e.associate(absent, remote)
	err := e.runner.Pass(context.Background())
	if err == nil || !strings.HasPrefix(err.Error(), "absent : clonage") {
		t.Errorf("erreur %v", err)
	}
	phone.Pull()
	if !strings.Contains(phone.Read("Note.md"), "> Bonjour.") {
		t.Error("dépôt sain non transcrit")
	}
	if a, r := e.status(absent), e.status(remote); a.Error == "" || r.Error != "" || r.Synced.IsZero() {
		t.Errorf("états %+v, %+v", a, r)
	}
	if e.events[0] != "absent:passage" {
		t.Errorf("journal %v", e.events)
	}
}

// Plusieurs dépôts : ajouter puis dissocier un autre dépôt pendant une longue
// transcription ne l'interrompt pas, et le dépôt ajouté est traité dès qu'elle
// finit, sans attendre le passage suivant.
func TestOtherRepositoriesDoNotInterruptTheWorkInProgress(t *testing.T) {
	e := newEnv(t)
	busy, phone := gittest.NewRemote(t, notes())
	gone, _ := gittest.NewRemote(t, map[string]string{"Note.md": "rien\n"})
	added, _ := gittest.NewRemote(t, notes())
	calls := 0
	e.runner.cfg.Service.Load = func(string) ([]float32, error) {
		if calls++; calls == 1 {
			e.associate(busy, added) // [gone] dissocié, [added] ajouté
		}
		return make([]float32, 16000), nil
	}
	e.runner.cfg.Service.OpenEngine = func() (transcribe.Engine, error) { return slowEngine{}, nil }
	e.associate(busy, gone)
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	phone.Pull()
	if !strings.Contains(phone.Read("Note.md"), "> Bonjour.") || calls != 2 {
		t.Errorf("transcription interrompue ou dépôt ajouté ignoré : %d décodages", calls)
	}
	if e.kept(gone) || e.status(added).Synced.IsZero() {
		t.Errorf("dissocié gardé : %v ; ajouté : %+v", e.kept(gone), e.status(added))
	}
}

// slowEngine dure plus longtemps que la surveillance des réglages, et
// s'arrête si elle est annulée.
type slowEngine struct{ engine }

func (s slowEngine) Transcribe(ctx context.Context, pcm []float32, o transcribe.Options) (transcribe.Result, error) {
	select {
	case <-ctx.Done():
		return transcribe.Result{}, ctx.Err()
	case <-time.After(watchEvery * 5 / 2):
		return s.engine.Transcribe(ctx, pcm, o)
	}
}

// Mise à jour depuis la 0.5.0 : le clone et l'état du dépôt unique sont
// repris, sans nouveau clonage ni transcription refaite.
func TestSingleRepositoryStateIsKept(t *testing.T) {
	e := newEnv(t)
	remote, _ := gittest.NewRemote(t, notes())
	gittest.Git(t, e.dir, "clone", "--quiet", remote, "depot")
	marker := filepath.Join(".git", "clone-de-la-0.5.0")
	os.WriteFile(filepath.Join(e.dir, "depot", marker), nil, 0o600)
	store, err := tasks.Open(filepath.Join(e.dir, "taches.json"))
	if err != nil {
		t.Fatal(err)
	}
	old := tasks.Task{ID: tasks.IDOf(voice), Voice: voice, Status: tasks.Waiting, Engine: "faux moteur", Language: "fr", Complete: true,
		Chunks: []tasks.Chunk{{End: 16000, Segments: []transcribe.Segment{{End: time.Second, Text: "Déjà transcrit."}}}}}
	if err := store.Put(old, time.Now()); err != nil {
		t.Fatal(err)
	}
	settings.WriteStatus(filepath.Join(e.dir, "service.json"), settings.Status{Repo: remote})
	os.WriteFile(filepath.Join(e.dir, "reglages.json"), []byte(`{"repo": `+strconv.Quote(remote)+`}`), 0o600)
	e.runner.cfg.Service.Load = func(string) ([]float32, error) { t.Error("transcrit de nouveau"); return nil, errors.New("non") }

	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	clone := repos.DirOf(e.dir, remote).Clone()
	if _, err := os.Stat(filepath.Join(clone, marker)); err != nil {
		t.Error("dépôt cloné de nouveau")
	}
	if data, _ := os.ReadFile(filepath.Join(clone, "Note.md")); !strings.Contains(string(data), "> Déjà transcrit.") {
		t.Errorf("transcription perdue : %s", data)
	}
	for _, name := range []string{"depot", "taches.json", "service.json"} {
		if _, err := os.Stat(filepath.Join(e.dir, name)); err == nil {
			t.Errorf("%s gardé à l'ancien endroit", name)
		}
	}
}

// Des réglages illisibles ne disent pas quels dépôts sont dissociés : rien
// n'est supprimé.
func TestUnreadableSettingsRemoveNothing(t *testing.T) {
	e := newEnv(t)
	remote, _ := gittest.NewRemote(t, notes())
	e.associate(remote)
	e.runner.Pass(context.Background())
	os.WriteFile(filepath.Join(e.dir, "reglages.json"), []byte("{abîmé"), 0o600)
	if err := e.runner.Pass(context.Background()); err == nil || errors.Is(err, ErrNoRepo) {
		t.Errorf("passage : %v", err)
	}
	if !e.kept(remote) {
		t.Error("clone supprimé")
	}
}

// blockedEngine transcrit jusqu'à l'annulation, comme un long enregistrement.
type blockedEngine struct {
	engine
	started chan struct{}
}

func (b blockedEngine) Transcribe(ctx context.Context, _ []float32, _ transcribe.Options) (transcribe.Result, error) {
	close(b.started)
	<-ctx.Done()
	return transcribe.Result{}, ctx.Err()
}

// Bug signalé le 22/12/2026 : dissocier doit tout arrêter, même pendant une
// longue transcription, sans attendre le passage suivant et sans rien envoyer.
func TestBug20261222DissociationStopsTheWorkInProgress(t *testing.T) {
	e := newEnv(t)
	remote, phone := gittest.NewRemote(t, notes())
	started := make(chan struct{})
	e.runner.cfg.Service.OpenEngine = func() (transcribe.Engine, error) { return blockedEngine{started: started}, nil }
	e.associate(remote)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- e.runner.Pass(ctx) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("transcription pas commencée")
	}
	e.associate()
	if err := <-done; !errors.Is(err, ErrNoRepo) {
		t.Fatalf("passage : %v", err)
	}
	if e.kept(remote) {
		t.Error("clone ou tâches gardés après dissociation")
	}
	phone.Pull()
	if strings.Contains(phone.Read("Note.md"), ">") {
		t.Error("citation envoyée après la dissociation")
	}
}

// Bug signalé le 22/12/2026 : entre deux passages, une dissociation est prise
// en compte aussitôt.
func TestBug20261222DissociationDoesNotWaitForTheNextPass(t *testing.T) {
	e := newEnv(t)
	remote, _ := gittest.NewRemote(t, map[string]string{"Note.md": "rien\n"})
	e.associate(remote)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.runner.Run(ctx, time.Hour); close(done) }()
	defer func() { cancel(); <-done }()
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(30 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(what)
			}
		}
	}
	until("dépôt jamais synchronisé", func() bool { return !e.status(remote).Synced.IsZero() })
	e.associate()
	until("dissociation ignorée", func() bool { return !e.kept(remote) })
}

func TestUnreachableRepositoryIsExplained(t *testing.T) {
	e := newEnv(t)
	absent := filepath.Join(t.TempDir(), "absent.git")
	e.associate(absent)
	if err := e.runner.Pass(context.Background()); err == nil {
		t.Fatal("dépôt absent accepté")
	}
	if s := e.status(absent); !strings.Contains(s.Error, "clonage") || !strings.Contains(s.Error, "fatal:") || !s.Synced.IsZero() {
		t.Errorf("état %+v", s)
	}
}

// Bug signalé le 19/12/2026 : l'état du service compte les passages en
// échec à la suite, pour que la fenêtre dise depuis quand ça ne marche pas.
func TestBug20261219ConsecutiveFailuresAreCounted(t *testing.T) {
	e := newEnv(t)
	absent := filepath.Join(t.TempDir(), "absent.git")
	e.associate(absent)
	e.runner.Pass(context.Background())
	first := e.status(absent)
	e.runner.Pass(context.Background())
	if s := e.status(absent); s.Failures != 2 || !s.FailingSince.Equal(first.FailingSince) || first.Failures != 1 ||
		!strings.Contains(s.Error, "(dépôt introuvable)") {
		t.Errorf("après deux échecs : %+v (premier %+v)", s, first)
	}
	gittest.Git(t, "", "init", "--quiet", "--bare", "--initial-branch=main", absent)
	remote, _ := gittest.NewRemote(t, notes())
	gittest.Git(t, remote, "push", "--quiet", absent, "main")
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := e.status(absent); s.Failures != 0 || !s.FailingSince.IsZero() || s.Error != "" {
		t.Errorf("après un succès : %+v", s)
	}
}

// CA-BG-4 : le délai choisi dans la fenêtre vaut dès le passage suivant, sans
// redémarrer le service.
func TestCABG4CalmComesFromTheSettings(t *testing.T) {
	e := newEnv(t)
	remote, phone := gittest.NewRemote(t, notes())
	e.runner.cfg.Service.Now = func() time.Time { return time.Now().Add(3 * time.Minute) }
	pass := func(minutes int) (quoted bool, reason string) {
		t.Helper()
		s := settings.Settings{Repos: []string{remote}, CalmMinutes: minutes}
		if err := settings.Write(filepath.Join(e.dir, "reglages.json"), s); err != nil {
			t.Fatal(err)
		}
		if err := e.runner.Pass(context.Background()); err != nil {
			t.Fatal(err)
		}
		phone.Pull()
		return strings.Contains(phone.Read("Note.md"), "> Bonjour."), e.tasks(remote)[0].Reason
	}
	if quoted, reason := pass(0); quoted || reason != "note modifiée il y a moins de 10 minutes" {
		t.Errorf("par défaut : %v, %q", quoted, reason)
	}
	if quoted, reason := pass(5); quoted || reason != "note modifiée il y a moins de 5 minutes" {
		t.Errorf("5 minutes : %v, %q", quoted, reason)
	}
	if quoted, reason := pass(1); !quoted {
		t.Errorf("1 minute : %v, %q", quoted, reason)
	}
}

// CA-BG-19 : un espace encore vide attend la première note sans erreur, puis est
// suivi dès qu'elle arrive.
func TestCABG19EmptySpaceWaitsForTheFirstNote(t *testing.T) {
	e := newEnv(t)
	remote := filepath.Join(t.TempDir(), "vide.git")
	gittest.Git(t, t.TempDir(), "init", "--quiet", "--bare", "--initial-branch=main", remote)
	e.associate(remote)
	for range 2 {
		if err := e.runner.Pass(context.Background()); err != nil {
			t.Fatal(err)
		}
		if s := e.status(remote); !s.Empty || s.Error != "" || s.Failures != 0 {
			t.Fatalf("espace vide : %+v", s)
		}
	}
	phone := gittest.Clone(t, remote)
	phone.Commit("Première note", notes())
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := e.status(remote); s.Empty || s.Error != "" {
		t.Errorf("après la première note : %+v", s)
	}
	phone.Pull()
	if !strings.Contains(phone.Read("Note.md"), "> Bonjour.") {
		t.Error("citation absente")
	}
}
