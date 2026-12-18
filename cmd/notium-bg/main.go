// Commande notium-bg : compagnon de bureau de Notium, qui transcrit en tâche
// de fond les notes vocales enregistrées par Notium.
//
// Socle : la commande démarre, ouvre son journal et s'arrête. La
// transcription arrive aux étapes suivantes de la conception.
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
//	go build -ldflags "-X main.version=0.1.0" ./cmd/notium-bg
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("notium-bg", flag.ContinueOnError)
	flags.SetOutput(stderr)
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

// defaultJournalDir suit la spécification XDG : $XDG_STATE_HOME/notium-bg/journal,
// sinon ~/.local/state/notium-bg/journal.
func defaultJournalDir() string {
	if state := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(state) {
		return filepath.Join(state, "notium-bg", "journal")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "notium-bg", "journal")
	}
	return filepath.Join(home, ".local", "state", "notium-bg", "journal")
}
