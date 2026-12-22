// Commande notium-bg : compagnon de bureau de Notium, qui transcrit en tâche
// de fond les notes vocales enregistrées par Notium.
//
//	notium-bg run -repo <adresse du dépôt des notes>   service de transcription
//	notium-bg taches                                    état des transcriptions
//	notium-bg fenetre                                   fenêtre de suivi
//	notium-bg cle-ssh                                   crée et affiche la clé SSH de Notium BG
//	notium-bg -version
//
// Construite avec -ldflags "-X main.edition=dev", la même commande devient
// notium-bg-dev (Notium BG dev) : voir edition.go.
//
// Les réglages de run peuvent aussi venir de variables d'environnement
// (NOTIUM_BG_REPO, NOTIUM_BG_MODEL…), ce qu'utilise le service systemd.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/notium/notium-bg/internal/journal"
)

// version est fixée à la construction :
//
//	go build -ldflags "-X main.version=0.4.1" ./cmd/notium-bg
var version = "dev"

func main() {
	attachConsole()
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "run":
			return runService(args[1:], stdout, stderr)
		case "taches":
			return listTasks(args[1:], stdout, stderr)
		case "fenetre":
			return runWindow(args[1:], stdout, stderr)
		case "cle-ssh":
			return createKey(args[1:], stdout, stderr)
		}
	}
	cmd := current().Command
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(stderr, "usage : %[1]s run -repo <adresse> | %[1]s taches | %[1]s fenetre | %[1]s cle-ssh | %[1]s -version\n", cmd)
		flags.PrintDefaults()
	}
	showVersion := flags.Bool("version", false, "affiche la version et s'arrête")
	journalDir := flags.String("journal", defaultJournalDir(), "dossier du journal")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, cmd, version)
		return 0
	}
	j, err := journal.New(*journalDir)
	if err != nil {
		fmt.Fprintln(stderr, "journal :", journal.DescribeError(err))
		return 1
	}
	j.Info("démarrage", "version "+version)
	return 0
}

// stateDir suit la spécification XDG : $XDG_STATE_HOME/notium-bg, sinon
// ~/.local/state/notium-bg (notium-bg-dev pour Notium BG dev). Il contient
// le journal, l'état des tâches et le clone du dépôt des notes. Sous Windows,
// il est dans %LOCALAPPDATA%, comme les réglages et les modèles (baseDir).
func stateDir() string {
	return xdgDir("XDG_STATE_HOME", ".local/state", current().Command)
}

// modelsDir contient les modèles : $XDG_DATA_HOME/notium-bg/models, sinon
// ~/.local/share/notium-bg/models. Notium BG dev lit les mêmes : ils ne
// changent pas d'une édition à l'autre, et Whisper large-v3 pèse 2,9 Go.
func modelsDir() string {
	return filepath.Join(xdgDir("XDG_DATA_HOME", ".local/share", "notium-bg"), "models")
}

func xdgDir(variable, fallback, name string) string {
	if dir := os.Getenv(variable); filepath.IsAbs(dir) {
		return filepath.Join(dir, name)
	}
	base, err := baseDir(fallback)
	if err != nil {
		return filepath.Join(os.TempDir(), name)
	}
	return filepath.Join(base, name)
}

// Fichiers du dossier d'état partagés avec la fenêtre : verrou du service et
// état de sa synchronisation.
const (
	lockName   = "notium-bg.lock"
	statusName = "service.json"
)

// settingsPath est le fichier des réglages écrits par la fenêtre :
// $XDG_CONFIG_HOME/notium-bg/reglages.json, sinon
// ~/.config/notium-bg/reglages.json (notium-bg-dev pour Notium BG dev).
func settingsPath() string {
	return filepath.Join(xdgDir("XDG_CONFIG_HOME", ".config", current().Command), "reglages.json")
}

func defaultJournalDir() string {
	return filepath.Join(stateDir(), "journal")
}
