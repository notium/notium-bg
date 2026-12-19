// Package audio charge un enregistrement en PCM 16 kHz mono, quel que soit
// son format : Ogg Opus (enregistrements de Notium) ou WAV (banc d'essai).
package audio

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"github.com/notium/notium-bg/internal/audio/ogg"
	"github.com/notium/notium-bg/internal/audio/opus"
	"github.com/notium/notium-bg/internal/audio/wav"
)

// SampleRate est la fréquence des échantillons rendus par [Load].
const SampleRate = opus.SampleRate

// Load lit le fichier [path] et rend ses échantillons en 16 kHz mono.
func Load(path string) ([]float32, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch {
	case bytes.HasPrefix(data, []byte("OggS")):
		s, err := ogg.Read(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return opus.Decode(s)
	case bytes.HasPrefix(data, []byte("RIFF")):
		return wav.Read(bytes.NewReader(data))
	}
	return nil, fmt.Errorf("audio : format non reconnu")
}

// Duration rend la durée de [pcm].
func Duration(pcm []float32) time.Duration {
	return time.Duration(len(pcm)) * time.Second / SampleRate
}
