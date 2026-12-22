package gitrepo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// gitCommand est la commande git installée avec Notium BG, dans le dossier
// « git » à côté de notium-bg.exe (packaging/windows/notium-bg.iss), sinon
// celle du système.
var gitCommand = sync.OnceValue(func() string {
	if exe, err := os.Executable(); err == nil {
		git := filepath.Join(filepath.Dir(exe), "git", "cmd", "git.exe")
		if _, err := os.Stat(git); err == nil {
			return git
		}
	}
	return "git"
})

const createNoWindow = 0x08000000

// prepare lance [cmd] sans ouvrir de fenêtre de console, et arrête aussi les
// commandes qu'elle a lancées (ssh…) en cas d'annulation : Windows ne le fait
// pas de lui-même.
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = hidden()
	cmd.Cancel = func() error {
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = hidden()
		if kill.Run() != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 5 * time.Second
}

func hidden() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
