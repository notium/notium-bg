package gui

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/github"
	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/instance"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/sshkey"
	"github.com/notium/notium-bg/internal/tasks"
	"github.com/notium/notium-bg/internal/updates"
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
	// Key est la même clé ; les clés propres à un espace sont rangées à côté.
	Key sshkey.Key
	// Installed est la version installée (« 1.2.0 ») ; vide, la fenêtre ne
	// cherche pas de nouvelle version.
	Installed string

	// lang est la langue de la fenêtre, system celle du système à l'ouverture.
	lang, system Lang

	app   fyne.App
	paths Paths
	loc   *time.Location
	// homePage est la page d'accueil, les autres pages s'ouvrent par-dessus.
	homePage *homePage
	pages    map[pageName]fyne.CanvasObject
	root     *fyne.Container // pages empilées, une seule visible
	page     pageName
	summary  *widget.Label
	list     *widget.List
	empty    *widget.Label
	rows     []Row
	// entries sont les lignes de la page « Transcriptions » : des titres et
	// des notes vocales.
	entries []entry
	repos   *repoPanel
	calm    *calmPanel
	update  *updatePanel
	// language est le choix de la langue, dans les réglages.
	language *widget.Select
	// setup est l'assistant de configuration, nil s'il est fermé ; setupPage
	// montre son écran.
	setup     *setup
	setupPage *fyne.Container
	// starting dit que le service démarre : un changement de langue ne l'oublie
	// pas.
	starting bool
	// updates est le résultat des vérifications de version, lu une fois ;
	// updating dit qu'une vérification est en cours.
	updates  *updates.State
	updating bool
	// associated sont les dépôts des réglages, running l'état du service, au
	// dernier rafraîchissement.
	associated []string
	running    bool
	// accounts donne, par adresse, le compte GitHub qui a servi à relier un
	// espace, au dernier rafraîchissement.
	accounts map[string]string
	// failures sont les dépôts associés dont le dernier passage a échoué, au
	// dernier rafraîchissement.
	failures []Failure
	// synced est la plus ancienne des dernières synchronisations ; unsynced
	// dit qu'un dépôt n'en a encore aucune.
	synced   time.Time
	unsynced bool
	// emptySpaces compte les espaces reliés mais encore vides.
	emptySpaces int
	// leftovers dit où en est la suppression d'un dépôt dissocié.
	leftovers string
	// settingsErr dit pourquoi les réglages sont illisibles.
	settingsErr error
	// check vérifie l'accès à un dépôt, github dialogue avec GitHub et openURL
	// ouvre le navigateur ; remplacés dans les tests.
	check   func(ctx context.Context, url, sshConfig string) error
	github  github.API
	openURL func(*url.URL) error
	// installEvery est le délai entre deux vérifications de l'autorisation de
	// Notium, keyRetry celui entre deux essais d'une clé tout juste déposée.
	installEvery, keyRetry time.Duration
	// latest lit le numéro de la dernière version ; remplacée dans les tests.
	latest func(ctx context.Context) (updates.Version, error)
	// do lance une fonction dans le fil de l'interface ; remplacée dans les
	// tests, où [fyne.Do] la lance dans la goroutine qui l'appelle.
	do func(func())
	// confirmCalm demande de confirmer le délai d'une minute ; remplacée
	// dans les tests.
	confirmCalm func(done func(ok bool))
	// Window porte les boîtes de dialogue ; sans elle, pas de dialogue.
	Window fyne.Window
	// Err est la dernière erreur de lecture, affichée sur la page d'accueil.
	Err error
}

