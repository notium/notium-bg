package gui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/github"
	"github.com/notium/notium-bg/internal/instance"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/settings"
)

// fakeGitHub tient un compte en mémoire. Il n'est appelé que par le travail en
// cours de l'assistant, une demande à la fois.
type fakeGitHub struct {
	answers   []github.Answer // réponses au code, dans l'ordre ; ensuite, accepté
	err       error           // rendue à la demande d'un code
	login     string
	spaces    []github.Space
	installed int                              // nombre de vérifications avant l'autorisation
	foreign   []string                         // espaces sans notes Notium
	keys      map[string][]string              // titre et clé, par espace
	addKey    func() (github.KeyResult, error) // remplace le dépôt d'une clé
	codes     int
	forgotten bool
}

func (g *fakeGitHub) RequestCode(context.Context) (github.Code, error) {
	g.codes++
	return github.Code{User: fmt.Sprintf("CODE-%d", g.codes), Page: "https://github.com/login/device", Interval: time.Millisecond}, g.err
}

func (g *fakeGitHub) CheckCode(ctx context.Context, _ github.Code) (github.Answer, error) {
	if ctx.Err() != nil {
		return github.Answer{}, &github.Failure{}
	}
	if len(g.answers) > 0 {
		a := g.answers[0]
		g.answers = g.answers[1:]
		return a, nil
	}
	g.forgotten = false
	return github.Answer{State: github.Accepted, Account: g}, nil
}

func (g *fakeGitHub) use() error {
	if g.forgotten {
		return &github.Failure{Step: "oublié"}
	}
	return nil
}

func (g *fakeGitHub) Login(context.Context) (string, error) { return g.login, g.use() }
func (g *fakeGitHub) Spaces(context.Context) ([]github.Space, bool, error) {
	if g.installed > 0 {
		g.installed--
		return nil, false, g.use()
	}
	return g.spaces, true, g.use()
}

func (g *fakeGitHub) Recognized(_ context.Context, s github.Space) (bool, error) {
	return !slices.Contains(g.foreign, s.Name), g.use()
}

func (g *fakeGitHub) AddKey(_ context.Context, s github.Space, title, public string) (github.KeyResult, error) {
	if g.addKey != nil {
		return g.addKey()
	}
	if g.keys == nil {
		g.keys = map[string][]string{}
	}
	g.keys[s.Name] = append(g.keys[s.Name], title, public)
	return github.KeyAdded, g.use()
}

func (g *fakeGitHub) Forget() { g.forgotten = true }

func space(name string) github.Space {
	return github.Space{Owner: "camille", Name: name, Private: true}
}

func addressOf(name string) string { return "git@github.com:camille/" + name + ".git" }

// setupTest est une vue reliée à un faux GitHub. L'accès aux dépôts est accepté,
// sauf avis contraire de refuse ; checked garde les adresses vérifiées et la
// configuration de ssh utilisée.
type setupTest struct {
	*View
	t       *testing.T
	paths   Paths
	after   chan func()
	checked map[string]string
	refuse  func(url, sshConfig string) error
	opened  []string
	window  fyne.Window
}

func setupView(t *testing.T, g *fakeGitHub) *setupTest {
	v, paths := repoView(t)
	s := &setupTest{View: v, t: t, paths: paths, after: make(chan func(), 10), checked: map[string]string{}}
	v.Key.Path = filepath.Join(paths.State, ".ssh", "notium_bg")
	if err := v.Key.Ensure(); err != nil {
		t.Fatal(err)
	}
	v.PublicKey = v.Key.Public()
	v.github, v.installEvery, v.keyRetry = g, time.Millisecond, time.Millisecond
	v.do = func(f func()) { s.after <- f }
	v.check = func(_ context.Context, url, sshConfig string) error {
		s.checked[url] = sshConfig
		if s.refuse != nil {
			return s.refuse(url, sshConfig)
		}
		return nil
	}
	v.openURL = func(u *url.URL) error { s.opened = append(s.opened, u.String()); return nil }
	s.window = test.NewTempWindow(t, v.Content())
	s.window.Resize(fyne.NewSize(720, 600))
	v.Refresh()
	return s
}

// wait laisse avancer l'assistant jusqu'à l'écran [step].
func (s *setupTest) wait(step setupStep) {
	s.t.Helper()
	s.until(fmt.Sprintf("écran %d", step), func() bool { return s.setup != nil && s.setup.step == step && !s.setup.busy })
}

func (s *setupTest) until(what string, ok func() bool) {
	s.t.Helper()
	limit := time.After(10 * time.Second)
	for !ok() {
		select {
		case f := <-s.after:
			f()
		case <-limit:
			s.t.Fatalf("%s jamais atteint : %q", what, s.texts())
		}
	}
}

