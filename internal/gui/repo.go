package gui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/settings"
)

// CheckTimeout borne la vérification de l'accès à un dépôt.
const CheckTimeout = 30 * time.Second

// repoPanel est la page « Dépôts des notes ».
type repoPanel struct {
	add  *widget.Button
	busy *widget.ProgressBarInfinite
	info *widget.Label
	rows []*repoRow
	box  *fyne.Container
	card *fyne.Container
}

// repoRow est la ligne d'un dépôt associé.
type repoRow struct {
	url      string
	dot      *canvas.Circle
	name     *widget.Label
	sync     *widget.Label
	dissolve *widget.Button
	content  fyne.CanvasObject
}

func (v *View) newRepoPanel() {
	p := &repoPanel{info: widget.NewLabel(""), busy: widget.NewProgressBarInfinite(), box: container.New(&columnLayout{})}
	p.info.Wrapping = fyne.TextWrapWord
	p.add = widget.NewButtonWithIcon(v.lang.T("Ajouter un dépôt…", "Add a repository…"), theme.ContentAddIcon(), v.askRepo)
	p.add.Importance = widget.HighImportance
	p.setBusy(v.checking)
	p.card = newCard(p.box)
	p.card.Hide()
	v.repos = p
}

// setBusy montre que l'accès à un dépôt est en cours de vérification.
func (p *repoPanel) setBusy(busy bool) {
	setVisible(p.busy, busy)
	if busy {
		p.busy.Start()
		p.add.Disable()
	} else {
		p.busy.Stop()
		p.add.Enable()
	}
}

func (v *View) reposContent() fyne.CanvasObject {
	p := v.repos
	return v.newPage(v.lang.T("Dépôts des notes", "Note repositories"), p.add, container.NewVScroll(container.New(&columnLayout{}, p.busy, p.info, p.card)))
}

func (v *View) newRepoRow(url string) *repoRow {
	r := &repoRow{url: url, dot: newDot(), name: widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), sync: newCaption("")}
	r.name.Truncation = fyne.TextTruncateEllipsis
	address := newCaption(url)
	address.TextStyle.Monospace = true
	address.Truncation = fyne.TextTruncateEllipsis
	r.dissolve = widget.NewButton(v.lang.T("Dissocier", "Unlink"), func() { v.askDissociate(url) })
	r.content = container.NewBorder(nil, nil, dotBox(r.dot), container.NewCenter(container.NewHBox(r.sync, r.dissolve)),
		container.New(&columnLayout{spacing: -14}, r.name, address))
	return r
}

