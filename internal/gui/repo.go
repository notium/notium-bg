package gui

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/settings"
)

// CheckTimeout borne la vérification de l'accès à un dépôt.
const CheckTimeout = 30 * time.Second

// repoPanel est la partie « Dépôt des notes » de la fenêtre.
type repoPanel struct {
	url       *widget.Label
	sync      *widget.Label
	associate *widget.Button
	dissolve  *widget.Button
	busy      *widget.ProgressBarInfinite
}

func (v *View) newRepoPanel() {
	p := &repoPanel{
		url:  widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Monospace: true}),
		sync: widget.NewLabel(""),
		busy: widget.NewProgressBarInfinite(),
	}
	p.url.Truncation = fyne.TextTruncateEllipsis
	p.sync.Truncation = fyne.TextTruncateEllipsis
	p.associate = widget.NewButtonWithIcon("Associer un dépôt…", theme.ContentAddIcon(), v.askRepo)
	p.dissolve = widget.NewButtonWithIcon("Dissocier", theme.ContentClearIcon(), v.askDissociate)
	p.busy.Hide()
	p.busy.Stop()
	v.repo = p
}

func (v *View) repoContent() fyne.CanvasObject {
	p := v.repo
	title := widget.NewLabelWithStyle("Dépôt des notes", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	buttons := container.NewHBox(p.associate, p.dissolve)
	return container.NewVBox(
		container.NewBorder(nil, nil, title, buttons, p.url),
		container.NewStack(p.sync, p.busy))
}

// refreshRepo relit les réglages et l'état du service.
func (v *View) refreshRepo() {
	p := v.repo
	s, err := settings.Read(v.paths.Settings)
	if err != nil {
		p.url.SetText("Réglages illisibles : " + err.Error())
		return
	}
	v.associated = s.Repo
	status, _ := settings.ReadStatus(v.paths.Status)
	v.status, v.failure = status, ""
	if status.Error != "" && (status.Repo == s.Repo || status.Repo == "" || v.checkedAfterSettings(status)) {
		v.failure = status.Error
	}
	v.refreshCalm(s, status)
	p.sync.Importance = widget.MediumImportance
	if s.Repo == "" {
		p.url.SetText("Aucun dépôt associé")
		p.associate.SetText("Associer un dépôt…")
		p.dissolve.Disable()
		p.sync.SetText("Associez le dépôt de vos notes, le même que dans Notium.")
	} else {
		p.url.SetText(s.Repo)
		p.associate.SetText("Changer…")
		p.dissolve.Enable()
		p.sync.SetText(syncText(s.Repo, status, v.loc))
		if status.Repo == s.Repo && status.Error != "" {
			p.sync.Importance = widget.DangerImportance
		}
	}
	if status.Repo != "" && status.Repo != s.Repo && status.Error == "" && v.running {
		p.sync.SetText("Le service suit un autre dépôt, fixé par NOTIUM_BG_REPO : " + status.Repo)
		p.sync.Importance = widget.WarningImportance
	}
	p.sync.Refresh()
}

// checkedAfterSettings dit si le dernier passage a suivi l'enregistrement
// des réglages : son état vaut alors pour eux, même pour un dépôt fixé par
// NOTIUM_BG_REPO.
func (v *View) checkedAfterSettings(s settings.Status) bool {
	info, err := os.Stat(v.paths.Settings)
	return err != nil || s.Checked.After(info.ModTime())
}

func syncText(repo string, s settings.Status, loc *time.Location) string {
	switch {
	case s.Repo != repo || s.Checked.IsZero():
		return "En attente du service : le dépôt sera cloné à son prochain passage."
	case s.Error != "" && !s.Synced.IsZero():
		return "Dernier passage " + Ago(s.Checked, loc) + " en échec, dernière synchronisation réussie " + Ago(s.Synced, loc)
	case s.Error != "":
		return "Dernier passage " + Ago(s.Checked, loc) + " en échec, jamais synchronisé"
	case !s.Synced.IsZero():
		return "Synchronisé " + Ago(s.Synced, loc)
	}
	return ""
}

// Associate vérifie l'accès au dépôt [url], puis l'enregistre dans les
// réglages : le service le clonera à son prochain passage.
func (v *View) Associate(ctx context.Context, url string) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return errors.New("indiquez l'adresse du dépôt")
	}
	ctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	if err := v.check(ctx, url); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("le dépôt ne répond pas")
		}
		return errors.New(gitrepo.Explain(err))
	}
	return v.saveRepo(url)
}

// Dissociate retire le dépôt des réglages : au prochain passage, le service
// supprime son clone et l'état des transcriptions. Les notes et les
// transcriptions déjà envoyées restent dans le dépôt, et les autres réglages
// sont gardés.
func (v *View) Dissociate() error {
	return v.saveRepo("")
}

// saveRepo change le dépôt des réglages et garde les autres ; un fichier
// illisible est remplacé.
func (v *View) saveRepo(url string) error {
	s, err := settings.Read(v.paths.Settings)
	if err != nil {
		s = settings.Settings{}
	}
	s.Repo = url
	return settings.Write(v.paths.Settings, s)
}

func (v *View) askRepo() {
	if v.Window == nil {
		return
	}
	entry := widget.NewEntry()
	entry.SetPlaceHolder("git@github.com:moi/mes-notes.git")
	entry.SetText(v.associated)
	help := widget.NewLabel("Adresse SSH du dépôt, la même que dans Notium. La clé SSH doit servir sans phrase de passe à saisir.")
	help.Wrapping = fyne.TextWrapWord
	items := []*widget.FormItem{widget.NewFormItem("Adresse", entry), widget.NewFormItem("", help)}
	if v.associated != "" {
		warn := widget.NewLabel("Le clone et l'état des transcriptions de l'ancien dépôt seront supprimés. Ce qui y a été envoyé reste dans le dépôt.")
		warn.Wrapping = fyne.TextWrapWord
		items = append(items, widget.NewFormItem("", warn))
	}
	d := dialog.NewForm("Dépôt des notes", "Associer", "Annuler", items, func(ok bool) {
		if ok && strings.TrimSpace(entry.Text) != v.associated {
			v.associateInBackground(entry.Text)
		}
	}, v.Window)
	d.Resize(fyne.NewSize(560, d.MinSize().Height))
	d.Show()
}

func (v *View) associateInBackground(url string) {
	p := v.repo
	p.associate.Disable()
	p.dissolve.Disable()
	p.sync.Hide()
	p.busy.Show()
	p.busy.Start()
	go func() {
		err := v.Associate(context.Background(), url)
		fyne.Do(func() {
			p.busy.Stop()
			p.busy.Hide()
			p.sync.Show()
			p.associate.Enable()
			if err != nil {
				dialog.ShowError(errors.New("Accès au dépôt impossible : "+err.Error()), v.Window)
			}
			v.Refresh()
		})
	}()
}

func (v *View) askDissociate() {
	if v.Window == nil {
		return
	}
	dialog.ShowConfirm("Dissocier le dépôt",
		v.Name+" cessera de transcrire les notes de ce dépôt, et supprimera son clone et l'état des transcriptions. Les notes et les transcriptions déjà envoyées restent dans le dépôt.",
		func(ok bool) {
			if !ok {
				return
			}
			if err := v.Dissociate(); err != nil {
				dialog.ShowError(err, v.Window)
			}
			v.Refresh()
		}, v.Window)
}
