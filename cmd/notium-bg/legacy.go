package main

import (
	"os"

	"github.com/notium/notium-bg/internal/journal"
	"github.com/notium/notium-bg/internal/settings"
)

// importLegacyRepo reprend dans les réglages [config] le dépôt de
// NOTIUM_BG_REPO, qui pouvait le fixer jusqu'à la 0.4.1. Les réglages sont
// désormais le seul endroit où le dépôt est enregistré : la variable ne sert
// plus ensuite, même si elle reste définie.
func importLegacyRepo(config string, j *journal.Journal) {
	imported, err := settings.ImportRepo(config, os.Getenv("NOTIUM_BG_REPO"))
	if err != nil {
		j.Error("reprise de NOTIUM_BG_REPO", err)
	} else if imported {
		j.Info("reprise de NOTIUM_BG_REPO", "dépôt enregistré dans les réglages")
	}
}
