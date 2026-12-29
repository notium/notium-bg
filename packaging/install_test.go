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
	// osRelease remplace /etc/os-release (NOTIUM_BG_OS_RELEASE) s'il n'est
	// pas vide.
	osRelease string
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
	if e.osRelease != "" {
		cmd.Env = append(cmd.Env, "NOTIUM_BG_OS_RELEASE="+e.osRelease)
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
	if !strings.Contains(out, "notium-bg 0.1.0 installé") || !strings.Contains(out, "Reliez maintenant vos notes") {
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
	if strings.Contains(out, "Reliez maintenant") {
		t.Errorf("dépôt déjà associé, sortie :\n%s", out)
	}
}

// Demande de Bertrand du 22/12/2026 : la désinstallation ne laisse rien sur le
// poste, ni réglages, ni copie des notes, ni modèles.
func TestUninstallRemovesEverything(t *testing.T) {
	e := newEnv(t)
	e.run(t, "--binaire", e.binary, "--sans-modeles")
	for _, file := range []string{".config/notium-bg/reglages.json", ".config/fyne/org.notium.NotiumBG/preferences.json",
		".local/state/notium-bg/taches.json", ".local/state/notium-bg/depot/.git/objects/ab/cd", ".local/state/notium-bg/journal/jour.log",
		".local/share/notium-bg/source/go.mod", ".local/share/notium-bg/models/ggml-large-v3.bin"} {
		path := filepath.Join(e.home, file)
		os.MkdirAll(filepath.Dir(path), 0o755)
		write(t, path, "x", 0o444)
	}
	e.systemctl(t)

	e.run(t, "--desinstaller")
	filepath.WalkDir(e.home, func(path string, d os.DirEntry, err error) error {
		// Index du bureau, commun à toutes les applications.
		if strings.HasSuffix(path, ".cache") {
			return nil
		}
		if err == nil && (!d.IsDir() || strings.Contains(strings.ToLower(d.Name()), "notium")) {
			t.Errorf("%s non retiré", path)
		}
		return nil
	})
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

const fakeDevBinary = `#!/bin/sh
echo "notium-bg-dev 0.1.0"
`

// Notium BG dev (demande de Bertrand du 19/12/2026) s'installe à côté de
// Notium BG : commande, service, réglages, entrée du menu et icône à part,
// et les deux services tournent ensemble.
func TestDevInstallsAlongsideNotiumBG(t *testing.T) {
	e := newEnv(t)
	e.run(t, "--binaire", e.binary, "--sans-modeles")
	write(t, filepath.Join(e.home, ".config/notium-bg/reglages.json"), `{"repo":"git@exemple:notes.git"}`, 0o600)
	e.systemctl(t)

	dev := filepath.Join(filepath.Dir(e.binary), "notium-bg-dev")
	write(t, dev, fakeDevBinary, 0o755)
	out := e.run(t, "--dev", "--binaire", dev, "--sans-modeles")

	bin := filepath.Join(e.home, ".local/bin/notium-bg-dev")
	if b, _ := os.ReadFile(bin); string(b) != fakeDevBinary {
		t.Errorf("commande dev : %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(e.home, ".local/bin/notium-bg")); string(b) != fakeBinary {
		t.Errorf("commande de Notium BG touchée : %q", b)
	}
	unit, _ := os.ReadFile(filepath.Join(e.home, ".config/systemd/user/notium-bg-dev.service"))
	for _, want := range []string{"ExecStart=%h/.local/bin/notium-bg-dev run\n", "EnvironmentFile=-%h/.config/notium-bg-dev/notium-bg-dev.env\n"} {
		if !strings.Contains(string(unit), want) {
			t.Errorf("service dev sans %q : %q", want, unit)
		}
	}
	envFile, err := os.ReadFile(filepath.Join(e.home, ".config/notium-bg-dev/notium-bg-dev.env"))
	if err != nil || !strings.Contains(string(envFile), "~/.config/notium-bg-dev/reglages.json") || !strings.Contains(string(envFile), "~/.config/notium-bg-dev/notium-bg-dev.env ") || strings.Contains(string(envFile), ".config/notium-bg/") {
		t.Errorf("réglages avancés dev : %v\n%s", err, envFile)
	}
	desktop, _ := os.ReadFile(filepath.Join(e.home, ".local/share/applications/org.notium.NotiumBGDev.desktop"))
	for _, want := range []string{"Name=Notium BG dev\n", "Exec=" + bin + " fenetre\n", "Icon=org.notium.NotiumBGDev\n", "StartupWMClass=org.notium.NotiumBGDev\n"} {
		if !strings.Contains(string(desktop), want) {
			t.Errorf("entrée du menu dev sans %q : %q", want, desktop)
		}
	}
	for _, icon := range []string{"16x16/apps/org.notium.NotiumBGDev.png", "512x512/apps/org.notium.NotiumBGDev.png", "scalable/apps/org.notium.NotiumBGDev.svg", "48x48/apps/org.notium.NotiumBG.png"} {
		if !exists(t, filepath.Join(e.home, ".local/share/icons/hicolor", icon)) {
			t.Errorf("icône absente : %s", icon)
		}
	}
	calls := e.systemctl(t)
	if !strings.Contains(calls, "--user start notium-bg-dev.service\n") || strings.Contains(calls, " notium-bg.service") {
		t.Errorf("seul le service dev attendu, appels :\n%s", calls)
	}
	// Le dépôt associé à Notium BG ne vaut pas pour Notium BG dev.
	if !strings.Contains(out, "« Notium BG dev »") || !strings.Contains(out, "Choisissez un autre espace") {
		t.Errorf("sortie :\n%s", out)
	}

	e.run(t, "--dev", "--desinstaller")
	if exists(t, bin) || exists(t, filepath.Join(e.home, ".local/share/applications/org.notium.NotiumBGDev.desktop")) {
		t.Error("Notium BG dev non retiré")
	}
	for _, kept := range []string{".local/bin/notium-bg", ".config/systemd/user/notium-bg.service", ".local/share/applications/org.notium.NotiumBG.desktop", ".config/notium-bg/reglages.json"} {
		if !exists(t, filepath.Join(e.home, kept)) {
			t.Errorf("désinstaller Notium BG dev a retiré %s", kept)
		}
	}
	if calls := e.systemctl(t); !strings.Contains(calls, "--user disable --now notium-bg-dev.service\n") || strings.Contains(calls, " notium-bg.service") {
		t.Errorf("appels :\n%s", calls)
	}
}

// Une commande de l'autre édition partagerait les dossiers de celle qu'on
// installe : install.sh la refuse.
func TestInstallRefusesABinaryOfTheOtherEdition(t *testing.T) {
	e := newEnv(t)
	if os.Geteuid() == 0 {
		t.Skip("install.sh refuse de tourner en root")
	}
	script, _ := filepath.Abs("../install.sh")
	cmd := exec.Command("bash", script, "--dev", "--binaire", e.binary, "--sans-modeles")
	cmd.Env = []string{"HOME=" + e.home, "PATH=" + e.stubs + ":" + os.Getenv("PATH")}
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "pas notium-bg-dev") {
		t.Errorf("refus attendu : %v\n%s", err, out)
	}
	if exists(t, filepath.Join(e.home, ".local/bin/notium-bg-dev")) {
		t.Error("commande installée malgré tout")
	}
}

// Contenu de /etc/os-release sur les systèmes que vérifient les tests.
const (
	osReleaseUbuntu = `PRETTY_NAME="Ubuntu 26.04.1 LTS"
NAME="Ubuntu"
VERSION_ID="26.04"
VERSION="26.04.1 LTS (Resolute Raccoon)"
VERSION_CODENAME=resolute
ID=ubuntu
ID_LIKE=debian
UBUNTU_CODENAME=resolute
`
	osReleaseMint = `NAME="Linux Mint"
VERSION="27 (Adrien)"
ID=linuxmint
ID_LIKE="ubuntu debian"
PRETTY_NAME="Linux Mint 27"
VERSION_ID="27"
VERSION_CODENAME=adrien
UBUNTU_CODENAME=resolute
`
	osReleaseFedora = `NAME="Fedora Linux"
VERSION="43 (Workstation Edition)"
ID=fedora
VERSION_ID=43
PRETTY_NAME="Fedora Linux 43 (Workstation Edition)"
`
)

// Linux Mint (bureau Cinnamon), demande de Bertrand du 20/12/2026 : le
// script le reconnaît comme Ubuntu et installe commande, service systemd et
// entrée du menu de la même façon, sans avertissement.
func TestInstallSupportsLinuxMint(t *testing.T) {
	for _, tc := range []struct {
		name, osRelease, system string
		warns                   bool
	}{
		{"Ubuntu", osReleaseUbuntu, "Ubuntu 26.04.1 LTS", false},
		{"Linux Mint", osReleaseMint, "Linux Mint 27", false},
		{"Fedora", osReleaseFedora, "Fedora Linux 43 (Workstation Edition)", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.osRelease = filepath.Join(e.stubs, "os-release")
			write(t, e.osRelease, tc.osRelease, 0o644)
			out := e.run(t, "--binaire", e.binary, "--sans-modeles")

			if !strings.Contains(out, "Système : "+tc.system+"\n") {
				t.Errorf("système %q attendu, sortie :\n%s", tc.system, out)
			}
			if got := strings.Contains(out, "Attention : ce script est prévu pour Ubuntu et Linux Mint"); got != tc.warns {
				t.Errorf("avertissement : %v, attendu %v ; sortie :\n%s", got, tc.warns, out)
			}
			// os-release définit VERSION : elle ne doit pas devenir la
			// version à installer, ni rien changer à la suite.
			if !strings.Contains(out, "notium-bg 0.1.0 installé") {
				t.Errorf("sortie :\n%s", out)
			}
			calls := e.systemctl(t)
			for _, want := range []string{"--user daemon-reload", "--user enable notium-bg.service", "--user start notium-bg.service"} {
				if !strings.Contains(calls, want+"\n") {
					t.Errorf("systemctl %q attendu, appels :\n%s", want, calls)
				}
			}
			if !exists(t, filepath.Join(e.home, ".local/share/applications/org.notium.NotiumBG.desktop")) {
				t.Error("entrée du menu absente")
			}
		})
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
	if out, err := exec.Command("shellcheck", "../install.sh", "../tool/deps/build.sh", "../tool/windows/build.sh").CombinedOutput(); err != nil {
		t.Errorf("shellcheck : %v\n%s", err, out)
	}
}

// fakeKeyBinary répond à cle-ssh comme notium-bg : il crée la clé si elle
// n'existe pas.
const fakeKeyBinary = `#!/bin/sh
case "$1" in
  cle-ssh)
    mkdir -p "$HOME/.ssh"
    [ -e "$HOME/.ssh/notium_bg" ] || echo privée > "$HOME/.ssh/notium_bg"
    echo "ssh-ed25519 AAAA notium_bg" | tee "$HOME/.ssh/notium_bg.pub" ;;
  *) echo "notium-bg 0.5.0" ;;
esac
`

// Demande de Bertrand du 22/12/2026 : comme sous Windows, l'installation crée
// la clé SSH de Notium BG, une mise à jour la garde et la désinstallation la
// supprime, sans toucher aux autres.
func TestInstallCreatesAndRemovesTheSSHKey(t *testing.T) {
	e := newEnv(t)
	write(t, e.binary, fakeKeyBinary, 0o755)
	out := e.run(t, "--binaire", e.binary, "--sans-modeles")
	// L'assistant de la fenêtre remplace la clé à copier dans GitHub ; elle reste
	// facile à retrouver.
	for _, want := range []string{"Clé de Notium BG : ", "Reliez maintenant vos notes", "L'assistant s'occupe du reste avec GitHub", "bin/notium-bg cle-ssh"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q attendu, sortie :\n%s", want, out)
		}
	}
	key := filepath.Join(e.home, ".ssh/notium_bg")
	other := filepath.Join(e.home, ".ssh/id_ed25519")
	devKey := filepath.Join(e.home, ".ssh/notium_bg_dev")
	write(t, key, "déjà acceptée", 0o600)
	write(t, other, "autre", 0o600)
	write(t, devKey, "dev", 0o600)
	e.run(t, "--binaire", e.binary, "--sans-modeles")
	if b, _ := os.ReadFile(key); string(b) != "déjà acceptée" {
		t.Errorf("clé remplacée par la mise à jour : %q", b)
	}

	e.run(t, "--desinstaller")
	if exists(t, key) || exists(t, key+".pub") {
		t.Error("clé gardée après la désinstallation")
	}
	if !exists(t, other) || !exists(t, devKey) {
		t.Error("autre clé supprimée")
	}
}

// Une version sans la commande cle-ssh s'installe encore.
func TestInstallOfAVersionWithoutSSHKey(t *testing.T) {
	e := newEnv(t)
	if out := e.run(t, "--binaire", e.binary, "--sans-modeles"); !strings.Contains(out, "il utilisera vos clés SSH") {
		t.Errorf("sortie :\n%s", out)
	}
}

// Les deux éditions partagent les modèles : ils restent tant que l'une d'elles
// est installée. Une mise à jour les garde.
func TestUninstallKeepsModelsUsedByTheOtherEdition(t *testing.T) {
	e := newEnv(t)
	dev := filepath.Join(filepath.Dir(e.binary), "notium-bg-dev")
	write(t, dev, fakeDevBinary, 0o755)
	model := filepath.Join(e.home, ".local/share/notium-bg/models/ggml-large-v3.bin")
	os.MkdirAll(filepath.Dir(model), 0o755)
	write(t, model, "modèle", 0o644)
	for range 2 {
		e.run(t, "--binaire", e.binary, "--sans-modeles")
	}
	e.run(t, "--dev", "--binaire", dev, "--sans-modeles")

	e.run(t, "--desinstaller")
	if !exists(t, model) {
		t.Error("modèles supprimés alors que Notium BG dev s'en sert")
	}
	e.run(t, "--dev", "--desinstaller")
	if exists(t, model) {
		t.Error("modèles gardés après le retrait des deux éditions")
	}
}

// Bug signalé le 29/12/2026 : un tag d'essai (v2.1.0-rc1) était classé au-dessus
// de la version publiée, et la commande d'installation l'installait chez tout
// le monde. Seuls les tags vX.Y.Z comptent, sauf demande explicite.
func TestBug20261229InstallIgnoresTrialTags(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("install.sh refuse de tourner en root")
	}
	e := newEnv(t)
	depot := filepath.Join(filepath.Dir(e.home), "depot")
	// Chaque version a un install.sh factice qui dit laquelle a été prise.
	setup := `set -e
git init -q -b main "$1" && cd "$1"
git config user.name t && git config user.email t@exemple.invalid
for v in main v2.0.0 v2.9.0 v2.10.0 v2.11.0-rc1 v3; do
  echo "echo prise=$v" > install.sh
  git add install.sh && git commit -q -m "$v"
  [ "$v" = main ] || git tag "$v"
done
`
	if out, err := exec.Command("bash", "-c", setup, "bash", depot).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// Hors d'un clone, comme par curl … | bash.
	script := filepath.Join(e.stubs, "install.sh")
	write(t, script, read(t, "../install.sh"), 0o755)
	taken := func(args ...string) string {
		cmd := exec.Command("bash", append([]string{script}, args...)...)
		cmd.Env = []string{"HOME=" + e.home, "PATH=" + e.stubs + ":" + os.Getenv("PATH"), "NOTIUM_BG_DEPOT_URL=" + depot}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("install.sh %v : %v\n%s", args, err, out)
		}
		_, version, _ := strings.Cut(string(out), "prise=")
		return strings.TrimSpace(version)
	}
	if got := taken(); got != "v2.10.0" {
		t.Errorf("version installée %q, attendu v2.10.0", got)
	}
	if got := taken("--version", "v2.11.0-rc1"); got != "v2.11.0-rc1" {
		t.Errorf("version demandée v2.11.0-rc1, installée %q", got)
	}
	// Sans aucune version publiée, la branche main, dont le dernier commit
	// est ici celui de v3.
	if out, err := exec.Command("git", "-C", depot, "tag", "-d", "v2.0.0", "v2.9.0", "v2.10.0").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.RemoveAll(filepath.Join(e.home, ".local")); err != nil {
		t.Fatal(err)
	}
	if got := taken(); got != "v3" {
		t.Errorf("sans version publiée : %q, attendu la branche main", got)
	}
}
