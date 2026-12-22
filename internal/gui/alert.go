package gui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/settings"
)

// newAlert prépare le bandeau qui signale un service en échec, en haut de
// la fenêtre (bug signalé le 19/12/2026 : un clonage en échec ne se voyait
// que dans le journal).
func (v *View) newAlert() {
	v.alertText = widget.NewLabel("")
	v.alertText.Wrapping = fyne.TextWrapWord
	v.alertText.Importance = widget.DangerImportance
	bg := canvas.NewRectangle(color.Transparent)
	bg.FillColor = withAlpha(theme.Color(theme.ColorNameError), 0x26)
	bg.CornerRadius = theme.InputRadiusSize()
	icon := widget.NewIcon(theme.NewErrorThemedResource(theme.WarningIcon()))
	v.alert = container.NewStack(bg, container.NewBorder(nil, nil, container.NewCenter(icon), nil, v.alertText))
	v.alert.Hide()
}

func withAlpha(c color.Color, a uint8) color.Color {
	r, g, b, _ := c.RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: a}
}

// refreshAlert montre le bandeau si le dernier passage a échoué pour un
// dépôt associé.
func (v *View) refreshAlert() {
	text := ""
	if len(v.failures) > 0 {
		text = AlertText(v.failures, v.loc, v.PublicKey != "")
	}
	if text == v.alertText.Text {
		return
	}
	v.alertText.SetText(text)
	if text == "" {
		v.alert.Hide()
	} else {
		v.alert.Show()
	}
	// Le texte replié ne connaît sa hauteur qu'une fois sa largeur fixée :
	// deux mises en page pour qu'il ne chevauche pas l'en-tête.
	if v.root != nil {
		v.top.Refresh()
		v.root.Refresh()
	}
}

// Alert rend le texte du bandeau, ou "" s'il est caché.
func (v *View) Alert() string {
	if !v.alert.Visible() {
		return ""
	}
	return v.alertText.Text
}

// Failure est un dépôt associé dont le dernier passage a échoué.
type Failure struct {
	// Name est le nom du dépôt à montrer ; vide s'il n'y en a qu'un d'associé.
	Name string
	settings.Status
}

// AlertText écrit le bandeau pour les dépôts en échec [failures] : ce qui a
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
	end := "Le service réessaie à chaque passage ; le bandeau disparaît dès qu'un passage réussit."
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
