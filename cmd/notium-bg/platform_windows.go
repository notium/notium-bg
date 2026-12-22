package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/notium/notium-bg/internal/instance"
)

// Sous Windows, tout est dans %LOCALAPPDATA%\notium-bg (notium-bg-dev pour
// Notium BG dev) : réglages, clone, état, journal et modèles.
func baseDir(string) (string, error) { return os.UserCacheDir() }

var kernel32 = syscall.NewLazyDLL("kernel32.dll")

// attachConsole relie la commande au terminal qui l'a lancée. notium-bg.exe
// est construit comme une application à fenêtre, pour que le service et la
// fenêtre de suivi n'ouvrent pas de console ; Windows ne lui donne donc pas
// celle du terminal.
func attachConsole() {
	if h, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != syscall.InvalidHandle {
		return // Sortie déjà fixée, par exemple vers un fichier.
	}
	const attachParentProcess = ^uintptr(0)
	if ok, _, _ := kernel32.NewProc("AttachConsole").Call(attachParentProcess); ok == 0 {
		return // Lancée depuis le menu ou à l'ouverture de session.
	}
	if out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = out, out
	}
}

// lowerPriority laisse le poste prioritaire sur la transcription, comme
// Nice=10 dans le service systemd.
func lowerPriority() {
	const belowNormal = 0x4000
	if self, err := syscall.GetCurrentProcess(); err == nil {
		kernel32.NewProc("SetPriorityClass").Call(uintptr(self), belowNormal)
	}
}

// startTimeout borne l'attente du service au démarrage.
const startTimeout = 10 * time.Second

// serviceStarter rend de quoi démarrer « notium-bg run [args] » depuis la
// fenêtre. Le service continue une fois la fenêtre fermée. L'appel rend la
// main quand il tient le verrou [lock], ou dit pourquoi il s'est arrêté.
func serviceStarter(lock string, args ...string) func() error {
	return func() error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		var output bytes.Buffer
		cmd := exec.Command(exe, append([]string{"run"}, args...)...)
		cmd.Stderr = &output
		if err := cmd.Start(); err != nil {
			return err
		}
		stopped := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(stopped)
		}()
		timeout := time.After(startTimeout)
		for {
			select {
			case <-stopped:
				if reason := strings.TrimSpace(output.String()); reason != "" {
					return errors.New(reason)
				}
				return errors.New("le service s'est arrêté aussitôt")
			case <-timeout:
				return errors.New("le service ne répond pas")
			case <-time.After(100 * time.Millisecond):
				if instance.Running(lock) {
					return nil
				}
			}
		}
	}
}
