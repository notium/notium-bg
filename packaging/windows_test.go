package packaging

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/notium/notium-bg/internal/sshkey"
)

// L'installateur Windows prend les mêmes modèles que install.sh.
func TestWindowsInstallerUsesTheSameModels(t *testing.T) {
	script, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	iss, err := os.ReadFile("windows/notium-bg.iss")
	if err != nil {
		t.Fatal(err)
	}
	for shell, inno := range map[string]string{
		"MODELES_URL": "ModelesUrl", "MODELE_SHA256": "ModeleSha256", "VAD_SHA256": "VadSha256",
	} {
		want := regexp.MustCompile(`(?m)^` + shell + `=(\S+)$`).FindSubmatch(script)
		got := regexp.MustCompile(`(?m)^#define ` + inno + ` "([^"]+)"$`).FindSubmatch(iss)
		if want == nil || got == nil || !bytes.Equal(want[1], got[1]) {
			t.Errorf("%s : %q dans install.sh, %q dans notium-bg.iss", inno, want, got)
		}
	}
}

// Sans BOM, Inno Setup lit le script dans la page de code du poste et perd
// les accents.
func TestWindowsInstallerIsUTF8WithBOM(t *testing.T) {
	iss, err := os.ReadFile("windows/notium-bg.iss")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(iss, []byte("\xef\xbb\xbf")) {
		t.Error("BOM UTF-8 absent")
	}
}

// Demande de Bertrand du 22/12/2026 : la désinstallation supprime la clé SSH
// de Notium BG, sous le nom que lui donne sshkey.
func TestWindowsUninstallRemovesTheSSHKeyAndData(t *testing.T) {
	path, err := sshkey.DefaultPath("notium-bg")
	if err != nil {
		t.Fatal(err)
	}
	iss, err := os.ReadFile("windows/notium-bg.iss")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{filepath.Base(path), filepath.Base(path) + ".pub"} {
		if !bytes.Contains(iss, []byte(`Type: files; Name: "{%USERPROFILE}\.ssh\`+name+`"`)) {
			t.Errorf("%s pas supprimé", name)
		}
	}
	// Demande de Bertrand du 22/12/2026 : réglages, copie des notes, journal et
	// modèles aussi.
	if !bytes.Contains(iss, []byte("Type: filesandordirs; Name: \"{localappdata}\\notium-bg\"\n")) {
		t.Error("données pas supprimées")
	}
}

// Demande de Bertrand du 22/12/2026 : Git est dans l'installateur, qui ne
// télécharge plus que les modèles. Le SBOM cite la version embarquée.
func TestWindowsInstallerEmbedsGit(t *testing.T) {
	iss, err := os.ReadFile("windows/notium-bg.iss")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(iss, []byte(`Source: "dist\windows\git\*"; DestDir: "{app}\git"`)) {
		t.Error("Git absent de l'installateur")
	}
	if bytes.Contains(iss, []byte("git-for-windows")) {
		t.Error("Git encore téléchargé par l'installateur")
	}
	build, err := os.ReadFile("../tool/windows/build.sh")
	if err != nil {
		t.Fatal(err)
	}
	sbom, err := os.ReadFile("../SBOM.csv")
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`(?m)^git_version=(\S+)$`).FindSubmatch(build)
	if version == nil || !bytes.Contains(sbom, []byte("Git (fourni avec Git pour Windows),"+string(version[1])+",")) {
		t.Errorf("version de Git %q absente du SBOM", version)
	}
}
