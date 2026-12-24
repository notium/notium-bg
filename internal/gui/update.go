package gui

import (
	"context"
	"fmt"
	"image/color"
	"net/url"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/updates"
)

// releasesPage est ouverte quand la vérification échoue : notium.org est
// peut-être en panne. Les liens sont dans le code, jamais dans le fichier lu.
const releasesPage = "https://github.com/notium/notium-bg/releases/latest"

// updatePanel annonce les nouvelles versions, en bas de la page d'accueil.
type updatePanel struct {
	// notice est un lien plutôt qu'un bouton, dont Fyne met toujours le texte
	// en gras.
	notice *widget.Hyperlink
	// icon suit notice et ouvre la même page.
	icon   *linkIcon
	choice *widget.Check
	// page est ouverte par notice.
	page string
}

func (v *View) newUpdatePanel() {
	p := &updatePanel{}
	p.notice = widget.NewHyperlink("", nil)
	open := func() {
		if page, err := url.Parse(p.page); err == nil {
			_ = v.app.OpenURL(page)
		}
	}
	p.notice.OnTapped = open
	p.icon = newLinkIcon(open)
	p.show(false)
	p.choice = widget.NewCheck(v.lang.T("Activé", "On"), nil)
	p.choice.Checked = true
	p.choice.OnChanged = v.chooseUpdates
	v.update = p
}

// show montre ou cache l'annonce et son icône.
func (p *updatePanel) show(visible bool) {
	setVisible(p.notice, visible)
	setVisible(p.icon, visible)
}

// noticeContent est l'annonce, centrée et de la couleur du texte courant.
func (v *View) noticeContent() fyne.CanvasObject {
	// Le lien a déjà une marge autour de son texte : l'icône s'en rapproche.
	row := container.New(layout.NewCustomPaddedHBoxLayout(-theme.Padding()), v.update.notice, container.NewCenter(v.update.icon))
	return container.NewCenter(container.NewThemeOverride(row, plainLinks{Theme()}))
}

// plainLinks est le thème de la fenêtre, avec les liens de la couleur du texte.
type plainLinks struct{ fyne.Theme }

func (p plainLinks) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	if name == theme.ColorNameHyperlink {
		name = theme.ColorNameForeground
	}
	return p.Theme.Color(name, variant)
}

func (v *View) updateContent() fyne.CanvasObject {
	return newSetting(v.lang.T("Vérifier les nouvelles versions", "Check for new versions"),
		fmt.Sprintf(v.lang.T("Une fois par jour, %s consulte notium.org. Aucune donnée sur vous ou vos notes n'est envoyée.",
			"Once a day, %s checks notium.org. No data about you or your notes is sent."), v.Name),
		container.NewCenter(v.update.choice))
}

func (v *View) updateFile() string { return filepath.Join(v.paths.State, "versions.json") }

// refreshUpdate affiche l'annonce et, une fois par jour, vérifie. Une version
// qui n'est pas publiée ([View.Installed] vide ou « …-essai.4 ») ne vérifie
// rien.
func (v *View) refreshUpdate(s settings.Settings) {
	p, l := v.update, v.lang
	if p.choice.Checked == s.NoUpdateCheck {
		p.choice.Checked = !s.NoUpdateCheck
		p.choice.Refresh()
	}
	installed, published := updates.Parse(v.Installed)
	if !published || s.NoUpdateCheck {
		p.show(false)
		return
	}
	if v.updates == nil {
		state := updates.Read(v.updateFile())
		v.updates = &state
	}
	text := ""
	if newer, available, failing := v.updates.Notice(installed); available {
		text, p.page = fmt.Sprintf(l.T("Version %s disponible", "Version %s available"), newer), l.T("https://notium.org/", "https://notium.org/en/")
	} else if failing {
		text, p.page = l.T("Vérification des mises à jour impossible", "Unable to check for updates"), releasesPage
	}
	if p.notice.Text != text {
		p.notice.SetText(text)
	}
	p.show(text != "")
	if !v.updating && v.updates.Due(now()) {
		v.checkUpdates()
	}
}

func (v *View) checkUpdates() {
	v.updating = true
	at := now()
	go func() {
		latest, err := v.latest(context.Background())
		v.do(func() {
			v.updating = false
			// Réglage désactivé pendant la requête : ne rien garder.
			s, readErr := settings.Read(v.paths.Settings)
			if readErr != nil || s.NoUpdateCheck || v.updates == nil {
				return
			}
			// Gardé en mémoire même si le fichier ne peut pas être écrit : pas de
			// nouvel essai avant le lendemain.
			state := v.updates.After(at, latest, err)
			v.updates = &state
			_ = updates.Write(v.updateFile(), state)
			v.refreshUpdate(s)
		})
	}()
}

// chooseUpdates enregistre le réglage. Désactiver oublie aussi ce que les
// vérifications ont gardé.
func (v *View) chooseUpdates(on bool) {
	// Des réglages illisibles ne sont pas remplacés : les dépôts associés y
	// sont peut-être encore.
	s, err := settings.Read(v.paths.Settings)
	if err == nil {
		s.NoUpdateCheck = !on
		err = settings.Write(v.paths.Settings, s)
	}
	if err != nil {
		v.update.choice.Checked = !on
		v.update.choice.Refresh()
		if v.Window != nil {
			dialog.ShowError(err, v.Window)
		}
		return
	}
	if !on {
		v.updates = nil
		_ = updates.Forget(v.updateFile())
	}
	v.refreshUpdate(s)
}
