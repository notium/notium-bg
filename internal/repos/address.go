package repos

import (
	"errors"
	neturl "net/url"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrAddress signale un texte qui n'est pas l'adresse d'un dépôt.
var ErrAddress = errors.New("adresse de dépôt non reconnue")

// scpAddress est l'écriture courte d'une adresse SSH : git@serveur:dossier, ou
// alias:dossier.
var scpAddress = regexp.MustCompile(`^(?:[\w.+-]+@)?\w[\w.-]+:[^\s:]\S*$`)

// webAddress est une adresse de navigateur copiée sans https://.
var webAddress = regexp.MustCompile(`^[\w-]+(?:\.[\w-]+)+/\S+$`)

// SSHAddress rend l'adresse SSH du dépôt désigné par [text] : une adresse SSH,
// gardée telle quelle, une adresse https://…, ou celle d'une page du dépôt dans
// un navigateur. Seule une clé SSH ouvre un dépôt sans mot de passe à saisir.
func SSHAddress(text string) (string, error) {
	text = strings.TrimSpace(text)
	lower := strings.ToLower(text)
	switch {
	case text == "" || strings.HasPrefix(text, "-") || strings.ContainsAny(text, " \t\r\n"):
		return "", ErrAddress
	case strings.HasPrefix(lower, "ssh://"), Local(text):
		return text, nil
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"):
	case strings.Contains(text, "://"):
		return "", ErrAddress
	case webAddress.MatchString(text) && !strings.Contains(strings.SplitN(text, "/", 2)[0], ":"):
		text = "https://" + text
	case scpAddress.MatchString(text):
		return text, nil
	default:
		return "", ErrAddress
	}
	u, err := neturl.Parse(text)
	if err != nil || u.Hostname() == "" {
		return "", ErrAddress
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	dir := repoPath(host, u.Path)
	if !strings.Contains(dir, "/") {
		return "", ErrAddress
	}
	return "git@" + host + ":" + dir + ".git", nil
}

// Local dit que [url] est un dossier, qui s'ouvre sans clé.
func Local(url string) bool {
	return strings.HasPrefix(strings.ToLower(url), "file://") || filepath.IsAbs(url)
}

// repoPath retire du chemin [path] d'une page ce qui suit le dépôt : fichier,
// branche, réglages…
func repoPath(host, path string) string {
	path = strings.Trim(path, "/")
	if before, _, ok := strings.Cut(path+"/", ".git/"); ok {
		return before
	}
	path, _, _ = strings.Cut(path, "/-/") // GitLab, où un dépôt peut être dans des sous-groupes.
	parts := strings.Split(path, "/")
	switch host {
	case "github.com", "bitbucket.org", "codeberg.org":
		parts = parts[:min(2, len(parts))]
	default:
		// Gitea et Forgejo : moi/notes/src/branch/main.
		if len(parts) > 3 && parts[2] == "src" && (parts[3] == "branch" || parts[3] == "commit" || parts[3] == "tag") {
			parts = parts[:2]
		}
	}
	return strings.Join(parts, "/")
}

// WebPage rend l'adresse probable de la page du dépôt [url] dans un navigateur,
// ou "" si elle ne se déduit pas (alias SSH, dossier local).
func WebPage(url string) string {
	_, dir, ok := strings.Cut(Identity(url), "/")
	if !ok || !strings.Contains(url, "@") {
		return ""
	}
	host, _, _ := strings.Cut(Identity(url), "/")
	host, _, _ = strings.Cut(host, ":") // Port de ssh, pas celui de la page.
	if !strings.Contains(host, ".") || strings.Contains(host, "@") || dir == "" {
		return ""
	}
	return (&neturl.URL{Scheme: "https", Host: host, Path: "/" + dir}).String()
}
