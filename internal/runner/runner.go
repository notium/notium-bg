// Package runner fait tourner le service sur le dépôt des notes associé :
// il lit les réglages à chaque passage, clone le dépôt s'il le faut, repart
// de zéro si le dépôt a changé, nettoie s'il a été dissocié, et écrit l'état
// du service pour la fenêtre de suivi.
package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/service"
	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/tasks"
)

// Config règle le passage.
type Config struct {
	// Settings est le fichier des réglages écrit par la fenêtre.
	Settings string
	// Clone est le dossier du clone de Notium BG.
	Clone string
	// Status est le fichier d'état lu par la fenêtre.
	Status string
	Store  *tasks.Store
	Log    service.Logger
	// Service prépare le service pour un clone ; [service.Config.Repo] et
	// [service.Config.Store] y sont fixés par le runner, et
	// [service.Config.Calm], s'il est nul, vient des réglages.
	Service service.Config
	Now     func() time.Time
}

// ErrNoRepo signale qu'aucun dépôt n'est associé.
var ErrNoRepo = errors.New("aucun dépôt des notes associé")

// watchEvery est le délai entre deux lectures des réglages, pour voir vite un
// changement de dépôt ou une dissociation.
const watchEvery = time.Second

// Runner enchaîne les passages.
type Runner struct {
	cfg  Config
	last settings.Status
}

// New prépare le runner.
func New(cfg Config) *Runner {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	r := &Runner{cfg: cfg}
	r.last, _ = settings.ReadStatus(cfg.Status)
	return r
}

// Run répète [Runner.Pass] toutes les [interval], et dès que le dépôt des
// réglages change, jusqu'à l'annulation de [ctx].
func (r *Runner) Run(ctx context.Context, interval time.Duration) {
	for {
		if err := r.Pass(ctx); err != nil && ctx.Err() == nil && !errors.Is(err, ErrNoRepo) {
			r.cfg.Log.Error("passage", err)
		}
		pause, cancel := context.WithTimeout(ctx, interval)
		r.watch(pause, r.last.Repo)
		cancel()
		if ctx.Err() != nil {
			return
		}
	}
}

// watch attend que le dépôt des réglages ne soit plus [url], et dit si c'est
// arrivé avant la fin de [ctx].
func (r *Runner) watch(ctx context.Context, url string) bool {
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
			if s, err := settings.Read(r.cfg.Settings); err == nil && s.Repo != url {
				return true
			}
		}
	}
}

// Pass fait un passage sur le dépôt associé. Si le dépôt change ou est
// dissocié entre-temps, il abandonne le travail en cours et recommence avec
// les nouveaux réglages.
func (r *Runner) Pass(ctx context.Context) error {
	for {
		s, err := settings.Read(r.cfg.Settings)
		if err != nil {
			return r.report("", fmt.Errorf("réglages illisibles : %w", err))
		}
		pass, cancel := context.WithCancel(ctx)
		go func() {
			if r.watch(pass, s.Repo) {
				cancel()
			}
		}()
		err = r.pass(pass, s)
		changed := pass.Err() != nil && ctx.Err() == nil
		cancel()
		if !changed {
			return err
		}
	}
}

// pass fait un passage avec les réglages [s].
func (r *Runner) pass(ctx context.Context, s settings.Settings) error {
	url := s.Repo

	current, err := gitrepo.CloneURL(ctx, r.cfg.Clone)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return r.report(url, err)
	}
	if current != "" && current != url {
		// Dépôt changé ou dissocié : le clone et les tâches appartenaient à
		// l'ancien dépôt. Ce qui a été envoyé y reste.
		if err := os.RemoveAll(r.cfg.Clone); err != nil {
			return r.report(url, err)
		}
		if err := r.cfg.Store.Reset(); err != nil {
			return r.report(url, err)
		}
		event := "changement de dépôt"
		if url == "" {
			event = "dissociation"
		}
		r.cfg.Log.Info(event, "clone et tâches de l'ancien dépôt supprimés")
	}
	if url == "" {
		r.report("", nil)
		return ErrNoRepo
	}

	repo, err := gitrepo.Open(ctx, url, r.cfg.Clone)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return r.report(url, fmt.Errorf("clonage : %w", err))
	}
	cfg := r.cfg.Service
	cfg.Repo, cfg.Store = repo, r.cfg.Store
	if cfg.Calm == 0 {
		cfg.Calm = s.Calm()
	}
	err = service.New(cfg).RunOnce(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return r.report(url, err)
}

// report écrit l'état du service et rend [err].
func (r *Runner) report(url string, err error) error {
	now := r.cfg.Now()
	s := settings.Status{Repo: url, Checked: now, FixedCalm: r.cfg.Service.Calm}
	if url == r.last.Repo {
		s.Synced = r.last.Synced
	}
	if err != nil {
		s.Error = gitrepo.Explain(err)
		s.Failures, s.FailingSince = 1, now
		if r.last.Error != "" && url == r.last.Repo {
			s.Failures, s.FailingSince = max(r.last.Failures, 1)+1, r.last.FailingSince
			if s.FailingSince.IsZero() {
				s.FailingSince = r.last.Checked
			}
		}
	} else if url != "" {
		s.Synced = now
	}
	r.last = s
	if werr := settings.WriteStatus(r.cfg.Status, s); werr != nil {
		return errors.Join(err, werr)
	}
	return err
}
