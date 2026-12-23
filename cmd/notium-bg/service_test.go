package main

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/notium/notium-bg/internal/gitrepo/gittest"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/settings"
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

// Bug signalé le 22/12/2026 : NOTIUM_BG_REPO fixait un second dépôt, que la
// fenêtre ne pouvait pas dissocier. Le dépôt n'est plus que dans les
// réglages : la variable y est reprise une fois, puis ne compte plus.
func TestBug20261222DissociationWinsOverNotiumBGRepo(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	remote, _ := gittest.NewRemote(t, map[string]string{"Note.md": "rien\n"})
	t.Setenv("NOTIUM_BG_REPO", remote)
	dir := t.TempDir()
	config, model := filepath.Join(dir, "reglages.json"), filepath.Join(dir, "modele.bin")
	os.WriteFile(model, nil, 0o600)
	var out bytes.Buffer
	args := []string{"run", "-once", "-state", dir, "-config", config, "-model", model, "-vad-model", ""}
	if code := run(args, &out, &out); code != 0 {
		t.Fatalf("installation existante : code %d : %s", code, out.String())
	}
	s, _ := settings.Read(config)
	if !slices.Equal(s.Repos, []string{remote}) {
		t.Fatalf("dépôt non repris dans les réglages : %q", s.Repos)
	}

	s.Repos = nil // ce que fait « Dissocier »
	if err := settings.Write(config, s); err != nil {
		t.Fatal(err)
	}
	if code := run(args, &out, &out); code != 2 {
		t.Errorf("après dissociation : code %d : %s", code, out.String())
	}
	if dirs, err := repos.Dirs(dir); err != nil || len(dirs) != 0 {
		t.Error("clone gardé après dissociation")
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
	config := filepath.Join(state, "reglages.json")
	if err := settings.Write(config, settings.Settings{Repos: []string{remote}}); err != nil {
		t.Fatal(err)
	}
	args := []string{"run", "-once", "-state", state, "-config", config, "-model", model, "-vad-model", "", "-gpu=false", "-threads", "2"}
	if code := run(args, &out, &out); code != 0 {
		t.Fatalf("code %d : %s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"taches", "-state", state}, &out, &out); code != 0 {
		t.Fatalf("code %d : %s", code, out.String())
	}
	if got := out.String(); !strings.Contains(got, "en attente") || !strings.Contains(got, "100 %") || !strings.Contains(got, repos.Name(remote, nil)) {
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

// L'icône de la fenêtre est le logo de Notium BG, la même que celle du menu
// des applications.
func TestWindowIconIsNotiumLogo(t *testing.T) {
	menu, err := os.ReadFile("../../packaging/icons/org.notium.NotiumBG_256.png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(menu, icone) {
		t.Error("cmd/notium-bg/icone.png diffère de packaging/icons/org.notium.NotiumBG_256.png")
	}
}

// Le logo de Notium BG est celui de Notium sur une tuile violette #52006f,
// celui de Notium BG dev sur la tuile bleue #007791, la couleur d'accent de
// Notium (NotiumColors.accent) : demandes de Bertrand du 19/12/2026, puis du
// 20/12/2026 pour inverser les deux couleurs.
func TestLogoBackgroundOfEachEdition(t *testing.T) {
	for _, c := range []struct {
		id, hex string
		want    color.NRGBA
	}{
		{"org.notium.NotiumBG", "#52006f", color.NRGBA{0x52, 0x00, 0x6f, 0xff}},
		{"org.notium.NotiumBGDev", "#007791", color.NRGBA{0x00, 0x77, 0x91, 0xff}},
	} {
		svg, err := os.ReadFile("../../packaging/icons/" + c.id + ".svg")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(svg), `<rect x="32" y="32" width="448" height="448" rx="98.56" fill="`+c.hex+`"/>`) {
			t.Errorf("%s : le fond du logo vectoriel n'est pas %s", c.id, c.hex)
		}
		for _, size := range []int{16, 24, 32, 48, 64, 128, 256, 512} {
			name := fmt.Sprintf("../../packaging/icons/%s_%d.png", c.id, size)
			f, err := os.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil {
				t.Fatalf("%s : %v", name, err)
			}
			// Point de la tuile au-dessus de la vague, loin des coins arrondis.
			got := color.NRGBAModel.Convert(img.At(size/2, size*15/100)).(color.NRGBA)
			if got != c.want {
				t.Errorf("%s : fond %v, attendu %v (%s)", name, got, c.want, c.hex)
			}
		}
	}
}

func TestCreateKeyPrintsThePublicKey(t *testing.T) {
	home, state := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows
	var first, second bytes.Buffer
	if code := run([]string{"cle-ssh", "-state", state}, &first, &first); code != 0 || !strings.HasPrefix(first.String(), "ssh-ed25519 ") {
		t.Fatalf("code %d : %s", code, first.String())
	}
	if run([]string{"cle-ssh", "-state", state}, &second, &second); second.String() != first.String() {
		t.Errorf("clé changée : %s puis %s", first.String(), second.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh", "notium_bg")); err != nil {
		t.Error(err)
	}
	withEdition(t, "dev")
	var dev bytes.Buffer
	if run([]string{"cle-ssh", "-state", t.TempDir()}, &dev, &dev); dev.String() == first.String() {
		t.Error("clé partagée avec Notium BG dev")
	}
}

// Demande de Bertrand du 22/12/2026 : le délai sans modification n'est que
// dans reglages.json ; l'option -calm n'existe plus.
func TestCABG4CalmHasNoOption(t *testing.T) {
	var out, errs bytes.Buffer
	if code := runService([]string{"-calm", "5m"}, &out, &errs); code != 2 || !strings.Contains(errs.String(), "-calm") {
		t.Errorf("code %d, %q", code, errs.String())
	}
}
