// Package gitrepo donne à Notium BG son propre clone du dépôt des notes, par
// la commande git du système. Notium BG s'y comporte comme un appareil de
// plus : il récupère, écrit, commite et envoie, sans jamais fusionner lui-même
// un contenu de l'utilisateur.
//
// Le clone appartient à Notium BG seul : personne d'autre n'y écrit. Ses
// propres modifications non envoyées peuvent donc être abandonnées sans
// perte, puisqu'elles se recalculent (une transcription déjà faite est
// gardée dans l'état local).
package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/notium/notium-bg/internal/atomicfile"
)

// Author est l'auteur des commits de Notium BG.
const (
	AuthorName  = "Notium BG"
	AuthorEmail = "notium@notium.org"
)

// ErrRejected signale un envoi refusé parce que le service distant a reçu
// d'autres commits entre-temps.
var ErrRejected = errors.New("git : envoi refusé, le service distant a changé")

// ErrEmpty signale un service distant où rien n'a encore été envoyé.
var ErrEmpty = errors.New("git : le service distant est encore vide")

// Repo est un clone de travail.
type Repo struct {
	URL    string // adresse du service distant
	Dir    string
	Remote string // nom du service distant, « origin »
	Branch string // branche des notes sur le service distant
}

// Open ouvre le clone [dir] ou le crée depuis [url]. La branche suivie est
// celle par défaut du service distant, sinon main, sinon master. Un service
// distant vide rend [ErrEmpty] ; le clone gardé sert dès la première note.
func Open(ctx context.Context, url, dir string) (*Repo, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
			return nil, err
		}
		tmp := dir + ".clone"
		_ = os.RemoveAll(tmp) // Reste d'un clonage interrompu.
		if _, err := run(ctx, "", configFor(url), "clone", "--quiet", "--origin", "origin", "--", url, tmp); err != nil {
			return nil, err
		}
		if err := atomicfile.Rename(tmp, dir); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if err := removeStaleLocks(filepath.Join(dir, ".git")); err != nil {
		return nil, err
	}
	r := &Repo{URL: url, Dir: dir, Remote: "origin"}
	b, err := r.defaultBranch(ctx)
	if err != nil {
		// Clone d'un espace vide : la première note est peut-être arrivée depuis.
		if _, ferr := r.git(ctx, "fetch", "--quiet", "--prune", r.Remote); ferr != nil {
			return nil, ferr
		}
		_, _ = r.git(ctx, "remote", "set-head", r.Remote, "--auto")
		if b, err = r.defaultBranch(ctx); err != nil {
			if refs, rerr := r.git(ctx, "for-each-ref", "--count=1", "refs/remotes/"+r.Remote); rerr == nil && refs == "" {
				return nil, ErrEmpty
			}
			return nil, err
		}
	}
	r.Branch = b
	return r, nil
}

// removeStaleLocks retire les verrous (index.lock…) qu'un git arrêté net a
// laissés dans [gitDir] : ils bloqueraient tous les passages suivants. Sous
// Windows, la fermeture de la session arrête les programmes sans les
// prévenir. Aucun git ne travaille ici à cet instant : le clone n'appartient
// qu'au service, qui est seul (package instance) et lance ses commandes l'une
// après l'autre.
func removeStaleLocks(gitDir string) error {
	return filepath.WalkDir(gitDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "objects" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), ".lock") {
			return os.Remove(p)
		}
		return nil
	})
}

func (r *Repo) defaultBranch(ctx context.Context) (string, error) {
	if out, err := r.git(ctx, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+r.Remote+"/HEAD"); err == nil {
		return strings.TrimPrefix(out, r.Remote+"/"), nil
	}
	for _, b := range []string{"main", "master"} {
		if _, err := r.git(ctx, "rev-parse", "--verify", "--quiet", "refs/remotes/"+r.Remote+"/"+b); err == nil {
			return b, nil
		}
	}
	return "", errors.New("git : branche des notes introuvable sur le service distant")
}

// Sync récupère le service distant et place le clone exactement sur sa
// dernière version. Les modifications et commits locaux de Notium BG non
// envoyés sont abandonnés.
func (r *Repo) Sync(ctx context.Context) error {
	if _, err := r.git(ctx, "fetch", "--quiet", "--prune", r.Remote); err != nil {
		return err
	}
	return r.Reset(ctx)
}

