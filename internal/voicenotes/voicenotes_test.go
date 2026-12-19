package voicenotes

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/transcribe"
)

const voice = ".notium_voice/2026/12/18/20261218_223305_123456.ogg"
const line = "{{Voice}}({{notium_voice}}/2026/12/18/20261218_223305_123456.ogg)"

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTranscriptPath(t *testing.T) {
	if got := TranscriptPath(voice); got != ".notium_voice/2026/12/18/20261218_223305_123456.transcript.json" {
		t.Errorf("got %q", got)
	}
}

func TestScanFindsVoicesWithoutTranscript(t *testing.T) {
	root := t.TempDir()
	other := ".notium_voice/2026/12/17/20261217_080000_000001.ogg"
	write(t, root, map[string]string{
		"20261218_223300_111111.md":        "Note\n" + line + "\n",
		"Travail/réunion.md":               "{{Voice}}({{notium_voice}}/2026/12/17/20261217_080000_000001.ogg)\n",
		".trash/20261201_000000_000000.md": line + "\n", // corbeille : ignorée
		"brouillon.txt":                    line + "\n", // pas une note
		voice:                              "audio",
		other:                              "audio",
		TranscriptPath(other):              "{}", // déjà transcrit
		"absent.md":                        "{{Voice}}({{notium_voice}}/2026/01/01/inexistant.ogg)\n",
	})
	got, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Ref{{Note: "20261218_223300_111111.md", Voice: voice}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestPathTraversalIsIgnored(t *testing.T) {
	text := "{{Voice}}({{notium_voice}}/../../.ssh/id_ed25519)\n{{Voice}}({{notium_voice}}/%2e%2e/secret.ogg)\n"
	if got := VoicesIn(text); len(got) != 0 {
		t.Errorf("chemins hors de .notium_voice acceptés : %v", got)
	}
}

// CA-BG-1 : la citation est juste sous la ligne {{Voice}}.
func TestCABG1QuoteGoesRightUnderTheVoiceLine(t *testing.T) {
	text := "---\ntype: note\n---\nCourses\n" + line + "\n"
	got, n := Insert(text, voice, "Penser à rappeler le plombier.")
	want := "---\ntype: note\n---\nCourses\n" + line + "\n> Penser à rappeler le plombier.\n"
	if n != 1 || got != want {
		t.Errorf("got %q", got)
	}
}

// CA-BG-3 : aucune ligne existante n'est modifiée ni retirée.
func TestCABG3OnlyAddsLines(t *testing.T) {
	cases := []string{
		line,                                 // sans fin de ligne
		"Avant\r\n" + line + "\r\nAprès\r\n", // CRLF, texte après
		line + "\n> ma propre citation\n",    // citation de l'utilisateur
		line + "\n\n" + line + "\nfin",       // deux fois la même
		"# Titre\n\n- [ ] tâche\n" + line + "\n",
	}
	for _, text := range cases {
		got, n := Insert(text, voice, "Bonjour.\nDeuxième ligne.")
		if n == 0 {
			t.Errorf("%q : rien inséré", text)
		}
		if !keepsLines(text, got) {
			t.Errorf("%q → %q : une ligne existante a changé", text, got)
		}
		// La citation ne se rattache pas à la ligne suivante.
		if strings.Contains(got, "Deuxième ligne.\nAprès") || strings.Contains(got, "Deuxième ligne.\n> ma") {
			t.Errorf("%q → %q : citation collée à la suite", text, got)
		}
	}
}

// keepsLines vérifie que les lignes de [before] se retrouvent, dans l'ordre
// et intactes, dans [after].
func keepsLines(before, after string) bool {
	norm := func(s string) []string {
		return strings.Split(strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
	}
	a, b := norm(before), norm(after)
	j := 0
	for _, l := range b {
		if j < len(a) && l == a[j] {
			j++
		}
	}
	return j == len(a)
}

func TestEmptyQuoteChangesNothing(t *testing.T) {
	text := line + "\n"
	if got, n := Insert(text, voice, "  "); n != 0 || got != text {
		t.Errorf("silence : %q", got)
	}
}

func TestOtherVoiceUntouched(t *testing.T) {
	text := "{{Voice}}({{notium_voice}}/2026/12/17/20261217_080000_000001.ogg)\n"
	if got, n := Insert(text, voice, "texte"); n != 0 || got != text {
		t.Errorf("autre enregistrement modifié : %q", got)
	}
}

func TestTranscriptRoundTrip(t *testing.T) {
	root := t.TempDir()
	r := transcribe.Result{Language: "fr", LanguageConfidence: 0.97, Segments: []transcribe.Segment{
		{Start: 0, End: 2500 * time.Millisecond, Text: " Penser à rappeler"},
		{Start: 2500 * time.Millisecond, End: 4 * time.Second, Text: " le plombier."},
	}}
	tr := NewTranscript(voice, "whisper.cpp ggml-large-v3.bin", r, time.Date(2026, 12, 19, 1, 2, 3, 4, time.UTC))
	if err := tr.Write(root, voice); err != nil {
		t.Fatal(err)
	}
	got, err := ReadTranscript(filepath.Join(root, TranscriptPath(voice)))
	if err != nil {
		t.Fatal(err)
	}
	if got.Format != 1 || got.Audio != "20261218_223305_123456.ogg" || got.Text != "Penser à rappeler le plombier." ||
		len(got.Segments) != 2 || got.Segments[1].StartMS != 2500 || !got.Created.Equal(time.Date(2026, 12, 19, 1, 2, 3, 0, time.UTC)) {
		t.Errorf("%+v", got)
	}
}
