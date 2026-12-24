// Package runner fait tourner le service sur les dépôts des notes associés :
// il lit les réglages, clone chaque dépôt s'il le faut, transcrit un
// enregistrement à la fois, le plus ancien d'abord, tous dépôts confondus,
// nettoie ce qui restait d'un dépôt dissocié, et écrit l'état de chaque dépôt
// pour la fenêtre de suivi.
//
// Les dépôts ne se gênent pas : la panne de l'un n'arrête pas les autres, et
// ajouter ou dissocier un dépôt n'interrompt que le travail du dépôt dissocié.
package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/notium/notium-bg/internal/atomicfile"
	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/service"
	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/tasks"
	"github.com/notium/notium-bg/internal/transcribe"
)

// Config règle le passage.
type Config struct {
	// Settings est le fichier des réglages écrit par la fenêtre.
	Settings string
	// State est le dossier d'état ; ce que Notium BG garde pour chaque dépôt
	// y a son dossier (package repos).
	State string
	Log   service.Logger
	// RepoLog rend le journal des événements du dépôt nommé [name].
	RepoLog func(name string) service.Logger
	// Service prépare le service d'un dépôt ; [service.Config.Repo],
	// [service.Config.Store], [service.Config.Log] et [service.Config.Calm],
	// qui vient des réglages, y sont fixés par le runner.
	Service service.Config
	Now     func() time.Time
}

// ErrNoRepo signale qu'aucun dépôt n'est associé.
var ErrNoRepo = errors.New("aucun dépôt des notes associé")

// watchEvery est le délai entre deux lectures des réglages, pour voir vite un
// dépôt ajouté ou dissocié.
const watchEvery = time.Second

// Runner enchaîne les passages.
type Runner struct {
	cfg    Config
	stores map[repos.Dir]*tasks.Store
	// urls sont les dépôts associés vus en dernier par le passage.
	urls []string
}

// New prépare le runner.
func New(cfg Config) *Runner {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Runner{cfg: cfg, stores: map[repos.Dir]*tasks.Store{}}
}

// Run répète [Runner.Pass] toutes les [interval], et dès qu'un dépôt est
// ajouté ou dissocié, jusqu'à l'annulation de [ctx]. Pass écrit lui-même ses
// erreurs dans le journal.
func (r *Runner) Run(ctx context.Context, interval time.Duration) {
	for ctx.Err() == nil {
		_ = r.Pass(ctx)
		pause, cancel := context.WithTimeout(ctx, interval)
		r.watch(pause, func(s settings.Settings) bool { return !equal(s.Repos, r.urls) })
		cancel()
	}
}

// watch attend que les réglages remplissent [cond], et dit si c'est arrivé
// avant la fin de [ctx].
func (r *Runner) watch(ctx context.Context, cond func(settings.Settings) bool) bool {
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
			if s, err := settings.Read(r.cfg.Settings); err == nil && cond(s) {
				return true
			}
		}
	}
}

// has dit si [url] est encore associé, à la même adresse.
func has(urls []string, url string) bool {
	for _, u := range urls {
		if u == url {
			return true
		}
	}
	return false
}

// equal dit si [a] et [b] contiennent les mêmes adresses.
func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, u := range a {
		if !has(b, u) {
			return false
		}
	}
	return true
}

// work est le travail d'un dépôt dans un passage.
type work struct {
	url    string
	name   string
	log    service.Logger
	svc    *service.Service
	voices []string // à traiter, les plus anciens d'abord
	done   bool     // passage terminé pour ce dépôt, réussi ou non
	empty  bool     // rien n'a encore été envoyé dans ce dépôt
}

