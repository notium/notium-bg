package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/notium/notium-bg/internal/gitrepo/gittest"
)

func TestRunNeedsTheRepository(t *testing.T) {
	t.Setenv("NOTIUM_BG_REPO", "")
	var out bytes.Buffer
	if code := run([]string{"run"}, &out, &out); code != 2 || !strings.Contains(out.String(), "-repo") {
		t.Errorf("code %d : %s", code, out.String())
	}
}

func TestOnlyOneServicePerFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notium-bg.lock")
	unlock, err := lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock(path); err == nil {
		t.Error("deuxième verrou accordé")
	}
	unlock()
	again, err := lock(path)
	if err != nil {
		t.Errorf("verrou non rendu : %v", err)
	} else {
		again()
	}
}

// Chaîne complète avec le vrai moteur (modèle de test de whisper.cpp) : le
// service clone, décode l'enregistrement Ogg Opus, le transcrit, et attend
// que la note soit calme.
func TestRunOnceEndToEnd(t *testing.T) {
	model := os.Getenv("NOTIUM_WHISPER_TEST_MODEL")
	if model == "" {
		t.Skip("NOTIUM_WHISPER_TEST_MODEL non défini (voir tool/deps/env.sh)")
	}
	ogg, err := os.ReadFile("../../internal/audio/testdata/sine440_2s.ogg")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	remote, _ := gittest.NewRemote(t, map[string]string{
		"Note.md": "{{Voice}}({{notium_voice}}/2026/12/19/20261219_090000_000001.ogg)\n",
		".notium_voice/2026/12/19/20261219_090000_000001.ogg": string(ogg),
	})
	state := t.TempDir()
	var out bytes.Buffer
	args := []string{"run", "-once", "-repo", remote, "-state", state, "-model", model, "-vad-model", "", "-gpu=false", "-threads", "2"}
	if code := run(args, &out, &out); code != 0 {
		t.Fatalf("code %d : %s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"taches", "-state", state}, &out, &out); code != 0 {
		t.Fatalf("code %d : %s", code, out.String())
	}
	if got := out.String(); !strings.Contains(got, "en attente") || !strings.Contains(got, "100 %") {
		t.Errorf("tâches :\n%s", got)
	}
}

// Les variables du fichier d'exemple du service systemd sont toutes lues par
// la commande, et inversement.
func TestSystemdExampleMatchesTheCommand(t *testing.T) {
	example, err := os.ReadFile("../../packaging/systemd/notium-bg.env.exemple")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("service.go")
	if err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for _, line := range strings.Split(string(example), "\n") {
		line = strings.TrimPrefix(line, "#")
		if name, _, ok := strings.Cut(line, "="); ok && strings.HasPrefix(name, "NOTIUM_BG_") {
			documented[name] = true
			if !strings.Contains(string(source), `"`+name+`"`) {
				t.Errorf("%s documentée mais pas lue", name)
			}
		}
	}
	for _, word := range strings.FieldsFunc(string(source), func(r rune) bool { return r == '"' }) {
		if strings.HasPrefix(word, "NOTIUM_BG_") && !strings.ContainsAny(word, " ()") && !documented[word] {
			t.Errorf("%s lue mais pas documentée", word)
		}
	}
}
