// Package repos distingue les dépôts des notes associés à Notium BG : il
// reconnaît un même dépôt sous plusieurs adresses, lui donne un nom court à
// afficher, et range à part ce que Notium BG garde pour chacun.
//
//	<état>/depots/<clé>/depot          clone
//	<état>/depots/<clé>/taches.json    état des transcriptions
//	<état>/depots/<clé>/relancer/      demandes de relance
//	<état>/depots/<clé>/service.json   dernière synchronisation, erreur
package repos

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Identity rend la même valeur pour les écritures d'une même adresse :
// git@github.com:moi/notes.git, ssh://git@github.com/moi/notes et
// https://github.com/moi/notes.git. Dans le doute, elle les distingue : un
// dépôt suivi deux fois coûte du calcul, un dépôt refusé à tort ne serait
// jamais transcrit.
func Identity(url string) string {
	url = strings.TrimSpace(url)
	var user, host, dir string
	web := false
	if scheme, rest, ok := strings.Cut(url, "://"); ok {
		scheme = strings.ToLower(scheme)
		if scheme == "file" {
			return trimSuffixes(rest)
		}
		host, dir, _ = strings.Cut(rest, "/")
		dir = "/" + dir
		if i := strings.LastIndex(host, "@"); i >= 0 {
			user, host = host[:i], host[i+1:]
		}
		switch scheme {
		case "ssh":
			host = strings.TrimSuffix(host, ":22")
		case "https":
			host = strings.TrimSuffix(host, ":443")
			web = true
		default:
			web = true
		}
	} else {
		before, after, ok := strings.Cut(url, ":")
		// « C:\notes » et « ./a:b » sont des dossiers, pas des serveurs.
		if !ok || len(before) < 2 || strings.ContainsAny(before, `/\`) {
			return trimSuffixes(url)
		}
		host, dir = before, after
		if i := strings.LastIndex(host, "@"); i >= 0 {
			user, host = host[:i], host[i+1:]
		}
		if !strings.HasPrefix(dir, "/") {
			dir = "/~/" + dir // Relatif au dossier personnel de l'utilisateur.
		}
	}
	host = strings.ToLower(host)
	dir = trimSuffixes(dir)
	if web || user == "git" {
		dir = strings.TrimPrefix(strings.TrimPrefix(dir, "/~"), "/")
		if host == "github.com" || host == "gitlab.com" {
			dir = strings.ToLower(dir)
		}
		return host + "/" + dir
	}
	return user + "@" + host + dir
}

func trimSuffixes(dir string) string {
	return strings.TrimSuffix(strings.TrimRight(dir, `/\`), ".git")
}

// Same dit si [a] et [b] sont deux adresses du même dépôt.
func Same(a, b string) bool { return Identity(a) == Identity(b) }

// Clean retire de [urls] les adresses vides et les doublons, dans l'ordre.
func Clean(urls []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" || seen[Identity(u)] {
			continue
		}
		seen[Identity(u)] = true
		out = append(out, u)
	}
	return out
}

// Name rend le nom court de [url] parmi les dépôts [all] : « notes », ou
// « moi/notes » (puis « serveur/moi/notes ») si un autre dépôt a le même nom.
func Name(url string, all []string) string {
	for depth := 1; depth <= 3; depth++ {
		name := lastParts(url, depth)
		unique := true
		for _, other := range all {
			if !Same(url, other) && strings.EqualFold(lastParts(other, depth), name) {
				unique = false
			}
		}
		if unique {
			return name
		}
	}
	return Identity(url)
}

// lastParts rend les [n] dernières parties de l'adresse [url], avec ses
// majuscules et sans .git.
func lastParts(url string, n int) string {
	url = strings.ReplaceAll(trimSuffixes(strings.TrimSpace(url)), `\`, "/")
	if scheme, rest, ok := strings.Cut(url, "://"); ok && scheme != "" {
		url = rest
	} else if before, after, ok := strings.Cut(url, ":"); ok && !strings.Contains(before, "/") {
		url = before + "/" + after
	}
	parts := strings.FieldsFunc(url, func(r rune) bool { return r == '/' })
	if len(parts) == 0 {
		return url
	}
	parts = parts[max(0, len(parts)-n):]
	parts[0] = parts[0][strings.LastIndex(parts[0], "@")+1:] // utilisateur du serveur
	return path.Join(parts...)
}

// Dir est le dossier de ce que Notium BG garde pour un dépôt.
type Dir string

// ID rend le nom de ce que Notium BG garde pour le dépôt [url] : son dossier et
// sa clé SSH. Il est le même pour toutes les écritures de l'adresse.
func ID(url string) string {
	h := sha256.Sum256([]byte(Identity(url)))
	return hex.EncodeToString(h[:6])
}

// DirOf rend le dossier du dépôt [url] dans le dossier d'état [state].
func DirOf(state, url string) Dir {
	return Dir(filepath.Join(state, "depots", ID(url)))
}

// Clone est le clone de travail.
func (d Dir) Clone() string { return filepath.Join(string(d), "depot") }

// Tasks est l'état des transcriptions.
func (d Dir) Tasks() string { return filepath.Join(string(d), "taches.json") }

// Status est l'état du service pour ce dépôt.
func (d Dir) Status() string { return filepath.Join(string(d), "service.json") }

var dirName = regexp.MustCompile(`^[0-9a-f]{12}$`)

// Dirs rend les dossiers des dépôts présents dans [state], associés ou non.
func Dirs(state string) ([]Dir, error) {
	root := filepath.Join(state, "depots")
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var dirs []Dir
	for _, e := range entries {
		if e.IsDir() && dirName.MatchString(e.Name()) {
			dirs = append(dirs, Dir(filepath.Join(root, e.Name())))
		}
	}
	return dirs, err
}

// Orphans rend les dossiers des dépôts qui ne sont plus dans [urls].
func Orphans(state string, urls []string) ([]Dir, error) {
	keep := map[Dir]bool{}
	for _, u := range urls {
		keep[DirOf(state, u)] = true
	}
	dirs, err := Dirs(state)
	var out []Dir
	for _, d := range dirs {
		if !keep[d] {
			out = append(out, d)
		}
	}
	return out, err
}
