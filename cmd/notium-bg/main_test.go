package main

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
)

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"-version"}, &out, &out); code != 0 {
		t.Fatalf("code %d", code)
	}
	if got := out.String(); got != "notium-bg dev\n" {
		t.Errorf("sortie %q", got)
	}
}

// Le titre de la fenêtre donne la version installée, pour chaque édition
// (demande de Bertrand du 22/12/2026).
func TestWindowTitleShowsTheVersion(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "0.4.1"
	if got := windowTitle(current()); got != "Notium BG – version 0.4.1" {
		t.Errorf("titre %q", got)
	}
	withEdition(t, "dev")
	if got := windowTitle(current()); got != "Notium BG dev – version 0.4.1" {
		t.Errorf("titre de Notium BG dev %q", got)
	}
}

// Notium BG dev ne cherche pas de nouvelle version.
func TestCABG11DevDoesNotCheckForUpdates(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "1.2.0"
	if got := installedVersion(current()); got != "1.2.0" {
		t.Errorf("version %q", got)
	}
	withEdition(t, "dev")
	if got := installedVersion(current()); got != "" {
		t.Errorf("version de Notium BG dev %q", got)
	}
}

func TestStartWritesTheJournal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	var out bytes.Buffer
	if code := run([]string{"-journal", dir}, &out, &out); code != 0 {
		t.Fatalf("code %d : %s", code, out.String())
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 || !strings.HasSuffix(files[0].Name(), ".jsonl") {
		t.Fatalf("journal attendu, trouvé %v", files)
	}
}

func TestJournalDirFollowsXDG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	if got := defaultJournalDir(); got != filepath.Join(dir, "notium-bg", "journal") {
		t.Errorf("got %q", got)
	}
	t.Setenv("XDG_STATE_HOME", "relatif") // Ignoré : XDG exige un chemin absolu.
	want := filepath.FromSlash(".local/state/notium-bg/journal")
	if runtime.GOOS == "windows" {
		want = filepath.Join(os.Getenv("LOCALAPPDATA"), "notium-bg", "journal")
	}
	if got := defaultJournalDir(); !strings.HasSuffix(got, want) {
		t.Errorf("got %q", got)
	}
}

// withEdition construit la commande comme -ldflags "-X main.edition=…".
func withEdition(t *testing.T, e string) {
	t.Helper()
	old := edition
	edition = e
	t.Cleanup(func() { edition = old })
}

// Notium BG dev (demande de Bertrand du 19/12/2026) tourne à côté de Notium
// BG : autre commande, autre identifiant, autres réglages, autre clone et
// autre verrou ; seuls les modèles sont partagés.
func TestDevEditionIsSeparateFromNotiumBG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "etat"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "donnees"))
	normal := current()
	normalState, normalSettings, normalModels := stateDir(), settingsPath(), modelsDir()

	withEdition(t, "dev")
	dev := current()
	if dev.Command != "notium-bg-dev" || dev.Name != "Notium BG dev" || dev.AppID != "org.notium.NotiumBGDev" {
		t.Errorf("identité %+v", dev)
	}
	if dev.AppID == normal.AppID || bytes.Equal(dev.Icon, normal.Icon) {
		t.Error("identifiant ou icône partagés avec Notium BG")
	}
	if got := stateDir(); got != filepath.Join(dir, "etat", "notium-bg-dev") || got == normalState {
		t.Errorf("dossier d'état %q", got)
	}
	if got := settingsPath(); got != filepath.Join(dir, "config", "notium-bg-dev", "reglages.json") || got == normalSettings {
		t.Errorf("réglages %q", got)
	}
	if got := modelsDir(); got != filepath.Join(dir, "donnees", "notium-bg", "models") || got != normalModels {
		t.Errorf("modèles %q, attendus partagés avec %q", got, normalModels)
	}

	var out bytes.Buffer
	if code := run([]string{"-version"}, &out, &out); code != 0 || out.String() != "notium-bg-dev dev\n" {
		t.Errorf("code %d, sortie %q", code, out.String())
	}
}

// L'icône embarquée de Notium BG a une tuile #52006f, celle de Notium BG dev
// une tuile #007791 (demande de Bertrand du 20/12/2026, qui inverse celle du
// 19/12/2026).
func TestEditionIconTileColor(t *testing.T) {
	for _, c := range []struct {
		edition string
		want    color.NRGBA
	}{
		{"", color.NRGBA{0x52, 0x00, 0x6f, 0xff}},
		{"dev", color.NRGBA{0x00, 0x77, 0x91, 0xff}},
	} {
		withEdition(t, c.edition)
		img, err := png.Decode(bytes.NewReader(current().Icon))
		if err != nil {
			t.Fatal(err)
		}
		// Haut de la tuile, loin de la vague blanche et des coins arrondis.
		b := img.Bounds()
		got := color.NRGBAModel.Convert(img.At(b.Dx()/2, b.Dy()/8)).(color.NRGBA)
		if got != c.want {
			t.Errorf("édition %q : tuile %v, attendue %v", c.edition, got, c.want)
		}
	}
}

// Bug signalé le 23/12/2026 : sous Ubuntu 26.04, la fenêtre n'était pas
// reconnue par le dock et n'avait pas son logo. Sa classe, qui est son titre à
// la création, n'était pas celle du fichier .desktop.
func TestBug20261223DockRecognisesTheWindow(t *testing.T) {
	for _, name := range []string{"", "dev"} {
		withEdition(t, name)
		id := current()
		desktop, err := os.ReadFile("../../packaging/" + id.AppID + ".desktop")
		if err != nil {
			t.Fatal(err)
		}
		if class := newWindow(test.NewTempApp(t), id).Title(); !strings.Contains(string(desktop), "\nStartupWMClass="+class+"\n") {
			t.Errorf("%s : classe %q absente du fichier .desktop", id.Name, class)
		}
	}
}
