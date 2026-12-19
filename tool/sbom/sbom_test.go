package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le SBOM du dépôt correspond aux dépendances résolues (§9.1).
func TestSBOMIsUpToDate(t *testing.T) {
	if err := run(filepath.Join("..", ".."), true); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, licenses, extras string, texts ...string) string {
	t.Helper()
	root := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "tool", "sbom"), 0o755))
	must(os.MkdirAll(filepath.Join(root, "licenses"), 0o755))
	must(os.WriteFile(filepath.Join(root, "tool", "sbom", "licenses.csv"), []byte("module,license\n"+licenses), 0o644))
	must(os.WriteFile(filepath.Join(root, "tool", "sbom", "extra_resources.csv"), []byte("name,version,license\n"+extras), 0o644))
	for _, name := range texts {
		must(os.WriteFile(filepath.Join(root, "licenses", name+".txt"), []byte("texte"), 0o644))
	}
	return root
}

func TestSortedByNameWithExtras(t *testing.T) {
	root := fixture(t, "fyne.io/fyne/v2,BSD-3-Clause\n", "whisper.cpp,1.8.2,MIT\n", "BSD-3-Clause", "MIT")
	got, err := build(root, []Entry{{Name: "fyne.io/fyne/v2", Version: "v2.7.0"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "name,version,license\nfyne.io/fyne/v2,v2.7.0,BSD-3-Clause\nwhisper.cpp,1.8.2,MIT\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestNativeLibrariesComeFromDepsLock(t *testing.T) {
	root := fixture(t, "", "", "BSD-3-Clause")
	os.MkdirAll(filepath.Join(root, "tool", "deps"), 0o755)
	lock := "# commentaire\nopus\thttps://github.com/notium/opus\t02ba31e\t1.0+02ba31e\tBSD-3-Clause\n"
	os.WriteFile(filepath.Join(root, "tool", "deps", "deps.lock"), []byte(lock), 0o644)
	got, err := build(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "name,version,license\nopus,1.0+02ba31e,BSD-3-Clause\n"; string(got) != want {
		t.Errorf("got\n%s", got)
	}
}

func TestUnreviewedLicenseStopsTheBuild(t *testing.T) {
	root := fixture(t, "", "", "MIT")
	_, err := build(root, []Entry{{Name: "example.com/inconnu", Version: "v1.0.0"}})
	if err == nil || !strings.Contains(err.Error(), "example.com/inconnu") {
		t.Fatalf("erreur attendue nommant le module, obtenu %v", err)
	}
}

func TestMissingLicenseTextStopsTheBuild(t *testing.T) {
	root := fixture(t, "", "libopus,1.5.2,BSD-3-Clause\n")
	_, err := build(root, nil)
	if err == nil || !strings.Contains(err.Error(), "BSD-3-Clause.txt") {
		t.Fatalf("erreur attendue nommant le texte manquant, obtenu %v", err)
	}
}
