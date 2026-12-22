package gui

import (
	"fmt"
	"image/color"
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

// refreshAlert montre le bandeau si le dernier passage du service a échoué.
func (v *View) refreshAlert() {
	text := ""
	if v.failure != "" {
		text = AlertText(v.status, v.failure, v.loc, v.PublicKey != "")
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

// AlertText écrit le bandeau pour l'erreur [failure] du dernier passage de
// [s] : ce qui a échoué, depuis quand, et quoi faire. [ownKey] dit si Notium
// BG a sa propre clé SSH.
func AlertText(s settings.Status, failure string, loc *time.Location, ownKey bool) string {
	text := "Le dernier passage du service a échoué " + Ago(s.Checked, loc) + " : " + failure
	if s.Failures > 1 && !s.FailingSince.IsZero() {
		text += fmt.Sprintf("\n%d passages en échec à la suite, depuis %s.", s.Failures, strings.TrimPrefix(Ago(s.FailingSince, loc), "à "))
	}
	if h := hint(failure, ownKey); h != "" {
		text += "\n" + h
	}
	return text + "\nLe service réessaie à chaque passage ; le bandeau disparaît dès qu'un passage réussit."
}

const addKeyHint = "Ajoutez la clé SSH de Notium BG au compte qui héberge vos notes : elle est montrée quand on associe ou change le dépôt."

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
	case strings.Contains(failure, "(dépôt introuvable"):
		return "Vérifiez l'adresse du dépôt, et que la clé SSH y a accès."
	case strings.Contains(failure, "(serveur injoignable"):
		return "Vérifiez la connexion au réseau."
	case strings.Contains(failure, "(identifiants demandés"):
		return "Utilisez l'adresse SSH du dépôt (git@…), pas son adresse HTTPS."
	}
	return ""
}
