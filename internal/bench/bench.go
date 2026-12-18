// Package bench mesure la fidélité d'un moteur de transcription sur des
// enregistrements dont la transcription exacte est connue (CA-BG-7).
//
// Deux sources : un dossier du jeu public FLEURS (une langue), ou un dossier
// d'enregistrements personnels où chaque fichier audio a, à côté, sa
// transcription corrigée en .txt et, s'il le faut, sa langue dans le nom
// (`…_fr.ogg`, `…_en.ogg`).
package bench

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/notium/notium-bg/internal/audio"
	"github.com/notium/notium-bg/internal/transcribe"
	"github.com/notium/notium-bg/internal/wer"
)

// Sample est un enregistrement de référence.
type Sample struct {
	Audio     string
	Reference string
	// Language est la langue attendue, « fr » ou « en », vide si inconnue.
	Language string
}

// FLEURS lit le fichier <dir>/<split>.tsv du jeu FLEURS : une langue par
// dossier (fr_fr, en_us), audio dans <dir>/audio/<split>/. La référence est
// la transcription brute (colonne 3), avec casse et ponctuation.
func FLEURS(dir, split string) ([]Sample, error) {
	f, err := os.Open(filepath.Join(dir, split+".tsv"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	lang := strings.SplitN(filepath.Base(filepath.Clean(dir)), "_", 2)[0]
	var samples []Sample
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) < 4 {
			continue
		}
		samples = append(samples, Sample{
			Audio:     filepath.Join(dir, "audio", split, cols[1]),
			Reference: cols[2],
			Language:  lang,
		})
	}
	return samples, sc.Err()
}

// Folder lit un dossier d'enregistrements personnels : chaque .ogg ou .wav
// qui a un .txt du même nom.
func Folder(dir string) ([]Sample, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var samples []Sample
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if e.IsDir() || (ext != ".ogg" && ext != ".wav") {
			continue
		}
		base := strings.TrimSuffix(e.Name(), ext)
		ref, err := os.ReadFile(filepath.Join(dir, base+".txt"))
		if err != nil {
			continue
		}
		lang := ""
		switch {
		case strings.HasSuffix(base, "_fr"):
			lang = "fr"
		case strings.HasSuffix(base, "_en"):
			lang = "en"
		}
		samples = append(samples, Sample{filepath.Join(dir, e.Name()), strings.TrimSpace(string(ref)), lang})
	}
	return samples, nil
}

// Outcome est le résultat d'un enregistrement.
type Outcome struct {
	Sample
	Detected   string
	Confidence float32
	Hypothesis string
	WER        wer.Result
	Duration   time.Duration
	Elapsed    time.Duration
	Err        error
}

// Summary résume une langue.
type Summary struct {
	Language          string
	Samples, Failures int
	WER               wer.Result
	LanguageCorrect   int
	LanguageChecked   int
	Audio, Elapsed    time.Duration
}

// RealTimeFactor rend le temps de calcul rapporté à la durée d'audio : 0,1
// veut dire dix fois plus vite que le temps réel.
func (s Summary) RealTimeFactor() float64 {
	if s.Audio == 0 {
		return 0
	}
	return s.Elapsed.Seconds() / s.Audio.Seconds()
}

// Run transcrit chaque échantillon avec [engine]. Si [forceLanguage] est
// vrai, la langue attendue est imposée au moteur ; sinon il la détecte.
// [progress] est appelée après chaque échantillon.
func Run(ctx context.Context, engine transcribe.Engine, samples []Sample, forceLanguage bool, progress func(Outcome)) []Outcome {
	out := make([]Outcome, 0, len(samples))
	for _, s := range samples {
		if ctx.Err() != nil {
			break
		}
		o := Outcome{Sample: s}
		pcm, err := audio.Load(s.Audio)
		if err != nil {
			o.Err = err
		} else {
			o.Duration = audio.Duration(pcm)
			opts := transcribe.Options{}
			if forceLanguage {
				opts.Language = s.Language
			}
			start := time.Now()
			r, err := engine.Transcribe(ctx, pcm, opts)
			o.Elapsed = time.Since(start)
			if err != nil {
				o.Err = err
			} else {
				o.Detected, o.Confidence, o.Hypothesis = r.Language, r.LanguageConfidence, r.Text()
				o.WER = wer.Compare(s.Reference, o.Hypothesis)
			}
		}
		if progress != nil {
			progress(o)
		}
		out = append(out, o)
	}
	return out
}

// Summarize regroupe les résultats par langue attendue, triés par langue.
func Summarize(outcomes []Outcome) []Summary {
	by := map[string]*Summary{}
	for _, o := range outcomes {
		key := o.Language
		if key == "" {
			key = "?"
		}
		s := by[key]
		if s == nil {
			s = &Summary{Language: key}
			by[key] = s
		}
		s.Samples++
		if o.Err != nil {
			s.Failures++
			continue
		}
		s.WER = s.WER.Add(o.WER)
		s.Audio += o.Duration
		s.Elapsed += o.Elapsed
		if o.Language != "" {
			s.LanguageChecked++
			if o.Detected == o.Language {
				s.LanguageCorrect++
			}
		}
	}
	var list []Summary
	for _, s := range by {
		list = append(list, *s)
	}
	sort.Slice(list, func(a, b int) bool { return list[a].Language < list[b].Language })
	return list
}

// Report écrit un rapport lisible.
func Report(engine string, summaries []Summary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Moteur : %s\n\n", engine)
	fmt.Fprintf(&b, "%-6s %8s %8s %10s %12s %10s\n", "langue", "fichiers", "échecs", "WER", "langue ok", "temps/audio")
	for _, s := range summaries {
		lang := "-"
		if s.LanguageChecked > 0 {
			lang = fmt.Sprintf("%d/%d", s.LanguageCorrect, s.LanguageChecked)
		}
		fmt.Fprintf(&b, "%-6s %8d %8d %9.1f%% %12s %10.3f\n",
			s.Language, s.Samples, s.Failures, 100*s.WER.Rate(), lang, s.RealTimeFactor())
	}
	return b.String()
}
