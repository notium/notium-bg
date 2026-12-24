package repos

import "testing"

// CA-BG-17 : une adresse https:// ou de navigateur devient une adresse SSH.
func TestCABG17AddressesBecomeSSH(t *testing.T) {
	for text, want := range map[string]string{
		"https://gitlab.com/camille/notes":                            "git@gitlab.com:camille/notes.git",
		" https://github.com/camille/notes.git\n":                     "git@github.com:camille/notes.git",
		"https://github.com/camille/notes/tree/main/Perso?a=b#c":      "git@github.com:camille/notes.git",
		"https://www.github.com/camille/notes/":                       "git@github.com:camille/notes.git",
		"github.com/camille/notes":                                    "git@github.com:camille/notes.git",
		"https://camille@bitbucket.org/camille/notes/src/main/":       "git@bitbucket.org:camille/notes.git",
		"https://gitlab.com/equipe/sous/notes/-/settings/repository":  "git@gitlab.com:equipe/sous/notes.git",
		"https://git.example.org:3000/camille/notes/src/branch/main/": "git@git.example.org:camille/notes.git",
		// Déjà une adresse SSH : gardée telle quelle, alias compris.
		"git@github.com:camille/notes.git":         "git@github.com:camille/notes.git",
		"github-perso:camille/notes.git":           "github-perso:camille/notes.git",
		"ssh://git@example.org:2222/camille/a.git": "ssh://git@example.org:2222/camille/a.git",
		// Refusées.
		"": "", "notes": "", "-oProxyCommand=x:y": "", "https://github.com/camille": "", "https://": "", "ftp://example.org/a/b": "", "mes notes": "",
	} {
		got, err := SSHAddress(text)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q : %q, %v", text, got, err)
		}
	}
}

func TestWebPage(t *testing.T) {
	for url, want := range map[string]string{
		"git@gitlab.com:camille/notes.git":             "https://gitlab.com/camille/notes",
		"ssh://git@example.org:2222/camille/notes.git": "https://example.org/camille/notes",
		"github-perso:camille/notes.git":               "",
		"/srv/notes.git":                               "",
	} {
		if got := WebPage(url); got != want {
			t.Errorf("%q : %q", url, got)
		}
	}
}
