package opus

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/notium/notium-bg/internal/audio/ogg"
)

func decodeFile(t *testing.T, name string) []float32 {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := ogg.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := Decode(s)
	if err != nil {
		t.Fatal(err)
	}
	return pcm
}

func TestDecodesTo16kHzMono(t *testing.T) {
	pcm := decodeFile(t, "sine440_2s.ogg")
	if len(pcm) != 2*SampleRate {
		t.Fatalf("%d échantillons, attendu %d (2 s à 16 kHz)", len(pcm), 2*SampleRate)
	}
	// Une sinusoïde à 440 Hz : énergie nette, et environ 880 passages par
	// zéro en 1 s, mesurés au milieu pour éviter les bords.
	mid := pcm[SampleRate/2 : SampleRate*3/2]
	var energy float64
	crossings := 0
	for i, v := range mid {
		energy += float64(v * v)
		if i > 0 && (mid[i-1] < 0) != (v < 0) {
			crossings++
		}
	}
	// ffmpeg génère la sinusoïde à 1/8 de la pleine échelle : RMS ≈ 0,088.
	if rms := math.Sqrt(energy / float64(len(mid))); rms < 0.08 || rms > 0.1 {
		t.Errorf("RMS %.3f, attendu environ 0,088", rms)
	}
	if crossings < 860 || crossings > 900 {
		t.Errorf("%d passages par zéro, attendu environ 880", crossings)
	}
}

func TestSilenceStaysSilent(t *testing.T) {
	for _, v := range decodeFile(t, "silence_1s.ogg") {
		if math.Abs(float64(v)) > 1e-3 {
			t.Fatalf("échantillon %v dans un silence", v)
		}
	}
}
