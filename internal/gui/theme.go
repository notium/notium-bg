package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// darkTheme est le thème de Fyne, toujours en version sombre : sans lui, la
// fenêtre suit le réglage de Windows et passe sur fond blanc.
type darkTheme struct{ fyne.Theme }

// Theme rend le thème de Notium BG, sombre quel que soit le réglage du
// système, comme Notium.
func Theme() fyne.Theme { return darkTheme{theme.DefaultTheme()} }

// darkColors remplace des couleurs du thème sombre de Fyne : des teintes plus
// douces, et des textes secondaires assez clairs pour rester lisibles.
var darkColors = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameDisabled:          color.NRGBA{R: 0x9e, G: 0x9e, B: 0xa6, A: 0xff}, // textes secondaires
	theme.ColorNameError:             color.NRGBA{R: 0xff, G: 0x6b, B: 0x60, A: 0xff},
	theme.ColorNameWarning:           color.NRGBA{R: 0xff, G: 0xb7, B: 0x4d, A: 0xff},
	theme.ColorNameSuccess:           color.NRGBA{R: 0x5f, G: 0xd0, B: 0x68, A: 0xff},
	theme.ColorNameHyperlink:         color.NRGBA{R: 0x6f, G: 0xa0, B: 0xff, A: 0xff},
	theme.ColorNameInputBorder:       color.NRGBA{R: 0x80, G: 0x80, B: 0x8a, A: 0xff}, // cases à cocher
	theme.ColorNameSeparator:         color.NRGBA{R: 0x30, G: 0x30, B: 0x36, A: 0xff},
	theme.ColorNameOverlayBackground: color.NRGBA{R: 0x21, G: 0x21, B: 0x24, A: 0xff},
}

// Color ignore la variante demandée par le système.
func (t darkTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	if c, ok := darkColors[name]; ok {
		return c
	}
	return t.Theme.Color(name, theme.VariantDark)
}

// sizeNameCode est la taille du code à saisir sur GitHub, propre à Notium BG.
const sizeNameCode fyne.ThemeSizeName = "notium-bg-code"

// Size agrandit un peu les petits textes et ajoute la taille du code.
func (t darkTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameCaptionText:
		return 12
	case sizeNameCode:
		return 36
	}
	return t.Theme.Size(name)
}
