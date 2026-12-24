package gui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/notium/notium-bg/internal/github"
	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/sshkey"
)

// CheckTimeout borne la vérification de l'accès à un dépôt.
const CheckTimeout = 30 * time.Second

// setupStep est un écran de l'assistant de configuration.
type setupStep int

const (
	stepIntro    setupStep = iota // ce que fait Notium BG
	stepService                   // GitHub ou configuration manuelle
	stepCode                      // code à saisir sur GitHub
	stepInstall                   // Notium n'est pas encore autorisé sur le compte
	stepSpaces                    // choix des espaces
	stepNoSpace                   // pas d'espace créé par Notium
	stepAddress                   // configuration manuelle : adresse
	stepKey                       // configuration manuelle : clé à autoriser
	stepWorking                   // dialogue avec GitHub en cours
	stepFailed                    // la mise en place n'a pas abouti
	stepDone                      // espaces reliés
	stepUnlinked                  // espace dissocié, clé à retirer chez l'hébergeur
)

// message est un texte dans la langue de la fenêtre, qui peut changer pendant
// l'assistant.
type message func(Lang) string

// setup est un parcours de l'assistant. Il n'est lu et changé que dans le fil de
// l'interface ; ce qui prend du temps passe par [View.inSetup].
//
// L'accès au compte GitHub ne vit que dans account : il est oublié dès que les
// clés sont déposées, et au plus tard quand l'assistant échoue, revient en
// arrière ou se ferme (CA-BG-15).
type setup struct {
	step setupStep
	// first dit que l'assistant a commencé par la présentation ; from est la
	// page où revenir.
	first bool
	from  pageName
	// reconnect est l'adresse de l'espace dont l'accès est à rétablir.
	reconnect string

	// ctx arrête le travail en cours quand on quitte l'écran qui l'attend.
	ctx    context.Context
	cancel context.CancelFunc
	// busy montre une vérification en cours sans quitter l'écran.
	busy bool
	// notice dit ce qui n'a pas marché, sur l'écran où le corriger.
	notice message

	code    github.Code
	renewed bool // le code précédent a expiré
	account github.Account
	login   string
	spaces  []*choice
	showAll bool // montrer aussi les espaces que Notium n'a pas créés

	address string // telle que saisie
	url     string // adresse SSH utilisée
	key     string // clé publique à autoriser

	// ready sont les espaces dont la clé est déposée, à vérifier puis à
	// enregistrer.
	ready []linked
	// done sont les espaces reliés, montrés à la fin.
	done []linked

	failure message
	detail  message
	retry   func()
}

// choice est un espace du compte GitHub.
type choice struct {
	github.Space
	linked, selected bool
}

func (c *choice) available() bool { return c.Private && !c.Archived && !c.linked }

// linked est un espace relié, ou en passe de l'être. login est le compte GitHub
// qui a servi, ou "" en configuration manuelle.
type linked struct{ url, login string }

// startSetup ouvre l'assistant : par la présentation tant qu'aucun espace n'est
// relié, sinon au choix du service.
func (v *View) startSetup() {
	s := v.openSetup()
	s.first = len(v.associated) == 0
	s.step = stepService
	if s.first {
		s.step = stepIntro
	}
	v.renderSetup()
}

func (v *View) openSetup() *setup {
	from := v.page
	if from == pageSetup {
		from = pageHome
	}
	v.closeSetup()
	v.setup = &setup{from: from}
	v.setup.ctx, v.setup.cancel = context.WithCancel(context.Background())
	v.show(pageSetup)
	return v.setup
}

// Reconnect rétablit l'accès à l'espace [url], sans toucher aux autres : par
// GitHub s'il a été relié ainsi, sinon en montrant sa clé.
func (v *View) Reconnect(url string) {
	s := v.openSetup()
	s.reconnect = url
	if v.accounts[url] != "" {
		v.askCode()
		return
	}
	s.url, s.address = url, url
	v.showKey()
}

