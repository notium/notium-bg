package gitrepo_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/gitrepo/gittest"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/sshkey"
)

// newKeys rend la clé commune d'un poste, et branche le choix des clés comme le
// service et la fenêtre.
func newKeys(t *testing.T) sshkey.Key {
	dir := t.TempDir()
	k := sshkey.Key{Path: filepath.Join(dir, ".ssh", "notium_bg"), Dir: filepath.Join(dir, "etat", "ssh")}
	if err := k.Ensure(); err != nil {
		t.Fatal(err)
	}
	gitrepo.SSHConfig = func(url string) string { return k.ConfigFor(repos.ID(url)) }
	t.Cleanup(func() { gitrepo.SSHConfig = nil })
	return k
}

func spaceKey(t *testing.T, k sshkey.Key, url string) sshkey.Key {
	t.Helper()
	own := k.ForSpace(repos.ID(url))
	if err := own.Ensure(); err != nil {
		t.Fatal(err)
	}
	return own
}

// CA-BG-13 : deux espaces du même serveur, chacun avec sa clé, se clonent et
// reçoivent un envoi, avec leur adresse normale.
func TestCABG13OneKeyPerSpaceOnTheSameServer(t *testing.T) {
	server, keys := gittest.NewServer(t), newKeys(t)
	ctx := context.Background()
	for _, name := range []string{"notes", "travail"} {
		url := server.Create(name)
		server.Authorize(name, spaceKey(t, keys, url).Public(), true)
		phone := gittest.Clone(t, server.Dir(name))
		phone.Commit("Note", map[string]string{"note.md": name})
	}
	for _, name := range []string{"notes", "travail"} {
		url := server.URL(name)
		if err := gitrepo.Check(ctx, url, keys.ConfigFor(repos.ID(url))); err != nil {
			t.Fatalf("%s : %s", name, gitrepo.Explain(err))
		}
		if out := gittest.Git(t, server.Dir(name), "branch"); out != "* main" {
			t.Errorf("%s : la vérification a laissé %q", name, out)
		}
		r, err := gitrepo.Open(ctx, url, filepath.Join(t.TempDir(), "clone"))
		if err != nil {
			t.Fatalf("%s : %s", name, gitrepo.Explain(err))
		}
		if err := r.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(r.Dir, "note.md"), []byte(name+"\n> texte\n"), 0o644)
		if err := r.Commit(ctx, []string{"note.md"}, "Transcription"); err != nil {
			t.Fatal(err)
		}
		if err := r.Push(ctx); err != nil {
			t.Fatalf("%s : %s", name, gitrepo.Explain(err))
		}
	}
}

// CA-BG-14 : une clé de l'agent ou la clé commune, que le serveur accepte aussi,
// ne passe jamais avant celle de l'espace, ni à sa place une fois retirée.
func TestCABG14OnlyTheKeyOfTheSpaceIsUsed(t *testing.T) {
	server, keys := gittest.NewServer(t), newKeys(t)
	ctx := context.Background()
	url := server.Create("notes")
	server.Create("autre")

	agent, err := exec.LookPath("ssh-agent")
	if err != nil {
		t.Skip("ssh-agent absent")
	}
	socket := filepath.Join(t.TempDir(), "agent")
	cmd := exec.Command(agent, "-D", "-a", socket)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	t.Setenv("SSH_AUTH_SOCK", socket)
	mine := filepath.Join(t.TempDir(), "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", mine).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	added := false
	for i := 0; i < 50 && !added; i++ {
		added = exec.Command("ssh-add", "-q", mine).Run() == nil
		if !added {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !added {
		t.Fatal("clé non ajoutée à l'agent")
	}
	public, _ := os.ReadFile(mine + ".pub")
	server.Authorize("autre", string(public), true)
	server.Authorize("autre", keys.Public(), true)

	own := spaceKey(t, keys, url)
	server.Authorize("notes", own.Public(), true)
	if err := gitrepo.Check(ctx, url, own.Config()); err != nil {
		t.Errorf("clé de l'espace : %s", gitrepo.Explain(err))
	}

	server.Revoke()
	server.Authorize("notes", string(public), true)
	server.Authorize("notes", keys.Public(), true)
	if err := gitrepo.Check(ctx, url, own.Config()); err == nil || !strings.Contains(err.Error(), "clé SSH refusée") {
		t.Errorf("clé de l'espace retirée, une autre a servi : %v", err)
	}
}

// Une clé sans droit d'écriture est refusée dès la vérification.
func TestCheckRequiresWriteAccess(t *testing.T) {
	server, keys := gittest.NewServer(t), newKeys(t)
	url := server.Create("notes")
	own := spaceKey(t, keys, url)
	server.Authorize("notes", own.Public(), false)
	if err := gitrepo.Check(context.Background(), url, own.Config()); err == nil || !strings.Contains(err.Error(), "droit d'écriture manquant") {
		t.Errorf("%v", err)
	}
}
