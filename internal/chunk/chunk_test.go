package chunk

import (
	"math"
	"testing"
)

func tone(n int) []float32 {
	pcm := make([]float32, n)
	for i := range pcm {
		pcm[i] = float32(0.3 * math.Sin(float64(i)*0.1))
	}
	return pcm
}

func TestShortRecordingIsOneChunk(t *testing.T) {
	pcm := tone(Max)
	if got := Next(pcm, 0); got != Max {
		t.Errorf("fin %d, attendu %d", got, Max)
	}
}

func TestCutsInTheQuietestPassage(t *testing.T) {
	pcm := tone(70 * SampleRate)
	// Silence de 300 ms vers 25 s.
	quiet := 25 * SampleRate
	for i := quiet; i < quiet+3*SampleRate/10; i++ {
		pcm[i] = 0
	}
	end := Next(pcm, 0)
	if end < quiet || end > quiet+3*SampleRate/10 {
		t.Errorf("coupe à %.2f s, attendu dans le silence vers 25 s", float64(end)/SampleRate)
	}
	// Le tronçon suivant part de la coupe et respecte les bornes.
	next := Next(pcm, end)
	if next-end < Min || next-end > Max {
		t.Errorf("tronçon suivant de %d échantillons", next-end)
	}
}

func TestChunksCoverTheWholeRecording(t *testing.T) {
	pcm := tone(95*SampleRate + 123)
	from, n := 0, 0
	for from < len(pcm) {
		end := Next(pcm, from)
		if end <= from {
			t.Fatalf("pas d'avancée à %d", from)
		}
		from, n = end, n+1
	}
	if from != len(pcm) || n < 3 || n > 5 {
		t.Errorf("fin %d sur %d, %d tronçons", from, len(pcm), n)
	}
}
