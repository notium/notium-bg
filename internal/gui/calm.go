package gui

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/settings"
)

// calmPanel règle le délai sans modification avant d'écrire dans une note.
type calmPanel struct {
	choice *widget.Select
	fixed  *widget.Label
	// saved est le délai des réglages ; asking dit que la confirmation d'un
	// autre délai est affichée.
	saved  time.Duration
	asking bool
}

func (v *View) newCalmPanel() {
	p := &calmPanel{fixed: widget.NewLabel("")}
	var labels []string
	for _, d := range settings.CalmChoices {
		labels = append(labels, calmLabel(d))
	}
	p.choice = widget.NewSelect(labels, v.chooseCalm)
	p.fixed.Truncation = fyne.TextTruncateEllipsis
	p.fixed.Importance = widget.WarningImportance
	v.calm = p
}

func (v *View) calmContent() fyne.CanvasObject {
	p := v.calm
	title := widget.NewLabelWithStyle("Transcrire une note non modifiée depuis", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	// Une liste déroulante ne réserve pas la place de son choix le plus long.
	size := p.choice.MinSize()
	for _, label := range p.choice.Options {
		size.Width = max(size.Width, widget.NewButtonWithIcon(label, theme.MenuDropDownIcon(), nil).MinSize().Width+theme.Padding())
	}
	choice := container.NewGridWrap(size, p.choice)
	return container.NewBorder(nil, nil, container.NewHBox(title, choice), nil, p.fixed)
}

func calmLabel(d time.Duration) string {
	label := calmText(d)
	if d == settings.DefaultCalm {
		label += " (par défaut)"
	}
	return label
}

// calmText écrit un délai ; seul un délai fixé par NOTIUM_BG_CALM peut ne pas
// tomber sur une minute ronde.
func calmText(d time.Duration) string {
	switch {
	case d%time.Minute != 0:
		return Duration(d)
	case d == time.Minute:
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", int(d.Minutes()))
}

// refreshCalm montre le délai des réglages [s], ou celui qu'impose
// NOTIUM_BG_CALM au service.
func (v *View) refreshCalm(s settings.Settings, status settings.Status) {
	p := v.calm
	p.saved = s.Calm()
	if !p.asking {
		p.show(p.saved)
	}
	if status.FixedCalm > 0 && v.running {
		p.fixed.SetText("Fixé à " + calmText(status.FixedCalm) + " par NOTIUM_BG_CALM")
		p.choice.Disable()
	} else {
		p.fixed.SetText("")
		p.choice.Enable()
	}
}

func (p *calmPanel) show(d time.Duration) {
	if label := calmLabel(d); p.choice.Selected != label {
		p.choice.SetSelected(label)
	}
}

// chooseCalm enregistre le délai choisi. Une minute augmente le risque de
// conflit : elle demande une confirmation.
func (v *View) chooseCalm(label string) {
	p := v.calm
	for _, d := range settings.CalmChoices {
		if calmLabel(d) != label || d == p.saved {
			continue
		}
		if d > time.Minute {
			v.saveCalm(d)
			return
		}
		if v.Window == nil {
			p.show(p.saved)
			return
		}
		p.asking = true
		v.confirmCalm(func(ok bool) {
			p.asking = false
			if ok {
				v.saveCalm(d)
			} else {
				p.show(p.saved)
			}
		})
		return
	}
}

func (v *View) saveCalm(d time.Duration) {
	p := v.calm
	// Des réglages illisibles ne sont pas remplacés : le dépôt associé y est
	// peut-être encore.
	s, err := settings.Read(v.paths.Settings)
	if err == nil {
		s.CalmMinutes = int(d.Minutes())
		err = settings.Write(v.paths.Settings, s)
	}
	if err != nil {
		p.show(p.saved)
		if v.Window != nil {
			dialog.ShowError(err, v.Window)
		}
		return
	}
	p.saved = d
}

// askCalm demande de confirmer le délai d'une minute.
func (v *View) askCalm(done func(ok bool)) {
	text := widget.NewLabel("Avec un délai aussi court, " + v.Name + " peut écrire dans une note que vous êtes encore en train de modifier sur un autre appareil. " +
		"Le risque de conflit entre les deux versions de la note augmente.\n\nUtiliser quand même 1 minute ?")
	text.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm("Risque accru de conflit", "Utiliser 1 minute", "Annuler", text, done, v.Window)
	d.Resize(fyne.NewSize(480, 260))
	d.Show()
}