// closeSetup abandonne l'assistant.
func (v *View) closeSetup() {
	if v.setup != nil {
		v.setup.cancel()
		v.dropAccess()
		v.setup = nil
	}
}

// dropAccess oublie le compte GitHub, et supprime du poste les clés d'espaces
// qui n'ont pas été reliés.
func (v *View) dropAccess() {
	s := v.setup
	if s.account != nil {
		s.account.Forget()
		s.account = nil
	}
	v.removeKeys(s.ready, s.reconnect)
	s.ready = nil
}

func (v *View) removeKeys(list []linked, keep string) {
	for _, l := range list {
		if l.url != keep {
			_ = v.keyOf(l.url).Remove()
		}
	}
}

func (v *View) keyOf(url string) sshkey.Key { return v.Key.ForSpace(repos.ID(url)) }

// restartSetup arrête le travail en cours et passe à l'écran [step].
func (v *View) restartSetup(step setupStep) {
	s := v.setup
	s.cancel()
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.step, s.busy, s.notice = step, false, nil
	v.renderSetup()
}

// setupBack est le bouton « Retour » de l'assistant.
func (v *View) setupBack() {
	s := v.setup
	switch {
	case s.step == stepIntro, s.step == stepDone, s.step == stepUnlinked, s.reconnect != "", s.step == stepService && !s.first:
		v.show(s.from)
		return
	case s.step == stepService:
		v.restartSetup(stepIntro)
	case s.step == stepKey:
		v.restartSetup(stepAddress)
	default:
		v.dropAccess()
		v.restartSetup(stepService)
	}
}

// inSetup lance [work] hors du fil de l'interface, puis la fonction qu'il rend
// dans ce fil. Si l'écran a été quitté entre-temps, c'est [dropped] qui est
// lancée.
func (v *View) inSetup(work func(context.Context) (next func()), dropped func()) {
	ctx := v.setup.ctx
	go func() {
		next := work(ctx)
		v.do(func() {
			if ctx.Err() == nil {
				next()
			} else if dropped != nil {
				dropped()
			}
		})
	}()
}

