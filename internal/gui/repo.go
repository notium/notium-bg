package gui

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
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

// visibleRepos est le nombre de dépôts montrés sans défiler, pour laisser la
// place à la liste des transcriptions.
const visibleRepos = 3

// repoPanel est la partie « Dépôts des notes » de la fenêtre.
type repoPanel struct {
	add    *widget.Button
	busy   *widget.ProgressBarInfinite
	info   *widget.Label
	rows   []*repoRow
	box    *fyne.Container
	scroll *container.Scroll
}

// repoRow est la ligne d'un dépôt associé.
type repoRow struct {
	url      string
	name     *widget.Label
	sync     *widget.Label
	dissolve *widget.Button
	content  fyne.CanvasObject
}

func (v *View) newRepoPanel() {
	p := &repoPanel{info: widget.NewLabel(""), busy: widget.NewProgressBarInfinite(), box: container.NewVBox()}
	p.info.Wrapping = fyne.TextWrapWord
	p.add = widget.NewButtonWithIcon("Ajouter un dépôt…", theme.ContentAddIcon(), v.askRepo)
	p.busy.Hide()
	p.busy.Stop()
	p.scroll = container.NewVScroll(p.box)
	p.scroll.Hide()
	v.repos = p
}

func (v *View) reposContent() fyne.CanvasObject {
	p := v.repos
	title := widget.NewLabelWithStyle("Dépôts des notes", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	return container.NewVBox(container.NewBorder(nil, nil, title, p.add), p.busy, p.info, p.scroll)
}

func (v *View) newRepoRow(url string) *repoRow {
	r := &repoRow{url: url, name: widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), sync: widget.NewLabel("")}
	address := widget.NewLabelWithStyle(url, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	address.Truncation = fyne.TextTruncateEllipsis
	r.dissolve = widget.NewButtonWithIcon("Dissocier", theme.ContentClearIcon(), func() { v.askDissociate(url) })
	r.content = container.NewBorder(nil, nil, r.name, container.NewHBox(r.sync, r.dissolve), address)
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
		p.rows = append(p.rows, r)
		p.box.Add(r.content)
	}
	p.box.Refresh()
	if len(urls) == 0 {
		p.scroll.Hide()
	} else {
		height := float32(0)
		for _, r := range p.rows[:min(len(urls), visibleRepos)] {
			height += r.content.MinSize().Height + theme.Padding()
		}
		p.scroll.SetMinSize(fyne.NewSize(0, height-theme.Padding()))
		p.scroll.Show()
	}
	if v.root != nil {
		v.top.Refresh()
		v.root.Refresh()
	}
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
	p := v.repos
	s, err := settings.Read(v.paths.Settings)
	if err != nil {
		p.setInfo("Réglages illisibles : " + err.Error())
		return
	}
	v.associated, v.failures = s.Repos, nil
	v.refreshCalm(s)
	p.setRepos(v, s.Repos)
	for _, r := range p.rows {
		status, _ := settings.ReadStatus(repos.DirOf(v.paths.State, r.url).Status())
		r.sync.Importance = widget.MediumImportance
		if status.Error != "" && status.Repo == r.url {
			r.sync.Importance = widget.DangerImportance
			f := Failure{Status: status}
			if len(s.Repos) > 1 {
				f.Name = repos.Name(r.url, s.Repos)
			}
			v.failures = append(v.failures, f)
		}
		r.sync.SetText(syncText(r.url, status, v.loc))
	}
	leftovers, _ := repos.Orphans(v.paths.State, s.Repos)
	switch {
	case len(leftovers) > 0 && v.running: // Le service n'a pas encore vu la dissociation.
		p.setInfo("Dissociation en cours : le service supprime son clone et l'état des transcriptions.")
	case len(leftovers) > 0:
		p.setInfo("Dissocié. Le clone et l'état des transcriptions seront supprimés au démarrage du service.")
	case len(s.Repos) == 0:
		p.setInfo("Aucun dépôt associé. Ajoutez le dépôt de vos notes, le même que dans Notium.")
	default:
		p.setInfo("")
	}
}

// syncText résume l'état du dépôt [repo] ; le bandeau détaille un échec.
func syncText(repo string, s settings.Status, loc *time.Location) string {
	switch {
	case s.Repo != repo || s.Checked.IsZero():
		return "En attente du service"
	case s.Error != "" && !s.Synced.IsZero():
		return "En échec " + Ago(s.Checked, loc) + ", synchronisé " + Ago(s.Synced, loc)
	case s.Error != "":
		return "En échec " + Ago(s.Checked, loc) + ", jamais synchronisé"
	case !s.Synced.IsZero():
		return "Synchronisé " + Ago(s.Synced, loc)
	}
	return ""
}

