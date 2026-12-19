package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/notium/notium-bg/internal/gitrepo/gittest"
)

func TestRunOnceWithoutRepositoryPointsToTheWindow(t *testing.T) {
	t.Setenv("NOTIUM_BG_REPO", "")
	dir := t.TempDir()
	model := filepath.Join(dir, "modele.bin")
	os.WriteFile(model, nil, 0o600)
	var out bytes.Buffer
	args := []string{"run", "-once", "-state", dir, "-config", filepath.Join(dir, "reglages.json"), "-model", model, "-vad-model", ""}
	if code := run(args, &out, &out); code != 2 || !strings.Contains(out.String(), "notium-bg fenetre") {
		t.Errorf("code %d : %s", code, out.String())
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
	args := []string{"run", "-once", "-repo", remote, "-state", state, "-config", filepath.Join(state, "reglages.json"), "-model", model, "-vad-model", "", "-gpu=false", "-threads", "2"}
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

// L'icône de la fenêtre est le logo de Notium tel quel, la même que celle du
// menu des applications.
func TestWindowIconIsNotiumLogo(t *testing.T) {
	menu, err := os.ReadFile("../../packaging/icons/org.notium.NotiumBG_256.png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(menu, icone) {
		t.Error("cmd/notium-bg/icone.png diffère de packaging/icons/org.notium.NotiumBG_256.png")
	}
}
