package packaging

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Les modèles copiés sous notium sont exactement ceux qu'installe install.sh.
func TestPublishedModelsMatchInstalledModels(t *testing.T) {
	install, publish := read(t, "../install.sh"), read(t, "../tool/modeles/publier.sh")
	for _, name := range []string{"MODELE_SHA256", "VAD_SHA256"} {
		m := regexp.MustCompile(`(?m)^` + name + `=([0-9a-f]{64})$`).FindStringSubmatch(install)
		if m == nil {
			t.Fatalf("%s absent de install.sh", name)
		}
		if !strings.Contains(publish, m[1]) {
			t.Errorf("%s : empreinte absente de publier.sh", name)
		}
	}
}

// Un fichier dont l'empreinte ne correspond pas arrête la copie avant toute
// publication.
func TestPublishRejectsUnexpectedModel(t *testing.T) {
	dir := t.TempDir()
	stubs := filepath.Join(dir, "stubs")
	if err := os.Mkdir(stubs, 0o755); err != nil {
		t.Fatal(err)
	}
	// curl écrit un autre contenu ; gh note ses appels et ne trouve aucune
	// release existante.
	write(t, filepath.Join(stubs, "curl"), `#!/bin/sh
while [ $# -gt 0 ]; do [ "$1" = -o ] && echo autre > "$2"; shift; done
`, 0o755)
	write(t, filepath.Join(stubs, "gh"), `#!/bin/sh
echo "$*" >> "$(dirname "$0")/gh.log"
exit 1
`, 0o755)
	cmd := exec.Command("bash", "../tool/modeles/publier.sh", "--publier", filepath.Join(dir, "modeles"))
	cmd.Env = []string{"PATH=" + stubs + ":" + os.Getenv("PATH"), "GITHUB_REPOSITORY=exemple/depot", "GITHUB_SHA=abc"}
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "empreinte inattendue pour ggml-large-v3.bin") {
		t.Fatalf("échec attendu : %v\n%s", err, out)
	}
	if log := read(t, filepath.Join(stubs, "gh.log")); strings.Contains(log, "create") {
		t.Errorf("release créée malgré l'empreinte :\n%s", log)
	}
}

// L'étiquette modeles-1 ne doit pas devenir le numéro de version de Notium BG.
func TestModelsTagIsNotAVersion(t *testing.T) {
	m := regexp.MustCompile(`git describe [^|]*--dirty`).FindString(read(t, "../install.sh"))
	if m == "" {
		t.Fatal("git describe absent de install.sh")
	}
	dir := t.TempDir()
	script := `set -e
git init -q . && git config user.name t && git config user.email t@exemple.invalid
git commit -q --allow-empty -m un && git tag v0.4.0
git commit -q --allow-empty -m deux && git tag modeles-1
` + m
	cmd := exec.Command("bash", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "v0.4.0-1-g") {
		t.Errorf("version = %q (%v)", out, err)
	}
	// Bug signalé le 29/12/2026 : ni un tag d'essai, même sur ce commit.
	cmd = exec.Command("bash", "-c", "git tag v0.5.0-rc1 && "+m)
	cmd.Dir = dir
	out, err = cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "v0.4.0-1-g") {
		t.Errorf("avec un tag d'essai, version = %q (%v)", out, err)
	}
}

// install.sh prend les modèles dans la release du dépôt, remet les parties
// dans l'ordre et reprend un téléchargement interrompu.
func TestInstallDownloadsModelsFromRepositoryRelease(t *testing.T) {
	e := newEnv(t)
	// curl écrit le nom du fichier demandé ; la partie 2 échoue tant que le
	// fichier « reseau » n'existe pas. sha256sum donne l'empreinte attendue si
	// le contenu est le bon.
	write(t, filepath.Join(e.stubs, "curl"), `#!/bin/sh
dir=$(dirname "$0")
while [ $# -gt 0 ]; do
  case $1 in -o) out=$2; shift ;; https://*) url=$1 ;; esac
  shift
done
echo "$url" >> "$dir/curl.log"
case $url in *partie-2) [ -f "$dir/reseau" ] || exit 56 ;; esac
printf '%s;' "${url##*/}" > "$out"
`, 0o755)
	write(t, filepath.Join(e.stubs, "sha256sum"), `#!/bin/sh
case $(cat "$1") in
  "ggml-large-v3.bin.partie-1;ggml-large-v3.bin.partie-2;") h=64d182b440b98d5203c4f9bd541544d84c605196c4f7b845dfa11fb23594d1e2 ;;
  "ggml-silero-v6.2.0.bin;") h=2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987 ;;
  *) h=0 ;;
esac
echo "$h  $1"
`, 0o755)

	if os.Geteuid() == 0 {
		t.Skip("install.sh refuse de tourner en root")
	}
	first := exec.Command("bash", "../install.sh", "--binaire", e.binary)
	first.Env = []string{"HOME=" + e.home, "PATH=" + e.stubs + ":" + os.Getenv("PATH")}
	if out, err := first.CombinedOutput(); err == nil {
		t.Fatalf("échec attendu, réseau coupé :\n%s", out)
	}
	write(t, filepath.Join(e.stubs, "reseau"), "", 0o644)
	e.run(t, "--binaire", e.binary)

	models := filepath.Join(e.home, ".local/share/notium-bg/models")
	entries, err := os.ReadDir(models)
	if err != nil || len(entries) != 2 {
		t.Errorf("deux modèles attendus, sans reste : %v (%v)", entries, err)
	}
	const base = "https://github.com/notium/notium-bg/releases/download/modeles-1/"
	want := base + "ggml-silero-v6.2.0.bin\n" + base + "ggml-large-v3.bin.partie-1\n" +
		base + "ggml-large-v3.bin.partie-2\n" + base + "ggml-large-v3.bin.partie-2\n"
	if log := read(t, filepath.Join(e.stubs, "curl.log")); log != want {
		t.Errorf("téléchargements :\n%s", log)
	}
}
