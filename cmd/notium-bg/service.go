package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/notium/notium-bg/internal/audio"
	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/journal"
	"github.com/notium/notium-bg/internal/service"
	"github.com/notium/notium-bg/internal/tasks"
	"github.com/notium/notium-bg/internal/transcribe"
	"github.com/notium/notium-bg/internal/transcribe/whisper"
)

// env rend la variable [name], ou [fallback] si elle est vide.
func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func envBool(name string, fallback bool) bool {
	if b, err := strconv.ParseBool(os.Getenv(name)); err == nil {
		return b
	}
	return fallback
}

func envDuration(name string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(name)); err == nil {
		return d
	}
	return fallback
}

func envInt(name string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return fallback
}

func runService(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("notium-bg run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repoURL := fs.String("repo", env("NOTIUM_BG_REPO", ""), "adresse du dépôt des notes, la même que dans Notium (NOTIUM_BG_REPO)")
	state := fs.String("state", env("NOTIUM_BG_STATE", stateDir()), "dossier privé : clone, état des tâches, journal (NOTIUM_BG_STATE)")
	models := filepath.Join(dataDir(), "models")
	model := fs.String("model", env("NOTIUM_BG_MODEL", filepath.Join(models, "ggml-large-v3.bin")), "modèle Whisper, format ggml (NOTIUM_BG_MODEL)")
	vad := fs.String("vad-model", env("NOTIUM_BG_VAD_MODEL", filepath.Join(models, "ggml-silero-v6.2.0.bin")), "modèle de détection de la parole (NOTIUM_BG_VAD_MODEL)")
	gpu := fs.Bool("gpu", envBool("NOTIUM_BG_GPU", true), "utiliser la carte graphique si le moteur la prend en charge (NOTIUM_BG_GPU)")
	threads := fs.Int("threads", envInt("NOTIUM_BG_THREADS", max(1, runtime.NumCPU()/2)), "fils de calcul ; par défaut la moitié des cœurs, pour laisser le poste réactif (NOTIUM_BG_THREADS)")
	interval := fs.Duration("interval", envDuration("NOTIUM_BG_INTERVAL", time.Minute), "délai entre deux passages (NOTIUM_BG_INTERVAL)")
	calm := fs.Duration("calm", envDuration("NOTIUM_BG_CALM", service.DefaultCalm), "délai sans modification avant d'écrire dans une note (NOTIUM_BG_CALM)")
	once := fs.Bool("once", false, "un seul passage, puis s'arrête")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *repoURL == "" {
		fmt.Fprintln(stderr, "notium-bg run : indiquez l'adresse du dépôt des notes avec -repo ou NOTIUM_BG_REPO")
		return 2
	}
	if *calm < time.Minute {
		fmt.Fprintln(stderr, "notium-bg run : -calm doit valoir au moins 1m")
		return 2
	}
	for _, f := range []string{*model, *vad} {
		if f == "" {
			continue // Sans modèle de détection de la parole (déconseillé).
		}
		if _, err := os.Stat(f); err != nil {
			fmt.Fprintln(stderr, "notium-bg run : modèle introuvable :", f)
			return 1
		}
	}
	if err := os.MkdirAll(*state, 0o700); err != nil {
		fmt.Fprintln(stderr, "notium-bg run :", err)
		return 1
	}
	unlock, err := lock(filepath.Join(*state, "notium-bg.lock"))
	if err != nil {
		fmt.Fprintln(stderr, "notium-bg run :", err)
		return 1
	}
	defer unlock()

	j, err := journal.New(filepath.Join(*state, "journal"))
	if err != nil {
		fmt.Fprintln(stderr, "journal :", journal.DescribeError(err))
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	j.Info("démarrage", "version "+version)
	repo, err := gitrepo.Open(ctx, *repoURL, filepath.Join(*state, "depot"))
	if err != nil {
		j.Error("clonage", err)
		fmt.Fprintln(stderr, "notium-bg run : clonage du dépôt des notes :", describeGitError(err))
		return 1
	}
	store, err := tasks.Open(filepath.Join(*state, "taches.json"))
	if err != nil {
		j.Error("état", err)
		fmt.Fprintln(stderr, "notium-bg run : état des tâches :", err)
		return 1
	}
	svc := service.New(service.Config{
		Repo: repo, Store: store, Log: j, Load: audio.Load, Calm: *calm,
		OpenEngine: func() (transcribe.Engine, error) {
			return whisper.Open(*model, whisper.Config{Threads: *threads, GPU: *gpu, VADModel: *vad})
		},
	})
	if *once {
		if err := svc.RunOnce(ctx); err != nil && ctx.Err() == nil {
			j.Error("passage", err)
			fmt.Fprintln(stderr, "notium-bg run :", describeGitError(err))
			return 1
		}
	} else {
		svc.Run(ctx, *interval)
	}
	j.Info("arrêt", "")
	return 0
}

// describeGitError ajoute, pour l'utilisateur seul (jamais au journal), la
// sortie de git, qui dit souvent pourquoi (clé SSH, adresse…).
func describeGitError(err error) string {
	var ge *gitrepo.Error
	if errors.As(err, &ge) && ge.Output != "" {
		return err.Error() + "\n" + ge.Output
	}
	return err.Error()
}

// lock empêche deux services de travailler sur le même dossier.
func lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("un autre notium-bg utilise déjà ce dossier")
	}
	return func() { f.Close() }, nil
}

func listTasks(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("notium-bg taches", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", env("NOTIUM_BG_STATE", stateDir()), "dossier privé de Notium BG (NOTIUM_BG_STATE)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	store, err := tasks.Open(filepath.Join(*state, "taches.json"))
	if err != nil {
		fmt.Fprintln(stderr, "notium-bg taches :", err)
		return 1
	}
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "MISE À JOUR\tÉTAT\tDURÉE\tAVANCÉE\tENREGISTREMENT\tRAISON")
	for _, t := range store.List() {
		progress := "–"
		if t.Complete || t.Status == tasks.Done {
			progress = "100 %"
		} else if t.Duration > 0 {
			done := time.Duration(t.Done()) * time.Second / audio.SampleRate
			progress = fmt.Sprintf("%d %%", int(100*done/t.Duration))
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", t.Updated.Local().Format("02/01 15:04"), t.Status,
			t.Duration.Round(time.Second), progress, filepath.Base(t.Voice), t.Reason)
	}
	w.Flush()
	return 0
}