// setRepos montre une ligne par dépôt de [urls].
func (p *repoPanel) setRepos(v *View, urls []string) {
	if slices.EqualFunc(p.rows, urls, func(r *repoRow, url string) bool { return r.url == url }) {
		return
	}
	p.rows, p.box.Objects = nil, nil
	for _, url := range urls {
		r := v.newRepoRow(url)
		r.name.SetText(repos.Name(url, urls))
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
	v.associated, v.failures, v.synced, v.unsynced = s.Repos, nil, time.Time{}, false
	v.refreshCalm(s)
	v.refreshUpdate(s)
	p.setRepos(v, s.Repos)
	for _, r := range p.rows {
		status, _ := settings.ReadStatus(repos.DirOf(v.paths.State, r.url).Status())
		r.sync.Importance = widget.LowImportance
		state := widget.SuccessImportance
		if status.Repo != r.url || status.Synced.IsZero() {
			v.unsynced, state = true, widget.LowImportance
		} else {
			v.synced = oldest(v.synced, status.Synced)
		}
		if status.Error != "" && status.Repo == r.url {
			r.sync.Importance, state = widget.DangerImportance, widget.DangerImportance
			f := Failure{Status: status}
			if len(s.Repos) > 1 {
				f.Name = repos.Name(r.url, s.Repos)
			}
			v.failures = append(v.failures, f)
		}
		setDot(r.dot, state)
		r.sync.SetText(syncText(l, r.url, status, v.loc))
	}
	leftovers, _ := repos.Orphans(v.paths.State, s.Repos)
	v.leftovers = ""
	switch {
	case len(leftovers) > 0 && v.running: // Le service n'a pas encore vu la dissociation.
		v.leftovers = l.T("Dissociation en cours : le service supprime son clone et l'état des transcriptions.",
			"Unlinking: the service is deleting its clone and the transcription status.")
	case len(leftovers) > 0:
		v.leftovers = l.T("Dissocié. Le clone et l'état des transcriptions seront supprimés au démarrage du service.",
			"Unlinked. The clone and the transcription status will be deleted when the service starts.")
	}
	switch {
	case v.leftovers != "":
		p.setInfo(v.leftovers)
	case len(s.Repos) == 0:
		p.setInfo(l.T("Aucun dépôt associé. Ajoutez le dépôt de vos notes, le même que dans Notium.",
			"No repository linked. Add the repository of your notes, the same as in Notium."))
	default:
		p.setInfo("")
	}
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

// Associate vérifie l'accès au dépôt [url], puis l'ajoute aux réglages : le
// service le clonera à son prochain passage. Un dépôt déjà associé, même sous
// une autre adresse, est refusé. Les erreurs sont dans la langue [l] : l'appel
// se fait hors du fil de l'interface, où la langue peut changer.
func (v *View) Associate(ctx context.Context, l Lang, url string) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return errors.New(l.T("indiquez l'adresse du dépôt", "enter the address of the repository"))
	}
	if err := v.refuseDuplicate(l, url); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	if err := v.check(ctx, url); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New(l.T("accès au dépôt impossible : le dépôt ne répond pas", "cannot access the repository: it does not respond"))
		}
		failure := gitrepo.Explain(err)
		text := l.T("accès au dépôt impossible : ", "cannot access the repository: ") + l.service(failure)
		if h := hint(l, failure, true); v.PublicKey != "" && h != "" {
			text += "\n\n" + h
		}
		return errors.New(text)
	}
	return v.saveRepos(l, func(urls []string) []string { return append(urls, url) })
}

func (v *View) refuseDuplicate(l Lang, url string) error {
	s, _ := settings.Read(v.paths.Settings)
	for _, u := range s.Repos {
		if repos.Same(u, url) {
			return errors.New(l.T("ce dépôt est déjà dans la liste : ", "this repository is already in the list: ") + u)
		}
	}
	return nil
}

// Dissociate retire le dépôt [url] des réglages, le seul endroit où il est
// enregistré : le service arrête aussitôt son travail en cours sur ce dépôt,
// puis supprime son clone et l'état de ses transcriptions. Les notes et les
// transcriptions déjà envoyées restent dans le dépôt ; les autres dépôts et
// les autres réglages sont gardés.
func (v *View) Dissociate(url string) error {
	return v.saveRepos(v.lang, func(urls []string) []string {
		return slices.DeleteFunc(urls, func(u string) bool { return u == url })
	})
}

// saveRepos change la liste des dépôts et garde les autres réglages. Des
// réglages illisibles ne sont pas remplacés : les autres dépôts y sont
// peut-être encore.
func (v *View) saveRepos(l Lang, change func([]string) []string) error {
	s, err := settings.Read(v.paths.Settings)
	if err != nil {
		return errors.New(l.T("réglages illisibles (", "unreadable settings (") + v.paths.Settings + l.T(") : ", "): ") + err.Error())
	}
	s.Repos = change(s.Repos)
	return settings.Write(v.paths.Settings, s)
}

