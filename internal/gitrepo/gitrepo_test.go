package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/gitrepo/gittest"
)

func TestCloneSyncCommitPush(t *testing.T) {
	ctx := context.Background()
	remote, phone := gittest.NewRemote(t, map[string]string{"note.md": "Bonjour\n"})
	dir := filepath.Join(t.TempDir(), "clone")

	r, err := Open(ctx, remote, dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Branch != "main" {
		t.Errorf("branche %q", r.Branch)
	}
	when, err := r.LastChange(ctx, "note.md")
	if err != nil || time.Since(when) > time.Minute {
		t.Errorf("LastChange = %v, %v", when, err)
	}

	os.WriteFile(filepath.Join(dir, "note.md"), []byte("Bonjour\n> transcrit\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "autre.md"), []byte("pas à commiter"), 0o644)
	if err := r.Commit(ctx, []string{"note.md"}, "Transcription : note.md"); err != nil {
		t.Fatal(err)
	}
	if err := r.Push(ctx); err != nil {
		t.Fatal(err)
	}
	phone.Pull()
	if got := phone.Read("note.md"); got != "Bonjour\n> transcrit\n" {
		t.Errorf("téléphone : %q", got)
	}
	if _, err := os.Stat(filepath.Join(phone.Dir, "autre.md")); err == nil {
		t.Error("un fichier non demandé a été commité")
	}
	author := gittest.Git(t, phone.Dir, "log", "-1", "--format=%an <%ae>|%s")
	if author != "Notium BG <notium@notium.org>|Transcription : note.md" {
		t.Errorf("commit : %q", author)
	}

	// Une réouverture garde le clone.
	if _, err := Open(ctx, remote, dir); err != nil {
		t.Fatal(err)
	}
}

// CA-BG-6 : un envoi refusé est signalé, et Sync revient sur la version
// distante sans commit de fusion.
func TestCABG6RejectedPushThenSync(t *testing.T) {
	ctx := context.Background()
	remote, phone := gittest.NewRemote(t, map[string]string{"note.md": "A\n"})
	dir := filepath.Join(t.TempDir(), "clone")
	r, err := Open(ctx, remote, dir)
	if err != nil {
		t.Fatal(err)
	}
	phone.Commit("Téléphone", map[string]string{"note.md": "A\nB\n"})

	os.WriteFile(filepath.Join(dir, "note.md"), []byte("A\n> transcrit\n"), 0o644)
	if err := r.Commit(ctx, []string{"note.md"}, "Transcription : note.md"); err != nil {
		t.Fatal(err)
	}
	if err := r.Push(ctx); !errors.Is(err, ErrRejected) {
		t.Fatalf("Push = %v, attendu ErrRejected", err)
	}
	if err := r.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "note.md"))
	if string(data) != "A\nB\n" {
		t.Errorf("après Sync : %q", data)
	}
	merges := gittest.Git(t, dir, "log", "--merges", "--oneline")
	if merges != "" {
		t.Errorf("commit de fusion : %s", merges)
	}
}

func TestErrorsDoNotCarryPaths(t *testing.T) {
	_, err := Open(context.Background(), filepath.Join(t.TempDir(), "absent.git"), filepath.Join(t.TempDir(), "c"))
	if err == nil {
		t.Fatal("clone d'un dépôt absent accepté")
	}
	if strings.Contains(err.Error(), "absent") {
		t.Errorf("le message d'erreur contient un chemin : %v", err)
	}
}

func TestCheckAndCloneURL(t *testing.T) {
	remote, _ := gittest.NewRemote(t, map[string]string{"Note.md": "x\n"})
	ctx := context.Background()
	if err := Check(ctx, remote); err != nil {
		t.Errorf("dépôt joignable refusé : %v", err)
	}
	missing := filepath.Join(t.TempDir(), "absent.git")
	err := Check(ctx, missing)
	if err == nil {
		t.Fatal("dépôt absent accepté")
	}
	if got := Explain(err); !strings.Contains(got, "git ls-remote") || !strings.Contains(got, "fatal:") {
		t.Errorf("explication %q", got)
	}
	if err := Check(ctx, "--upload-pack=touch /tmp/x"); err == nil {
		t.Error("option passée pour une adresse")
	}

	dir := filepath.Join(t.TempDir(), "depot")
	if u, err := CloneURL(ctx, dir); err != nil || u != "" {
		t.Errorf("sans clone : %q, %v", u, err)
	}
	if _, err := Open(ctx, remote, dir); err != nil {
		t.Fatal(err)
	}
	if u, err := CloneURL(ctx, dir); err != nil || u != remote {
		t.Errorf("adresse du clone %q, %v", u, err)
	}
}

// Bug signalé le 19/12/2026 : le journal ne disait que « git clone : code
// 128 ». Toute erreur git dit maintenant pourquoi, en mots fixes.
func TestBug20261219GitErrorsSayWhy(t *testing.T) {
	_, err := Open(context.Background(), filepath.Join(t.TempDir(), "absent.git"), filepath.Join(t.TempDir(), "c"))
	if err == nil || err.Error() != "git clone : code 128 (dépôt introuvable)" {
		t.Errorf("clonage : %v", err)
	}
	for out, want := range map[string]string{
		"git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.": "clé SSH refusée ou indisponible",
		"Host key verification failed.\nfatal: Could not read from remote repository.":                  "hôte SSH non reconnu",
		"ERROR: Repository not found.\nfatal: Could not read from remote repository.":                   "dépôt introuvable",
		"ssh: Could not resolve hostname github.com: Temporary failure in name resolution":              "serveur injoignable",
		"fatal: Could not read from remote repository.\n\nPlease make sure you have the correct access": "accès au dépôt refusé",
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled":            "identifiants demandés",
		"fatal: quelque chose d'inconnu": "",
	} {
		if got := cause(out); got != want {
			t.Errorf("%q : %q, attendu %q", out, got, want)
		}
	}
	fetch := &Error{Command: "fetch", Code: 128, Cause: "serveur injoignable"}
	if fetch.Error() != "git fetch : code 128 (serveur injoignable)" {
		t.Errorf("%v", fetch)
	}
}

// CA-BG-3 : Git pour Windows est réglé d'origine pour convertir les fins de
// ligne ; les notes gardent les leurs.
func TestCABG3LineEndingsAreKept(t *testing.T) {
	config := filepath.Join(t.TempDir(), "gitconfig")
	os.WriteFile(config, []byte("[core]\n\tautocrlf = true\n"), 0o644)
	ctx := context.Background()
	remote, phone := gittest.NewRemote(t, map[string]string{"lf.md": "A\nB\n"})
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	r, err := Open(ctx, remote, filepath.Join(t.TempDir(), "depot"))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(r.Dir, "lf.md")); string(data) != "A\nB\n" {
		t.Errorf("note lue %q", data)
	}
	os.WriteFile(filepath.Join(r.Dir, "crlf.md"), []byte("A\r\nB\r\n"), 0o644)
	if err := r.Commit(ctx, []string{"crlf.md"}, "essai"); err != nil {
		t.Fatal(err)
	}
	if err := r.Push(ctx); err != nil {
		t.Fatal(err)
	}
	gittest.Git(t, phone.Dir, "-c", "core.autocrlf=false", "pull", "--quiet", "origin", "main")
	if got := phone.Read("crlf.md"); got != "A\r\nB\r\n" {
		t.Errorf("note envoyée %q", got)
	}
}

// Un arrêt brutal pendant une commande git (fermeture de session sous
// Windows) laisse un verrou, qui ne doit pas bloquer les passages suivants.
func TestOpenRemovesStaleLocks(t *testing.T) {
	ctx := context.Background()
	remote, _ := gittest.NewRemote(t, map[string]string{"note.md": "A\n"})
	dir := filepath.Join(t.TempDir(), "depot")
	if _, err := Open(ctx, remote, dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.lock", "refs/remotes/origin/main.lock"} {
		if err := os.WriteFile(filepath.Join(dir, ".git", filepath.FromSlash(name)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Open(ctx, remote, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Sync(ctx); err != nil {
		t.Errorf("synchronisation : %v\n%s", err, Explain(err))
	}
}
