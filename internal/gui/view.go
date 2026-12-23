package gui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/instance"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/tasks"
)

// Paths sont les fichiers lus par l'interface.
type Paths struct {
	// State est le dossier d'état, où le service écrit ce qu'il sait de chaque
	// dépôt (package repos).
	State   string
	Lock    string // verrou du service
	Journal string // dossier du journal
	// Settings est le fichier des réglages (dépôts associés, délai sans
	// modification), écrit par la fenêtre et lu par le service.
	Settings string
}

// View est le contenu de la fenêtre de suivi.
type View struct {
	// Name est le nom affiché (« Notium BG » ou « Notium BG dev ») et Unit
	// le service systemd utilisateur à démarrer ; New les règle pour Notium
	// BG.
	Name, Unit string
	// Start démarre le service quand il est arrêté (Windows). Nil, la fenêtre
	// indique la commande systemd à lancer.
	Start func() error
	// PublicKey est la clé SSH publique réservée à Notium BG, à ajouter au
	// compte qui héberge les notes ; vide, il utilise celles de
	// l'utilisateur.
	PublicKey string

	app     fyne.App
	paths   Paths
	loc     *time.Location
	service *widget.Label
	// start démarre le service ; caché si Start est nil ou s'il tourne.
	start   *widget.Button
	summary *widget.Label
	// alert dit, bien en vue, que le service échoue et pourquoi.
	alert *fyne.Container
	// alertText porte le texte de [alert].
	alertText *widget.Label
	// top est le haut de la fenêtre, remis en page quand le bandeau change.
	top, root *fyne.Container
	list      *widget.List
	empty     *widget.Label
	rows      []Row
	repos     *repoPanel
	calm      *calmPanel
	// associated sont les dépôts des réglages, running l'état du service, au
	// dernier rafraîchissement.
	associated []string
	running    bool
	// failures sont les dépôts associés dont le dernier passage a échoué, au
	// dernier rafraîchissement.
	failures []Failure
	// check vérifie l'accès à un dépôt ; remplacée dans les tests.
	check func(ctx context.Context, url string) error
	// confirmCalm demande de confirmer le délai d'une minute ; remplacée
	// dans les tests.
	confirmCalm func(done func(ok bool))
	// Window porte les boîtes de dialogue ; sans elle, pas de dialogue.
	Window fyne.Window
	// Err est la dernière erreur de lecture, affichée dans l'en-tête.
	Err error
}

// New prépare la vue ; [Refresh] la remplit.
func New(app fyne.App, paths Paths) *View {
	v := &View{Name: "Notium BG", Unit: "notium-bg", app: app, paths: paths, loc: time.Local, check: gitrepo.Check}
	v.newRepoPanel()
	v.newCalmPanel()
	v.confirmCalm = v.askCalm
	v.service = widget.NewLabel("")
	v.service.TextStyle = fyne.TextStyle{Bold: true}
	v.summary = widget.NewLabel("")
	v.start = widget.NewButtonWithIcon("Démarrer", theme.MediaPlayIcon(), v.startInBackground)
	v.start.Hide()
	v.newAlert()
	v.empty = widget.NewLabel("Les notes vocales enregistrées avec Notium apparaîtront ici.")
	v.empty.Alignment = fyne.TextAlignCenter
	v.list = widget.NewList(
		func() int { return len(v.rows) },
		v.newItem,
		func(id widget.ListItemID, o fyne.CanvasObject) { v.fill(id, o) },
	)
	v.list.OnSelected = func(widget.ListItemID) { v.list.UnselectAll() }
	return v
}

// Content rend le contenu de la fenêtre.
func (v *View) Content() fyne.CanvasObject {
	journal := widget.NewButtonWithIcon("Ouvrir le journal", theme.FolderOpenIcon(), func() {
		v.app.OpenURL(fileURL(v.paths.Journal))
	})
	header := container.NewBorder(nil, nil, nil, container.NewHBox(v.start, journal), container.NewVBox(v.service, v.summary))
	v.top = container.NewVBox(v.alert, header, widget.NewSeparator(), v.reposContent(), v.calmContent(), widget.NewSeparator())
	v.root = container.NewBorder(v.top, nil, nil, nil, container.NewStack(v.empty, v.list))
	return v.root
}

// fileURL rend l'adresse file:// de [path], avec trois barres sous Windows
// (file:///C:/…).
func fileURL(path string) *url.URL {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return &url.URL{Scheme: "file", Path: path}
}

// stopped complète « Service arrêté » : la commande qui le démarre, ou rien
// quand le bouton « Démarrer » est là.
func (v *View) stopped(text string) string {
	if v.Start != nil {
		return text
	}
	return text + " : systemctl --user start " + v.Unit
}

func (v *View) startInBackground() {
	v.start.Disable()
	go func() {
		err := v.Start()
		fyne.Do(func() {
			v.start.Enable()
			if err != nil && v.Window != nil {
				dialog.ShowError(errors.New("Démarrage du service impossible : "+err.Error()), v.Window)
			}
			v.Refresh()
		})
	}()
}

