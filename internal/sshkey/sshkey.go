// Package sshkey crée la clé SSH réservée à Notium BG, sans phrase de passe,
// et la configuration de ssh qui l'utilise. Les installateurs Linux et
// Windows s'en servent (notium-bg cle-ssh), pour que l'utilisateur n'ait rien à taper.
//
// Les autres clés de ~/.ssh ne sont ni modifiées ni remplacées, et servent
// encore si le dépôt les accepte.
//
// L'assistant de configuration crée en plus une clé par espace
// ([Key.ForSpace]), dans le dossier privé de Notium BG : GitHub refuse la même
// clé de déploiement sur deux dépôts.
package sshkey

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/notium/notium-bg/internal/atomicfile"
)

const (
	hostsName  = "known_hosts"
	configName = "config"
	// spacesName est le dossier des clés propres à un espace, une par dossier.
	spacesName = "espaces"
	keyName    = "cle"
	algorithm  = "ssh-ed25519"
	pemType    = "OPENSSH PRIVATE KEY"
	magic      = "openssh-key-v1\x00"
)

// githubHosts sont les clés de serveur publiées par GitHub
// (« GitHub's SSH key fingerprints » de sa documentation, relevées le
// 22/12/2026) : sans elles, ssh
// refuse la première connexion à un serveur qu'il ne connaît pas.
const githubHosts = `github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl
github.com ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEmKSENjQEezOmxkZMy7opKgwFB9nkt5YRrYMjNuG5N87uRgg6CLrbo5wAdT/y6v0mKV0U2w0WZ2YB/++Tpockg=
github.com ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQCj7ndNxQowgcQnjshcLrqPEiiphnt+VTTvDP6mHBL9j1aNUkY4Ue1gvwnGLVlOhGeYrnZaMgRK6+PKCUXaDbC7qtbW8gIkhL7aGCsOr/C56SJMy/BCZfxd1nWzAOxSDPgVsmerOBYfNqltV9/hWCqBywINIR+5dIg6JTJ72pcEpEjcYgXkE2YEFXV1JHnsKgbLWNlhScqb2UmyRkQyytRLtL+38TGxkxCflmO+5Z8CSSNY7GidjMIZ7Q4zMjA2n1nGrlTDkzwDCsw+wqFPGQA179cnfGWOWRVruj16z6XyvxvjJwbz0wQZ75XK5tKSb7FNyeIEs4TT4jk+S4dhPeAUC5y+bDYirYgM4GC7uEnztnZyaVWQ7B381AK4Qdrwt51ZqExKbQpTUNn+EjqoTwvqNj4kqx5QUCI0ThS/YkOxJCXmPUWZbhjpCg56i+2aB6CmK2JGhn57K5mj0MNdBXA4/WnwH6XoPWJzK5Nyu2zB3nAZp+S5hpQs+p1vN1/wsjk=
`

// Key est la clé SSH de Notium BG.
type Key struct {
	// Path est la clé privée. Son nom suit une convention fixe (DefaultPath) :
	// une mise à jour retrouve la même clé, déjà acceptée par le dépôt des
	// notes. La désinstallation la supprime (install.sh,
	// packaging/windows/notium-bg.iss).
	Path string
	// Dir est le dossier privé de Notium BG où écrire la configuration de ssh.
	Dir string
	// only dit que ssh ne doit proposer que cette clé.
	only bool
}

// ForSpace rend la clé de l'espace [id] (repos.ID), qu'elle existe ou non.
// Elle est dans le dossier privé de Notium BG, que la désinstallation supprime.
func (k Key) ForSpace(id string) Key {
	dir := filepath.Join(k.Dir, spacesName, id)
	return Key{Path: filepath.Join(dir, keyName), Dir: dir, only: true}
}

// ConfigFor rend la configuration de ssh à utiliser pour l'espace [id] : celle
// de sa propre clé s'il en a une, sinon celle de la clé commune.
func (k Key) ConfigFor(id string) string {
	if config := k.ForSpace(id).Config(); config != "" {
		return config
	}
	return k.Config()
}

// Remove supprime du poste la clé d'un espace. La clé commune, elle, ne part
// qu'à la désinstallation.
func (k Key) Remove() error {
	if !k.only {
		return errors.New("la clé commune ne se supprime pas")
	}
	return os.RemoveAll(k.Dir)
}

// DefaultPath est la clé de la commande [command] (notium-bg ou
// notium-bg-dev) : ~/.ssh/notium_bg ou ~/.ssh/notium_bg_dev.
func DefaultPath(command string) (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".ssh", strings.ReplaceAll(command, "-", "_")), err
}

