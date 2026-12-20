package main

import _ "embed"

// edition est fixée à la construction. Vide : Notium BG. « dev » : Notium BG
// dev, une seconde installation qui tourne à côté de la première, sur un
// autre dépôt des notes :
//
//	go build -ldflags "-X main.edition=dev" -o notium-bg-dev ./cmd/notium-bg
var edition = ""

// icone est l'icône de Notium sur la tuile violette (#52006f) de Notium BG.
//
//go:embed icone.png
var icone []byte

// iconeDev est la même icône sur la tuile bleue (#007791) de Notium BG dev,
// pour le distinguer au premier coup d'œil.
//
//go:embed icone-dev.png
var iconeDev []byte

// identity rassemble tout ce qui distingue une édition de l'autre : chaque
// nom ci-dessous est propre à l'édition, de sorte que Notium BG et Notium BG
// dev ne partagent ni réglages, ni clone, ni verrou, ni service, ni fenêtre.
// Seuls les modèles de transcription sont communs (voir modelsDir).
type identity struct {
	Command string // commande, dossiers XDG et service systemd
	Name    string // nom affiché
	AppID   string // identifiant auprès du bureau (fichier .desktop)
	Icon    []byte
}

func current() identity {
	if edition == "dev" {
		return identity{Command: "notium-bg-dev", Name: "Notium BG dev", AppID: "org.notium.NotiumBGDev", Icon: iconeDev}
	}
	return identity{Command: "notium-bg", Name: "Notium BG", AppID: "org.notium.NotiumBG", Icon: icone}
}
