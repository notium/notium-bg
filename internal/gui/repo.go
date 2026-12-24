package gui

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/settings"
)

// repoPanel est la page « Espaces des notes ».
type repoPanel struct {
	add  *widget.Button
	info *widget.Label
	rows []*repoRow
	box  *fyne.Container
	card *fyne.Container
}

// repoRow est la ligne d'un espace relié ; account est le compte GitHub qui a
// servi à le relier, ou "".
type repoRow struct {
	url, account string
	dot          *canvas.Circle
	name         string
	sync         *widget.Label
	reconnect    *widget.Button
	dissolve     *widget.Button
	// side est remise en page quand son texte ou ses boutons changent.
	side, content *fyne.Container
}

func (v *View) newRepoPanel() {
	p := &repoPanel{info: widget.NewLabel(""), box: container.New(&columnLayout{})}
	p.info.Wrapping = fyne.TextWrapWord
	p.add = widget.NewButtonWithIcon(v.lang.T("Ajouter un espace…", "Add a space…"), theme.ContentAddIcon(), v.startSetup)
	p.add.Importance = widget.HighImportance
	p.card = newCard(p.box)
	p.card.Hide()
	v.repos = p
}

func (v *View) reposContent() fyne.CanvasObject {
	p := v.repos
	return v.newPage(v.lang.T("Espaces des notes", "Note spaces"), p.add, container.NewVScroll(container.New(&columnLayout{}, p.info, p.card)))
}

func (v *View) newRepoRow(url, account string) *repoRow {
	r := &repoRow{url: url, account: account, name: repos.Name(url, v.associated), dot: newDot(), sync: newCaption("")}
	r.reconnect = primary(v.reconnectLabel(url), nil, func() { v.Reconnect(url) })
	r.reconnect.Hide()
	r.dissolve = widget.NewButton(v.lang.T("Dissocier", "Unlink"), func() { v.askDissociate(url) })
	r.side = container.NewHBox(container.NewCenter(r.sync), container.NewCenter(r.reconnect), container.NewCenter(r.dissolve))
	r.content = container.NewBorder(nil, nil, dotBox(r.dot), r.side,
		v.spaceTexts(url, account))
	return r
}

// setRepos montre une ligne par espace relié.
func (p *repoPanel) setRepos(v *View) {
	urls := v.associated
	if slices.EqualFunc(p.rows, urls, func(r *repoRow, url string) bool { return r.url == url && r.account == v.accounts[url] }) {
		return
	}
	p.rows, p.box.Objects = nil, nil
	for _, url := range urls {
		r := v.newRepoRow(url, v.accounts[url])
		if len(p.rows) > 0 {
			p.box.Add(widget.NewSeparator())
		}
		p.rows = append(p.rows, r)
		p.box.Add(r.content)
	}
	p.box.Refresh()
	setVisible(p.card, len(urls) > 0)
}

func (p *repoPanel) setInfo(text string) {
	p.info.SetText(text)
	if text == "" {
		p.info.Hide()
	} else {
		p.info.Show()
	}
}

// refreshRepos relit les réglages et l'état du service pour chaque dépôt.
func (v *View) refreshRepos() {
	s, err := settings.Read(v.paths.Settings)
	v.settingsErr = err
	if err != nil {
		v.repos.setInfo(v.lang.T("Réglages illisibles : ", "Unreadable settings: ") + err.Error())
		return
	}
	v.setLanguage(v.languageFor(s))
	p, l := v.repos, v.lang
	v.associated, v.accounts, v.failures, v.synced, v.unsynced, v.emptySpaces = s.Repos, s.GitHub, nil, time.Time{}, false, 0
	v.refreshCalm(s)
	v.refreshUpdate(s)
	p.setRepos(v)
	for _, r := range p.rows {
		status := v.statusOf(r.url)
		text := syncText(l, r.url, status, v.loc)
		lost := false
		r.sync.Importance = widget.LowImportance
		state := widget.SuccessImportance
		if status.Repo != r.url || status.Synced.IsZero() {
			v.unsynced, state = true, widget.LowImportance
		} else {
			v.synced = oldest(v.synced, status.Synced)
		}
		if status.Empty && status.Error == "" && status.Repo == r.url {
			v.emptySpaces++
			r.sync.Importance, state = widget.WarningImportance, widget.WarningImportance
			text = l.T("En attente de la première note", "Waiting for the first note")
		}
		if status.Error != "" && status.Repo == r.url {
			r.sync.Importance, state = widget.DangerImportance, widget.DangerImportance
			f := Failure{Status: status, URL: r.url, Account: s.GitHub[r.url], OwnKey: v.keyOf(r.url).Config() != ""}
			if len(s.Repos) > 1 {
				f.Name = repos.Name(r.url, s.Repos)
			}
			v.failures = append(v.failures, f)
			if lost = f.reconnectable(); lost {
				text = l.T("Accès perdu", "Access lost")
			}
		}
		setDot(r.dot, state)
		if r.sync.Text != text || r.reconnect.Visible() != lost {
			r.sync.SetText(text)
			setVisible(r.reconnect, lost)
			r.side.Refresh()
			r.content.Refresh()
		}
	}
	leftovers, _ := repos.Orphans(v.paths.State, s.Repos)
	v.leftovers = ""
	switch {
	case len(leftovers) > 0 && v.running: // Le service n'a pas encore vu la dissociation.
		v.leftovers = l.T("Dissociation en cours : le service supprime sa copie des notes et l'état des transcriptions.",
			"Unlinking: the service is deleting its copy of the notes and the transcription status.")
	case len(leftovers) > 0:
		v.leftovers = l.T("Dissocié. La copie des notes et l'état des transcriptions seront supprimés au démarrage du service.",
			"Unlinked. The copy of the notes and the transcription status will be deleted when the service starts.")
	}
	switch {
	case v.leftovers != "":
		p.setInfo(v.leftovers)
	case len(s.Repos) == 0:
		p.setInfo(l.T("Aucun espace relié. Ajoutez celui de vos notes, le même que dans Notium.",
			"No space linked. Add the one of your notes, the same as in Notium."))
	default:
		p.setInfo("")
	}
}