// Reset replace le clone sur la dernière version récupérée, sans réseau.
func (r *Repo) Reset(ctx context.Context) error {
	if _, err := r.git(ctx, "checkout", "--quiet", "--force", "-B", r.Branch, r.Remote+"/"+r.Branch); err != nil {
		return err
	}
	_, err := r.git(ctx, "clean", "--quiet", "-d", "--force")
	return err
}

// Root rend le dossier du clone.
func (r *Repo) Root() string { return r.Dir }

// Head rend l'empreinte du commit courant.
func (r *Repo) Head(ctx context.Context) (string, error) {
	return r.git(ctx, "rev-parse", "HEAD")
}

// LastChange rend la date du dernier commit qui touche [path] (relatif au
// dépôt), ou le zéro s'il n'y en a pas.
func (r *Repo) LastChange(ctx context.Context, path string) (time.Time, error) {
	out, err := r.git(ctx, "log", "-1", "--format=%ct", "--", path)
	if err != nil || out == "" {
		return time.Time{}, err
	}
	sec, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(sec, 0), nil
}

// Commit enregistre [paths] (relatifs au dépôt), et eux seuls, dans un
// commit de Notium BG.
func (r *Repo) Commit(ctx context.Context, paths []string, message string) error {
	if _, err := r.git(ctx, append([]string{"add", "--"}, paths...)...); err != nil {
		return err
	}
	args := []string{
		"-c", "user.name=" + AuthorName, "-c", "user.email=" + AuthorEmail,
		"commit", "--quiet", "--no-verify", "-m", message, "--",
	}
	_, err := r.git(ctx, append(args, paths...)...)
	return err
}

// Push envoie la branche. Un refus parce que le service distant a avancé
// rend [ErrRejected].
func (r *Repo) Push(ctx context.Context) error {
	_, err := r.git(ctx, "push", "--quiet", "--porcelain", r.Remote, "HEAD:refs/heads/"+r.Branch)
	var ge *Error
	if errors.As(err, &ge) && (strings.Contains(ge.Output, "[rejected]") ||
		strings.Contains(ge.Output, "non-fast-forward") || strings.Contains(ge.Output, "fetch first")) {
		return ErrRejected
	}
	return err
}

// Error est l'échec d'une commande git. Output peut contenir des chemins de
// notes : il ne va jamais au journal tel quel. Cause, en mots fixes, y va.
type Error struct {
	Command string // sous-commande git (« push », « fetch »…)
	Code    int
	Output  string
	// Cause dit en mots fixes pourquoi git a échoué (« clé SSH refusée »…),
	// ou "" si la sortie de git n'est pas reconnue.
	Cause string
}

func (e *Error) Error() string {
	if e.Cause != "" {
		return fmt.Sprintf("git %s : code %d (%s)", e.Command, e.Code, e.Cause)
	}
	return fmt.Sprintf("git %s : code %d", e.Command, e.Code)
}

// causes reconnaît, dans la sortie de git (en anglais, LC_ALL=C), les
// raisons d'échec les plus courantes. Les plus précises viennent d'abord.
var causes = []struct {
	cause   string
	markers []string
}{
	{"clé SSH refusée ou indisponible", []string{"permission denied (publickey"}},
	{"hôte SSH non reconnu", []string{"host key verification failed"}},
	{"droit d'écriture manquant", []string{"marked as read only", "does not have write access", "not allowed to push", "denied to "}},
	{"dépôt introuvable", []string{"repository not found", "does not exist", "does not appear to be a git repository"}},
	{"serveur injoignable", []string{"could not resolve host", "connection timed out", "operation timed out",
		"network is unreachable", "no route to host", "connection refused", "connection closed", "connection reset",
		"could not resolve hostname", "timeout, server", "broken pipe"}},
	{"commande ssh introuvable", []string{"ssh: not found", "cannot run ssh"}},
	{"identifiants demandés", []string{"terminal prompts disabled", "could not read username", "could not read password"}},
	{"disque plein", []string{"no space left on device"}},
	{"accès au dépôt refusé", []string{"could not read from remote repository", "permission denied"}},
}

// cause rend la raison reconnue dans la sortie [out] de git, ou "".
func cause(out string) string {
	lower := strings.ToLower(out)
	for _, c := range causes {
		for _, m := range c.markers {
			if strings.Contains(lower, m) {
				return c.cause
			}
		}
	}
	return ""
}

func (r *Repo) git(ctx context.Context, args ...string) (string, error) {
	return run(ctx, r.Dir, configFor(r.URL), args...)
}

