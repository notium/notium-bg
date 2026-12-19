// Package packaging vérifie le script d'installation install.sh (à la racine
// du dépôt) sur un dossier personnel temporaire, avec une commande notium-bg
// et un systemctl factices : rien n'est construit, téléchargé ni installé
// sur le poste.
package packaging

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fakeBinary = `#!/bin/sh
echo "notium-bg 0.1.0"
`

// fakeSystemctl note chaque appel ; is-active répond selon le fichier
// « actif » à côté du journal.
const fakeSystemctl = `#!/bin/sh
dir=$(dirname "$0")
echo "$*" >> "$dir/systemctl.log"
case "$*" in
  *is-active*) [ -f "$dir/actif" ] ;;
esac
`

type env struct {
	home, stubs, binary string
}

func newEnv(t *testing.T) env {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash absent")
	}
	dir := t.TempDir()
	e := env{home: filepath.Join(dir, "home"), stubs: filepath.Join(dir, "stubs"), binary: filepath.Join(dir, "notium-bg")}
	for _, d := range []string{e.home, e.stubs} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, e.binary, fakeBinary, 0o755)
	write(t, filepath.Join(e.stubs, "systemctl"), fakeSystemctl, 0o755)
	return e
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func (e env) run(t *testing.T, args ...string) string {
	t.Helper()
	return e.runIn(t, "", args...)
}

// runIn lance install.sh depuis le dossier [dir] (le dossier courant si vide).
func (e env) runIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("install.sh refuse de tourner en root")
	}
	script, _ := filepath.Abs("../install.sh")
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{
		"HOME=" + e.home,
		"PATH=" + e.stubs + ":" + os.Getenv("PATH"),
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh %v : %v\n%s", args, err, out)
	}
	return string(out)
}

func (e env) systemctl(t *testing.T) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(e.stubs, "systemctl.log"))
	os.Remove(filepath.Join(e.stubs, "systemctl.log"))
	return string(b)
}

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	return err == nil
}

func TestInstallSetsUpCommandServiceAndMenu(t *testing.T) {
	e := newEnv(t)
	out := e.run(t, "--binaire", e.binary, "--sans-modeles")

	bin := filepath.Join(e.home, ".local/bin/notium-bg")
	if info, err := os.Stat(bin); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("commande non installée : %v", err)
	}
	unit, _ := os.ReadFile(filepath.Join(e.home, ".config/systemd/user/notium-bg.service"))
	if !strings.Contains(string(unit), "ExecStart=%h/.local/bin/notium-bg run") {
		t.Errorf("service systemd : %q", unit)
	}
	envFile := filepath.Join(e.home, ".config/notium-bg/notium-bg.env")
	if info, err := os.Stat(envFile); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("réglages avancés : %v", err)
	}
	desktop, _ := os.ReadFile(filepath.Join(e.home, ".local/share/applications/org.notium.NotiumBG.desktop"))
	if !strings.Contains(string(desktop), "Exec="+bin+" fenetre\n") {
		t.Errorf("entrée du menu : %q", desktop)
	}
	for _, icon := range []string{"16x16/apps/org.notium.NotiumBG.png", "512x512/apps/org.notium.NotiumBG.png", "scalable/apps/org.notium.NotiumBG.svg"} {
		if !exists(t, filepath.Join(e.home, ".local/share/icons/hicolor", icon)) {
			t.Errorf("icône absente : %s", icon)
		}
	}
	calls := e.systemctl(t)
	for _, want := range []string{"--user daemon-reload", "--user enable notium-bg.service", "--user start notium-bg.service"} {
		if !strings.Contains(calls, want+"\n") {
			t.Errorf("systemctl %q attendu, appels :\n%s", want, calls)
		}
	}
	if !strings.Contains(out, "notium-bg 0.1.0 installé") || !strings.Contains(out, "Associez maintenant le dépôt des notes") {
		t.Errorf("sortie :\n%s", out)
	}
}