// Pass fait un passage sur tous les dépôts associés. Il relit les réglages
// avant chaque enregistrement : un dépôt ajouté est pris en compte aussitôt
// après l'enregistrement en cours, un dépôt dissocié est abandonné sans
// attendre. L'erreur rendue rassemble celles des dépôts, déjà au journal.
func (r *Runner) Pass(ctx context.Context) error {
	engine := &sharedEngine{open: r.cfg.Service.OpenEngine}
	defer engine.close()
	works := map[string]*work{}
	var failures []error
	first := true
passage:
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		s, err := settings.Read(r.cfg.Settings)
		if err != nil {
			// Surtout ne rien nettoyer : la liste des dépôts est inconnue.
			err = fmt.Errorf("réglages illisibles : %w", err)
			r.cfg.Log.Error("passage", err)
			return errors.Join(append(failures, err)...)
		}
		if first || !equal(s.Repos, r.urls) {
			first, r.urls = false, s.Repos
			for url := range works {
				if !has(s.Repos, url) {
					delete(works, url)
				}
			}
			if err := r.clean(ctx, s.Repos); err != nil {
				r.cfg.Log.Error("dissociation", err)
				failures = append(failures, err)
			}
		}

		var next *work
		for _, url := range s.Repos {
			w := works[url]
			if w == nil {
				w = &work{url: url, name: repos.Name(url, s.Repos)}
				w.log = r.cfg.RepoLog(w.name)
				works[url] = w
				stopped, err := r.guard(ctx, url, func(ctx context.Context) error {
					return r.prepare(ctx, w, s.Calm(), engine)
				})
				if stopped {
					delete(works, url)
					continue passage
				}
				if err != nil {
					failures = append(failures, r.finish(w, err))
				} else if len(w.voices) == 0 {
					if !w.empty {
						err = w.svc.Finish()
					}
					if err := r.finish(w, err); err != nil {
						failures = append(failures, err)
					}
				}
			}
			if !w.done && (next == nil || service.Older(w.voices[0], next.voices[0])) {
				next = w
			}
		}
		if next == nil {
			// Tout est fait, sauf si la liste a changé entre-temps.
			latest, err := settings.Read(r.cfg.Settings)
			if err == nil && !equal(latest.Repos, s.Repos) {
				continue
			}
			if len(s.Repos) == 0 {
				return errors.Join(append(failures, ErrNoRepo)...)
			}
			return errors.Join(failures...)
		}

		voice := next.voices[0]
		stopped, err := r.guard(ctx, next.url, func(ctx context.Context) error {
			return next.svc.Process(ctx, voice)
		})
		if stopped {
			delete(works, next.url)
			continue
		}
		next.voices = next.voices[1:]
		if err == nil && len(next.voices) > 0 {
			continue
		}
		if err := r.finish(next, errors.Join(err, next.svc.Finish())); err != nil {
			failures = append(failures, err)
		}
	}
}

// guard lance [f], annulée dès que le dépôt [url] est dissocié. stopped dit
// si [f] a été arrêtée, par cette dissociation ou par la fin de [ctx].
func (r *Runner) guard(ctx context.Context, url string, f func(context.Context) error) (stopped bool, err error) {
	running, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		if r.watch(running, func(s settings.Settings) bool { return !has(s.Repos, url) }) {
			cancel()
		}
	}()
	err = f(running)
	return running.Err() != nil, err
}

// prepare ouvre le clone de [w], créé au besoin, et cherche son travail.
func (r *Runner) prepare(ctx context.Context, w *work, calm time.Duration, engine *sharedEngine) error {
	dir := repos.DirOf(r.cfg.State, w.url)
	if err := os.MkdirAll(string(dir), 0o700); err != nil {
		return err
	}
	current, err := gitrepo.CloneURL(ctx, dir.Clone())
	if err != nil {
		return err
	}
	if current != "" && current != w.url {
		// Même dépôt, associé de nouveau sous une autre adresse : seul le
		// clone est à refaire.
		if err := os.RemoveAll(dir.Clone()); err != nil {
			return err
		}
	}
	repo, err := gitrepo.Open(ctx, w.url, dir.Clone())
	if errors.Is(err, gitrepo.ErrEmpty) {
		w.empty = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("clonage : %w", err)
	}
	store := r.stores[dir]
	if store == nil {
		if store, err = tasks.Open(dir.Tasks()); err != nil {
			return fmt.Errorf("état des transcriptions : %w", err)
		}
		r.stores[dir] = store
	}
	cfg := r.cfg.Service
	cfg.Repo, cfg.Store, cfg.Log, cfg.Calm = repo, store, w.log, calm
	cfg.OpenEngine = engine.get
	w.svc = service.New(cfg)
	w.voices, err = w.svc.Prepare(ctx)
	return err
}