// Refresh relit l'état des tâches et le verrou du service.
func (v *View) Refresh() {
	v.running = instance.Running(v.paths.Lock)
	if v.running {
		v.service.SetText("Service actif")
		v.service.Importance = widget.SuccessImportance
	} else {
		v.service.SetText(v.stopped("Service arrêté"))
		v.service.Importance = widget.WarningImportance
	}
	if v.Start != nil && !v.running {
		v.start.Show()
	} else {
		v.start.Hide()
	}
	v.refreshRepos()
	lists, err := v.readTasks()
	v.Err = err
	v.rows = Rows(lists, v.loc)
	if n := len(v.failures); n > 0 {
		v.service.SetText("Service en échec : les notes vocales ne sont plus transcrites")
		if n < len(v.associated) {
			v.service.SetText(fmt.Sprintf("Service actif, %d dépôt%s sur %d en échec", n, plural(n), len(v.associated)))
		}
		if !v.running {
			v.service.SetText(v.stopped("Service arrêté après un échec"))
		}
		v.service.Importance = widget.DangerImportance
	}
	v.service.Refresh()
	v.refreshAlert()
	var all []tasks.Task
	for _, l := range lists {
		all = append(all, l.Tasks...)
	}
	summary := Summary(all)
	if err != nil {
		summary = "État des tâches illisible : " + err.Error()
	}
	v.summary.SetText(summary)
	if len(v.rows) == 0 {
		v.empty.Show()
	} else {
		v.empty.Hide()
	}
	v.list.Refresh()
}

// readTasks lit les tâches des dépôts associés. Un état illisible n'empêche
// pas de montrer les autres.
func (v *View) readTasks() ([]RepoTasks, error) {
	var lists []RepoTasks
	var failed error
	for _, url := range v.associated {
		l := RepoTasks{State: repos.DirOf(v.paths.State, url).Tasks()}
		if len(v.associated) > 1 {
			l.Name = repos.Name(url, v.associated)
		}
		var err error
		if l.Tasks, err = tasks.Read(l.State); err != nil && failed == nil {
			failed = err
		}
		lists = append(lists, l)
	}
	return lists, failed
}

func plural(n int) string {
	if n > 1 {
		return "s"
	}
	return ""
}

// Rows rend les lignes affichées.
func (v *View) Rows() []Row { return v.rows }

// item est le gabarit d'une ligne.
type item struct {
	widget.BaseWidget
	title, detail, state *widget.Label
	progress             *widget.ProgressBar
	retry                *widget.Button
	box                  *fyne.Container
}

func (it *item) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(it.box)
}

func (v *View) newItem() fyne.CanvasObject {
	it := &item{
		title:    widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detail:   widget.NewLabel(""),
		state:    widget.NewLabel(""),
		progress: widget.NewProgressBar(),
		retry:    widget.NewButtonWithIcon("Réessayer", theme.ViewRefreshIcon(), nil),
	}
	it.state.Truncation = fyne.TextTruncateEllipsis
	it.title.Truncation = fyne.TextTruncateEllipsis
	bar := container.NewGridWrap(fyne.NewSize(160, it.progress.MinSize().Height), it.progress)
	it.box = container.NewVBox(
		container.NewBorder(nil, nil, nil, it.detail, it.title),
		container.NewBorder(nil, nil, nil, container.NewHBox(bar, it.retry), it.state))
	it.ExtendBaseWidget(it)
	return it
}

func (v *View) fill(id widget.ListItemID, o fyne.CanvasObject) {
	if id < 0 || id >= len(v.rows) {
		return
	}
	r, it := v.rows[id], o.(*item)
	it.title.SetText(r.Title)
	it.detail.SetText(r.Detail)
	it.state.SetText(r.State)
	switch r.Status {
	case tasks.Failed:
		it.state.Importance = widget.DangerImportance
	case tasks.Running:
		it.state.Importance = widget.HighImportance
	default:
		it.state.Importance = widget.MediumImportance
	}
	it.state.Refresh()
	if r.Progress >= 0 {
		it.progress.SetValue(r.Progress)
		it.progress.Show()
	} else {
		it.progress.Hide() // La place reste réservée : les lignes gardent leur alignement.
	}
	if r.CanRetry {
		it.retry.OnTapped = func() { v.Retry(r) }
		it.retry.Enable()
		it.retry.Show()
	} else {
		it.retry.Hide()
	}
}

// Retry demande au service de relancer la tâche de la ligne [r].
func (v *View) Retry(r Row) {
	if err := tasks.RequestRetry(r.TaskFile, r.ID); err != nil {
		v.summary.SetText("Relance impossible : " + err.Error())
		return
	}
	for i := range v.rows {
		if v.rows[i].ID == r.ID && v.rows[i].TaskFile == r.TaskFile {
			v.rows[i].CanRetry = false
			v.rows[i].State = "Relance demandée : nouvel essai au prochain passage du service"
		}
	}
	v.list.Refresh()
}