// run lance git sans interaction : ni invite de mot de passe, ni éditeur,
// ni pager, messages en anglais pour être reconnus. [sshConfig] est la
// configuration de ssh, ou "" pour celle de l'utilisateur.
func run(ctx context.Context, dir, sshConfig string, args ...string) (string, error) {
	// Les notes gardent leurs fins de ligne : Git pour Windows les
	// convertirait en CRLF, puis en LF à l'envoi (CA-BG-3).
	config := []string{"-c", "core.autocrlf=false", "-c", "core.longpaths=true"}
	cmd := exec.CommandContext(ctx, gitCommand(), append(config, args...)...)
	prepare(cmd)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "GIT_PAGER=cat", "LC_ALL=C",
		"GCM_INTERACTIVE=never", // Git pour Windows ouvrirait une fenêtre de connexion.
		"GIT_SSH_COMMAND="+sshCommand(sshConfig))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if err != nil {
		sub := ""
		for _, a := range args {
			if !strings.HasPrefix(a, "-") && !strings.Contains(a, "=") {
				sub = a
				break
			}
		}
		code := -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		return text, &Error{Command: sub, Code: code, Output: text, Cause: cause(text)}
	}
	return text, nil
}

// SSHConfig rend la configuration de ssh à utiliser pour le dépôt [url]
// (package sshkey), donc la clé qui l'ouvre ; "", celle de l'utilisateur. Elle
// est fixée au démarrage.
var SSHConfig func(url string) string

func configFor(url string) string {
	if SSHConfig == nil {
		return ""
	}
	return SSHConfig(url)
}

// sshCommand est la commande ssh de git, qui la confie à un shell.
func sshCommand(config string) string {
	// Un serveur qui ne répond pas ne doit pas retenir longtemps les autres
	// dépôts : 15 secondes pour se connecter, une minute de silence ensuite.
	command := "ssh -o BatchMode=yes -o ConnectTimeout=15 -o ServerAliveInterval=15 -o ServerAliveCountMax=4"
	if config != "" {
		command += " -F '" + strings.ReplaceAll(filepath.ToSlash(config), "'", `'\''`) + "'"
	}
	return command
}

// Check vérifie, sans invite et sans rien y changer, que le dépôt [url] se lit
// et s'écrit avec la configuration de ssh [sshConfig] (vide, celle de
// l'utilisateur) : adresse, clé, droits. L'envoi est seulement simulé.
func Check(ctx context.Context, url, sshConfig string) error {
	if strings.HasPrefix(strings.TrimSpace(url), "-") {
		return errors.New("git : adresse invalide")
	}
	if _, err := run(ctx, "", sshConfig, "ls-remote", "--quiet", "--heads", "--", url); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "notium-bg-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"-c", "user.name=" + AuthorName, "-c", "user.email=" + AuthorEmail, "-c", "commit.gpgsign=false",
			"commit", "--quiet", "--no-verify", "--allow-empty", "-m", "Vérification"},
		{"push", "--quiet", "--dry-run", "--", url, "HEAD:refs/heads/notium-bg-verification"},
	} {
		if _, err := run(ctx, dir, sshConfig, args...); err != nil {
			return err
		}
	}
	return nil
}

// CloneURL rend l'adresse du service distant du clone [dir], ou "" s'il n'y
// a pas de clone.
func CloneURL(ctx context.Context, dir string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return run(ctx, dir, "", "remote", "get-url", "origin")
}

// Explain rend [err] avec, pour une erreur de git, la ligne de sa sortie qui
// dit pourquoi (clé SSH refusée, dépôt introuvable…). Elle est destinée à
// l'utilisateur, jamais au journal : la sortie de git peut nommer des notes.
func Explain(err error) string {
	var ge *Error
	if !errors.As(err, &ge) {
		return err.Error()
	}
	reason := ""
	for _, line := range strings.Split(ge.Output, "\n") {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		switch {
		case line == "":
		case strings.HasPrefix(lower, "fatal:"), strings.HasPrefix(lower, "error:"),
			strings.Contains(lower, "denied"), strings.Contains(lower, "not found"),
			strings.Contains(lower, "could not resolve"):
			if reason == "" || strings.Contains(lower, "denied") || strings.Contains(lower, "not found") {
				reason = line
			}
		}
	}
	if reason == "" {
		return err.Error()
	}
	return err.Error() + " : " + reason
}