func (s *setupTest) texts() string { return strings.Join(textsOf(s.setupPage), "|") }

func (s *setupTest) has(texts ...string) {
	s.t.Helper()
	for _, want := range texts {
		if !strings.Contains(s.texts(), want) {
			s.t.Errorf("%q absent de %q", want, s.texts())
		}
	}
}

// tap appuie sur le bouton, le lien ou la carte [text] de la page visible.
func (s *setupTest) tap(text string) {
	s.t.Helper()
	for _, o := range test.LaidOutObjects(s.pages[s.page]) {
		switch o := o.(type) {
		case *widget.Button:
			if o.Text == text && o.Visible() {
				if o.Disabled() {
					s.t.Fatalf("« %s » est désactivé", text)
				}
				test.Tap(o)
				return
			}
		case *widget.Hyperlink:
			if o.Text == text {
				o.OnTapped()
				return
			}
		case *tapArea:
			if slices.Contains(textsOf(o.content), text) {
				test.Tap(o)
				return
			}
		}
	}
	s.t.Fatalf("« %s » absent de %q", text, s.texts())
}

func (s *setupTest) settings() settings.Settings {
	s.t.Helper()
	all, err := settings.Read(s.paths.Settings)
	if err != nil {
		s.t.Fatal(err)
	}
	return all
}

func (s *setupTest) keyFiles() (list []string) {
	list, _ = filepath.Glob(filepath.Join(s.Key.Dir, "espaces", "*", "cle"))
	return list
}

func TestSetupFromTheFirstWindowToTheLinkedSpace(t *testing.T) {
	g := &fakeGitHub{login: "camille", spaces: []github.Space{space("notium-notes"), space("recettes")}, installed: 2,
		answers: []github.Answer{{State: github.Pending}}}
	v := setupView(t, g)
	v.tap("Commencer")
	v.has("Étape 1 sur 3", "Vos notes vocales deviennent du texte", "activez la synchronisation dans Notium")
	v.tap("Continuer")
	v.has("Étape 2 sur 3", "Conseillé")
	v.tap("GitHub")
	v.wait(stepCode)
	v.has("Étape 3 sur 3", "CODE-1", "GitHub affichera le nom « Notium »")
	v.tap("Copier le code et ouvrir GitHub")
	if v.app.Clipboard().Content() != "CODE-1" || !slices.Equal(v.opened, []string{"https://github.com/login/device"}) {
		t.Errorf("presse-papiers %q, page %q", v.app.Clipboard().Content(), v.opened)
	}
	v.wait(stepInstall)
	v.tap("Ouvrir GitHub")
	if v.opened[1] != github.InstallPage {
		t.Errorf("page %q", v.opened[1])
	}
	v.wait(stepSpaces)
	v.has("Quel espace voulez-vous transcrire ?", "Compte GitHub : |camille", "notium-notes", "Créé par Notium", "Voir mes autres espaces (1)")
	if strings.Contains(v.texts(), "recettes") {
		t.Error("autres espaces montrés d'emblée")
	}
	v.tap("Relier cet espace")
	v.wait(stepDone)
	v.has("Vos notes sont reliées", "camille, sur GitHub", "La transcription commence")
	if s := v.settings(); !slices.Equal(s.Repos, []string{addressOf("notium-notes")}) || s.GitHub[addressOf("notium-notes")] != "camille" {
		t.Errorf("réglages %+v", s)
	}
	host, _ := os.Hostname()
	if key := g.keys["notium-notes"]; len(key) != 2 || key[0] != "Notium BG, "+host || key[1] != v.keyOf(addressOf("notium-notes")).Public() {
		t.Errorf("clé déposée %q", key)
	}
	v.tap("Terminer")
	if v.page != pageHome || v.setup != nil {
		t.Errorf("page %v", v.page)
	}
}

// CA-BG-12 : Notium BG ne crée jamais d'espace.
func TestCABG12NoSpaceAsksForNotiumFirst(t *testing.T) {
	g := &fakeGitHub{login: "camille", spaces: []github.Space{space("notes-perso")}}
	v := setupView(t, g)
	v.startSetup()
	v.askCode()
	v.wait(stepNoSpace)
	v.has("Activez d'abord la synchronisation dans Notium", "camille", "Sauvegarde et synchronisation")
	if len(g.keys) > 0 || len(v.settings().Repos) > 0 {
		t.Errorf("clés %v, réglages %+v", g.keys, v.settings())
	}
	// La synchronisation est activée dans Notium entre-temps.
	g.spaces = append([]github.Space{space("notium-notes")}, g.spaces...)
	v.tap("Réessayer")
	v.wait(stepSpaces)
	v.has("notium-notes")

	g.spaces = g.spaces[1:]
	v.askCode()
	v.wait(stepNoSpace)
	v.tap("Mes notes sont dans un autre espace")
	v.has("notes-perso")
	if len(v.setup.selectedSpaces()) != 0 {
		t.Error("espace coché d'avance")
	}
	v.tap("notes-perso")
	v.tap("Relier cet espace")
	v.wait(stepDone)
}

