package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/gitrepo/gittest"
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

type logger struct{ events []string }

func (l *logger) Info(event, _ string)        { l.events = append(l.events, event) }
func (l *logger) Error(event string, _ error) { l.events = append(l.events, event) }

type env struct {
	t      *testing.T
	dir    string
	runner *Runner
	store  *tasks.Store
	log    *logger
}

func newEnv(t *testing.T) *env {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	dir := t.TempDir()
	store, err := tasks.Open(filepath.Join(dir, "taches.json"))
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, dir: dir, store: store, log: &logger{}}
	e.runner = New(Config{
		Settings: filepath.Join(dir, "reglages.json"),
		Clone:    filepath.Join(dir, "depot"),
		Status:   filepath.Join(dir, "service.json"),
		Store:    store,
		Log:      e.log,
		Service: service.Config{
			Log:        e.log,
			OpenEngine: func() (transcribe.Engine, error) { return engine{}, nil },
			Load:       func(string) ([]float32, error) { return make([]float32, 16000), nil },
			Now:        func() time.Time { return time.Now().Add(time.Hour) },
		},
	})
	return e
}

func (e *env) associate(url string) {
	if err := settings.Write(filepath.Join(e.dir, "reglages.json"), settings.Settings{Repo: url}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) status() settings.Status {
	s, err := settings.ReadStatus(filepath.Join(e.dir, "service.json"))
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) cloned() bool {
	_, err := os.Stat(filepath.Join(e.dir, "depot", ".git"))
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
	if s := e.status(); s.Repo != "" || s.Error != "" || s.Checked.IsZero() {
		t.Errorf("état %+v", s)
	}
}

func TestAssociatedRepositoryIsClonedAndTranscribed(t *testing.T) {
	e := newEnv(t)
	remote, phone := gittest.NewRemote(t, notes())
	e.associate(remote)
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := e.status(); s.Repo != remote || s.Synced.IsZero() || s.Error != "" {
		t.Errorf("état %+v", s)
	}
	phone.Pull()
	if !strings.Contains(phone.Read("Note.md"), "> Bonjour.") {
		t.Error("citation absente")
	}
}

func TestChangingRepositoryStartsAfresh(t *testing.T) {
	e := newEnv(t)
	first, _ := gittest.NewRemote(t, notes())
	e.associate(first)
	e.runner.Pass(context.Background())
	if len(e.store.List()) != 1 {
		t.Fatalf("tâches %v", e.store.List())
	}

	second, _ := gittest.NewRemote(t, map[string]string{"Autre.md": "rien\n"})
	e.associate(second)
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if u, _ := os.ReadFile(filepath.Join(e.dir, "depot", "Autre.md")); string(u) != "rien\n" {
		t.Error("clone du nouveau dépôt absent")
	}
	if n := len(e.store.List()); n != 0 {
		t.Errorf("%d tâches de l'ancien dépôt gardées", n)
	}
	if s := e.status(); s.Repo != second || s.Synced.IsZero() {
		t.Errorf("état %+v", s)
	}
}

func TestDissociationRemovesTheCloneAndTasks(t *testing.T) {
	e := newEnv(t)
	remote, _ := gittest.NewRemote(t, notes())
	e.associate(remote)
	e.runner.Pass(context.Background())
	if !e.cloned() {
		t.Fatal("pas de clone")
	}

	e.associate("")
	if err := e.runner.Pass(context.Background()); !errors.Is(err, ErrNoRepo) {
		t.Fatalf("passage : %v", err)
	}
	if e.cloned() || len(e.store.List()) != 0 {
		t.Error("clone ou tâches gardés après dissociation")
	}
	if s := e.status(); s.Repo != "" || !s.Synced.IsZero() {
		t.Errorf("état %+v", s)
	}
	if strings.Join(e.log.events, ",") != "transcription,envoi,dissociation" {
		t.Errorf("journal %v", e.log.events)
	}
}

func TestUnreachableRepositoryIsExplained(t *testing.T) {
	e := newEnv(t)
	e.associate(filepath.Join(t.TempDir(), "absent.git"))
	if err := e.runner.Pass(context.Background()); err == nil {
		t.Fatal("dépôt absent accepté")
	}
	if s := e.status(); !strings.Contains(s.Error, "clonage") || !strings.Contains(s.Error, "fatal:") || !s.Synced.IsZero() {
		t.Errorf("état %+v", s)
	}
}

// Bug signalé le 19/12/2026 : l'état du service compte les passages en
// échec à la suite, pour que la fenêtre dise depuis quand ça ne marche pas.
func TestBug20261219ConsecutiveFailuresAreCounted(t *testing.T) {
	e := newEnv(t)
	e.associate(filepath.Join(t.TempDir(), "absent.git"))
	e.runner.Pass(context.Background())
	first := e.status()
	e.runner.Pass(context.Background())
	if s := e.status(); s.Failures != 2 || !s.FailingSince.Equal(first.FailingSince) || first.Failures != 1 ||
		!strings.Contains(s.Error, "(dépôt introuvable)") {
		t.Errorf("après deux échecs : %+v (premier %+v)", s, first)
	}
	remote, _ := gittest.NewRemote(t, notes())
	e.associate(remote)
	if err := e.runner.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := e.status(); s.Failures != 0 || !s.FailingSince.IsZero() || s.Error != "" {
		t.Errorf("après un succès : %+v", s)
	}
}
