package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/gui"
)

// windowTitle est le titre de la fenêtre : le nom de l'édition et la version
// installée, « Notium BG – version 0.4.1 ».
func windowTitle(id identity) string {
	return id.Name + " – version " + version
}

func runWindow(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(current().Command+" fenetre", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", env("NOTIUM_BG_STATE", stateDir()), "dossier privé de Notium BG (NOTIUM_BG_STATE)")
	config := fs.String("config", env("NOTIUM_BG_CONFIG", settingsPath()), "réglages : dépôt associé, délai sans modification (NOTIUM_BG_CONFIG)")
	every := fs.Duration("refresh", 2*time.Second, "délai entre deux lectures de l'état")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *every < 100*time.Millisecond {
		fmt.Fprintln(stderr, current().Command+" fenetre : -refresh doit valoir au moins 100ms")
		return 2
	}

	gitrepo.SSHConfig = sshKey(*state).Config()
	id := current()
	// L'identifiant sépare aussi les préférences que Fyne garde pour
	// l'application.
	a := app.NewWithID(id.AppID)
	a.SetIcon(fyne.NewStaticResource("icone.png", id.Icon))
	w := a.NewWindow(id.Name)
	v := gui.New(a, gui.Paths{
		State:    filepath.Join(*state, "taches.json"),
		Lock:     filepath.Join(*state, lockName),
		Journal:  filepath.Join(*state, "journal"),
		Settings: *config,
		Status:   filepath.Join(*state, statusName),
	})
	v.Name, v.Unit = id.Name, id.Command
	v.PublicKey = sshKey(*state).Public()
	v.Start = serviceStarter(filepath.Join(*state, lockName), "-state", *state, "-config", *config)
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
	w.Show()
	// Sous X11, la classe de la fenêtre (WM_CLASS) reprend le titre donné à la
	// création : la version s'ajoute ensuite, pour que le bureau reconnaisse
	// la même application d'une version à l'autre.
	w.SetTitle(windowTitle(id))
	a.Run()
	close(done)
	return 0
}