// finish termine le passage du dépôt [w] : son erreur [err] va au journal et
// dans son état, et revient précédée de son nom.
func (r *Runner) finish(w *work, err error) error {
	w.done = true
	if err != nil {
		w.log.Error("passage", err)
	}
	if werr := r.report(w, err); werr != nil {
		w.log.Error("état", werr)
		err = errors.Join(err, werr)
	}
	if err != nil {
		return fmt.Errorf("%s : %w", w.name, err)
	}
	return nil
}

// report écrit l'état du dépôt [w] après un passage qui a donné [err].
func (r *Runner) report(w *work, err error) error {
	path := repos.DirOf(r.cfg.State, w.url).Status()
	last, _ := settings.ReadStatus(path)
	now := r.cfg.Now()
	s := settings.Status{Repo: w.url, Checked: now, Synced: now, Empty: w.empty}
	if err != nil {
		s.Synced = last.Synced
		s.Error = gitrepo.Explain(err)
		s.Failures, s.FailingSince = 1, now
		if last.Error != "" {
			s.Failures, s.FailingSince = max(last.Failures, 1)+1, last.FailingSince
			if s.FailingSince.IsZero() {
				s.FailingSince = last.Checked
			}
		}
	}
	return settings.WriteStatus(path, s)
}

// clean range l'état d'avant la gestion de plusieurs dépôts, puis supprime le
// clone et l'état des dépôts qui ne sont plus dans [urls]. Ce qui y a été
// envoyé y reste.
func (r *Runner) clean(ctx context.Context, urls []string) error {
	if err := r.migrate(ctx); err != nil {
		return fmt.Errorf("reprise de l'ancien état : %w", err)
	}
	orphans, err := repos.Orphans(r.cfg.State, urls)
	for _, dir := range orphans {
		log := r.cfg.Log
		if s, _ := settings.ReadStatus(dir.Status()); s.Repo != "" {
			log = r.cfg.RepoLog(repos.Name(s.Repo, urls))
		}
		// L'état du service part en dernier : il nomme le dépôt si la
		// suppression doit être reprise.
		delete(r.stores, dir)
		rerr := os.RemoveAll(dir.Clone())
		if rerr == nil {
			rerr = os.RemoveAll(string(dir))
		}
		if rerr != nil {
			err = errors.Join(err, rerr)
			continue
		}
		log.Info("dissociation", "clone et état des transcriptions supprimés")
	}
	return err
}

// migrate donne son dossier au dépôt unique des versions jusqu'à la 0.5.0 :
// ni nouveau clonage, ni transcription perdue. Le clone est déplacé en
// dernier : interrompue, la reprise recommence.
func (r *Runner) migrate(ctx context.Context) error {
	old := repos.Dir(r.cfg.State)
	url, err := gitrepo.CloneURL(ctx, old.Clone())
	if err != nil {
		return err
	}
	files := []string{"taches.json", "relancer", "service.json", "depot"}
	if url == "" {
		// Jamais cloné : rien à reprendre.
		for _, name := range append(files, "depot.clone") {
			if err := os.RemoveAll(filepath.Join(string(old), name)); err != nil {
				return err
			}
		}
		return nil
	}
	dir := repos.DirOf(r.cfg.State, url)
	if err := os.MkdirAll(string(dir), 0o700); err != nil {
		return err
	}
	for _, name := range files {
		from, to := filepath.Join(string(old), name), filepath.Join(string(dir), name)
		if _, err := os.Lstat(from); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if _, err := os.Lstat(to); err == nil {
			if err := os.RemoveAll(from); err != nil {
				return err
			}
		} else if err := atomicfile.Rename(from, to); err != nil {
			return err
		}
	}
	r.cfg.Log.Info("reprise de l'ancien état", "clone et transcriptions du dépôt gardés")
	return nil
}

// sharedEngine garde le moteur chargé d'un dépôt à l'autre pendant un passage :
// le modèle pèse 3 Go.
type sharedEngine struct {
	open   func() (transcribe.Engine, error)
	engine transcribe.Engine
}

// borrowed est le moteur prêté à un dépôt, que le passage libère lui-même.
type borrowed struct{ transcribe.Engine }

func (borrowed) Close() error { return nil }

func (e *sharedEngine) get() (transcribe.Engine, error) {
	if e.engine == nil {
		engine, err := e.open()
		if err != nil {
			return nil, err
		}
		e.engine = engine
	}
	return borrowed{e.engine}, nil
}

func (e *sharedEngine) close() {
	if e.engine != nil {
		e.engine.Close()
	}
}
