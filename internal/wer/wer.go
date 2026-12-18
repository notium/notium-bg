// Package wer mesure la fidélité d'une transcription : le taux d'erreur sur
// les mots (WER), après normalisation de la casse et de la ponctuation.
package wer

import (
	"strings"
	"unicode"
)

// Normalize met [text] en minuscules, remplace la ponctuation, les tirets et
// les apostrophes par des espaces, et réduit les espaces. « L'homme » et
// « l’homme », « peut-être » et « peut être » deviennent identiques : ces
// écarts ne sont pas des erreurs de transcription.
func Normalize(text string) []string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return strings.Fields(b.String())
}

// Result est la comparaison d'une transcription à sa référence.
type Result struct {
	Substitutions, Deletions, Insertions int
	// RefWords est le nombre de mots de la référence.
	RefWords int
}

// Errors rend le nombre total d'erreurs.
func (r Result) Errors() int { return r.Substitutions + r.Deletions + r.Insertions }

// Rate rend le taux d'erreur, entre 0 et 1 (ou plus, si la transcription
// ajoute beaucoup de mots). Une référence vide donne 0 si l'hypothèse est
// vide aussi, 1 sinon.
func (r Result) Rate() float64 {
	if r.RefWords == 0 {
		if r.Insertions == 0 {
			return 0
		}
		return 1
	}
	return float64(r.Errors()) / float64(r.RefWords)
}

// Add cumule deux résultats, pour un taux global pondéré par les mots.
func (r Result) Add(o Result) Result {
	return Result{
		r.Substitutions + o.Substitutions,
		r.Deletions + o.Deletions,
		r.Insertions + o.Insertions,
		r.RefWords + o.RefWords,
	}
}

// Compare aligne l'hypothèse [hyp] sur la référence [ref] (distance
// d'édition sur les mots normalisés).
func Compare(ref, hyp string) Result {
	r, h := Normalize(ref), Normalize(hyp)
	type cell struct{ cost, sub, del, ins int }
	prev := make([]cell, len(h)+1)
	cur := make([]cell, len(h)+1)
	for j := range prev {
		prev[j] = cell{cost: j, ins: j}
	}
	for i := 1; i <= len(r); i++ {
		cur[0] = cell{cost: i, del: i}
		for j := 1; j <= len(h); j++ {
			if r[i-1] == h[j-1] {
				cur[j] = prev[j-1]
				continue
			}
			s, d, n := prev[j-1], prev[j], cur[j-1]
			switch {
			case s.cost <= d.cost && s.cost <= n.cost:
				cur[j] = cell{s.cost + 1, s.sub + 1, s.del, s.ins}
			case d.cost <= n.cost:
				cur[j] = cell{d.cost + 1, d.sub, d.del + 1, d.ins}
			default:
				cur[j] = cell{n.cost + 1, n.sub, n.del, n.ins + 1}
			}
		}
		prev, cur = cur, prev
	}
	last := prev[len(h)]
	return Result{last.sub, last.del, last.ins, len(r)}
}