// pause attend [d], ou la fin de [ctx].
func pause(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// failSetup montre l'échec [text], avec de quoi réessayer. L'accès au compte est
// oublié.
func (v *View) failSetup(text, detail message, retry func()) {
	s := v.setup
	if s.account != nil {
		s.account.Forget()
		s.account = nil
	}
	s.failure, s.detail, s.retry = text, detail, retry
	v.restartSetup(stepFailed)
}

func (v *View) failGitHub(err error) {
	v.failSetup(func(l Lang) string {
		return l.T("Vérifiez votre connexion, puis réessayez. Vos notes en ligne ne sont pas modifiées.",
			"Check your connection, then try again. Your notes online are not changed.")
	}, func(l Lang) string { return githubFailure(l, err) }, v.askCode)
}

// githubFailure dit ce que GitHub a répondu, sans nommer ni compte ni espace.
func githubFailure(l Lang, err error) string {
	var f *github.Failure
	switch {
	case !errors.As(err, &f):
		return err.Error()
	case f.Status == 0:
		return l.T("GitHub ne répond pas.", "GitHub does not respond.")
	}
	return fmt.Sprintf(l.T("GitHub a répondu : code %d.", "GitHub answered: code %d."), f.Status)
}

// noAnswer dit que [err] est une coupure du réseau : pendant une attente, on
// repose la question.
func noAnswer(err error) bool {
	var f *github.Failure
	return errors.As(err, &f) && f.Status == 0
}

// askCode demande un code à GitHub et attend qu'il soit accepté.
func (v *View) askCode() {
	v.dropAccess()
	v.restartSetup(stepWorking)
	v.newCode(false)
}

func (v *View) newCode(renewed bool) {
	v.inSetup(func(ctx context.Context) func() {
		code, err := v.github.RequestCode(ctx)
		return func() {
			if err != nil {
				v.failGitHub(err)
				return
			}
			s := v.setup
			s.code, s.renewed, s.step = code, renewed, stepCode
			v.renderSetup()
			v.waitForCode(code, code.Interval)
		}
	}, nil)
}

func (v *View) waitForCode(code github.Code, every time.Duration) {
	var answer github.Answer
	v.inSetup(func(ctx context.Context) func() {
		pause(ctx, every)
		var err error
		answer, err = v.github.CheckCode(ctx, code)
		return func() {
			switch {
			case noAnswer(err):
				v.waitForCode(code, every)
			case err != nil:
				v.failGitHub(err)
			case answer.State == github.Pending:
				v.waitForCode(code, every)
			case answer.State == github.SlowDown:
				v.waitForCode(code, every+5*time.Second)
			case answer.State == github.Expired:
				v.newCode(true)
			case answer.State == github.Refused:
				v.refuseCode()
			default:
				v.setup.account = answer.Account
				v.setup.step = stepWorking
				v.renderSetup()
				v.findSpaces()
			}
		}
	}, func() {
		// Accepté juste après l'abandon.
		if answer.Account != nil {
			answer.Account.Forget()
		}
	})
}

func (v *View) refuseCode() {
	refused := func(l Lang) string {
		return l.T("L'autorisation a été refusée sur GitHub. Rien n'a été relié.", "The authorization was refused on GitHub. Nothing was linked.")
	}
	if v.setup.reconnect != "" {
		v.failSetup(refused, nil, v.askCode)
		return
	}
	v.restartSetup(stepService)
	v.setup.notice = refused
	v.renderSetup()
}

// findSpaces cherche les espaces du compte. Tant que Notium n'y est pas
// autorisé, il attend l'accord de la personne.
func (v *View) findSpaces() {
	account := v.setup.account
	v.inSetup(func(ctx context.Context) func() {
		list, installed, err := account.Spaces(ctx)
		login := ""
		if err == nil {
			login, err = account.Login(ctx)
		}
		return func() {
			s := v.setup
			waiting := s.step == stepInstall
			switch {
			case waiting && noAnswer(err):
				v.waitForInstall()
			case err != nil:
				v.failGitHub(err)
			case !installed:
				if !waiting {
					s.step = stepInstall
					v.renderSetup()
				}
				v.waitForInstall()
			default:
				s.login = login
				v.showSpaces(list)
			}
		}
	}, nil)
}

func (v *View) waitForInstall() {
	v.inSetup(func(ctx context.Context) func() {
		pause(ctx, v.installEvery)
		return v.findSpaces
	}, nil)
}

// showSpaces propose les espaces [list], celui de Notium coché d'avance. Notium
// BG n'en crée jamais : c'est à Notium de le faire (CA-BG-12).
func (v *View) showSpaces(list []github.Space) {
	s := v.setup
	if s.reconnect != "" {
		for _, one := range list {
			if repos.Same(one.Address(), s.reconnect) {
				v.link([]github.Space{one})
				return
			}
		}
		v.wrongAccount()
		return
	}
	made := github.MadeByNotium(list, s.login)
	s.spaces, s.showAll = nil, false
	for i := range list {
		c := &choice{Space: list[i], linked: slices.ContainsFunc(v.associated, func(url string) bool { return repos.Same(url, list[i].Address()) })}
		if &list[i] == made {
			c.selected = c.available()
			s.showAll = !c.selected
		}
		s.spaces = append(s.spaces, c)
	}
	s.step = stepSpaces
	if made == nil {
		s.step = stepNoSpace
	}
	v.renderSetup()
}

func (v *View) wrongAccount() {
	s := v.setup
	login, name, expected := s.login, repos.Name(s.reconnect, v.associated), v.accounts[s.reconnect]
	v.failSetup(func(l Lang) string {
		if strings.EqualFold(login, expected) {
			return fmt.Sprintf(l.T("L'espace « %s » n'existe plus sur le compte GitHub %s, ou Notium n'y est pas autorisé.",
				"The “%s” space no longer exists on the %s GitHub account, or Notium is not allowed to access it."), name, login)
		}
		return fmt.Sprintf(l.T("Le compte GitHub %s n'ouvre pas l'espace « %s ». Dans votre navigateur, connectez-vous à GitHub avec le compte %s, puis réessayez.",
			"The %s GitHub account does not open the “%s” space. In your browser, sign in to GitHub with the %s account, then try again."), login, name, expected)
	}, nil, v.askCode)
}

// selectedSpaces rend les espaces cochés.
func (s *setup) selectedSpaces() []github.Space {
	var list []github.Space
	for _, c := range s.spaces {
		if c.selected && c.available() {
			list = append(list, c.Space)
		}
	}
	return list
}

// link vérifie que les espaces [list] sont ceux de notes Notium, y dépose une clé
// à chacun, puis oublie l'accès au compte. Rien n'est relié si l'un ne convient
// pas.
func (v *View) link(list []github.Space) {
	s := v.setup
	account, login, reconnect, title := s.account, s.login, s.reconnect, v.keyTitle()
	s.step, s.notice = stepWorking, nil
	v.renderSetup()
	var ready []linked
	v.inSetup(func(ctx context.Context) func() {
		for _, one := range list {
			ok, err := one.Private && !one.Archived, error(nil)
			if ok {
				ok, err = account.Recognized(ctx, one)
			}
			if err != nil {
				return func() { v.failGitHub(err) }
			}
			if !ok {
				return func() { v.refuseSpace(one) }
			}
		}
		for _, one := range list {
			l := linked{one.Address(), login}
			ready = append(ready, l)
			if err := v.depositKey(ctx, account, one, title, reconnect != ""); err != nil {
				return func() {
					v.removeKeys(ready, reconnect)
					v.failGitHub(err)
				}
			}
		}
		account.Forget()
		return func() {
			s.account = nil
			if reconnect != "" {
				ready[0].url = reconnect // La même, telle qu'enregistrée.
			}
			s.ready = ready
			v.checkReady()
		}
	}, func() { v.removeKeys(ready, reconnect) })
}

func (v *View) refuseSpace(one github.Space) {
	notice := func(l Lang) string {
		if !one.Private {
			return fmt.Sprintf(l.T("L'espace « %s » est public : tout le monde pourrait lire vos notes.", "The “%s” space is public: anyone could read your notes."), one.Name)
		}
		return fmt.Sprintf(l.T("L'espace « %s » ne contient pas de notes Notium. Il n'a pas été relié.", "The “%s” space does not hold Notium notes. It was not linked."), one.Name)
	}
	if v.setup.reconnect != "" {
		v.failSetup(notice, nil, v.askCode)
		return
	}
	for _, c := range v.setup.spaces {
		if c.Space == one {
			c.selected = false
		}
	}
	v.setup.showAll = true
	v.setup.step, v.setup.notice = stepSpaces, notice
	v.renderSetup()
}

// keyTitle nomme la clé chez GitHub, pour la reconnaître plus tard : « Notium BG,
// pc-camille ».
func (v *View) keyTitle() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		return v.Name
	}
	return v.Name + ", " + host
}

