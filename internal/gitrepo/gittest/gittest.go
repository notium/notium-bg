// Package gittest prépare des dépôts Git pour les tests : un service distant
// nu et un « téléphone » qui y écrit comme Notium.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Git lance git dans [dir] et échoue le test en cas d'erreur.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	// Comme Notium, le téléphone garde les fins de ligne (Git pour Windows les
	// convertit d'origine).
	cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Notium", "GIT_AUTHOR_EMAIL=notium@notium.org",
		"GIT_COMMITTER_NAME=Notium", "GIT_COMMITTER_EMAIL=notium@notium.org",
		"GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s : %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Phone est un clone qui écrit comme Notium sur un téléphone.
type Phone struct {
	t   testing.TB
	Dir string
}

// NewRemote crée un service distant nu, branche main, et un téléphone qui y
// a envoyé [files] (chemin relatif → contenu) dans un premier commit.
func NewRemote(t testing.TB, files map[string]string) (remote string, phone *Phone) {
	t.Helper()
	root := t.TempDir()
	remote = filepath.Join(root, "remote.git")
	Git(t, root, "init", "--quiet", "--bare", "--initial-branch=main", remote)
	phone = Clone(t, remote)
	phone.Commit("Création", files)
	return remote, phone
}

// Clone crée un téléphone sur le dépôt [remote], même vide.
func Clone(t testing.TB, remote string) *Phone {
	t.Helper()
	root := t.TempDir()
	phone := &Phone{t: t, Dir: filepath.Join(root, "phone")}
	Git(t, root, "clone", "--quiet", remote, phone.Dir)
	Git(t, phone.Dir, "checkout", "--quiet", "-B", "main")
	return phone
}

// Commit écrit [files] et les envoie dans un commit.
func (p *Phone) Commit(message string, files map[string]string) {
	p.t.Helper()
	for name, content := range files {
		path := filepath.Join(p.Dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			p.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			p.t.Fatal(err)
		}
		Git(p.t, p.Dir, "add", "--", name)
	}
	Git(p.t, p.Dir, "commit", "--quiet", "--allow-empty", "-m", message)
	Git(p.t, p.Dir, "push", "--quiet", "origin", "HEAD:refs/heads/main")
}

// Pull récupère le service distant.
func (p *Phone) Pull() {
	p.t.Helper()
	Git(p.t, p.Dir, "pull", "--quiet", "--rebase", "origin", "main")
}

// Read rend le contenu de [name] chez le téléphone.
func (p *Phone) Read(name string) string {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join(p.Dir, name))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}