// New prépare la vue ; [Refresh] la remplit. L'application passe en thème
// sombre, et la fenêtre dans la langue du système jusqu'à la lecture des
// réglages.
func New(app fyne.App, paths Paths) *View {
	app.Settings().SetTheme(Theme())
	v := &View{Name: "Notium BG", Unit: "notium-bg", app: app, paths: paths, loc: time.Local, do: fyne.Do,
		Key: sshkey.Key{Dir: filepath.Join(paths.State, "ssh")}, check: gitrepo.Check, github: github.New(), openURL: app.OpenURL,
		installEvery: 5 * time.Second, keyRetry: 3 * time.Second}
	v.confirmCalm = v.askCalm
	v.latest = func(ctx context.Context) (updates.Version, error) { return updates.Latest(ctx, updates.URL) }
	v.system = systemLanguage()
	v.setLanguage(v.system)
	return v
}

// build construit les pages dans la langue [View.lang] ; [Refresh] les remplit.
func (v *View) build() {
	v.newRepoPanel()
	v.newCalmPanel()
	v.newLanguageChoice()
	v.newUpdatePanel()
	v.newHomePage()
	v.newTaskList()
	if v.root != nil {
		v.fillRoot()
	}
}

// Content rend le contenu de la fenêtre, ouvert sur la page d'accueil.
func (v *View) Content() fyne.CanvasObject {
	v.root = container.NewStack()
	v.page = pageHome
	v.fillRoot()
	return v.root
}

func (v *View) fillRoot() {
	v.setupPage = container.NewStack()
	v.renderSetup()
	v.pages = map[pageName]fyne.CanvasObject{
		pageHome:     v.homePage.content,
		pageTasks:    v.tasksContent(),
		pageRepos:    v.reposContent(),
		pageSettings: v.settingsContent(),
		pageSetup:    v.setupPage,
	}
	v.root.Objects = nil
	for _, name := range []pageName{pageHome, pageTasks, pageRepos, pageSettings, pageSetup} {
		v.root.Add(v.pages[name])
	}
	v.show(v.page)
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

func (v *View) startInBackground() {
	v.starting = true
	v.homePage.start.Disable()
	go func() {
		err := v.Start()
		v.do(func() {
			v.starting = false
			v.homePage.start.Enable()
			if err != nil && v.Window != nil {
				dialog.ShowError(errors.New(v.lang.T("Démarrage du service impossible : ", "Could not start the service: ")+v.lang.service(err.Error())), v.Window)
			}
			v.Refresh()
		})
	}()
}

// Refresh relit l'état des tâches et le verrou du service.
func (v *View) Refresh() {
	v.running = instance.Running(v.paths.Lock)
	v.refreshRepos()
	lists, err := v.readTasks()
	v.Err = err
	v.rows = Rows(v.lang, lists, v.loc)
	var all []tasks.Task
	for _, l := range lists {
		all = append(all, l.Tasks...)
	}
	summary := Summary(v.lang, all)
	if err != nil {
		summary = v.lang.T("État des tâches illisible : ", "Unreadable task status: ") + err.Error()
	}
	v.summary.SetText(summary)
	v.refreshList()
	v.refreshHome()
}

// Alert détaille les dépôts en échec, ou rend "" si tout va bien.
func (v *View) Alert() string {
	if len(v.failures) == 0 {
		return ""
	}
	return AlertText(v.lang, v.failures, v.loc, v.PublicKey != "")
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

// Rows rend les lignes affichées.
func (v *View) Rows() []Row { return v.rows }

// Retry demande au service de relancer la tâche de la ligne [r].
func (v *View) Retry(r Row) {
	if err := tasks.RequestRetry(r.TaskFile, r.ID); err != nil {
		if v.Window != nil {
			dialog.ShowError(errors.New(v.lang.T("Relance impossible : ", "Could not retry: ")+v.lang.service(err.Error())), v.Window)
		}
		return
	}
	for i := range v.rows {
		if v.rows[i].ID == r.ID && v.rows[i].TaskFile == r.TaskFile {
			v.rows[i].CanRetry = false
			v.rows[i].State = v.lang.T("Relance demandée : nouvel essai au prochain passage du service", "Retry requested: new attempt on the next run of the service")
			v.rows[i].Brief = v.lang.T("Relance demandée", "Retry requested")
		}
	}
	v.refreshList()
	v.refreshHome()
}
