// Commande notium-bench : banc d'essai de la transcription (CA-BG-7).
//
// Exemples :
//
//	notium-bench -model models/ggml-large-v3.bin -fleurs ~/fleurs/fr_fr -limit 100
//	notium-bench -model models/ggml-large-v3.bin -dir ~/notium-reference -max-wer 0.10
//
// Le rapport donne, par langue, le taux d'erreur sur les mots (WER), la
// détection de langue et le temps de calcul rapporté à la durée d'audio.
// Avec -csv, le détail par fichier (textes compris) est écrit dans un
// fichier local ; il n'est envoyé nulle part.
package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"

	"github.com/notium/notium-bg/internal/bench"
	"github.com/notium/notium-bg/internal/transcribe/whisper"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("notium-bench", flag.ContinueOnError)
	fs.SetOutput(stderr)
	model := fs.String("model", "", "modèle Whisper au format ggml (obligatoire)")
	vad := fs.String("vad-model", "", "modèle Silero VAD au format ggml (facultatif)")
	vadPad := fs.Duration("vad-pad", 0, "marge autour de chaque passage de parole (0 = 300ms)")
	verbose := fs.Bool("v", false, "afficher le journal technique de whisper.cpp (carte graphique utilisée…)")
	gpu := fs.Bool("gpu", true, "utiliser la carte graphique si le moteur la prend en charge")
	threads := fs.Int("threads", 0, "fils de calcul (0 = tous les cœurs)")
	fleurs := fs.String("fleurs", "", "dossier d'une langue du jeu FLEURS (fr_fr, en_us)")
	split := fs.String("split", "test", "partie du jeu FLEURS : test ou dev")
	dir := fs.String("dir", "", "dossier d'enregistrements personnels (.ogg ou .wav + .txt)")
	limit := fs.Int("limit", 0, "nombre maximal de fichiers (0 = tous)")
	force := fs.Bool("force-language", false, "imposer la langue attendue au lieu de la détecter")
	maxWER := fs.Float64("max-wer", 0, "taux d'erreur maximal par langue, 0,10 pour 10 % (0 = pas de seuil)")
	csvPath := fs.String("csv", "", "fichier CSV du détail par fichier")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *model == "" || (*fleurs == "") == (*dir == "") {
		fmt.Fprintln(stderr, "notium-bench : -model et une source, -fleurs ou -dir, sont obligatoires")
		fs.Usage()
		return 2
	}

	var samples []bench.Sample
	var err error
	if *fleurs != "" {
		samples, err = bench.FLEURS(*fleurs, *split)
	} else {
		samples, err = bench.Folder(*dir)
	}
	if err != nil {
		fmt.Fprintln(stderr, "notium-bench :", err)
		return 1
	}
	if *limit > 0 && len(samples) > *limit {
		samples = samples[:*limit]
	}
	if len(samples) == 0 {
		fmt.Fprintln(stderr, "notium-bench : aucun enregistrement avec sa référence")
		return 1
	}

	engine, err := whisper.Open(*model, whisper.Config{Threads: *threads, GPU: *gpu, VADModel: *vad, VADPad: *vadPad, Verbose: *verbose})
	if err != nil {
		fmt.Fprintln(stderr, "notium-bench :", err)
		return 1
	}
	defer engine.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	done := 0
	outcomes := bench.Run(ctx, engine, samples, *force, func(o bench.Outcome) {
		done++
		status := fmt.Sprintf("WER %5.1f %%", 100*o.WER.Rate())
		if o.Err != nil {
			status = "échec : " + o.Err.Error()
		}
		fmt.Fprintf(stderr, "[%d/%d] %s\n", done, len(samples), status)
	})

	summaries := bench.Summarize(outcomes)
	fmt.Fprint(stdout, bench.Report(engine.Name(), summaries))

	if *csvPath != "" {
		if err := writeCSV(*csvPath, outcomes); err != nil {
			fmt.Fprintln(stderr, "notium-bench :", err)
			return 1
		}
	}
	if *maxWER > 0 {
		for _, s := range summaries {
			if s.WER.Rate() > *maxWER {
				fmt.Fprintf(stdout, "\nÉchec : WER %s %.1f %% au-dessus du seuil de %.1f %%\n",
					s.Language, 100*s.WER.Rate(), 100**maxWER)
				return 1
			}
		}
	}
	return 0
}

func writeCSV(path string, outcomes []bench.Outcome) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	_ = w.Write([]string{"audio", "langue_attendue", "langue_detectee", "confiance", "mots", "erreurs", "wer", "duree_s", "calcul_s", "reference", "transcription", "erreur"})
	for _, o := range outcomes {
		errText := ""
		if o.Err != nil {
			errText = o.Err.Error()
		}
		_ = w.Write([]string{
			o.Audio, o.Language, o.Detected,
			strconv.FormatFloat(float64(o.Confidence), 'f', 3, 32),
			strconv.Itoa(o.WER.RefWords), strconv.Itoa(o.WER.Errors()),
			strconv.FormatFloat(o.WER.Rate(), 'f', 4, 64),
			strconv.FormatFloat(o.Duration.Seconds(), 'f', 2, 64),
			strconv.FormatFloat(o.Elapsed.Seconds(), 'f', 2, 64),
			o.Reference, o.Hypothesis, errText,
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
