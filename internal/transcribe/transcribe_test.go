package transcribe

import "testing"

func TestChooseLanguagePrefersFrenchWhenUnsure(t *testing.T) {
	cases := []struct {
		fr, en  float32
		want    string
		minConf float32
		comment string
	}{
		{0.9, 0.05, "fr", 0.9, "français net"},
		{0.02, 0.9, "en", 0.95, "anglais net"},
		{0.3, 0.5, "fr", 0.375, "anglais trop peu sûr : français"},
		{0, 0, "fr", 0.5, "ni l'un ni l'autre"},
	}
	for _, c := range cases {
		lang, conf := ChooseLanguage(c.fr, c.en)
		if lang != c.want || conf < c.minConf {
			t.Errorf("%s : %s %.2f", c.comment, lang, conf)
		}
	}
}

// CA-BG-8 : un silence ne produit aucun texte, même si le moteur invente une
// phrase de sous-titres.
func TestCABG8CleanDropsSubtitleHallucinations(t *testing.T) {
	got := Clean([]Segment{
		{Text: " Sous-titres réalisés par la communauté d'Amara.org"},
		{Text: "Thank you for watching!"},
		{Text: "...", NoSpeech: 0.2},
		{Text: "Euh", NoSpeech: 0.95},
	})
	if len(got) != 0 {
		t.Errorf("gardé : %+v", got)
	}
}

func TestCleanKeepsSpeechWordForWord(t *testing.T) {
	in := []Segment{
		{Text: " Penser à rappeler le plombier."},
		{Text: " Penser à rappeler le plombier."}, // boucle de décodage
		{Text: " Et checker le devis."},
		{Text: " Penser à rappeler le plombier."}, // répété plus loin : gardé
	}
	r := Result{Segments: Clean(in)}
	want := "Penser à rappeler le plombier. Et checker le devis. Penser à rappeler le plombier."
	if r.Text() != want {
		t.Errorf("got %q", r.Text())
	}
}