// CA-BG-13 : deux espaces reliés d'affilée ont chacun leur clé et leur adresse
// normale ; rien n'est écrit dans le dossier .ssh de l'utilisateur.
func TestCABG13TwoSpacesHaveTheirOwnKeys(t *testing.T) {
	g := &fakeGitHub{login: "camille", spaces: []github.Space{space("notium-notes"), space("travail")}}
	v := setupView(t, g)
	before, _ := os.ReadDir(filepath.Dir(v.Key.Path))
	v.startSetup()
	v.askCode()
	v.wait(stepSpaces)
	v.tap("Voir mes autres espaces (1)")
	v.has("Quels espaces voulez-vous transcrire ?")
	v.tap("travail")
	v.tap("Relier 2 espaces")
	v.wait(stepDone)
	a, b := addressOf("notium-notes"), addressOf("travail")
	if !slices.Equal(v.settings().Repos, []string{a, b}) {
		t.Errorf("réglages %+v", v.settings())
	}
	if g.keys["notium-notes"][1] == g.keys["travail"][1] || v.checked[a] != v.keyOf(a).Config() || v.checked[b] != v.keyOf(b).Config() || v.checked[a] == v.checked[b] {
		t.Errorf("clés %v, vérifications %v", g.keys, v.checked)
	}
	if after, _ := os.ReadDir(filepath.Dir(v.Key.Path)); len(after) != len(before) {
		t.Errorf("dossier .ssh changé : %v", after)
	}

	// Un troisième s'ajoute sans repasser par la présentation ; les deux premiers
	// ne se choisissent plus.
	g.spaces = append(g.spaces, space("maison"))
	v.tap("Ajouter un autre espace")
	v.has("Étape 2 sur 3")
	v.tap("GitHub")
	v.wait(stepSpaces)
	v.has("Déjà relié")
	v.tap("travail") // Sans effet.
	v.tap("maison")
	v.tap("Relier cet espace")
	v.wait(stepDone)
	if s := v.settings(); len(s.Repos) != 3 || len(s.GitHub) != 3 || len(v.keyFiles()) != 3 {
		t.Errorf("réglages %+v, clés %q", s, v.keyFiles())
	}
}

// CA-BG-15 : l'accès au compte est oublié à la fin, à l'abandon et en cas
// d'échec, et n'est écrit nulle part.
func TestCABG15AccessIsForgotten(t *testing.T) {
	start := func(g *fakeGitHub) *setupTest {
		v := setupView(t, g)
		v.startSetup()
		v.askCode()
		return v
	}
	list := []github.Space{space("notium-notes")}

	g := &fakeGitHub{login: "camille", spaces: list}
	v := start(g)
	v.wait(stepSpaces)
	v.tap("Relier cet espace")
	v.wait(stepDone)
	if !g.forgotten || v.setup.account != nil {
		t.Error("accès gardé à la fin")
	}

	g = &fakeGitHub{login: "camille", spaces: list}
	v = start(g)
	v.wait(stepSpaces)
	v.tap("Retour")
	if !g.forgotten || v.setup.account != nil || v.setup.step != stepService {
		t.Error("accès gardé après « Retour »")
	}
	v.tap("Retour")
	v.tap("Retour")
	if v.page != pageHome || v.setup != nil {
		t.Errorf("page %v", v.page)
	}

	// Accepté juste après l'abandon.
	g = &fakeGitHub{login: "camille", spaces: list}
	v = start(g)
	(<-v.after)() // Le code est montré ; la réponse arrive ensuite.
	late := <-v.after
	v.show(pageHome)
	late()
	if !g.forgotten {
		t.Error("accès gardé après l'abandon")
	}

	g = &fakeGitHub{login: "camille", spaces: list, addKey: func() (github.KeyResult, error) { return 0, &github.Failure{Step: "clé", Status: 500} }}
	v = start(g)
	v.wait(stepSpaces)
	v.tap("Relier cet espace")
	v.wait(stepFailed)
	v.has("Vos notes ne sont pas encore reliées", "GitHub a répondu : code 500.")
	if !g.forgotten || v.setup.account != nil || len(v.keyFiles()) > 0 || len(v.settings().Repos) > 0 {
		t.Errorf("après un échec : oublié %v, clés %q", g.forgotten, v.keyFiles())
	}
}