// Associate vérifie l'accès au dépôt [url], puis l'ajoute aux réglages : le
// service le clonera à son prochain passage. Un dépôt déjà associé, même sous
// une autre adresse, est refusé.
func (v *View) Associate(ctx context.Context, url string) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return errors.New("indiquez l'adresse du dépôt")
	}
	if err := v.refuseDuplicate(url); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	if err := v.check(ctx, url); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("accès au dépôt impossible : le dépôt ne répond pas")
		}
		return errors.New("accès au dépôt impossible : " + gitrepo.Explain(err))
	}
	return v.saveRepos(func(urls []string) []string { return append(urls, url) })
}

func (v *View) refuseDuplicate(url string) error {
	s, _ := settings.Read(v.paths.Settings)
	for _, u := range s.Repos {
		if repos.Same(u, url) {
			return errors.New("ce dépôt est déjà dans la liste : " + u)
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
	return v.saveRepos(func(urls []string) []string {
		return slices.DeleteFunc(urls, func(u string) bool { return u == url })
	})
}

// saveRepos change la liste des dépôts et garde les autres réglages. Des
// réglages illisibles ne sont pas remplacés : les autres dépôts y sont
// peut-être encore.
func (v *View) saveRepos(change func([]string) []string) error {
	s, err := settings.Read(v.paths.Settings)
	if err != nil {
		return errors.New("réglages illisibles (" + v.paths.Settings + ") : " + err.Error())
	}
	s.Repos = change(s.Repos)
	return settings.Write(v.paths.Settings, s)
}

func (v *View) askRepo() {
	if v.Window == nil {
		return
	}
	entry := widget.NewEntry()
	entry.SetPlaceHolder("git@github.com:moi/mes-notes.git")
	text := "Adresse SSH du dépôt, la même que dans Notium."
	if v.PublicKey == "" {
		text += " La clé SSH doit servir sans phrase de passe à saisir."
	}
	help := widget.NewLabel(text)
	help.Wrapping = fyne.TextWrapWord
	items := []*widget.FormItem{widget.NewFormItem("Adresse", entry), widget.NewFormItem("", help)}
	if v.PublicKey != "" {
		items = append(items, widget.NewFormItem("Clé SSH", v.keyContent()))
	}
	d := dialog.NewForm("Ajouter un dépôt des notes", "Ajouter", "Annuler", items, func(ok bool) {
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
	help := widget.NewLabel("La première fois, copiez cette clé et ajoutez-la à votre compte GitHub, ou à celui qui héberge vos notes. " +
		"Elle ouvre alors tous les dépôts de ce compte. Pour un dépôt d'un autre compte GitHub, invitez-y le vôtre comme collaborateur, avec le droit d'écriture.")
	help.Wrapping = fyne.TextWrapWord
	var copyKey *widget.Button
	copyKey = widget.NewButtonWithIcon("Copier la clé", theme.ContentCopyIcon(), func() {
		v.app.Clipboard().SetContent(v.PublicKey)
		copyKey.SetText("Clé copiée")
	})
	open := widget.NewButtonWithIcon("Ouvrir GitHub", theme.ComputerIcon(), func() {
		if u, err := url.Parse(githubKeysURL); err == nil {
			_ = v.app.OpenURL(u)
		}
	})
	return container.NewVBox(key, container.NewHBox(copyKey, open), help)
}

func (v *View) associateInBackground(address string) {
	p := v.repos
	p.add.Disable()
	p.busy.Show()
	p.busy.Start()
	go func() {
		err := v.Associate(context.Background(), address)
		fyne.Do(func() {
			p.busy.Stop()
			p.busy.Hide()
			p.add.Enable()
			if err != nil {
				text := "Ajout impossible : " + err.Error()
				if h := hint(err.Error(), true); v.PublicKey != "" && h != "" {
					text += "\n\n" + h
				}
				dialog.ShowError(errors.New(text), v.Window)
			}
			v.Refresh()
		})
	}()
}

func (v *View) askDissociate(url string) {
	if v.Window == nil {
		return
	}
	name := repos.Name(url, v.associated)
	dialog.ShowConfirm("Dissocier « "+name+" »",
		v.Name+" cessera de transcrire les notes de ce dépôt, et supprimera son clone et l'état de ses transcriptions.\nLes notes et les transcriptions déjà envoyées restent dans le dépôt.",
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
