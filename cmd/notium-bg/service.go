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
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/notium/notium-bg/internal/audio"
	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/instance"
	"github.com/notium/notium-bg/internal/journal"
	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/runner"
	"github.com/notium/notium-bg/internal/service"
	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/sshkey"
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
	fs := flag.NewFlagSet(current().Command+" run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	config := fs.String("config", env("NOTIUM_BG_CONFIG", settingsPath()), "réglages écrits par la fenêtre : dépôts associés, délai sans modification (NOTIUM_BG_CONFIG)")
	state := fs.String("state", env("NOTIUM_BG_STATE", stateDir()), "dossier privé : clones, état des tâches, journal (NOTIUM_BG_STATE)")
	models := modelsDir()
	model := fs.String("model", env("NOTIUM_BG_MODEL", filepath.Join(models, "ggml-large-v3.bin")), "modèle Whisper, format ggml (NOTIUM_BG_MODEL)")
	vad := fs.String("vad-model", env("NOTIUM_BG_VAD_MODEL", filepath.Join(models, "ggml-silero-v6.2.0.bin")), "modèle de détection de la parole (NOTIUM_BG_VAD_MODEL)")
	gpu := fs.Bool("gpu", envBool("NOTIUM_BG_GPU", true), "utiliser la carte graphique si le moteur la prend en charge (NOTIUM_BG_GPU)")
	threads := fs.Int("threads", envInt("NOTIUM_BG_THREADS", max(1, runtime.NumCPU()/2)), "fils de calcul ; par défaut la moitié des cœurs, pour laisser le poste réactif (NOTIUM_BG_THREADS)")
	interval := fs.Duration("interval", envDuration("NOTIUM_BG_INTERVAL", time.Minute), "délai entre deux passages (NOTIUM_BG_INTERVAL)")
	once := fs.Bool("once", false, "un seul passage, puis s'arrête")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	for _, f := range []string{*model, *vad} {
		if f == "" {
			continue // Sans modèle de détection de la parole (déconseillé).
		}
		if _, err := os.Stat(f); err != nil {
			fmt.Fprintln(stderr, current().Command+" run : modèle introuvable :", f)
			return 1
		}
	}
	if err := os.MkdirAll(*state, 0o700); err != nil {
		fmt.Fprintln(stderr, current().Command+" run :", err)
		return 1
	}
	useKeys(sshKey(*state))
	unlock, err := instance.Lock(filepath.Join(*state, lockName))
	if err != nil {
		fmt.Fprintln(stderr, current().Command+" run :", err)
		return 1
	}
	defer unlock()
	lowerPriority()

	j, err := journal.New(filepath.Join(*state, "journal"))
	if err != nil {
		fmt.Fprintln(stderr, "journal :", journal.DescribeError(err))
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	j.Info("démarrage", "version "+version)
	importLegacyRepo(*config, j)
	r := runner.New(runner.Config{
		Settings: *config,
		State:    *state,
		Log:      j,
		RepoLog:  func(name string) service.Logger { return j.ForRepo(name) },
		Service: service.Config{
			Load: audio.Load,
			OpenEngine: func() (transcribe.Engine, error) {
				return whisper.Open(*model, whisper.Config{Threads: *threads, GPU: *gpu, VADModel: *vad})
			},
		},
	})
	if *once {
		if err := r.Pass(ctx); err != nil && ctx.Err() == nil {
			if errors.Is(err, runner.ErrNoRepo) {
				fmt.Fprintln(stderr, current().Command+" run : associez un dépôt depuis la fenêtre ("+current().Command+" fenetre)")
				return 2
			}
			fmt.Fprintln(stderr, current().Command+" run :", describeGitError(err))
			return 1
		}
	} else {
		r.Run(ctx, *interval)
	}
	j.Info("arrêt", "")
	return 0
}

// sshKey est la clé SSH de cette édition ; sa configuration est dans le
// dossier d'état [state].
func sshKey(state string) sshkey.Key {
	path, err := sshkey.DefaultPath(current().Command)
	if err != nil {
		return sshkey.Key{} // Pas de dossier personnel : pas de clé.
	}
	return sshkey.Key{Path: path, Dir: filepath.Join(state, "ssh")}
}

// useKeys donne à chaque dépôt la clé qui l'ouvre : la sienne si l'assistant lui
// en a créé une, sinon la clé commune [key].
func useKeys(key sshkey.Key) {
	gitrepo.SSHConfig = func(url string) string { return key.ConfigFor(repos.ID(url)) }
}

// createKey crée la clé SSH de Notium BG, ou réutilise la sienne si elle
// existe déjà, et affiche la clé publique, à ajouter au compte qui héberge les notes. Le service s'en
// sert à partir de son démarrage suivant.
func createKey(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(current().Command+" cle-ssh", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", env("NOTIUM_BG_STATE", stateDir()), "dossier privé de Notium BG (NOTIUM_BG_STATE)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	key := sshKey(*state)
	if key.Path == "" {
		fmt.Fprintln(stderr, current().Command+" cle-ssh : dossier personnel introuvable")
		return 1
	}
	if err := key.Ensure(); err != nil {
		fmt.Fprintln(stderr, current().Command+" cle-ssh :", err)
		return 1
	}
	fmt.Fprintln(stdout, key.Public())
	return 0
}

// describeGitError ajoute, pour l'utilisateur seul (jamais au journal), la
// sortie de git, qui dit souvent pourquoi (clé SSH, adresse…).
func describeGitError(err error) string {
	if all, ok := err.(interface{ Unwrap() []error }); ok { // un par dépôt en échec
		var lines []string
		for _, err := range all.Unwrap() {
			lines = append(lines, describeGitError(err))
		}
		return strings.Join(lines, "\n")
	}
	var ge *gitrepo.Error
	if errors.As(err, &ge) && ge.Output != "" {
		return err.Error() + "\n" + ge.Output
	}
	return err.Error()
}

func listTasks(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(current().Command+" taches", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", env("NOTIUM_BG_STATE", stateDir()), "dossier privé de Notium BG (NOTIUM_BG_STATE)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dirs, err := repos.Dirs(*state)
	if err != nil {
		fmt.Fprintln(stderr, current().Command+" taches :", err)
		return 1
	}
	urls := make([]string, len(dirs)) // connus une fois le premier passage terminé
	for i, dir := range dirs {
		s, _ := settings.ReadStatus(dir.Status())
		urls[i] = s.Repo
	}
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "DÉPÔT\tMISE À JOUR\tÉTAT\tDURÉE\tAVANCÉE\tENREGISTREMENT\tRAISON")
	for i, dir := range dirs {
		list, err := tasks.Read(dir.Tasks())
		if err != nil {
			fmt.Fprintln(stderr, current().Command+" taches :", err)
			return 1
		}
		name := "–"
		if urls[i] != "" {
			name = repos.Name(urls[i], urls)
		}
		for _, t := range list {
			progress := "–"
			if t.Complete || t.Status == tasks.Done {
				progress = "100 %"
			} else if t.Duration > 0 {
				done := time.Duration(t.Done()) * time.Second / audio.SampleRate
				progress = fmt.Sprintf("%d %%", int(100*done/t.Duration))
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", name, t.Updated.Local().Format("02/01 15:04"), t.Status,
				t.Duration.Round(time.Second), progress, filepath.Base(t.Voice), t.Reason)
		}
	}
	w.Flush()
	return 0
}
