package gui

import (
	"regexp"
	"strings"
)

// serviceTexts traduit les textes écrits par le service, en français, dans
// l'état des tâches et des dépôts. Un message est une suite de morceaux séparés
// par « : », traduits un à un ; un morceau inconnu reste tel quel.
// TestServiceTextsAreTranslated vérifie qu'il n'en manque pas.
var serviceTexts = map[string]string{
	// Étapes d'un passage (runner, service).
	"clonage":                          "cloning",
	"synchronisation":                  "sync",
	"envoi":                            "sending",
	"parcours des notes":               "reading the notes",
	"demandes de relance":              "retry requests",
	"état des transcriptions":          "transcription status",
	"réglages illisibles":              "unreadable settings",
	"reprise de l'ancien état":         "moving the previous state",
	"chargement du modèle":             "loading the model",
	"décodage":                         "decoding",
	"création du décodeur":             "creating the decoder",
	"tâches":                           "tasks",
	"le service ne répond pas":         "the service does not respond",
	"le service s'est arrêté aussitôt": "the service stopped immediately",
	"un autre notium-bg utilise déjà ce dossier": "another notium-bg already uses this folder",

	// Raisons d'une tâche (service).
	"transcription déjà présente dans le dépôt":                   "transcription already in the space",
	"l'enregistrement a été supprimé":                             "the recording was deleted",
	"l'enregistrement n'est plus cité par une note":               "no note refers to the recording any more",
	"envoi impossible, nouvel essai au prochain passage":          "sending failed, will retry on the next run",
	"envoi refusé à répétition, nouvel essai au prochain passage": "sending repeatedly rejected, will retry on the next run",
	"ligne {{Voice}} retirée de la note":                          "{{Voice}} line removed from the note",
	"aucune parole":                                               "no speech",
	"seul le fichier de transcription est écrit":                  "only the transcription file is written",

	// Causes d'un échec de git (gitrepo).
	"clé SSH refusée ou indisponible":                      "SSH key rejected or unavailable",
	"droit d'écriture manquant":                            "write access missing",
	"hôte SSH non reconnu":                                 "unknown SSH host",
	"dépôt introuvable":                                    "space not found",
	"serveur injoignable":                                  "server unreachable",
	"commande ssh introuvable":                             "ssh command not found",
	"identifiants demandés":                                "credentials requested",
	"disque plein":                                         "disk full",
	"accès au dépôt refusé":                                "access to the space denied",
	"envoi refusé, le service distant a changé":            "sending rejected, the remote has changed",
	"branche des notes introuvable sur le service distant": "notes branch not found on the remote",
	"le service distant est encore vide":                   "the remote is still empty",
	"adresse invalide":                                     "invalid address",

	// Enregistrement illisible (audio) ou moteur en échec (whisper).
	"format non reconnu":               "unknown format",
	"ogg: pas un fichier Ogg":          "ogg: not an Ogg file",
	"ogg: le flux n'est pas de l'Opus": "ogg: the stream is not Opus",
	"ogg: somme de contrôle invalide":  "ogg: invalid checksum",
	"wav: pas un fichier WAV":          "wav: not a WAV file",
	"wav: bloc fmt trop court":         "wav: fmt chunk too short",
	"wav: bloc data avant fmt":         "wav: data chunk before fmt",
	"wav: bloc data absent":            "wav: no data chunk",
	"modèle introuvable":               "model not found",
	"modèle illisible":                 "unreadable model",
	"le modèle n'est pas multilingue":  "the model is not multilingual",
	"moteur fermé":                     "engine closed",
	"échec de la transcription":        "transcription failed",
	"calcul du spectrogramme":          "computing the spectrogram",
	"détection de la langue":           "detecting the language",
}

// servicePatterns traduit les morceaux qui contiennent un nombre.
var servicePatterns = []struct {
	fr *regexp.Regexp
	en string
}{
	{regexp.MustCompile(`^note modifiée il y a moins de (\d+) (minutes?)$`), "note changed less than $1 $2 ago"},
	{regexp.MustCompile(`^paquet (\d+)$`), "packet $1"},
	{regexp.MustCompile(`^ogg: fichier de plus de (\d+) octets$`), "ogg: file larger than $1 bytes"},
	{regexp.MustCompile(`^ogg: page invalide à l'octet (\d+)$`), "ogg: invalid page at byte $1"},
	{regexp.MustCompile(`^ogg: version (\d+) inconnue$`), "ogg: unknown version $1"},
	{regexp.MustCompile(`^ogg: version OpusHead (\d+) non prise en charge$`), "ogg: unsupported OpusHead version $1"},
	{regexp.MustCompile(`^ogg: (\d+) canaux non pris en charge$`), "ogg: $1 channels not supported"},
	{regexp.MustCompile(`^wav: (\d+) canaux à (\d+) Hz, attendu mono 16 kHz$`), "wav: $1 channels at $2 Hz, expected mono 16 kHz"},
	{regexp.MustCompile(`^wav: format (\d+) sur (\d+) bits non pris en charge$`), "wav: format $1 with $2 bits not supported"},
	{regexp.MustCompile(`^langue (\S+) non prise en charge$`), "language $1 not supported"},
	{regexp.MustCompile(`^identifiant (\S+) invalide$`), "invalid identifier $1"},
}

// frenchTexts parle d'« espace », comme le reste de la fenêtre, là où le service
// parle de dépôt.
var frenchTexts = strings.NewReplacer(
	"dépôt introuvable", "espace introuvable",
	"accès au dépôt refusé", "accès à l'espace refusé",
	"transcription déjà présente dans le dépôt", "transcription déjà présente dans l'espace",
)

// gitCode est l'échec d'une commande git : « code 128 (dépôt introuvable) ».
var gitCode = regexp.MustCompile(`^(code -?\d+) \(([^)]+)\)$`)

// service rend dans la langue [l] un texte écrit par le service. Les conseils
// (hint) se choisissent toujours sur le texte d'origine.
func (l Lang) service(text string) string {
	if l != English {
		return frenchTexts.Replace(text)
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		parts := strings.Split(line, " : ")
		for j, p := range parts {
			parts[j] = translatePart(p)
		}
		lines[i] = strings.ReplaceAll(strings.Join(parts, ": "), "<fichier>", "<file>")
	}
	return strings.Join(lines, "\n")
}

func translatePart(p string) string {
	if en, ok := serviceTexts[p]; ok {
		return en
	}
	if m := gitCode.FindStringSubmatch(p); m != nil {
		return m[1] + " (" + translatePart(m[2]) + ")"
	}
	for _, s := range servicePatterns {
		if s.fr.MatchString(p) {
			return s.fr.ReplaceAllString(p, s.en)
		}
	}
	return p
}
