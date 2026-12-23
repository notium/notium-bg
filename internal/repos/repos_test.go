package repos

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Plusieurs dépôts (demande de Bertrand du 22/12/2026) : un dépôt déjà associé
// est reconnu même si son adresse est écrite autrement.
func TestSameRepositoryUnderSeveralAddresses(t *testing.T) {
	same := []string{
		"git@github.com:moi/notes.git", " git@github.com:moi/notes\n", "git@GitHub.com:Moi/Notes.git", "git@github.com:/moi/notes.git/",
		"ssh://git@github.com/moi/notes.git", "ssh://git@github.com:22/moi/notes", "https://github.com/moi/notes", "https://jeton@github.com/moi/notes.git/",
	}
	for _, u := range same {
		if !Same(u, same[0]) {
			t.Errorf("%q distingué : %q", u, Identity(u))
		}
	}
	for _, pair := range [][2]string{
		{"git@github.com:moi/notes.git", "git@github.com:toi/notes.git"},
		{"git@github.com:moi/notes.git", "git@gitlab.com:moi/notes.git"},
		{"zoe@serveur:notes.git", "max@serveur:notes.git"}, // dossiers personnels
		{"zoe@serveur:notes.git", "zoe@serveur:/notes.git"},
		{"git@serveur:moi/Notes.git", "git@serveur:moi/notes.git"},
		{"ssh://git@serveur:2222/notes", "ssh://git@serveur/notes"},
		{"/srv/notes", "/srv/autres"},
		{`C:\notes`, `D:\notes`},
	} {
		if Same(pair[0], pair[1]) {
			t.Errorf("%q et %q confondus", pair[0], pair[1])
		}
	}
	if !Same("zoe@serveur:/srv/notes.git", "ssh://zoe@serveur/srv/notes") || !Same("/srv/notes.git", "/srv/notes/") {
		t.Error("même dépôt distingué")
	}
	if got := Clean([]string{" ", same[0], "/srv/notes", same[4]}); !slices.Equal(got, []string{same[0], "/srv/notes"}) {
		t.Errorf("liste %q", got)
	}
}

func TestShortNames(t *testing.T) {
	mine, yours := "git@github.com:Moi/mes-notes.git", "https://github.com/toi/Mes-Notes"
	lab := "ssh://git@gitlab.com/moi/mes-notes.git"
	for _, c := range []struct {
		url  string
		all  []string
		want string
	}{
		{mine, nil, "mes-notes"},
		{mine, []string{mine, "git@github.com:moi/travail.git"}, "mes-notes"},
		{mine, []string{mine, yours}, "Moi/mes-notes"},
		{yours, []string{mine, yours}, "toi/Mes-Notes"},
		{lab, []string{mine, lab}, "gitlab.com/moi/mes-notes"},
		{mine, []string{mine, lab}, "github.com/Moi/mes-notes"},
		{"git@serveur:notes.git", []string{"git@autre:notes.git"}, "serveur/notes"},
		{`C:\Users\moi\notes.git`, nil, "notes"},
	} {
		if got := Name(c.url, c.all); got != c.want {
			t.Errorf("%s parmi %q : %q, attendu %q", c.url, c.all, got, c.want)
		}
	}
}

func TestOrphansAreOnlyRepositoryFolders(t *testing.T) {
	state := t.TempDir()
	kept, gone := DirOf(state, "/srv/a"), DirOf(state, "/srv/b")
	for _, d := range []string{string(kept), string(gone), filepath.Join(state, "depots", "autre")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Orphans(state, []string{"/srv/a.git"})
	if err != nil || !slices.Equal(got, []Dir{gone}) {
		t.Errorf("%v, %v", got, err)
	}
	if got, err := Orphans(t.TempDir(), nil); err != nil || got != nil {
		t.Errorf("sans dossier : %v, %v", got, err)
	}
}
