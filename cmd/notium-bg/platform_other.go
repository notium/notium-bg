//go:build !windows

package main

import (
	"os"
	"path/filepath"
)

// baseDir est le dossier de l'utilisateur où ranger les données de Notium BG :
// [fallback], relatif au dossier personnel, selon la spécification XDG.
func baseDir(fallback string) (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, filepath.FromSlash(fallback)), err
}

// attachConsole et lowerPriority n'ont rien à faire ici : la commande a déjà
// son terminal, et systemd règle la priorité du service.
func attachConsole() {}

func lowerPriority() {}

// serviceStarter : le service se démarre par systemd, pas par la fenêtre.
func serviceStarter(lock string, args ...string) func() error { return nil }