// depositKey dépose dans l'espace [one] sa propre clé. Pour rétablir un accès,
// celle du poste est reprise si elle existe encore.
func (v *View) depositKey(ctx context.Context, account github.Account, one github.Space, title string, reuse bool) error {
	key := v.keyOf(one.Address())
	if !reuse {
		if err := key.Remove(); err != nil {
			return err // Reste d'un essai abandonné.
		}
	}
	for range 2 {
		if err := key.Ensure(); err != nil {
			return err
		}
		result, err := account.AddKey(ctx, one, title, key.Public())
		if err != nil || result != github.KeyUsedElsewhere {
			return err
		}
		if err := key.Remove(); err != nil {
			return err
		}
	}
	return errors.New("clé refusée par GitHub")
}

// checkReady vérifie que les clés déposées ouvrent les espaces, puis enregistre
// ceux-ci. GitHub met parfois quelques secondes à connaître une nouvelle clé.
func (v *View) checkReady() {
	s := v.setup
	v.restartSetup(stepWorking)
	ready := s.ready
	v.inSetup(func(ctx context.Context) func() {
		for _, l := range ready {
			var err error
			for attempt := range 3 {
				if attempt > 0 {
					pause(ctx, v.keyRetry)
				}
				if err = v.checkAccess(ctx, l.url, v.keyOf(l.url).Config()); err == nil || !accessLost(err.Error()) {
					break
				}
			}
			if err != nil {
				return func() { v.failAccess(err) }
			}
		}
		return func() { v.finishSetup(ready) }
	}, nil)
}

