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

// installedVersion est la version à comparer à la dernière publiée ; vide pour
// Notium BG dev, qui ne cherche pas de nouvelle version (CA-BG-11).
func installedVersion(id identity) string {
	if id.Command != "notium-bg" {
		return ""
	}
	return version
}

// newWindow crée la fenêtre de l'édition [id]. Sous X11, donc aussi sur le
// bureau d'Ubuntu, où Fyne passe par XWayland, la classe de la fenêtre
// (WM_CLASS) est son titre à la création : l'identifiant, le même que
// StartupWMClass dans le fichier .desktop, pour que le dock reconnaisse
// l'application et montre son logo. Le vrai titre vient après l'affichage.
func newWindow(a fyne.App, id identity) fyne.Window {
	return a.NewWindow(id.AppID)
}

func runWindow(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(current().Command+" fenetre", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", env("NOTIUM_BG_STATE", stateDir()), "dossier privé de Notium BG (NOTIUM_BG_STATE)")
	config := fs.String("config", env("NOTIUM_BG_CONFIG", settingsPath()), "réglages : dépôts associés, délai sans modification (NOTIUM_BG_CONFIG)")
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
	w := newWindow(a, id)
	v := gui.New(a, gui.Paths{
		State:    *state,
		Lock:     filepath.Join(*state, lockName),
		Journal:  filepath.Join(*state, "journal"),
		Settings: *config,
	})
	v.Name, v.Unit = id.Name, id.Command
	v.PublicKey = sshKey(*state).Public()
	v.Installed = installedVersion(id)
	v.Start = serviceStarter(filepath.Join(*state, lockName), "-state", *state, "-config", *config)
	v.Window = w
	w.SetContent(v.Content())
	w.Resize(fyne.NewSize(720, 600))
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
				fyne.Do(func() {
					darkTitleBar(w) // Fyne la remet au thème de Windows quand il change.
					v.Refresh()
				})
			}
		}
	}()
	a.Lifecycle().SetOnStarted(func() { darkTitleBar(w) })
	w.Show()
	// Seulement une fois la fenêtre créée : voir newWindow.
	w.SetTitle(windowTitle(id))
	a.Run()
	close(done)
	return 0
}
