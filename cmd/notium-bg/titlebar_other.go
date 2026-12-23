//go:build !windows

package main

import "fyne.io/fyne/v2"

// darkTitleBar ne fait rien ici : le bureau dessine la barre de titre.
func darkTitleBar(fyne.Window) {}
