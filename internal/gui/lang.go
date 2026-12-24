package gui

import (
	"encoding/json"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	fynelang "fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/settings"
)

// Lang est la langue de la fenêtre. Chaque texte est écrit à l'endroit où il
// sert, dans les deux langues, par [Lang.T] : aucune traduction ne peut
// manquer. Ceux du service, en français dans l'état des tâches, passent par
// [Lang.service].
type Lang string

const (
	French  Lang = settings.French
	English Lang = settings.English
)

// languages sont les langues proposées, chacune sous son propre nom.
var languages = []struct {
	lang Lang
	name string
}{{French, "Français"}, {English, "English"}}

// T rend le texte dans la langue [l].
func (l Lang) T(fr, en string) string {
	if l == English {
		return en
	}
	return fr
}

func (l Lang) name() string {
	for _, c := range languages {
		if c.lang == l {
			return c.name
		}
	}
	return ""
}

// plural rend la forme qui convient au nombre [n] : en français, zéro est au
// singulier.
func (l Lang) plural(n int, one, many string) string {
	if n == 1 || n == 0 && l == French {
		return one
	}
	return many
}

// systemLanguage rend la langue du système ; remplacée dans les tests.
var systemLanguage = func() Lang { return languageOf(fynelang.SystemLocale().String()) }

// languageOf rend la langue de la fenêtre pour le réglage [locale] du système
// (« fr-CA ») : le français s'il est en français, l'anglais pour toute autre
// langue.
func languageOf(locale string) Lang {
	if base, _, _ := strings.Cut(strings.ToLower(locale), "-"); base == "fr" {
		return French
	}
	return English
}

// languageFor rend la langue choisie dans les réglages [s], sinon celle du
// système.
func (v *View) languageFor(s settings.Settings) Lang {
	switch s.Language {
	case settings.French, settings.English:
		return Lang(s.Language)
	}
	return v.system
}

// setLanguage passe la fenêtre dans la langue [l], sans la fermer : les pages
// sont reconstruites et la page ouverte le reste.
func (v *View) setLanguage(l Lang) {
	if l == v.lang {
		return
	}
	v.lang = l
	translateFyne(l)
	v.build()
}

// fyneTexts sont les textes que Fyne écrit lui-même dans la fenêtre : boutons
// des boîtes de dialogue et menu d'un champ de saisie.
var fyneTexts = map[Lang]map[string]string{
	French: {
		"(Select one)": "(Choisir)", "Cancel": "Annuler", "Confirm": "Confirmer", "Copy": "Copier", "Cut": "Couper", "Error": "Erreur", "No": "Non", "OK": "OK",
		"Paste": "Coller", "Quit": "Quitter", "Redo": "Rétablir", "Select all": "Tout sélectionner", "Undo": "Annuler", "Yes": "Oui",
	},
	English: {
		"(Select one)": "(Select one)", "Cancel": "Cancel", "Confirm": "Confirm", "Copy": "Copy", "Cut": "Cut", "Error": "Error", "No": "No", "OK": "OK",
		"Paste": "Paste", "Quit": "Quit", "Redo": "Redo", "Select all": "Select all", "Undo": "Undo", "Yes": "Yes",
	},
}

// translateFyne met les textes de Fyne dans la langue [l]. Fyne suit toujours
// la langue du système : ce sont ses textes pour cette langue-là qui sont
// remplacés.
func translateFyne(l Lang) {
	data, err := json.Marshal(fyneTexts[l])
	if err == nil {
		err = fynelang.AddTranslationsForLocale(data, fyne.Locale(fynelang.SystemLocale().LanguageString()))
	}
	if err != nil {
		fyne.LogError("Textes de Fyne non traduits", err)
	}
}

func (v *View) newLanguageChoice() {
	var names []string
	for _, c := range languages {
		names = append(names, c.name)
	}
	v.language = widget.NewSelect(names, v.chooseLanguage)
	v.language.Selected = v.lang.name()
}

func (v *View) languageContent() fyne.CanvasObject {
	return newSetting(v.lang.T("Langue", "Language"),
		v.lang.T("Sans choix de votre part, la fenêtre suit la langue du système.", "Until you choose one, the window follows the system language."),
		container.NewGridWrap(selectSize(v.language), v.language))
}

// chooseLanguage enregistre la langue nommée [name] et l'applique aussitôt.
func (v *View) chooseLanguage(name string) {
	for _, c := range languages {
		if c.name != name {
			continue
		}
		// Des réglages illisibles ne sont pas remplacés : les dépôts associés y
		// sont peut-être encore.
		s, err := settings.Read(v.paths.Settings)
		if err == nil {
			s.Language = string(c.lang)
			err = settings.Write(v.paths.Settings, s)
		}
		if err != nil {
			v.language.Selected = v.lang.name()
			v.language.Refresh()
			if v.Window != nil {
				dialog.ShowError(err, v.Window)
			}
			return
		}
		v.Refresh()
	}
}
