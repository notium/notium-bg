package wer

import (
	"math"
	"testing"
)

func TestNormalizeIgnoresCaseAndPunctuation(t *testing.T) {
	a := Compare("L'Amazone est, peut-être, le plus large.", "l’amazone est peut être le plus large")
	if a.Errors() != 0 || a.RefWords != 8 {
		t.Errorf("%+v", a)
	}
}

func TestCountsEachKindOfError(t *testing.T) {
	cases := []struct {
		ref, hyp      string
		sub, del, ins int
	}{
		{"penser à rappeler le plombier", "penser à appeler le plombier", 1, 0, 0},
		{"penser à rappeler le plombier", "penser rappeler le plombier", 0, 1, 0},
		{"penser à rappeler le plombier", "penser à bien rappeler le plombier", 0, 0, 1},
		{"checker le devis", "checker le devis demain matin", 0, 0, 2},
	}
	for _, c := range cases {
		got := Compare(c.ref, c.hyp)
		if got.Substitutions != c.sub || got.Deletions != c.del || got.Insertions != c.ins {
			t.Errorf("%q / %q : %+v", c.ref, c.hyp, got)
		}
	}
}

func TestRate(t *testing.T) {
	r := Compare("un deux trois quatre", "un deux trois cinq")
	if math.Abs(r.Rate()-0.25) > 1e-9 {
		t.Errorf("Rate = %v", r.Rate())
	}
	total := r.Add(Compare("un deux trois quatre", "un deux trois quatre"))
	if math.Abs(total.Rate()-0.125) > 1e-9 {
		t.Errorf("taux global = %v, attendu pondéré par les mots", total.Rate())
	}
	if Compare("", "").Rate() != 0 || Compare("", "bruit").Rate() != 1 {
		t.Error("référence vide")
	}
}