func (v *View) failAccess(err error) {
	v.failSetup(func(l Lang) string {
		return l.T("L'ordinateur n'arrive pas à ouvrir vos notes. Vérifiez votre connexion, puis réessayez. Certains réseaux d'entreprise bloquent cet accès (SSH).",
			"This computer cannot open your notes. Check your connection, then try again. Some company networks block this access (SSH).")
	}, func(l Lang) string { return capitalize(l.service(gitrepo.Explain(err))) }, v.checkReady)
}

// checkAccess vérifie que le dépôt [url] se lit et s'écrit, en un temps limité.
func (v *View) checkAccess(ctx context.Context, url, sshConfig string) error {
	limited, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	err := v.check(limited, url, sshConfig)
	if err != nil && errors.Is(limited.Err(), context.DeadlineExceeded) {
		return errNoResponse
	}
	return err
}

var errNoResponse = errors.New("git ls-remote : code 128 (serveur injoignable)")

// finishSetup enregistre les espaces [list] dans les réglages : le service les
// clonera aussitôt.
func (v *View) finishSetup(list []linked) {
	s := v.setup
	err := v.saveSettings(v.lang, func(all *settings.Settings) {
		if all.GitHub == nil {
			all.GitHub = map[string]string{}
		}
		for _, l := range list {
			if !slices.Contains(all.Repos, l.url) {
				all.Repos = append(all.Repos, l.url)
			}
			if l.login != "" {
				all.GitHub[l.url] = l.login
			}
		}
	})
	if err != nil {
		v.failSetup(func(Lang) string { return err.Error() }, nil, func() { v.finishSetup(list) })
		return
	}
	for _, l := range list {
		// L'échec noté avant cet instant ne compte plus : voir [View.statusOf].
		if key := v.keyOf(l.url); key.Config() != "" {
			at := time.Now()
			_ = os.Chtimes(key.Path, at, at)
		}
	}
	s.ready, s.done = nil, list
	v.restartSetup(stepDone)
	v.Refresh()
}

// setAddress suit la saisie de l'adresse, et rend l'adresse SSH qui servira si
// elle est différente (CA-BG-17).
func (v *View) setAddress(text string) (converted string) {
	s := v.setup
	s.address = text
	if url, err := repos.SSHAddress(text); err == nil && url != strings.TrimSpace(text) {
		return url
	}
	return ""
}

