package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	_ "embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/notium/notium-bg/internal/gui"
)

// icone est l'icône de Notium, reprise pour Notium BG.
//
//go:embed icone.png
var icone []byte

// AppID identifie l'application auprès du bureau (fichier .desktop).
const AppID = "org.notium.NotiumBG"

func runWindow(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("notium-bg fenetre", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", env("NOTIUM_BG_STATE", stateDir()), "dossier privé de Notium BG (NOTIUM_BG_STATE)")
	config := fs.String("config", env("NOTIUM_BG_CONFIG", settingsPath()), "réglages : dépôt associé (NOTIUM_BG_CONFIG)")
	every := fs.Duration("refresh", 2*time.Second, "délai entre deux lectures de l'état")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *every < 100*time.Millisecond {
		fmt.Fprintln(stderr, "notium-bg fenetre : -refresh doit valoir au moins 100ms")
		return 2
	}

	a := app.NewWithID(AppID)
	a.SetIcon(fyne.NewStaticResource("icone.png", icone))
	w := a.NewWindow("Notium BG")
	v := gui.New(a, gui.Paths{
		State:    filepath.Join(*state, "taches.json"),
		Lock:     filepath.Join(*state, lockName),
		Journal:  filepath.Join(*state, "journal"),
		Settings: *config,
		Status:   filepath.Join(*state, statusName),
	})
	v.Window = w
	w.SetContent(v.Content())
	w.Resize(fyne.NewSize(720, 520))
	v.Refresh()

	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(*every)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				fyne.Do(v.Refresh)
			}
		}
	}()
	w.ShowAndRun()
	close(done)
	return 0
}
