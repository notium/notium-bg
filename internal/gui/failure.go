package gui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/notium/notium-bg/internal/settings"
)

// Failure est un dépôt associé dont le dernier passage a échoué.
type Failure struct {
	// Name est le nom du dépôt à montrer ; vide s'il n'y en a qu'un d'associé.
	Name string
	settings.Status
}

// AlertText détaille les dépôts en échec [failures] : ce qui a
// échoué, depuis quand, et quoi faire. [ownKey] dit si Notium BG a sa propre
// clé SSH.
func AlertText(l Lang, failures []Failure, loc *time.Location, ownKey bool) string {
	var lines, hints []string
	for _, f := range failures {
		text := l.T("Le dernier passage du service a échoué ", "The last run of the service failed ")
		if f.Name != "" {
			text = fmt.Sprintf(l.T("Dépôt « %s » : le dernier passage a échoué ", "Repository “%s”: the last run failed "), f.Name)
		}
		text += Ago(l, f.Checked, loc) + l.T(" : ", ": ") + l.service(f.Error)
		if f.Failures > 1 && !f.FailingSince.IsZero() {
			text += fmt.Sprintf(l.T("\n%d passages en échec à la suite, depuis %s.", "\n%d failed runs in a row, since %s."), f.Failures, since(l, f.FailingSince, loc))
		}
		lines = append(lines, text)
		if h := hint(l, f.Error, ownKey); h != "" && !slices.Contains(hints, h) {
			hints = append(hints, h)
		}
	}
	end := l.T("Le service réessaie à chaque passage.", "The service retries on every run.")
	if failures[0].Name != "" {
		end = l.T("Les autres dépôts ne sont pas touchés. ", "The other repositories are not affected. ") + end
	}
	return strings.Join(append(append(lines, hints...), end), "\n")
}

func addKeyHint(l Lang) string {
	return l.T("La clé SSH de Notium BG doit avoir accès au dépôt : ajoutez-la au compte qui héberge vos notes. "+
		"Si elle est déjà sur un autre compte GitHub, invitez ce compte sur le dépôt, avec le droit d'écriture, et acceptez l'invitation. "+
		"La clé est montrée quand on ajoute un dépôt.",
		"The SSH key of Notium BG must have access to the repository: add it to the account that hosts your notes. "+
			"If it is already on another GitHub account, invite that account to the repository, with write access, and accept the invitation. "+
			"The key is shown when you add a repository.")
}

func keyRefused(failure string) bool {
	return strings.Contains(failure, "(clé SSH refusée") || strings.Contains(failure, "(accès au dépôt refusé")
}

// hint rend un conseil pour l'erreur [failure], selon la cause reconnue
// par gitrepo : [failure] est le texte d'origine, en français.
func hint(l Lang, failure string, ownKey bool) string {
	switch {
	case ownKey && keyRefused(failure):
		return addKeyHint(l)
	case keyRefused(failure):
		return l.T("Le service n'a pas pu utiliser de clé SSH acceptée par le dépôt. La clé de l'agent du trousseau "+
			"n'est pas toujours prête pour lui (juste après l'ouverture de session) : une clé dédiée sans "+
			"phrase de passe, déclarée dans ~/.ssh/config, évite ce problème.",
			"The service could not use an SSH key accepted by the repository. The key of the keyring agent "+
				"is not always ready for it (right after you log in): a dedicated key without a passphrase, "+
				"declared in ~/.ssh/config, avoids this problem.")
	case strings.Contains(failure, "(hôte SSH non reconnu"):
		return l.T("Connectez-vous une fois au serveur avec ssh pour l'ajouter à ~/.ssh/known_hosts.", "Connect to the server once with ssh to add it to ~/.ssh/known_hosts.")
	case ownKey && strings.Contains(failure, "(dépôt introuvable"):
		// GitHub répond « introuvable » pour un dépôt privé que la clé n'ouvre pas.
		return l.T("Vérifiez l'adresse du dépôt. ", "Check the address of the repository. ") + addKeyHint(l)
	case strings.Contains(failure, "(dépôt introuvable"):
		return l.T("Vérifiez l'adresse du dépôt, et que la clé SSH y a accès.", "Check the address of the repository, and that the SSH key has access to it.")
	case strings.Contains(failure, "(serveur injoignable"):
		return l.T("Vérifiez la connexion au réseau.", "Check the network connection.")
	case strings.Contains(failure, "(identifiants demandés"):
		return l.T("Utilisez l'adresse SSH du dépôt (git@…), pas son adresse HTTPS.", "Use the SSH address of the repository (git@…), not its HTTPS address.")
	}
	return ""
}

// gitCause trouve la cause reconnue par gitrepo : « git clone : code 128
// (dépôt introuvable) ».
var gitCause = regexp.MustCompile(`code \d+ \(([^)]+)\)`)

// failureTitle résume l'échec en quelques mots : « Dépôt « travail »
// introuvable ».
func failureTitle(l Lang, f Failure) string {
	cause := ""
	if m := gitCause.FindStringSubmatch(f.Error); m != nil {
		cause = m[1]
	}
	repo := l.T("Dépôt", "Repository")
	if f.Name != "" {
		repo += fmt.Sprintf(l.T(" « %s »", " “%s”"), f.Name)
	}
	switch {
	case cause == "dépôt introuvable":
		return repo + l.T(" introuvable", " not found")
	case cause == "" && f.Name == "":
		return l.T("Le dernier passage a échoué", "The last run failed")
	case cause == "":
		return repo + l.T(" en échec", " failed")
	case f.Name == "":
		return capitalize(l.service(cause))
	}
	return repo + l.T(" : ", ": ") + l.service(cause)
}

// failureText dit depuis quand le passage échoue et quoi faire, en bref ;
// [AlertText] donne tout, avec la réponse de git.
func failureText(l Lang, f Failure, loc *time.Location, ownKey bool) string {
	text := l.T("En échec ", "Failed ") + Ago(l, f.Checked, loc) + ". "
	if f.Failures > 1 && !f.FailingSince.IsZero() {
		text = fmt.Sprintf(l.T("%d passages en échec depuis %s. ", "%d failed runs since %s. "), f.Failures, since(l, f.FailingSince, loc))
	}
	switch {
	case ownKey && keyRefused(f.Error):
		return text + l.T("Ajoutez la clé SSH de Notium BG au compte qui héberge vos notes.", "Add the SSH key of Notium BG to the account that hosts your notes.")
	case ownKey && strings.Contains(f.Error, "(dépôt introuvable"):
		return text + l.T("Vérifiez l'adresse du dépôt, et que la clé SSH de Notium BG y a accès.",
			"Check the address of the repository, and that the SSH key of Notium BG has access to it.")
	}
	if h := hint(l, f.Error, ownKey); h != "" {
		return text + h
	}
	return text + capitalize(l.service(f.Error))
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}