// CA-BG-16 : un espace public, archivé ou sans notes Notium n'est pas relié, et ne
// reçoit aucune clé.
func TestCABG16UnsuitableSpacesAreRefused(t *testing.T) {
	public, archived := space("blog"), space("vieux")
	public.Private, archived.Archived = false, true
	g := &fakeGitHub{login: "camille", spaces: []github.Space{space("notium-notes"), public, space("code"), archived}, foreign: []string{"code"}}
	v := setupView(t, g)
	v.startSetup()
	v.askCode()
	v.wait(stepSpaces)
	v.tap("Voir mes autres espaces (3)")
	v.has("Public : tout le monde pourrait lire vos notes", "Archivé", "Non disponible")
	v.tap("blog")
	v.tap("vieux")
	if n := len(v.setup.selectedSpaces()); n != 1 {
		t.Errorf("%d espaces cochés", n)
	}
	v.tap("code")
	v.tap("Relier 2 espaces")
	v.wait(stepSpaces)
	v.has("L'espace « code » ne contient pas de notes Notium. Il n'a pas été relié.")
	if len(g.keys) > 0 || len(v.settings().Repos) > 0 || len(v.keyFiles()) > 0 {
		t.Errorf("clés %v, réglages %+v", g.keys, v.settings())
	}
	v.tap("Relier cet espace")
	v.wait(stepDone)
}

// CA-BG-17 : l'adresse SSH déduite est montrée avant d'être utilisée.
func TestCABG17ConvertedAddressIsShown(t *testing.T) {
	v := setupView(t, &fakeGitHub{})
	v.startSetup()
	v.restartSetup(stepService)
	v.tap("Configuration manuelle")
	v.has("Configuration manuelle", "Collez l'adresse du dépôt de vos notes")
	entry := v.entry()
	if entry.PlaceHolder != "git@example.org:moi/notes.git" || entry.Text != "" {
		t.Errorf("champ %q, exemple %q", entry.Text, entry.PlaceHolder)
	}
	test.Type(entry, "https://gitlab.com/camille/notes")
	v.has("Notium BG utilisera : git@gitlab.com:camille/notes.git")
	// La clé commune ouvre déjà ce dépôt : rien d'autre à faire.
	v.tap("Continuer")
	v.wait(stepDone)
	const url = "git@gitlab.com:camille/notes.git"
	if s := v.settings(); !slices.Equal(s.Repos, []string{url}) || len(s.GitHub) != 0 || v.checked[url] != v.Key.Config() || len(v.keyFiles()) != 0 {
		t.Errorf("réglages %+v, vérifié %v, clés %q", s, v.checked, v.keyFiles())
	}
}

func (s *setupTest) entry() *widget.Entry {
	s.t.Helper()
	for _, o := range test.LaidOutObjects(s.setupPage) {
		if e, ok := o.(*widget.Entry); ok {
			return e
		}
	}
	s.t.Fatal("champ absent")
	return nil
}

// Si la clé commune n'ouvre pas le dépôt, une clé propre à ce dépôt est montrée,
// puis vérifiée ; elle est la même après un aller-retour.
func TestManualSetupCreatesAKeyForTheRepository(t *testing.T) {
	v := setupView(t, &fakeGitHub{})
	v.startSetup()
	v.restartSetup(stepAddress)
	const url = "git@gitlab.com:camille/notes.git"
	v.refuse = func(string, string) error {
		return errors.New("git ls-remote : code 128 (clé SSH refusée ou indisponible)")
	}
	test.Type(v.entry(), url)
	v.tap("Continuer")
	v.wait(stepKey)
	key := v.keyOf(url).Public()
	v.has("Autorisez cet ordinateur à ouvrir le dépôt", key, "avec le droit d'écriture")
	v.tap("Copier la clé")
	v.tap("Ouvrir la page du dépôt")
	if v.app.Clipboard().Content() != key || !slices.Equal(v.opened, []string{"https://gitlab.com/camille/notes/-/settings/repository"}) {
		t.Errorf("presse-papiers %q, pages %q", v.app.Clipboard().Content(), v.opened)
	}
	v.tap("Vérifier et relier")
	v.until("refus", func() bool { return v.setup.notice != nil })
	v.has("votre hébergeur ne connaît pas encore cette clé")
	v.refuse = func(string, string) error { return errors.New("git push : code 128 (droit d'écriture manquant)") }
	v.tap("Vérifier et relier")
	v.until("refus", func() bool { return strings.Contains(v.texts(), "sans le droit d'écriture") })
	v.tap("Retour")
	if v.entry().Text != url {
		t.Errorf("adresse oubliée : %q", v.entry().Text)
	}
	v.tap("Continuer")
	v.wait(stepKey)
	if v.keyOf(url).Public() != key {
		t.Error("clé changée")
	}
	v.refuse = nil
	v.tap("Vérifier et relier")
	v.wait(stepDone)
	if s := v.settings(); !slices.Equal(s.Repos, []string{url}) || v.checked[url] != v.keyOf(url).Config() {
		t.Errorf("réglages %+v, vérifié %v", s, v.checked)
	}
}

