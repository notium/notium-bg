// Package whisper est le moteur de transcription whisper.cpp, compilé depuis
// la copie sous l'organisation notium (tool/deps) et lié statiquement.
//
// Avec l'étiquette de construction « vulkan », la carte graphique est
// utilisée par Vulkan (cartes AMD comprises, sans ROCm).
package whisper

/*
#cgo LDFLAGS: -lnotium_whisper -lstdc++ -lm -fopenmp -lpthread
#include <stdlib.h>
#include <whisper.h>

static void notium_quiet(enum ggml_log_level level, const char * text, void * data) {}

static void notium_silence_logs(void) {
	whisper_log_set(notium_quiet, NULL);
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/notium/notium-bg/internal/transcribe"
)

// Config règle le moteur.
type Config struct {
	// Threads est le nombre de fils de calcul ; 0 = nombre de cœurs.
	Threads int
	// GPU active la carte graphique si le moteur a été compilé avec.
	GPU bool
	// VADModel est le chemin du modèle de détection d'activité vocale
	// (Silero, format ggml) ; vide, pas de détection.
	VADModel string
	// VADPad est la marge gardée avant et après chaque passage de parole
	// détecté ; 0 = 300 ms. La valeur par défaut de whisper.cpp (30 ms)
	// coupe le premier mot d'une phrase qui commence sans silence : 44
	// fichiers sur 200 en anglais au banc d'essai du 19/12/2026.
	VADPad time.Duration
	// BeamSize est la largeur de la recherche en faisceau ; 0 = 5.
	BeamSize int
	// Verbose laisse whisper.cpp écrire son journal technique (carte
	// graphique utilisée, temps par étape) sur la sortie d'erreur.
	Verbose bool
}

// Engine transcrit avec un modèle Whisper chargé en mémoire. Une seule
// transcription à la fois : les appels concurrents attendent.
type Engine struct {
	mu   sync.Mutex
	ctx  *C.struct_whisper_context
	cfg  Config
	name string
}

var silenceOnce sync.Once

// Open charge le modèle [model] (fichier ggml).
func Open(model string, cfg Config) (*Engine, error) {
	if !cfg.Verbose {
		silenceOnce.Do(func() { C.notium_silence_logs() })
	}
	if cfg.Threads <= 0 {
		cfg.Threads = runtime.NumCPU()
	}
	if cfg.BeamSize <= 0 {
		cfg.BeamSize = 5
	}
	if cfg.VADPad <= 0 {
		cfg.VADPad = 300 * time.Millisecond
	}
	cpath := C.CString(model)
	defer C.free(unsafe.Pointer(cpath))
	params := C.whisper_context_default_params()
	params.use_gpu = C.bool(cfg.GPU)
	ctx := C.whisper_init_from_file_with_params(cpath, params)
	if ctx == nil {
		return nil, errors.New("whisper : modèle illisible")
	}
	if C.whisper_is_multilingual(ctx) == 0 {
		C.whisper_free(ctx)
		return nil, errors.New("whisper : le modèle n'est pas multilingue")
	}
	return &Engine{ctx: ctx, cfg: cfg, name: "whisper.cpp " + filepath.Base(model)}, nil
}

// Name rend le moteur et le nom du fichier du modèle.
func (e *Engine) Name() string { return e.name }

// Close libère le modèle.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ctx != nil {
		C.whisper_free(e.ctx)
		e.ctx = nil
	}
	return nil
}

const sampleRate = 16000

// Transcribe transcrit [pcm] (16 kHz mono).
func (e *Engine) Transcribe(ctx context.Context, pcm []float32, opts transcribe.Options) (transcribe.Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ctx == nil {
		return transcribe.Result{}, errors.New("whisper : moteur fermé")
	}
	if err := ctx.Err(); err != nil {
		return transcribe.Result{}, err
	}
	if len(pcm) < sampleRate/10 {
		return transcribe.Result{Language: "fr", LanguageConfidence: 1}, nil // Moins de 0,1 s : rien à dire.
	}

	res := transcribe.Result{Language: opts.Language, LanguageConfidence: 1}
	if res.Language == "" {
		lang, conf, err := e.detect(pcm)
		if err != nil {
			return transcribe.Result{}, err
		}
		res.Language, res.LanguageConfidence = lang, conf
	}
	if res.Language != "fr" && res.Language != "en" {
		return transcribe.Result{}, fmt.Errorf("whisper : langue %q non prise en charge", res.Language)
	}

	params := C.whisper_full_default_params(C.WHISPER_SAMPLING_BEAM_SEARCH)
	params.n_threads = C.int(e.cfg.Threads)
	params.beam_search.beam_size = C.int(e.cfg.BeamSize)
	params.print_progress = false
	params.print_realtime = false
	params.print_timestamps = false
	params.print_special = false
	params.translate = false
	params.suppress_blank = true
	params.suppress_nst = true
	clang := C.CString(res.Language)
	defer C.free(unsafe.Pointer(clang))
	params.language = clang
	params.detect_language = false
	if e.cfg.VADModel != "" {
		cvad := C.CString(e.cfg.VADModel)
		defer C.free(unsafe.Pointer(cvad))
		params.vad = true
		params.vad_model_path = cvad
		params.vad_params.speech_pad_ms = C.int(e.cfg.VADPad.Milliseconds())
	}

	if C.whisper_full(e.ctx, params, (*C.float)(unsafe.Pointer(&pcm[0])), C.int(len(pcm))) != 0 {
		return transcribe.Result{}, errors.New("whisper : échec de la transcription")
	}
	if err := ctx.Err(); err != nil {
		return transcribe.Result{}, err
	}
	n := int(C.whisper_full_n_segments(e.ctx))
	segments := make([]transcribe.Segment, 0, n)
	for i := range n {
		ci := C.int(i)
		segments = append(segments, transcribe.Segment{
			// Les horodatages de whisper.cpp sont en centièmes de seconde.
			Start:    time.Duration(C.whisper_full_get_segment_t0(e.ctx, ci)) * 10 * time.Millisecond,
			End:      time.Duration(C.whisper_full_get_segment_t1(e.ctx, ci)) * 10 * time.Millisecond,
			Text:     C.GoString(C.whisper_full_get_segment_text(e.ctx, ci)),
			NoSpeech: float32(C.whisper_full_get_segment_no_speech_prob(e.ctx, ci)),
		})
	}
	res.Segments = transcribe.Clean(segments)
	return res, nil
}

// detect choisit entre le français et l'anglais sur les 30 premières
// secondes.
func (e *Engine) detect(pcm []float32) (string, float32, error) {
	head := pcm[:min(len(pcm), 30*sampleRate)]
	if C.whisper_pcm_to_mel(e.ctx, (*C.float)(unsafe.Pointer(&head[0])), C.int(len(head)), C.int(e.cfg.Threads)) != 0 {
		return "", 0, errors.New("whisper : calcul du spectrogramme")
	}
	probs := make([]float32, int(C.whisper_lang_max_id())+1)
	if C.whisper_lang_auto_detect(e.ctx, 0, C.int(e.cfg.Threads), (*C.float)(unsafe.Pointer(&probs[0]))) < 0 {
		return "", 0, errors.New("whisper : détection de la langue")
	}
	fr, en := C.CString("fr"), C.CString("en")
	defer C.free(unsafe.Pointer(fr))
	defer C.free(unsafe.Pointer(en))
	lang, conf := transcribe.ChooseLanguage(probs[C.whisper_lang_id(fr)], probs[C.whisper_lang_id(en)])
	return lang, conf, nil
}

var _ transcribe.Engine = (*Engine)(nil)