func (v *View) askRepo() {
	if v.Window == nil {
		return
	}
	l := v.lang
	entry := widget.NewEntry()
	entry.SetPlaceHolder(l.T("git@github.com:moi/mes-notes.git", "git@github.com:me/my-notes.git"))
	text := l.T("Adresse SSH du dépôt, la même que dans Notium.", "SSH address of the repository, the same as in Notium.")
	if v.PublicKey == "" {
		text += l.T(" La clé SSH doit servir sans phrase de passe à saisir.", " The SSH key must work without typing a passphrase.")
	}
	help := widget.NewLabel(text)
	help.Wrapping = fyne.TextWrapWord
	items := []*widget.FormItem{widget.NewFormItem(l.T("Adresse", "Address"), entry), widget.NewFormItem("", help)}
	if v.PublicKey != "" {
		items = append(items, widget.NewFormItem(l.T("Clé SSH", "SSH key"), v.keyContent()))
	}
	d := dialog.NewForm(l.T("Ajouter un dépôt des notes", "Add a note repository"), l.T("Ajouter", "Add"), l.T("Annuler", "Cancel"), items, func(ok bool) {
		if ok {
			v.associateInBackground(entry.Text)
		}
	}, v.Window)
	d.Resize(fyne.NewSize(560, d.MinSize().Height))
	d.Show()
}

// githubKeysURL est la page de GitHub où ajouter une clé SSH.
const githubKeysURL = "https://github.com/settings/ssh/new"

// keyContent montre la clé publique de Notium BG et aide à l'ajouter au
// compte qui héberge les notes.
func (v *View) keyContent() fyne.CanvasObject {
	key := widget.NewLabelWithStyle(v.PublicKey, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	key.Truncation = fyne.TextTruncateEllipsis
	help := widget.NewLabel(v.lang.T("La première fois, copiez cette clé et ajoutez-la à votre compte GitHub, ou à celui qui héberge vos notes. "+
		"Elle ouvre alors tous les dépôts de ce compte. Pour un dépôt d'un autre compte GitHub, invitez-y le vôtre comme collaborateur, avec le droit d'écriture.",
		"The first time, copy this key and add it to your GitHub account, or to the one that hosts your notes. "+
			"It then opens all the repositories of that account. For a repository of another GitHub account, invite yours to it as a collaborator, with write access."))
	help.Wrapping = fyne.TextWrapWord
	return container.NewVBox(key, v.keyButtons(), help)
}

// keyButtons copie la clé publique et ouvre la page où l'ajouter.
func (v *View) keyButtons() fyne.CanvasObject {
	l := v.lang
	var copyKey *widget.Button
	copyKey = widget.NewButtonWithIcon(l.T("Copier la clé", "Copy key"), theme.ContentCopyIcon(), func() {
		v.app.Clipboard().SetContent(v.PublicKey)
		copyKey.SetText(l.T("Clé copiée", "Key copied"))
	})
	open := widget.NewButtonWithIcon(l.T("Ouvrir GitHub", "Open GitHub"), theme.ComputerIcon(), func() {
		if u, err := url.Parse(githubKeysURL); err == nil {
			_ = v.app.OpenURL(u)
		}
	})
	return container.NewHBox(copyKey, open)
}

func (v *View) associateInBackground(address string) {
	l := v.lang
	v.show(pageRepos) // Montre que la vérification avance.
	v.checking = true
	v.repos.setBusy(true)
	go func() {
		err := v.Associate(context.Background(), l, address)
		v.do(func() {
			v.checking = false
			v.repos.setBusy(false)
			if err != nil {
				dialog.ShowError(errors.New(l.T("Ajout impossible : ", "Could not add it: ")+err.Error()), v.Window)
			}
			v.Refresh()
		})
	}()
}

func (v *View) askDissociate(url string) {
	if v.Window == nil {
		return
	}
	name, l := repos.Name(url, v.associated), v.lang
	dialog.ShowConfirm(fmt.Sprintf(l.T("Dissocier « %s »", "Unlink “%s”"), name),
		v.Name+l.T(" cessera de transcrire les notes de ce dépôt, et supprimera son clone et l'état de ses transcriptions.\nLes notes et les transcriptions déjà envoyées restent dans le dépôt.",
			" will stop transcribing the notes of this repository, and will delete its clone and its transcription status.\nThe notes and the transcriptions already sent stay in the repository."),
		func(ok bool) {
			if !ok {
				return
			}
			if err := v.Dissociate(url); err != nil {
				dialog.ShowError(err, v.Window)
			}
			v.Refresh()
		}, v.Window)
}