func TestManualSetupRefusesWhatCannotWork(t *testing.T) {
	v := setupView(t, &fakeGitHub{})
	associate(t, v.paths, testRepo)
	v.Refresh()
	v.startSetup()
	v.restartSetup(stepAddress)
	try := func(address, want string) {
		t.Helper()
		v.setAddress(address)
		v.useAddress()
		v.until(want, func() bool { return !v.setup.busy && v.setup.notice != nil })
		v.has(want)
	}
	try("mes notes", "Ce n'est pas l'adresse d'un dépôt")
	try("https://github.com/Moi/notes", "Ce dépôt est déjà relié : "+testRepo)
	if len(v.checked) > 0 {
		t.Errorf("accès vérifié pour rien : %v", v.checked)
	}
	// Sans réseau, inutile de créer une clé.
	v.refuse = func(string, string) error { return errNoResponse }
	try("git@gitlab.com:camille/notes.git", "Le serveur ne répond pas")
	if len(v.keyFiles()) > 0 || len(v.settings().Repos) != 1 {
		t.Errorf("clés %q, réglages %+v", v.keyFiles(), v.settings())
	}
}

// CA-BG-18 : un dépôt associé avant l'assistant garde sa clé et son adresse, et
// n'a pas de « Reconnecter ».
func TestCABG18RepositoriesLinkedBeforeAreUntouched(t *testing.T) {
	v := setupView(t, &fakeGitHub{})
	const alias = "github-perso:moi/notes.git"
	if err := os.MkdirAll(filepath.Dir(v.paths.Settings), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, v.paths.Settings, `{"repos":["`+alias+`"],"calm_minutes":5}`)
	writeStatus(t, v.paths, settings.Status{Repo: alias, Checked: now(), Synced: now()})
	v.Refresh()
	if r := v.repos.rows; len(r) != 1 || r[0].name != "notes" || !slices.Contains(textsOf(r[0].content), alias) || !strings.HasPrefix(r[0].sync.Text, "Synchronisé") {
		t.Errorf("lignes %+v", r)
	}
	if v.Key.ConfigFor(repos.ID(alias)) != v.Key.Config() {
		t.Error("clé commune abandonnée")
	}
	unlock, err := instance.Lock(v.paths.Lock)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	writeStatus(t, v.paths, settings.Status{Repo: alias, Checked: time.Now().Add(time.Second), Error: "clonage : git clone : code 128 (clé SSH refusée ou indisponible)"})
	v.Refresh()
	if v.repos.rows[0].reconnect.Visible() || v.homePage.shown.Reconnect != "" || !v.homePage.shown.SeeKey {
		t.Errorf("accueil %+v", v.homePage.shown)
	}
}

// CA-BG-19 : la fenêtre montre un espace vide comme une attente, pas une erreur.
func TestCABG19EmptySpaceIsNotAFailure(t *testing.T) {
	v, paths := activeView(t)
	writeStatus(t, paths, settings.Status{Repo: testRepo, Checked: now(), Synced: now(), Empty: true})
	v.Refresh()
	if h := v.homePage.shown; h.Mood != MoodWaiting || h.Title != "En attente de votre première note" || !strings.Contains(h.Text, "Votre espace notes est relié") || h.Status != "Service actif" || h.StatusMood != MoodWaiting {
		t.Errorf("accueil %+v", h)
	}
	if got := v.repos.rows[0].sync.Text; got != "En attente de la première note" {
		t.Errorf("ligne %q", got)
	}
	writeStatus(t, paths, settings.Status{Repo: testRepo, Checked: now(), Synced: now()})
	v.Refresh()
	if h := v.homePage.shown; h.Title != "Aucune note vocale" {
		t.Errorf("après la première note : %+v", h)
	}
}

