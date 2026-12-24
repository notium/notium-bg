package sshkey

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newKey(t *testing.T, folder string) Key {
	dir := filepath.Join(t.TempDir(), folder)
	return Key{Path: filepath.Join(dir, ".ssh", "notium_bg"), Dir: filepath.Join(dir, "etat")}
}

// Demande de Bertrand du 22/12/2026 : le nom de la clé suit une convention, et
// une clé existante est réutilisée après une mise à jour ou une
// réinstallation, même si les données de Notium BG ont été effacées.
func TestExistingKeyIsReused(t *testing.T) {
	k := newKey(t, "")
	if k.Public() != "" || k.Config() != "" {
		t.Error("clé vue avant sa création")
	}
	if err := k.Ensure(); err != nil {
		t.Fatal(err)
	}
	public := k.Public()
	if !strings.HasPrefix(public, "ssh-ed25519 AAAA") || !strings.HasSuffix(public, " notium_bg") {
		t.Errorf("clé publique %q", public)
	}
	if info, _ := os.Stat(k.Path); info.Mode().Perm() != 0o600 && runtime.GOOS != "windows" {
		t.Errorf("droits de la clé privée : %v", info.Mode().Perm())
	}
	private, _ := os.ReadFile(k.Path)

	os.RemoveAll(k.Dir)
	os.Remove(k.Path + ".pub")
	if err := k.Ensure(); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(k.Path); string(again) != string(private) || k.Public() != public {
		t.Error("clé existante remplacée")
	}
	if data, _ := os.ReadFile(k.Path + ".pub"); strings.TrimSpace(string(data)) != public {
		t.Errorf("fichier .pub %q", data)
	}
}

// OpenSSH et Notium BG lisent les clés l'un de l'autre ; une clé protégée par
// une phrase de passe est refusée, sans être modifiée.
func TestKeysAreCompatibleWithOpenSSH(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("ssh-keygen absent")
	}
	k := newKey(t, "")
	if err := k.Ensure(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" { // ssh-keygen refuse les droits hérités du dossier temporaire.
		exec.Command("icacls", k.Path, "/inheritance:r", "/grant:r", os.Getenv("USERNAME")+":F").Run()
	}
	out, err := exec.Command(keygen, "-y", "-P", "", "-f", k.Path).CombinedOutput()
	if fields := strings.Fields(string(out)); err != nil || len(fields) < 2 || !strings.HasPrefix(k.Public(), fields[0]+" "+fields[1]+" ") {
		t.Errorf("%v : %s", err, out)
	}

	for _, passphrase := range []string{"", "une phrase"} {
		k := newKey(t, "")
		os.MkdirAll(filepath.Dir(k.Path), 0o700)
		if out, err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", passphrase, "-f", k.Path).CombinedOutput(); err != nil {
			t.Fatalf("%v : %s", err, out)
		}
		before, _ := os.ReadFile(k.Path)
		err := k.Ensure()
		if passphrase == "" {
			pub, _ := os.ReadFile(k.Path + ".pub")
			if f := strings.Fields(string(pub)); err != nil || !strings.HasPrefix(k.Public(), f[0]+" "+f[1]+" ") {
				t.Errorf("clé d'OpenSSH : %v, %q au lieu de %q", err, k.Public(), pub)
			}
		} else if err == nil || !strings.Contains(err.Error(), "phrase de passe") {
			t.Errorf("clé protégée : %v", err)
		}
		if after, _ := os.ReadFile(k.Path); string(after) != string(before) {
			t.Error("clé existante modifiée")
		}
	}
}

func TestUnreadableKeyIsNotReplaced(t *testing.T) {
	k := newKey(t, "")
	os.MkdirAll(filepath.Dir(k.Path), 0o700)
	os.WriteFile(k.Path, []byte("abîmée"), 0o600)
	if err := k.Ensure(); err == nil {
		t.Error("clé illisible acceptée")
	}
	if data, _ := os.ReadFile(k.Path); string(data) != "abîmée" {
		t.Error("clé illisible remplacée")
	}
}

// La configuration vaut pour un dossier avec espace, accent et « % », et
// propose la clé et les serveurs connus de Notium BG.
func TestOpenSSHReadsTheConfig(t *testing.T) {
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("ssh absent")
	}
	k := newKey(t, "Zoé 100%h")
	if err := k.Ensure(); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(ssh, "-G", "-F", k.Config(), "git@github.com").CombinedOutput()
	if err != nil {
		t.Fatalf("%v : %s", err, out)
	}
	for _, want := range []string{"identityfile ", "userknownhostsfile "} {
		found := false
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(line, want) && strings.Contains(line, "100%") {
				found = true
			}
		}
		if !found {
			t.Errorf("%sde Notium BG absent :\n%s", want, out)
		}
	}
}

// CA-BG-18 : la clé commune sert tant qu'un espace n'a pas la sienne.
// CA-BG-21 : supprimer celle d'un espace ne touche pas aux autres.
func TestCABG18And21KeysOfSpaces(t *testing.T) {
	k := newKey(t, "")
	if err := k.Ensure(); err != nil {
		t.Fatal(err)
	}
	a, b := k.ForSpace("aaaaaaaaaaaa"), k.ForSpace("bbbbbbbbbbbb")
	if k.ConfigFor("aaaaaaaaaaaa") != k.Config() || a.Public() != "" {
		t.Error("clé d'un espace vue avant sa création")
	}
	for _, own := range []Key{a, b} {
		if err := own.Ensure(); err != nil {
			t.Fatal(err)
		}
	}
	if a.Public() == b.Public() || a.Public() == k.Public() || k.ConfigFor("aaaaaaaaaaaa") != a.Config() {
		t.Error("clés confondues")
	}
	if err := a.Remove(); err != nil {
		t.Fatal(err)
	}
	if a.Public() != "" || b.Public() == "" || k.Public() == "" || k.ConfigFor("aaaaaaaaaaaa") != k.Config() {
		t.Error("après la suppression de la première clé")
	}
	if err := k.Remove(); err == nil || k.Public() == "" {
		t.Error("clé commune supprimée")
	}
}