// useAddress essaie d'abord la clé commune, et montre une clé propre au dépôt si
// elle ne l'ouvre pas en écriture.
func (v *View) useAddress() {
	s := v.setup
	url, err := repos.SSHAddress(s.address)
	if err != nil {
		v.notify(func(l Lang) string {
			return l.T("Ce n'est pas l'adresse d'un dépôt. Exemple : ", "This is not the address of a repository. Example: ") + addressExample(l)
		})
		return
	}
	for _, u := range v.associated {
		if repos.Same(u, url) {
			v.notify(func(l Lang) string {
				return l.T("Ce dépôt est déjà relié : ", "This repository is already linked: ") + u
			})
			return
		}
	}
	s.url, s.notice, s.busy = url, nil, true
	v.renderSetup()
	v.inSetup(func(ctx context.Context) func() {
		err := v.checkAccess(ctx, url, v.Key.Config())
		return func() {
			switch {
			case err == nil:
				_ = v.keyOf(url).Remove() // Reste d'un essai précédent, qui passerait avant.
				v.finishSetup([]linked{{url: url}})
			case repos.Local(url) || !needsKey(err.Error()):
				v.notify(func(l Lang) string { return accessFailure(l, err) })
			default:
				v.showKey()
			}
		}
	}, nil)
}

// addressExample est le même exemple que dans Notium.
func addressExample(l Lang) string {
	return l.T("git@example.org:moi/notes.git", "git@example.org:me/notes.git")
}

func (v *View) notify(notice message) {
	v.setup.busy, v.setup.notice = false, notice
	v.renderSetup()
}

// showKey crée la clé du dépôt au besoin, et la montre.
func (v *View) showKey() {
	key := v.keyOf(v.setup.url)
	if err := key.Ensure(); err != nil {
		v.failSetup(func(Lang) string { return err.Error() }, nil, v.showKey)
		return
	}
	v.setup.key = key.Public()
	v.restartSetup(stepKey)
}

// verifyKey relie le dépôt si sa clé est maintenant autorisée.
func (v *View) verifyKey() {
	s := v.setup
	url := s.url
	s.busy, s.notice = true, nil
	v.renderSetup()
	v.inSetup(func(ctx context.Context) func() {
		err := v.checkAccess(ctx, url, v.keyOf(url).Config())
		return func() {
			if err != nil {
				v.notify(func(l Lang) string { return accessFailure(l, err) })
				return
			}
			v.finishSetup([]linked{{url: url}})
		}
	}, nil)
}

// accessFailure dit, en configuration manuelle, pourquoi le dépôt ne s'ouvre pas.
func accessFailure(l Lang, err error) string {
	failure := err.Error()
	switch {
	case strings.Contains(failure, "(clé SSH refusée"):
		return l.T("Accès refusé : votre hébergeur ne connaît pas encore cette clé.", "Access denied: your host does not know this key yet.")
	case strings.Contains(failure, "(droit d'écriture manquant"):
		return l.T("La clé est connue, mais sans le droit d'écriture. Ajoutez-le chez votre hébergeur, puis réessayez.",
			"The key is known, but without write access. Add it at your host, then try again.")
	case strings.Contains(failure, "(dépôt introuvable"):
		return l.T("Dépôt introuvable. Vérifiez l'adresse, et que la clé est ajoutée à ce dépôt.", "Repository not found. Check the address, and that the key is added to this repository.")
	case strings.Contains(failure, "(serveur injoignable"):
		return l.T("Le serveur ne répond pas. Vérifiez l'adresse et votre connexion.", "The server does not respond. Check the address and your connection.")
	}
	return l.T("Accès au dépôt impossible : ", "Cannot access the repository: ") + l.service(gitrepo.Explain(err))
}

// needsKey dit qu'une clé propre au dépôt peut résoudre l'échec [failure].
func needsKey(failure string) bool {
	return accessLost(failure) || strings.Contains(failure, "(accès au dépôt refusé") || strings.Contains(failure, "(hôte SSH non reconnu")
}

// accessLost dit que l'hébergeur a répondu et refuse la clé. Une panne de réseau
// n'en est jamais une (CA-BG-20).
func accessLost(failure string) bool {
	return strings.Contains(failure, "(clé SSH refusée") || strings.Contains(failure, "(droit d'écriture manquant") || strings.Contains(failure, "(dépôt introuvable")
}
