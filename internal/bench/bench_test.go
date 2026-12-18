package bench

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/notium/notium-bg/internal/transcribe"
)

// fakeEngine rend un texte fixé par fichier, pour tester le banc sans
// modèle.
type fakeEngine struct {
	texts map[int]string // par longueur d'audio en échantillons
	lang  string
	seen  []transcribe.Options
}

func (f *fakeEngine) Name() string { return "faux" }
func (f *fakeEngine) Close() error { return nil }
func (f *fakeEngine) Transcribe(_ context.Context, pcm []float32, o transcribe.Options) (transcribe.Result, error) {
	f.seen = append(f.seen, o)
	lang := f.lang
	if o.Language != "" {
		lang = o.Language
	}
	return transcribe.Result{Language: lang, LanguageConfidence: 0.9,
		Segments: []transcribe.Segment{{Text: f.texts[len(pcm)]}}}, nil
}

// writeWAV écrit un WAV 16 kHz mono de [n] échantillons.
func writeWAV(t *testing.T, path string, n int) {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+2*n))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(16000), uint32(32000), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(2*n))
	b.Write(make([]byte, 2*n))
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFLEURSLayout(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fr_fr")
	os.MkdirAll(filepath.Join(dir, "audio", "test"), 0o755)
	tsv := "1646\ta.wav\tLes plages sont nombreuses.\tles plages sont nombreuses\tl e s |\t178560\tMALE\n"
	os.WriteFile(filepath.Join(dir, "test.tsv"), []byte(tsv), 0o644)
	got, err := FLEURS(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Language != "fr" || got[0].Reference != "Les plages sont nombreuses." ||
		got[0].Audio != filepath.Join(dir, "audio", "test", "a.wav") {
		t.Errorf("%+v", got)
	}
}

// CA-BG-7 : le banc mesure le taux d'erreur par langue et la détection de
// langue, sur des enregistrements personnels.
func TestCABG7MeasuresWERPerLanguage(t *testing.T) {
	dir := t.TempDir()
	writeWAV(t, filepath.Join(dir, "plombier_fr.wav"), 16000)
	os.WriteFile(filepath.Join(dir, "plombier_fr.txt"), []byte("Penser à rappeler le plombier.\n"), 0o644)
	writeWAV(t, filepath.Join(dir, "meeting_en.wav"), 32000)
	os.WriteFile(filepath.Join(dir, "meeting_en.txt"), []byte("Book the meeting room."), 0o644)
	writeWAV(t, filepath.Join(dir, "sans_reference.wav"), 8000)

	samples, err := Folder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("%d échantillons, attendu 2 (le fichier sans .txt est ignoré)", len(samples))
	}
	engine := &fakeEngine{lang: "fr", texts: map[int]string{
		16000: "Penser à appeler le plombier.", // 1 erreur sur 5 mots
		32000: "Book the meeting room.",
	}}
	sums := Summarize(Run(context.Background(), engine, samples, false, nil))
	if len(sums) != 2 {
		t.Fatalf("%+v", sums)
	}
	en, fr := sums[0], sums[1]
	if math.Abs(fr.WER.Rate()-0.2) > 1e-9 || en.WER.Rate() != 0 {
		t.Errorf("WER fr %.2f en %.2f", fr.WER.Rate(), en.WER.Rate())
	}
	if fr.LanguageCorrect != 1 || en.LanguageCorrect != 0 || en.LanguageChecked != 1 {
		t.Errorf("détection : fr %d/%d, en %d/%d", fr.LanguageCorrect, fr.LanguageChecked, en.LanguageCorrect, en.LanguageChecked)
	}
	report := Report(engine.Name(), sums)
	if !strings.Contains(report, "20.0%") || !strings.Contains(report, "0/1") {
		t.Errorf("rapport :\n%s", report)
	}
}

func TestForceLanguagePassesTheExpectedLanguage(t *testing.T) {
	dir := t.TempDir()
	writeWAV(t, filepath.Join(dir, "a_en.wav"), 1600)
	os.WriteFile(filepath.Join(dir, "a_en.txt"), []byte("hello"), 0o644)
	samples, _ := Folder(dir)
	engine := &fakeEngine{lang: "fr"}
	Run(context.Background(), engine, samples, true, nil)
	if len(engine.seen) != 1 || engine.seen[0].Language != "en" {
		t.Errorf("options %+v", engine.seen)
	}
}

func TestUnreadableAudioIsAFailureNotACrash(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "x_fr.ogg"), []byte("pas de l'audio"), 0o644)
	os.WriteFile(filepath.Join(dir, "x_fr.txt"), []byte("texte"), 0o644)
	samples, _ := Folder(dir)
	sums := Summarize(Run(context.Background(), &fakeEngine{}, samples, false, nil))
	if len(sums) != 1 || sums[0].Failures != 1 {
		t.Errorf("%+v", sums)
	}
}