// CA-BG-20 : un accès refusé propose « Reconnecter » pour cet espace seulement, qui
// lui remet une clé ; une panne de réseau ne le propose jamais.
func TestCABG20ReconnectOnlyTheLostSpace(t *testing.T) {
	g := &fakeGitHub{login: "camille", spaces: []github.Space{space("notium-notes"), space("maison")}}
	v := setupView(t, g)
	a, b := addressOf("notium-notes"), addressOf("maison")
	accounts := map[string]string{a: "camille", b: "camille"}
	if err := settings.Write(v.paths.Settings, settings.Settings{Repos: []string{a, b}, GitHub: accounts}); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{a, b} {
		if err := v.keyOf(url).Ensure(); err != nil {
			t.Fatal(err)
		}
	}
	other := v.keyOf(a).Public()
	unlock, err := instance.Lock(v.paths.Lock)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	later := time.Now().Add(time.Second) // Passage après la création des clés.
	writeStatus(t, v.paths, settings.Status{Repo: a, Checked: later, Synced: later})
	fail := func(cause string) {
		writeStatus(t, v.paths, settings.Status{Repo: b, Checked: later, Error: "synchronisation : git fetch : code 128 (" + cause + ")"})
		v.Refresh()
	}

	for _, cause := range []string{"serveur injoignable", "accès au dépôt refusé", "disque plein"} {
		fail(cause)
		if h := v.homePage.shown; h.Reconnect != "" || v.homePage.reconnect.Visible() || v.repos.rows[1].reconnect.Visible() {
			t.Errorf("%s : %+v", cause, h)
		}
	}
	for _, cause := range []string{"dépôt introuvable", "droit d'écriture manquant", "clé SSH refusée ou indisponible"} {
		fail(cause)
		h := v.homePage.shown
		if h.Reconnect != b || h.Title != "Notium BG n'a plus accès à l'espace « maison »" || !strings.Contains(h.Text, "les autres espaces continuent. Reconnectez-vous avec le compte GitHub camille") || !h.Details || h.SeeKey {
			t.Errorf("%s : %+v", cause, h)
		}
	}
	if r := v.repos.rows; r[0].reconnect.Visible() || !r[1].reconnect.Visible() || r[1].sync.Text != "Accès perdu" {
		t.Errorf("lignes %+v, %+v", r[0], r[1])
	}
	if d := v.Alert(); !strings.Contains(d, "Reconnectez-vous avec le compte GitHub camille") {
		t.Errorf("détails %q", d)
	}

	// Un autre compte n'ouvre pas cet espace.
	g.login, g.spaces = "zoe", nil
	v.tap("Reconnecter")
	v.wait(stepFailed)
	v.has("Le compte GitHub zoe n'ouvre pas l'espace « maison »", "avec le compte camille")
	g.login, g.spaces = "camille", []github.Space{space("notium-notes"), space("maison")}
	v.tap("Réessayer")
	v.wait(stepDone)
	v.has("L'accès est rétabli", "maison")
	if len(g.keys) != 1 || g.keys["maison"][1] != v.keyOf(b).Public() || v.keyOf(a).Public() != other || len(v.checked) != 1 {
		t.Errorf("clés déposées %v, vérifications %v", g.keys, v.checked)
	}
	if s := v.settings(); !slices.Equal(s.Repos, []string{a, b}) || len(s.GitHub) != 2 {
		t.Errorf("réglages %+v", s)
	}
}

// Après « Reconnecter », l'échec d'avant ne se montre plus en attendant le service.
func TestOldFailureIsForgottenOnceReconnected(t *testing.T) {
	v := setupView(t, &fakeGitHub{})
	url := addressOf("maison")
	if err := settings.Write(v.paths.Settings, settings.Settings{Repos: []string{url}, GitHub: map[string]string{url: "camille"}}); err != nil {
		t.Fatal(err)
	}
	if err := v.keyOf(url).Ensure(); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	os.Chtimes(v.keyOf(url).Path, past, past)
	writeStatus(t, v.paths, settings.Status{Repo: url, Checked: time.Now().Add(-time.Minute), Error: "synchronisation : git fetch : code 128 (dépôt introuvable)"})
	v.Refresh()
	if len(v.failures) != 1 {
		t.Fatalf("échecs %+v", v.failures)
	}
	v.openSetup()
	v.setup.reconnect = url
	v.finishSetup([]linked{{url, "camille"}})
	if len(v.failures) != 0 || v.repos.rows[0].sync.Text != "En attente du service" {
		t.Errorf("échecs %+v, ligne %q", v.failures, v.repos.rows[0].sync.Text)
	}
}