// Ensure crée la clé si elle n'existe pas, puis écrit la configuration de
// ssh. Une clé existante est réutilisée, jamais remplacée.
func (k Key) Ensure() error {
	for _, dir := range []string{filepath.Dir(k.Path), k.Dir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	if _, err := os.Stat(k.Path); errors.Is(err, os.ErrNotExist) {
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		if err := atomicfile.Write(k.Path, marshal(public, private, filepath.Base(k.Path)), 0o600); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	line, err := k.read()
	if err != nil {
		return err
	}
	// Pour l'utilisateur seulement : Notium BG lit la clé publique dans la clé
	// privée, qui la contient.
	if _, err := os.Stat(k.Path + ".pub"); errors.Is(err, os.ErrNotExist) {
		if err := atomicfile.Write(k.Path+".pub", []byte(line+"\n"), 0o644); err != nil {
			return err
		}
	}
	if err := atomicfile.Write(filepath.Join(k.Dir, hostsName), []byte(githubHosts), 0o644); err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(k.Dir, configName), []byte(k.config()), 0o600)
}

// Public rend la clé publique, à ajouter au compte qui héberge les notes, ou
// "" si Notium BG n'a pas de clé à lui.
func (k Key) Public() string {
	if k.Config() == "" {
		return ""
	}
	line, _ := k.read()
	return line
}

// Config rend le chemin de la configuration de ssh, ou "" si Notium BG n'a
// pas de clé à lui.
func (k Key) Config() string {
	config := filepath.Join(k.Dir, configName)
	for _, path := range []string{k.Path, config} {
		if _, err := os.Stat(path); err != nil {
			return ""
		}
	}
	return config
}

// config garde d'abord les réglages de l'utilisateur, puis propose la clé de
// Notium BG avant ses clés habituelles. ssh ignore les fichiers absents.
//
// Pour la clé d'un espace, ssh ne propose qu'elle : ni l'agent, ni une autre clé
// du poste, que le même serveur accepterait d'abord avant de refuser l'accès à
// cet espace. La configuration de l'utilisateur, qui peut en désigner, n'est
// donc pas lue. Comme Notium, elle retient la clé d'un serveur à la première
// connexion, puis refuse qu'elle change.
func (k Key) config() string {
	quote := func(path string) string {
		return `"` + strings.ReplaceAll(filepath.ToSlash(path), "%", "%%") + `"`
	}
	if k.only {
		return "# Écrit par Notium BG.\n" +
			"Host *\n" +
			"IdentityFile " + quote(k.Path) + "\n" +
			"IdentitiesOnly yes\n" +
			"IdentityAgent none\n" +
			"PreferredAuthentications publickey\n" +
			"StrictHostKeyChecking accept-new\n" +
			"UserKnownHostsFile " + quote(filepath.Join(filepath.Dir(k.Dir), hostsName)) + " " +
			quote(filepath.Join(k.Dir, hostsName)) + " ~/.ssh/known_hosts\n"
	}
	return "# Écrit par Notium BG.\n" +
		"Include ~/.ssh/config\n" +
		"Host *\n" +
		"IdentityFile " + quote(k.Path) + "\n" +
		"IdentityFile ~/.ssh/id_ed25519\n" +
		"IdentityFile ~/.ssh/id_ecdsa\n" +
		"IdentityFile ~/.ssh/id_rsa\n" +
		"UserKnownHostsFile ~/.ssh/known_hosts " + quote(filepath.Join(k.Dir, hostsName)) + "\n" +
		"Include /etc/ssh/ssh_config\n" // Que ssh ne lit plus de lui-même avec -F.
}

// read rend la ligne de clé publique contenue dans la clé privée, et refuse
// une clé que le service ne pourrait pas utiliser sans invite.
func (k Key) read() (string, error) {
	data, err := os.ReadFile(k.Path)
	if err != nil {
		return "", err
	}
	unreadable := errors.New("clé SSH illisible : " + k.Path)
	block, _ := pem.Decode(data)
	if block == nil || block.Type != pemType {
		return "", unreadable
	}
	rest, ok := strings.CutPrefix(string(block.Bytes), magic)
	if !ok {
		return "", unreadable
	}
	var cipher, public, name string
	for _, field := range []*string{&cipher, nil, nil} { // chiffrement, dérivation, ses options
		value, after, ok := cutString(rest)
		if !ok {
			return "", unreadable
		}
		if field != nil {
			*field = value
		}
		rest = after
	}
	if cipher != "none" {
		return "", errors.New("la clé SSH a une phrase de passe, que le service ne peut pas saisir : " + k.Path)
	}
	if len(rest) < 4 {
		return "", unreadable
	}
	if public, _, ok = cutString(rest[4:]); !ok { // après le nombre de clés
		return "", unreadable
	}
	if name, _, ok = cutString(public); !ok {
		return "", unreadable
	}
	return name + " " + base64.StdEncoding.EncodeToString([]byte(public)) + " " + filepath.Base(k.Path), nil
}

// cutString lit une chaîne précédée de sa longueur, l'inverse de
// [appendString].
func cutString(s string) (value, rest string, ok bool) {
	if len(s) < 4 {
		return "", "", false
	}
	n := uint64(binary.BigEndian.Uint32([]byte(s[:4])))
	if uint64(len(s)-4) < n {
		return "", "", false
	}
	return s[4 : 4+n], s[4+n:], true
}

func publicBlob(public ed25519.PublicKey) []byte {
	return appendString(appendString(nil, []byte(algorithm)), public)
}

// marshal écrit la clé au format « openssh-key-v1 » d'OpenSSH (fichier
// PROTOCOL.key de ses sources), sans chiffrement.
func marshal(public ed25519.PublicKey, private ed25519.PrivateKey, comment string) []byte {
	var check [4]byte
	rand.Read(check[:]) // Ne rend jamais d'erreur.
	secret := append(check[:], check[:]...)
	secret = appendString(secret, []byte(algorithm))
	secret = appendString(secret, public)
	secret = appendString(secret, private)
	secret = appendString(secret, []byte(comment))
	for i := byte(1); len(secret)%8 != 0; i++ {
		secret = append(secret, i)
	}

	out := []byte(magic)
	out = appendString(out, []byte("none")) // chiffrement
	out = appendString(out, []byte("none")) // dérivation de la phrase de passe
	out = appendString(out, nil)
	out = binary.BigEndian.AppendUint32(out, 1) // nombre de clés
	out = appendString(out, publicBlob(public))
	out = appendString(out, secret)
	return pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: out})
}

func appendString(out, s []byte) []byte {
	return append(binary.BigEndian.AppendUint32(out, uint32(len(s))), s...)
}
