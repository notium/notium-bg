package gittest

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Server est un vrai serveur ssh local, qui, comme GitHub, accepte la connexion
// d'une clé connue puis lui refuse les dépôts des autres clés.
type Server struct {
	t    testing.TB
	root string
	addr string
	keys []string
}

// gate lance la commande de git si la clé ouvre ce dépôt : $1 est son nom, $2
// « ecriture » ou « lecture ».
const gate = `#!/bin/sh
case "$SSH_ORIGINAL_COMMAND" in
*"'/$1.git'") ;;
*) echo "ERROR: Repository not found." >&2; exit 1 ;;
esac
case "$SSH_ORIGINAL_COMMAND" in
git-receive-pack*) [ "$2" = ecriture ] || { echo "ERROR: The key you are authenticating with has been marked as read only." >&2; exit 1; }
  exec git receive-pack "%[1]s/$1.git" ;;
git-upload-pack*) exec git upload-pack "%[1]s/$1.git" ;;
esac
exit 1
`

// NewServer démarre un serveur ssh ; le test est ignoré si le poste n'en a pas ou
// ne le permet pas, pour ne pas bloquer une installation (install.sh).
func NewServer(t testing.TB) *Server {
	t.Helper()
	sshd := "/usr/sbin/sshd"
	if _, err := os.Stat(sshd); err != nil {
		t.Skip("sshd absent")
	}
	if os.Geteuid() == 0 {
		_ = os.MkdirAll("/run/sshd", 0o755) // Exigé par sshd lancé par root.
	}
	s := &Server{t: t, root: t.TempDir()}
	path := func(name string) string { return filepath.Join(s.root, name) }
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", path("hote")).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen : %v\n%s", err, out)
	}
	s.write("porte", fmt.Sprintf(gate, s.root), 0o755)
	s.write("cles", "", 0o600)
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.addr = free.Addr().String()
	free.Close()
	_, port, _ := net.SplitHostPort(s.addr)
	s.write("reglages", "Port "+port+"\nListenAddress 127.0.0.1\nHostKey "+path("hote")+"\nAuthorizedKeysFile "+path("cles")+
		"\nStrictModes no\nPasswordAuthentication no\nPermitRootLogin yes\nPidFile none\n", 0o600)
	cmd := exec.Command(sshd, "-D", "-e", "-f", path("reglages"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	for i := 0; ; i++ {
		c, err := net.Dial("tcp", s.addr)
		if err == nil {
			c.Close()
			return s
		}
		if i == 100 {
			t.Skipf("sshd ne démarre pas sur ce poste : %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s *Server) write(name, text string, mode os.FileMode) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.root, name), []byte(text), mode); err != nil {
		s.t.Fatal(err)
	}
}

// Create crée un dépôt vide [name] et rend son adresse SSH.
func (s *Server) Create(name string) (url string) {
	s.t.Helper()
	Git(s.t, s.root, "init", "--quiet", "--bare", "--initial-branch=main", s.Dir(name))
	return s.URL(name)
}

// URL rend l'adresse SSH du dépôt [name].
func (s *Server) URL(name string) string {
	s.t.Helper()
	me, err := user.Current()
	if err != nil {
		s.t.Fatal(err)
	}
	return "ssh://" + me.Username + "@" + s.addr + "/" + name + ".git"
}

// Dir rend le dossier du dépôt [name], pour y écrire sans passer par ssh.
func (s *Server) Dir(name string) string { return filepath.Join(s.root, name+".git") }

// Authorize ouvre le dépôt [name], et lui seul, à la clé [public].
func (s *Server) Authorize(name, public string, write bool) {
	s.t.Helper()
	mode := "lecture"
	if write {
		mode = "ecriture"
	}
	s.keys = append(s.keys, fmt.Sprintf("command=\"%s %s %s\" %s", filepath.Join(s.root, "porte"), name, mode, strings.TrimSpace(public)))
	s.write("cles", strings.Join(s.keys, "\n")+"\n", 0o600)
}

// Revoke retire toutes les clés.
func (s *Server) Revoke() {
	s.t.Helper()
	s.keys = nil
	s.write("cles", "", 0o600)
}
