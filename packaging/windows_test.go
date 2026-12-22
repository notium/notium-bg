package packaging

import (
	"bytes"
	"os"
	"regexp"
	"testing"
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
