package tasks

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/transcribe"
)

var t0 = time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

const voice = ".notium_voice/2026/12/19/20261219_090000_000001.ogg"

func TestStoreSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "etat", "taches.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Ensure(voice, t0)
	if err != nil {
		t.Fatal(err)
	}
	task.Status = Running
	task.Engine, task.Language = "moteur", "fr"
	task.Chunks = append(task.Chunks, Chunk{End: 480000, Segments: []transcribe.Segment{{Start: 0, End: time.Second, Text: "Bonjour."}}})
	if err := s.Put(task, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("fichier d'état : %v %v", info, err)
	}

	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := again.Get(voice)
	if !ok {
		t.Fatal("tâche perdue")
	}
	// Une tâche « en cours » lors d'un arrêt brutal repart « à faire », avec
	// ses tronçons.
	if got.Status != Todo || got.Done() != 480000 || got.Result().Text() != "Bonjour." || got.ID != IDOf(voice) {
		t.Errorf("tâche relue : %+v", got)
	}
}

func TestUnreadableStateIsDiscarded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "taches.json")
	os.WriteFile(path, []byte("{pas du json"), 0o600)
	s, err := Open(path)
	if err != nil || len(s.List()) != 0 {
		t.Fatalf("état %v, %v", s.List(), err)
	}
}

func TestForgetKeepsPendingTasks(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "taches.json"))
	for i, st := range []Status{Done, Dropped, Failed, Todo} {
		task, _ := s.Ensure(string(rune('a'+i)), t0)
		task.Status = st
		s.Put(task, t0)
	}
	if err := s.Forget(24*time.Hour, t0.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := len(s.List()); n != 2 {
		t.Errorf("%d tâches gardées, attendu 2", n)
	}
}

func TestIDDoesNotNameTheRecording(t *testing.T) {
	id := IDOf(voice)
	if len(id) != 8 || id == IDOf(voice+"x") {
		t.Errorf("identifiant %q", id)
	}
}
