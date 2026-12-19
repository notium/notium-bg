package voicenotes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/notium/notium-bg/internal/atomicfile"
	"github.com/notium/notium-bg/internal/transcribe"
)

// TranscriptFormat est la version du format du fichier de transcription.
// Toute évolution incompatible l'augmente ; les anciennes versions restent
// lisibles.
const TranscriptFormat = 1

// Transcript est le contenu de `<nom>.transcript.json`. Il garde la
// transcription brute, telle que le moteur l'a rendue, même si
// l'utilisateur corrige ensuite la citation dans sa note.
type Transcript struct {
	Format             int       `json:"format"`
	Audio              string    `json:"audio"` // nom du fichier audio, sans dossier
	Engine             string    `json:"engine"`
	Language           string    `json:"language"`
	LanguageConfidence float32   `json:"language_confidence"`
	Created            time.Time `json:"created"` // UTC
	Text               string    `json:"text"`
	Segments           []Segment `json:"segments"`
}

// Segment est un passage horodaté, en millisecondes depuis le début.
type Segment struct {
	StartMS int64  `json:"start_ms"`
	EndMS   int64  `json:"end_ms"`
	Text    string `json:"text"`
}

// NewTranscript prépare le fichier de transcription de [voice].
func NewTranscript(voice, engine string, r transcribe.Result, now time.Time) Transcript {
	t := Transcript{
		Format:             TranscriptFormat,
		Audio:              filepath.Base(voice),
		Engine:             engine,
		Language:           r.Language,
		LanguageConfidence: r.LanguageConfidence,
		Created:            now.UTC().Truncate(time.Second),
		Text:               r.Text(),
		Segments:           []Segment{},
	}
	for _, s := range r.Segments {
		t.Segments = append(t.Segments, Segment{s.Start.Milliseconds(), s.End.Milliseconds(), s.Text})
	}
	return t
}

// Write écrit le fichier de transcription de [voice] dans le dépôt [root],
// de façon atomique.
func (t Transcript) Write(root, voice string) error {
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(root, filepath.FromSlash(TranscriptPath(voice))), append(data, '\n'), 0o644)
}

// ReadTranscript lit un fichier de transcription.
func ReadTranscript(path string) (Transcript, error) {
	var t Transcript
	data, err := os.ReadFile(path)
	if err != nil {
		return t, err
	}
	err = json.Unmarshal(data, &t)
	return t, err
}
