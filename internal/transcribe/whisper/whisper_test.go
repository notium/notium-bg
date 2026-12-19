package whisper

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/transcribe"
)

// testModel rend le modèle de test de whisper.cpp (poids factices, pour
// vérifier la chaîne sans la qualité), ou saute le test s'il est absent.
func testModel(t *testing.T) string {
	t.Helper()
	path := os.Getenv("NOTIUM_WHISPER_TEST_MODEL")
	if path == "" {
		t.Skip("NOTIUM_WHISPER_TEST_MODEL non défini (voir tool/deps/env.sh)")
	}
	return path
}

func TestTranscribeRunsEndToEnd(t *testing.T) {
	e, err := Open(testModel(t), Config{Threads: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	pcm := make([]float32, 2*sampleRate)
	for _, opts := range []transcribe.Options{{}, {Language: "en"}} {
		r, err := e.Transcribe(context.Background(), pcm, opts)
		if err != nil {
			t.Fatalf("%+v : %v", opts, err)
		}
		if r.Language != "fr" && r.Language != "en" {
			t.Errorf("langue %q", r.Language)
		}
		if opts.Language != "" && r.Language != opts.Language {
			t.Errorf("langue imposée %q, obtenue %q", opts.Language, r.Language)
		}
	}
}

func TestRejectsOtherLanguagesAndCancelledContexts(t *testing.T) {
	e, err := Open(testModel(t), Config{Threads: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	pcm := make([]float32, sampleRate)
	if _, err := e.Transcribe(context.Background(), pcm, transcribe.Options{Language: "de"}); err == nil {
		t.Error("allemand accepté")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Transcribe(ctx, pcm, transcribe.Options{}); err == nil {
		t.Error("contexte annulé ignoré")
	}
}

func TestMissingModel(t *testing.T) {
	if _, err := Open("/nonexistent/ggml-large-v3.bin", Config{}); err == nil {
		t.Error("modèle absent accepté")
	}
}

// Bug du premier mot coupé, relevé au banc d'essai du 19/12/2026 : avec la
// marge par défaut de whisper.cpp (30 ms), la détection d'activité vocale
// retirait le début des phrases qui commencent sans silence.
func TestBugPremierMotCoupe19122026VADKeepsAMargin(t *testing.T) {
	e, err := Open(testModel(t), Config{Threads: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if e.cfg.VADPad < 200*time.Millisecond {
		t.Errorf("marge VAD %v, au moins 200 ms attendus", e.cfg.VADPad)
	}
}