func TestUpdateKeepsSettingsAndRestartsTheService(t *testing.T) {
	e := newEnv(t)
	e.run(t, "--binaire", e.binary, "--sans-modeles")
	e.systemctl(t)

	envFile := filepath.Join(e.home, ".config/notium-bg/notium-bg.env")
	write(t, envFile, "NOTIUM_BG_THREADS=4\n", 0o600)
	write(t, filepath.Join(e.home, ".config/notium-bg/reglages.json"), `{"repo":"git@exemple:notes.git"}`, 0o600)
	write(t, filepath.Join(e.stubs, "actif"), "", 0o644)

	out := e.run(t, "--binaire", e.binary, "--sans-modeles")
	if b, _ := os.ReadFile(envFile); string(b) != "NOTIUM_BG_THREADS=4\n" {
		t.Errorf("réglages avancés écrasés : %q", b)
	}
	calls := e.systemctl(t)
	if !strings.Contains(calls, "--user restart notium-bg.service\n") || strings.Contains(calls, "--user start ") {
		t.Errorf("redémarrage attendu, appels :\n%s", calls)
	}
	if strings.Contains(out, "Associez maintenant") {
		t.Errorf("dépôt déjà associé, sortie :\n%s", out)
	}
}

func TestUninstallKeepsModelsAndSettings(t *testing.T) {
	e := newEnv(t)
	e.run(t, "--binaire", e.binary, "--sans-modeles")
	model := filepath.Join(e.home, ".local/share/notium-bg/models/ggml-large-v3.bin")
	write(t, filepath.Join(e.home, ".config/notium-bg/reglages.json"), "{}", 0o600)
	os.MkdirAll(filepath.Dir(model), 0o755)
	write(t, model, "modèle", 0o644)
	e.systemctl(t)

	e.run(t, "--desinstaller")
	for _, gone := range []string{".local/bin/notium-bg", ".config/systemd/user/notium-bg.service",
		".local/share/applications/org.notium.NotiumBG.desktop", ".local/share/icons/hicolor/48x48/apps/org.notium.NotiumBG.png"} {
		if exists(t, filepath.Join(e.home, gone)) {
			t.Errorf("%s non retiré", gone)
		}
	}
	for _, kept := range []string{".config/notium-bg/reglages.json", ".config/notium-bg/notium-bg.env", ".local/share/notium-bg/models/ggml-large-v3.bin"} {
		if !exists(t, filepath.Join(e.home, kept)) {
			t.Errorf("%s supprimé", kept)
		}
	}
	if calls := e.systemctl(t); !strings.Contains(calls, "--user disable --now notium-bg.service\n") {
		t.Errorf("service non arrêté, appels :\n%s", calls)
	}
}

// Bug signalé le 19/12/2026 : « ./install.sh --binaire notium-bg », lancé
// depuis le dossier d'une archive, cherchait notium-bg dans le PATH et
// s'arrêtait sur « notium-bg ne démarre pas ».
func TestBug20261219InstallAcceptsARelativeBinaryPath(t *testing.T) {
	e := newEnv(t)
	e.runIn(t, filepath.Dir(e.binary), "--binaire", filepath.Base(e.binary), "--sans-modeles")
	if !exists(t, filepath.Join(e.home, ".local/bin/notium-bg")) {
		t.Fatal("commande non installée")
	}
}

func TestInstallRefusesUnknownOption(t *testing.T) {
	script, _ := filepath.Abs("../install.sh")
	out, err := exec.Command("bash", script, "--inconnue").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "option inconnue") {
		t.Errorf("erreur attendue : %v\n%s", err, out)
	}
}

func TestInstallScriptPassesShellcheck(t *testing.T) {
	if _, err := exec.LookPath("shellcheck"); err != nil {
		t.Skip("shellcheck absent")
	}
	if out, err := exec.Command("shellcheck", "../install.sh", "../tool/deps/build.sh").CombinedOutput(); err != nil {
		t.Errorf("shellcheck : %v\n%s", err, out)
	}
}
