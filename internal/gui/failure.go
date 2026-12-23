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
func AlertText(failures []Failure, loc *time.Location, ownKey bool) string {
	var lines, hints []string
	for _, f := range failures {
		text := "Le dernier passage du service a échoué "
		if f.Name != "" {
			text = "Dépôt « " + f.Name + " » : le dernier passage a échoué "
		}
		text += Ago(f.Checked, loc) + " : " + f.Error
		if f.Failures > 1 && !f.FailingSince.IsZero() {
			text += fmt.Sprintf("\n%d passages en échec à la suite, depuis %s.", f.Failures, strings.TrimPrefix(Ago(f.FailingSince, loc), "à "))
		}
		lines = append(lines, text)
		if h := hint(f.Error, ownKey); h != "" && !slices.Contains(hints, h) {
			hints = append(hints, h)
		}
	}
	end := "Le service réessaie à chaque passage."
	if failures[0].Name != "" {
		end = "Les autres dépôts ne sont pas touchés. Le service réessaie à chaque passage."
	}
	return strings.Join(append(append(lines, hints...), end), "\n")
}

const addKeyHint = "La clé SSH de Notium BG doit avoir accès au dépôt : ajoutez-la au compte qui héberge vos notes. " +
	"Si elle est déjà sur un autre compte GitHub, invitez ce compte sur le dépôt, avec le droit d'écriture, et acceptez l'invitation. " +
	"La clé est montrée quand on ajoute un dépôt."

func keyRefused(failure string) bool {
	return strings.Contains(failure, "(clé SSH refusée") || strings.Contains(failure, "(accès au dépôt refusé")
}

// hint rend un conseil pour l'erreur [failure], selon la cause reconnue
// par gitrepo.
func hint(failure string, ownKey bool) string {
	switch {
	case ownKey && keyRefused(failure):
		return addKeyHint
	case keyRefused(failure):
		return "Le service n'a pas pu utiliser de clé SSH acceptée par le dépôt. La clé de l'agent du trousseau " +
			"n'est pas toujours prête pour lui (juste après l'ouverture de session) : une clé dédiée sans " +
			"phrase de passe, déclarée dans ~/.ssh/config, évite ce problème."
	case strings.Contains(failure, "(hôte SSH non reconnu"):
		return "Connectez-vous une fois au serveur avec ssh pour l'ajouter à ~/.ssh/known_hosts."
	case ownKey && strings.Contains(failure, "(dépôt introuvable"):
		// GitHub répond « introuvable » pour un dépôt privé que la clé n'ouvre pas.
		return "Vérifiez l'adresse du dépôt. " + addKeyHint
	case strings.Contains(failure, "(dépôt introuvable"):
		return "Vérifiez l'adresse du dépôt, et que la clé SSH y a accès."
	case strings.Contains(failure, "(serveur injoignable"):
		return "Vérifiez la connexion au réseau."
	case strings.Contains(failure, "(identifiants demandés"):
		return "Utilisez l'adresse SSH du dépôt (git@…), pas son adresse HTTPS."
	}
	return ""
}

// gitCause trouve la cause reconnue par gitrepo : « git clone : code 128
// (dépôt introuvable) ».
var gitCause = regexp.MustCompile(`code \d+ \(([^)]+)\)`)

// failureTitle résume l'échec en quelques mots : « Dépôt « travail »
// introuvable ».
func failureTitle(f Failure) string {
	cause := ""
	if m := gitCause.FindStringSubmatch(f.Error); m != nil {
		cause = m[1]
	}
	repo := "Dépôt"
	if f.Name != "" {
		repo += " « " + f.Name + " »"
	}
	switch {
	case cause == "dépôt introuvable":
		return repo + " introuvable"
	case cause == "" && f.Name == "":
		return "Le dernier passage a échoué"
	case cause == "":
		return repo + " en échec"
	case f.Name == "":
		return capitalize(cause)
	}
	return repo + " : " + cause
}

// failureText dit depuis quand le passage échoue et quoi faire, en bref ;
// [AlertText] donne tout, avec la réponse de git.
func failureText(f Failure, loc *time.Location, ownKey bool) string {
	text := "En échec " + Ago(f.Checked, loc) + ". "
	if f.Failures > 1 && !f.FailingSince.IsZero() {
		text = fmt.Sprintf("%d passages en échec depuis %s. ", f.Failures, strings.TrimPrefix(Ago(f.FailingSince, loc), "à "))
	}
	switch {
	case ownKey && keyRefused(f.Error):
		return text + "Ajoutez la clé SSH de Notium BG au compte qui héberge vos notes."
	case ownKey && strings.Contains(f.Error, "(dépôt introuvable"):
		return text + "Vérifiez l'adresse du dépôt, et que la clé SSH de Notium BG y a accès."
	}
	if h := hint(f.Error, ownKey); h != "" {
		return text + h
	}
	return text + capitalize(f.Error)
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}