// CA-BG-21 : dissocier un espace supprime sa clé, sans toucher à celles des
// autres, et dit où la retirer chez GitHub.
func TestCABG21UnlinkingDeletesOnlyItsKey(t *testing.T) {
	g := &fakeGitHub{login: "camille", spaces: []github.Space{space("notium-notes"), space("travail")}}
	v := setupView(t, g)
	v.startSetup()
	v.askCode()
	v.wait(stepSpaces)
	v.tap("Voir mes autres espaces (1)")
	v.tap("travail")
	v.tap("Relier 2 espaces")
	v.wait(stepDone)
	a, b := addressOf("notium-notes"), addressOf("travail")
	kept := v.keyOf(b).Public()
	v.show(pageRepos)
	v.unlink(a)
	v.has("L'espace « notium-notes » est dissocié", "Notium BG, ", "sa clé de cet ordinateur")
	if v.keyOf(a).Public() != "" || v.keyOf(b).Public() != kept || kept == "" || v.Key.Public() == "" {
		t.Errorf("clés restantes %q", v.keyFiles())
	}
	if s := v.settings(); !slices.Equal(s.Repos, []string{b}) || len(s.GitHub) != 1 {
		t.Errorf("réglages %+v", s)
	}
	v.tap("Ouvrir GitHub")
	if !slices.Equal(v.opened, []string{"https://github.com/camille/notium-notes/settings/keys"}) {
		t.Errorf("page %q", v.opened)
	}
	v.tap("Terminer")
	if v.page != pageRepos {
		t.Errorf("page %v", v.page)
	}
}

// Bug signalé le 24/12/2026 : le seul bouton pour quitter l'écran d'un espace
// dissocié s'appelait « Plus tard », même une fois la clé supprimée sur GitHub.
func TestBug20261224UnlinkedScreenClosesWithFinish(t *testing.T) {
	v := setupView(t, &fakeGitHub{login: "camille", spaces: []github.Space{space("notium-notes")}})
	v.startSetup()
	v.askCode()
	v.wait(stepSpaces)
	v.tap("Relier cet espace")
	v.wait(stepDone)
	v.show(pageRepos)
	v.unlink(addressOf("notium-notes"))
	if strings.Contains(v.texts(), "Plus tard") {
		t.Errorf("« Plus tard » encore présent : %q", v.texts())
	}
	v.tap("Ouvrir GitHub")
	v.tap("Terminer")
	if v.page != pageRepos {
		t.Errorf("page %v", v.page)
	}
}

func TestExpiredAndRefusedCodes(t *testing.T) {
	g := &fakeGitHub{login: "camille", answers: []github.Answer{{State: github.Expired}, {State: github.Pending}, {State: github.Refused}}}
	v := setupView(t, g)
	v.startSetup()
	v.askCode()
	v.until("nouveau code", func() bool { return strings.Contains(v.texts(), "CODE-2") })
	v.has("Le code a expiré, en voici un nouveau.")
	v.wait(stepService)
	v.has("L'autorisation a été refusée sur GitHub")

	g.err = &github.Failure{Step: "code"}
	v.tap("GitHub")
	v.wait(stepFailed)
	v.has("GitHub ne répond pas.")
	g.err = nil
	v.tap("Réessayer")
	v.wait(stepCode)
}

// Bug signalé le 24/12/2026 : le code de GitHub ne pouvait pas être sélectionné
// à la souris, seul le bouton le copiait.
func TestBug20261224GitHubCodeCanBeSelected(t *testing.T) {
	v := setupView(t, &fakeGitHub{login: "camille", answers: make([]github.Answer, 100)}) // accord en attente
	v.startSetup()
	v.askCode()
	v.wait(stepCode)

	var code *widget.Label
	for _, o := range test.LaidOutObjects(v.setupPage) {
		if l, ok := o.(*widget.Label); ok && l.Text == v.setup.code.User {
			code = l
		}
	}
	if code == nil {
		t.Fatal("le code n'est pas un texte à sélectionner")
	}
	// De gauche à droite, sur toute la largeur du code.
	start, size := fyne.CurrentApp().Driver().AbsolutePositionForObject(code), code.Size()
	test.Drag(v.window.Canvas(), start.AddXY(size.Width-1, size.Height/2), size.Width-2, 0)
	// LaidOutObjects refait les objets internes du label : la sélection se lit
	// donc sur l'objet affiché, qui a le focus.
	selected := func() string {
		s, ok := v.window.Canvas().Focused().(interface{ SelectedText() string })
		if !ok {
			return ""
		}
		return s.SelectedText()
	}
	if got := selected(); got != v.setup.code.User {
		t.Fatalf("sélection à la souris : %q, attendu %q", got, v.setup.code.User)
	}

	// La sélection reste pendant l'attente de l'accord sur GitHub.
	page := v.setupPage.Objects[0]
	for range 3 {
		(<-v.after)()
	}
	v.Refresh()
	if v.setupPage.Objects[0] != page || selected() != v.setup.code.User {
		t.Error("la sélection a disparu pendant l'attente")
	}

	v.window.Canvas().Focused().(fyne.Shortcutable).TypedShortcut(&fyne.ShortcutCopy{})
	if got := v.app.Clipboard().Content(); got != v.setup.code.User {
		t.Errorf("Ctrl+C a copié %q", got)
	}
}

