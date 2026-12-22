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
}