// statusOf rend l'état du service pour l'espace [url]. Un échec d'avant le
// rétablissement de l'accès ne compte plus : le service n'a pas encore réessayé.
func (v *View) statusOf(url string) settings.Status {
	status, _ := settings.ReadStatus(repos.DirOf(v.paths.State, url).Status())
	if status.Error == "" {
		return status
	}
	if key, err := os.Stat(v.keyOf(url).Path); err == nil && key.ModTime().After(status.Checked) {
		status.Error, status.Failures, status.Checked = "", 0, time.Time{}
	}
	return status
}

// syncText résume l'état du dépôt [repo] ; « Détails », sur la page d'accueil, donne la cause d'un échec.
func syncText(l Lang, repo string, s settings.Status, loc *time.Location) string {
	switch {
	case s.Repo != repo || s.Checked.IsZero():
		return l.T("En attente du service", "Waiting for the service")
	case s.Error != "" && !s.Synced.IsZero():
		return l.T("En échec ", "Failed ") + Ago(l, s.Checked, loc) + l.T(", synchronisé ", ", synced ") + Ago(l, s.Synced, loc)
	case s.Error != "":
		return l.T("En échec ", "Failed ") + Ago(l, s.Checked, loc) + l.T(", jamais synchronisé", ", never synced")
	case !s.Synced.IsZero():
		return l.T("Synchronisé ", "Synced ") + Ago(l, s.Synced, loc)
	}
	return ""
}

// Dissociate retire le dépôt [url] des réglages, le seul endroit où il est
// enregistré : le service arrête aussitôt son travail en cours sur ce dépôt,
// puis supprime son clone et l'état de ses transcriptions. Les notes et les
// transcriptions déjà envoyées restent dans le dépôt ; les autres dépôts et
// les autres réglages sont gardés.
//
// La clé propre à cet espace est supprimée du poste aussitôt ; la clé commune et
// celles des autres espaces restent.
func (v *View) Dissociate(url string) error {
	err := v.saveSettings(v.lang, func(s *settings.Settings) {
		s.Repos = slices.DeleteFunc(s.Repos, func(u string) bool { return u == url })
	})
	if err != nil {
		return err
	}
	return v.keyOf(url).Remove()
}

// saveSettings change les réglages avec [change], qui garde le reste. Des
// réglages illisibles ne sont pas remplacés : les autres espaces y sont
// peut-être encore.
func (v *View) saveSettings(l Lang, change func(*settings.Settings)) error {
	s, err := settings.Read(v.paths.Settings)
	if err != nil {
		return errors.New(l.T("réglages illisibles (", "unreadable settings (") + v.paths.Settings + l.T(") : ", "): ") + err.Error())
	}
	change(&s)
	return settings.Write(v.paths.Settings, s)
}

// githubKeysURL est la page de GitHub où ajouter une clé SSH.
const githubKeysURL = "https://github.com/settings/ssh/new"

// keyButtons copie la clé publique et ouvre la page où l'ajouter.
func (v *View) keyButtons() fyne.CanvasObject {
	l := v.lang
	var copyKey *widget.Button
	copyKey = widget.NewButtonWithIcon(l.T("Copier la clé", "Copy key"), theme.ContentCopyIcon(), func() {
		v.app.Clipboard().SetContent(v.PublicKey)
		copyKey.SetText(l.T("Clé copiée", "Key copied"))
	})
	open := widget.NewButtonWithIcon(l.T("Ouvrir GitHub", "Open GitHub"), linkResource(), func() {
		v.open(githubKeysURL)
	})
	return container.NewHBox(copyKey, open)
}

func (v *View) askDissociate(url string) {
	if v.Window == nil {
		return
	}
	name, l := repos.Name(url, v.associated), v.lang
	dialog.ShowConfirm(fmt.Sprintf(l.T("Dissocier « %s »", "Unlink “%s”"), name),
		v.Name+l.T(" cessera de transcrire les notes de cet espace, et supprimera sa copie et l'état de ses transcriptions.\nVos notes et les transcriptions déjà ajoutées restent en ligne.",
			" will stop transcribing the notes of this space, and will delete its copy and its transcription status.\nYour notes and the transcriptions already added stay online."),
		func(ok bool) {
			if !ok {
				return
			}
			v.unlink(url)
		}, v.Window)
}

// unlink dissocie l'espace [url], puis dit où retirer sa clé s'il en avait une.
func (v *View) unlink(url string) {
	name, account, ownKey := repos.Name(url, v.associated), v.accounts[url], v.keyOf(url).Config() != ""
	err := v.Dissociate(url)
	v.Refresh()
	switch {
	case err != nil && v.Window != nil:
		dialog.ShowError(err, v.Window)
	case err == nil && (ownKey || account != ""):
		v.showUnlinked(url, name, account)
	}
}
