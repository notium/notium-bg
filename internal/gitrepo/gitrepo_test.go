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
