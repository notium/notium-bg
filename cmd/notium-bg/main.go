// Commande notium-bg : compagnon de bureau de Notium, qui transcrit en tâche
// de fond les notes vocales enregistrées par Notium.
//
//	notium-bg run -repo <adresse du dépôt des notes>   service de transcription
//	notium-bg taches                                    état des transcriptions
//	notium-bg fenetre                                   fenêtre de suivi
//	notium-bg -version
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
//	go build -ldflags "-X main.version=0.2.0" ./cmd/notium-bg
var version = "dev"

func main() {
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
		}
	}
	flags := flag.NewFlagSet("notium-bg", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage : notium-bg run -repo <adresse> | notium-bg taches | notium-bg fenetre | notium-bg -version")
		flags.PrintDefaults()
	}
	showVersion := flags.Bool("version", false, "affiche la version et s'arrête")
	journalDir := flags.String("journal", defaultJournalDir(), "dossier du journal")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "notium-bg", version)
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
// ~/.local/state/notium-bg. Il contient le journal, l'état des tâches et le
// clone du dépôt des notes.
func stateDir() string {
	return xdgDir("XDG_STATE_HOME", ".local/state")
}

// dataDir contient les modèles : $XDG_DATA_HOME/notium-bg, sinon
// ~/.local/share/notium-bg.
func dataDir() string {
	return xdgDir("XDG_DATA_HOME", ".local/share")
}

func xdgDir(variable, fallback string) string {
	if dir := os.Getenv(variable); filepath.IsAbs(dir) {
		return filepath.Join(dir, "notium-bg")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "notium-bg")
	}
	return filepath.Join(home, filepath.FromSlash(fallback), "notium-bg")
}

// Fichiers du dossier d'état partagés avec la fenêtre : verrou du service et
// état de sa synchronisation.
const (
	lockName   = "notium-bg.lock"
	statusName = "service.json"
)

// settingsPath est le fichier des réglages écrits par la fenêtre :
// $XDG_CONFIG_HOME/notium-bg/reglages.json, sinon
// ~/.config/notium-bg/reglages.json.
func settingsPath() string {
	return filepath.Join(xdgDir("XDG_CONFIG_HOME", ".config"), "reglages.json")
}

func defaultJournalDir() string {
	return filepath.Join(stateDir(), "journal")
}
