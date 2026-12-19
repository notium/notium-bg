// Package transcribe définit l'interface d'un moteur de transcription et les
// règles de fidélité communes à tous les moteurs : choix de la langue entre
// le français et l'anglais, et retrait des phrases inventées.
//
// Les moteurs (whisper.cpp aujourd'hui) sont dans des sous-paquets ; le reste
// de Notium BG ne dépend que de cette interface.
package transcribe

import (
	"context"
	"strings"
	"time"

	"github.com/notium/notium-bg/internal/wer"
)

// Segment est un passage transcrit, horodaté depuis le début de
// l'enregistrement.
type Segment struct {
	Start, End time.Duration
	Text       string
	// NoSpeech est la probabilité, selon le moteur, qu'il n'y ait pas de
	// parole dans ce passage (0 si le moteur ne la donne pas).
	NoSpeech float32
}

// Result est la transcription d'un enregistrement.
type Result struct {
	// Language est « fr » ou « en ».
	Language string
	// LanguageConfidence est la part de la langue retenue entre le français
	// et l'anglais, entre 0,5 et 1 ; 1 si la langue a été imposée.
	LanguageConfidence float32
	Segments           []Segment
}

// Text rend le texte complet, passages séparés par une espace.
func (r Result) Text() string {
	parts := make([]string, 0, len(r.Segments))
	for _, s := range r.Segments {
		if t := strings.TrimSpace(s.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

// Options règle une transcription.
type Options struct {
	// Language impose « fr » ou « en » ; vide, la langue est détectée par
	// [ChooseLanguage].
	Language string
}

// Engine est un moteur de transcription local.
type Engine interface {
	// Name identifie le moteur et son modèle, pour le fichier de
	// transcription et le banc d'essai.
	Name() string
	// Transcribe transcrit [pcm], échantillons 16 kHz mono.
	Transcribe(ctx context.Context, pcm []float32, opts Options) (Result, error)
	Close() error
}

// EnglishShare est la part minimale de l'anglais, entre le français et
// l'anglais, pour retenir l'anglais. En dessous, c'est le français, langue
// par défaut de Notium : une note courte ou ambiguë est transcrite en
// français, et les mots anglais y restent écrits en anglais.
const EnglishShare = 0.8

// ChooseLanguage choisit entre le français et l'anglais d'après les
// probabilités de détection du moteur ; les autres langues sont ignorées.
func ChooseLanguage(pFrench, pEnglish float32) (lang string, confidence float32) {
	total := pFrench + pEnglish
	if total <= 0 {
		return "fr", 0.5
	}
	en := pEnglish / total
	if en >= EnglishShare {
		return "en", en
	}
	return "fr", 1 - en
}

// knownHallucinations sont des phrases que les modèles Whisper écrivent sur
// des silences ou des bruits : elles viennent des sous-titres de leurs
// données d'entraînement, jamais d'une note vocale.
var knownHallucinations = []string{
	"sous-titres réalisés par la communauté d'Amara.org",
	"sous-titres réalisés para la communauté d'Amara.org",
	"sous-titres fait par la communauté d'Amara.org",
	"sous-titrage Société Radio-Canada",
	"sous-titrage ST' 501",
	"sous-titrage FR 2021",
	"merci d'avoir regardé cette vidéo",
	"abonnez-vous",
	"thank you for watching",
	"thanks for watching",
	"subtitles by the Amara.org community",
}

var hallucinationKeys = func() map[string]bool {
	m := map[string]bool{}
	for _, h := range knownHallucinations {
		m[strings.Join(wer.Normalize(h), " ")] = true
	}
	return m
}()

// NoSpeechLimit est la probabilité d'absence de parole au-delà de laquelle
// un passage est retiré.
const NoSpeechLimit = 0.8

// Clean retire les passages qui ne sont pas de la parole : phrases connues
// des sous-titres, passages que le moteur juge sans parole, et répétitions
// immédiates d'un même passage (boucle de décodage). Rien n'est reformulé :
// les passages gardés le sont mot pour mot.
func Clean(segments []Segment) []Segment {
	var kept []Segment
	last := ""
	for _, s := range segments {
		key := strings.Join(wer.Normalize(s.Text), " ")
		switch {
		case key == "":
		case hallucinationKeys[key]:
		case s.NoSpeech > NoSpeechLimit:
		case key == last:
		default:
			kept = append(kept, s)
			last = key
		}
	}
	return kept
}