// Un accès SSH bloqué laisse réessayer sans redemander l'accord de GitHub, et
// abandonner supprime la clé du poste.
func TestBlockedSSHCanBeRetried(t *testing.T) {
	g := &fakeGitHub{login: "camille", spaces: []github.Space{space("notium-notes")}}
	v := setupView(t, g)
	v.refuse = func(string, string) error { return errNoResponse }
	v.startSetup()
	v.askCode()
	v.wait(stepSpaces)
	v.tap("Relier cet espace")
	v.wait(stepFailed)
	v.has("Certains réseaux d'entreprise bloquent cet accès")
	if len(v.settings().Repos) > 0 || len(v.keyFiles()) != 1 {
		t.Errorf("réglages %+v, clés %q", v.settings(), v.keyFiles())
	}
	v.tap("Réessayer")
	v.wait(stepFailed)
	if g.codes != 1 {
		t.Errorf("%d codes demandés", g.codes)
	}
	v.tap("Retour")
	if len(v.keyFiles()) != 0 {
		t.Errorf("clés gardées %q", v.keyFiles())
	}
}

// Changer de langue pendant l'assistant garde l'écran, la saisie et la
// vérification en cours ; aucun écran ne garde de français.
func TestSetupInEnglish(t *testing.T) {
	private := space("work")
	public := space("blog")
	public.Private = false
	g := &fakeGitHub{login: "camille", spaces: []github.Space{space("notium-notes"), private, public}, foreign: []string{"work"}}
	v := setupView(t, g)
	v.startSetup()
	v.restartSetup(stepAddress)
	v.setAddress("https://gitlab.com/camille/notes")
	v.useAddress()
	v.language.SetSelected("English")
	if v.page != pageSetup || !v.setup.busy || v.entry().Text != "https://gitlab.com/camille/notes" {
		t.Errorf("page %v, vérification oubliée ou adresse perdue", v.page)
	}
	v.wait(stepDone)
	check := func() {
		t.Helper()
		v.renderSetup()
		for _, s := range textsOf(v.setupPage) {
			if frenchText.MatchString(s) {
				t.Errorf("texte en français : %q", s)
			}
		}
	}
	check()
	v.startSetup()
	for _, step := range []setupStep{stepIntro, stepService, stepAddress, stepInstall, stepWorking} {
		v.restartSetup(step)
		check()
	}
	v.setAddress("??")
	v.useAddress()
	check()
	v.setup.url, v.setup.key = "git@gitlab.com:camille/other.git", "ssh-ed25519 AAAA"
	v.restartSetup(stepKey)
	check()
	for _, cause := range []string{"clé SSH refusée ou indisponible", "droit d'écriture manquant", "dépôt introuvable", "serveur injoignable", "disque plein"} {
		v.notify(func(l Lang) string { return accessFailure(l, errors.New("git push : code 128 ("+cause+")")) })
		check()
	}
	v.askCode()
	v.wait(stepCode)
	check()
	v.wait(stepSpaces)
	v.tap("View my other spaces (2)")
	v.tap("work")
	check()
	v.tap("Link 2 spaces")
	v.wait(stepSpaces)
	check()
	v.refuse = func(string, string) error { return errNoResponse }
	v.tap("Link this space")
	v.wait(stepFailed)
	check()
	v.setup.step = stepNoSpace
	check()
	v.showUnlinked(addressOf("notium-notes"), "notium-notes", "camille")
	check()
}

// Une ligne dont le texte s'allonge ou qui gagne un bouton reste lisible : rien
// ne se recouvre.
func TestSpaceRowsDoNotOverlap(t *testing.T) {
	v := setupView(t, &fakeGitHub{})
	url := addressOf("maison")
	if err := settings.Write(v.paths.Settings, settings.Settings{Repos: []string{url}, GitHub: map[string]string{url: "camille"}}); err != nil {
		t.Fatal(err)
	}
	v.show(pageRepos)
	v.Refresh()
	writeStatus(t, v.paths, settings.Status{Repo: url, Checked: now(), Error: "synchronisation : git fetch : code 128 (dépôt introuvable)"})
	v.Refresh()
	r := v.repos.rows[0]
	x := func(o fyne.CanvasObject) float32 { return v.app.Driver().AbsolutePositionForObject(o).X }
	if x(r.sync)+r.sync.MinSize().Width > x(r.reconnect) || x(r.reconnect)+r.reconnect.MinSize().Width > x(r.dissolve) || !r.reconnect.Visible() {
		t.Errorf("texte à %v (largeur %v), boutons à %v et %v", x(r.sync), r.sync.MinSize().Width, x(r.reconnect), x(r.dissolve))
	}
}
