package gitrepo_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/repos"
)

// CA-BG-13 et CA-BG-14 sous Windows, avec le Git de l'installateur et le serveur
// ssh de la machine : la clé de l'espace l'ouvre en lecture et en écriture, et la
// clé commune, que le serveur accepte aussi, ne la remplace pas.
//
// Lancé par tool/windows/essai-installation.ps1, qui prépare le serveur :
// NOTIUM_ESSAI_SSH_URL est l'adresse d'un dépôt avec une branche main,
// NOTIUM_ESSAI_SSH_CLES le fichier des clés autorisées, réécrit ici.
func TestCABG14WindowsUsesOnlyTheKeyOfTheSpace(t *testing.T) {
	url, authorized := os.Getenv("NOTIUM_ESSAI_SSH_URL"), os.Getenv("NOTIUM_ESSAI_SSH_CLES")
	if url == "" || authorized == "" {
		t.Skip("lancé par essai-installation.ps1 seulement")
	}
	authorize := func(public string) {
		t.Helper()
		if err := os.WriteFile(authorized, []byte(public+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	keys := newKeys(t)
	own := spaceKey(t, keys, url)

	authorize(own.Public())
	if err := gitrepo.Check(ctx, url, keys.ConfigFor(repos.ID(url))); err != nil {
		t.Fatalf("clé de l'espace : %s", gitrepo.Explain(err))
	}
	r, err := gitrepo.Open(ctx, url, filepath.Join(t.TempDir(), "clone"))
	if err != nil {
		t.Fatalf("clonage : %s", gitrepo.Explain(err))
	}
	if err := r.Sync(ctx); err != nil {
		t.Fatalf("synchronisation : %s", gitrepo.Explain(err))
	}
	if err := os.WriteFile(filepath.Join(r.Dir, "essai.md"), []byte("essai\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(ctx, []string{"essai.md"}, "Essai"); err != nil {
		t.Fatal(err)
	}
	if err := r.Push(ctx); err != nil {
		t.Fatalf("envoi : %s", gitrepo.Explain(err))
	}

	// La clé commune est bien acceptée, mais ne sert pas pour cet espace.
	authorize(keys.Public())
	if err := gitrepo.Check(ctx, url, keys.Config()); err != nil {
		t.Fatalf("clé commune : %s", gitrepo.Explain(err))
	}
	if err := gitrepo.Check(ctx, url, own.Config()); err == nil || !strings.Contains(err.Error(), "clé SSH refusée") {
		t.Errorf("clé de l'espace retirée, une autre a servi : %v", err)
	}
}
