// Package service est le travail de Notium BG sur un dépôt des notes : le
// récupérer, transcrire les enregistrements qui n'ont pas de fichier de
// transcription, puis, quand la note est calme, insérer la citation et envoyer
// le tout dans un seul commit. Le package runner enchaîne [Service.Prepare],
// [Service.Process] et [Service.Finish] pour chaque dépôt.
//
// Règles (conception, section « Synchronisation ») :
//
//   - un enregistrement est transcrit dès qu'il est reçu ; la note n'est
//     touchée que si son dernier commit date d'au moins [Config.Calm]
//     (CA-BG-4) ;
//   - la citation et le fichier de transcription partent dans un commit
//     distinct, écrit sur la dernière version distante (CA-BG-1) ;
//   - un enregistrement qui a son fichier de transcription n'est jamais
//     retranscrit (CA-BG-2) ;
//   - un envoi refusé abandonne le commit local et recommence sur la
//     nouvelle version distante, sans fusion (CA-BG-6) ;
//   - la transcription avance par tronçons gardés dans l'état local
//     (CA-BG-5).
package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/notium/notium-bg/internal/atomicfile"
	"github.com/notium/notium-bg/internal/chunk"
	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/journal"
	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/tasks"
	"github.com/notium/notium-bg/internal/transcribe"
	"github.com/notium/notium-bg/internal/voicenotes"
)

// DefaultCalm est le délai sans modification après lequel une note est
// calme.
const DefaultCalm = settings.DefaultCalm

// PushAttempts est le nombre d'envois tentés dans un même passage avant de
// remettre la tâche au passage suivant.
const PushAttempts = 3

// Keep est la durée pendant laquelle une tâche terminée reste visible.
const Keep = 30 * 24 * time.Hour

// ParagraphGap est le silence, entre deux passages, qui ouvre un nouveau
// paragraphe dans la citation.
const ParagraphGap = 3 * time.Second

// Logger reçoit les événements du journal. Le détail ne nomme jamais une
// note ni un enregistrement, et ne cite jamais de texte (CA-BG-9).
type Logger interface {
	Info(event, detail string)
	Error(event string, err error)
}

// Repository est le clone de travail ; [gitrepo.Repo] en est
// l'implémentation.
type Repository interface {
	Root() string
	Sync(ctx context.Context) error
	Reset(ctx context.Context) error
	LastChange(ctx context.Context, path string) (time.Time, error)
	Commit(ctx context.Context, paths []string, message string) error
	Push(ctx context.Context) error
}

var _ Repository = (*gitrepo.Repo)(nil)

// Config règle le service.
type Config struct {
	Repo  Repository
	Store *tasks.Store
	Log   Logger
	// OpenEngine charge le moteur ; il n'est chargé que s'il y a à
	// transcrire, et libéré à la fin du passage.
	OpenEngine func() (transcribe.Engine, error)
	// Load décode un enregistrement en PCM 16 kHz mono.
	Load func(path string) ([]float32, error)
	Calm time.Duration
	Now  func() time.Time
}

// Service transcrit les enregistrements d'un dépôt.
type Service struct {
	cfg    Config
	engine transcribe.Engine
	failed error // premier envoi impossible du passage
}

// New prépare le service.
func New(cfg Config) *Service {
	if cfg.Calm == 0 {
		cfg.Calm = DefaultCalm
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Service{cfg: cfg}
}

// Prepare synchronise le dépôt et rend les enregistrements à traiter, les plus
// anciens d'abord ; chacun a sa tâche dans l'état local.
func (s *Service) Prepare(ctx context.Context) ([]string, error) {
	s.failed = nil
	if err := s.cfg.Store.ApplyRetries(s.cfg.Now()); err != nil {
		return nil, fmt.Errorf("demandes de relance : %w", err)
	}
	if err := s.cfg.Repo.Sync(ctx); err != nil {
		return nil, fmt.Errorf("synchronisation : %w", err)
	}
	refs, err := voicenotes.Scan(s.cfg.Repo.Root())
	if err != nil {
		return nil, fmt.Errorf("parcours des notes : %w", err)
	}
	pending := map[string]bool{}
	notes := map[string]string{} // première note qui cite chaque enregistrement
	var voices []string
	for _, r := range refs {
		if !pending[r.Voice] {
			pending[r.Voice] = true
			notes[r.Voice] = r.Note
			voices = append(voices, r.Voice)
		}
	}
	uncited, err := s.settle(pending)
	if err != nil {
		return nil, err
	}
	voices = append(voices, uncited...)
	sort.SliceStable(voices, func(a, b int) bool { return Older(voices[a], voices[b]) })
	for _, v := range voices {
		task, err := s.cfg.Store.Ensure(v, s.cfg.Now())
		if err != nil {
			return nil, err
		}
		if n, ok := notes[v]; ok && task.Note != n {
			task.Note = n
			if err := s.cfg.Store.Put(task, s.cfg.Now()); err != nil {
				return nil, err
			}
		}
	}
	return voices, nil
}

// Older dit si l'enregistrement [a] est plus ancien que [b] : le nom commence
// par la date.
func Older(a, b string) bool { return path.Base(a) < path.Base(b) }

// Process transcrit l'enregistrement [voice] s'il ne l'est pas encore, puis
// l'insère dans ses notes si elles sont calmes. Un échec de transcription ou
// d'envoi n'est pas une erreur ici : la tâche le garde, et [Service.Finish]
// rend le premier envoi impossible.
func (s *Service) Process(ctx context.Context, voice string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	task, err := s.cfg.Store.Ensure(voice, s.cfg.Now())
	if err != nil {
		return err
	}
	if task.Status == tasks.Failed && task.Attempts >= tasks.MaxAttempts {
		return nil
	}
	if !task.Complete {
		if err := s.transcribe(ctx, &task); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			task.Attempts++
			task.Status, task.Reason = tasks.Todo, journal.DescribeError(err)
			if task.Attempts >= tasks.MaxAttempts {
				task.Status = tasks.Failed
			}
			s.cfg.Log.Error("transcription", fmt.Errorf("tâche %s, essai %d : %w", task.ID, task.Attempts, err))
			return s.cfg.Store.Put(task, s.cfg.Now())
		}
	}
	sendErr, err := s.apply(ctx, &task)
	if s.failed == nil {
		s.failed = sendErr
	}
	return err
}

// Finish termine le passage. Un envoi impossible n'arrête pas le passage, mais
// le passage est en échec : la fenêtre doit le dire (bug signalé le
// 19/12/2026).
func (s *Service) Finish() error {
	s.closeEngine()
	return errors.Join(s.failed, s.cfg.Store.Forget(Keep, s.cfg.Now()))
}

// settle clôt les tâches dont l'enregistrement n'est plus en attente : son
// fichier de transcription est arrivé d'ailleurs, l'enregistrement a été
// supprimé, ou plus aucune note ne le cite alors qu'il n'est pas encore
// transcrit. Elle rend les enregistrements déjà transcrits dont la ligne
// {{Voice}} a été retirée : leur fichier de transcription est quand même
// écrit (conception, section « Insertion »).
func (s *Service) settle(pending map[string]bool) ([]string, error) {
	var uncited []string
	for _, t := range s.cfg.Store.List() {
		if pending[t.Voice] || t.Status == tasks.Done || t.Status == tasks.Dropped {
			continue
		}
		switch {
		case s.exists(voicenotes.TranscriptPath(t.Voice)):
			t.Reason = "transcription déjà présente dans le dépôt"
		case !s.exists(t.Voice):
			t.Reason = "l'enregistrement a été supprimé"
		case t.Complete:
			uncited = append(uncited, t.Voice)
			continue
		default:
			t.Reason = "l'enregistrement n'est plus cité par une note"
		}
		t.Status, t.Chunks = tasks.Dropped, nil
		s.cfg.Log.Info("abandon", "tâche "+t.ID+" : "+t.Reason)
		if err := s.cfg.Store.Put(t, s.cfg.Now()); err != nil {
			return nil, err
		}
	}
	return uncited, nil
}

func (s *Service) closeEngine() {
	if s.engine != nil {
		s.engine.Close()
		s.engine = nil
	}
}

func (s *Service) openEngine() (transcribe.Engine, error) {
	if s.engine == nil {
		e, err := s.cfg.OpenEngine()
		if err != nil {
			return nil, fmt.Errorf("chargement du modèle : %w", err)
		}
		s.engine = e
	}
	return s.engine, nil
}

// transcribe transcrit [task] tronçon par tronçon, en gardant chaque tronçon
// dans l'état local.
func (s *Service) transcribe(ctx context.Context, task *tasks.Task) error {
	engine, err := s.openEngine()
	if err != nil {
		return err
	}
	pcm, err := s.cfg.Load(s.abs(task.Voice))
	if err != nil {
		return fmt.Errorf("décodage : %w", err)
	}
	if task.Engine != engine.Name() {
		task.Restart()
		task.Engine = engine.Name()
	}
	task.Duration = time.Duration(len(pcm)) * time.Second / chunk.SampleRate
	task.Status, task.Reason = tasks.Running, ""
	if err := s.cfg.Store.Put(*task, s.cfg.Now()); err != nil {
		return err
	}
	started, resumed := time.Now(), task.Done()
	for from := task.Done(); from < len(pcm); {
		end := chunk.Next(pcm, from)
		r, err := engine.Transcribe(ctx, pcm[from:end], transcribe.Options{Language: task.Language})
		if err != nil {
			return err
		}
		offset := time.Duration(from) * time.Second / chunk.SampleRate
		for i := range r.Segments {
			r.Segments[i].Start += offset
			r.Segments[i].End += offset
		}
		// La langue se décide sur le premier tronçon où il y a de la parole,
		// puis s'impose aux suivants.
		if task.Language == "" && len(r.Segments) > 0 {
			task.Language, task.LanguageConfidence = r.Language, r.LanguageConfidence
		}
		task.Chunks = append(task.Chunks, tasks.Chunk{End: end, Segments: r.Segments})
		if err := s.cfg.Store.Put(*task, s.cfg.Now()); err != nil {
			return err
		}
		from = end
	}
	if task.Language == "" {
		task.Language, task.LanguageConfidence = "fr", 0.5 // Aucune parole.
	}
	task.Complete, task.Status = true, tasks.Waiting
	detail := fmt.Sprintf("tâche %s : %s d'audio, %d tronçons, langue %s, %s",
		task.ID, task.Duration.Round(time.Second), len(task.Chunks), task.Language, time.Since(started).Round(time.Second))
	if resumed > 0 {
		detail += ", reprise en cours de route"
	}
	s.cfg.Log.Info("transcription", detail)
	return s.cfg.Store.Put(*task, s.cfg.Now())
}

// apply insère la citation dans les notes calmes et envoie le commit. Un
// envoi impossible (clé refusée, réseau…) est rendu dans [sendErr] : la
// tâche attend le passage suivant, et les autres tâches continuent.
func (s *Service) apply(ctx context.Context, task *tasks.Task) (sendErr, err error) {
	for attempt := 1; attempt <= PushAttempts; attempt++ {
		// La transcription a pu durer : repartir de la dernière version
		// distante, et abandonner un commit local refusé.
		if err := s.cfg.Repo.Sync(ctx); err != nil {
			return nil, fmt.Errorf("synchronisation : %w", err)
		}
		done, err := s.commit(ctx, task)
		if err != nil || done {
			return nil, err
		}
		pushErr := s.cfg.Repo.Push(ctx)
		if pushErr == nil {
			task.Status, task.Chunks = tasks.Done, nil
			s.cfg.Log.Info("envoi", "tâche "+task.ID+" : envoyée")
			return nil, s.cfg.Store.Put(*task, s.cfg.Now())
		}
		if !errors.Is(pushErr, gitrepo.ErrRejected) {
			s.wait(task, "envoi impossible, nouvel essai au prochain passage")
			s.cfg.Log.Error("envoi", pushErr)
			return fmt.Errorf("envoi : %w", pushErr), errors.Join(s.cfg.Store.Put(*task, s.cfg.Now()), s.cfg.Repo.Reset(ctx))
		}
		s.cfg.Log.Info("envoi refusé", fmt.Sprintf("tâche %s, essai %d : le dépôt a changé, nouvel essai sur la dernière version", task.ID, attempt))
	}
	s.wait(task, "envoi refusé à répétition, nouvel essai au prochain passage")
	return nil, errors.Join(s.cfg.Store.Put(*task, s.cfg.Now()), s.cfg.Repo.Reset(ctx))
}

// minutes écrit un délai en minutes : « 1 minute », « 10 minutes ».
func minutes(d time.Duration) string {
	if n := int(d.Minutes()); n > 1 {
		return fmt.Sprintf("%d minutes", n)
	}
	return "1 minute"
}

func (s *Service) wait(task *tasks.Task, reason string) {
	task.Status, task.Reason = tasks.Waiting, reason
}

// commit prépare le commit de [task] sur la version courante du clone. Il
// rend done=true quand il n'y a rien à envoyer : tâche close, ou note pas
// encore calme.
func (s *Service) commit(ctx context.Context, task *tasks.Task) (done bool, err error) {
	if s.exists(voicenotes.TranscriptPath(task.Voice)) {
		task.Status, task.Reason, task.Chunks = tasks.Dropped, "transcription déjà présente dans le dépôt", nil
		return true, s.cfg.Store.Put(*task, s.cfg.Now())
	}
	if !s.exists(task.Voice) {
		task.Status, task.Reason, task.Chunks = tasks.Dropped, "l'enregistrement a été supprimé", nil
		return true, s.cfg.Store.Put(*task, s.cfg.Now())
	}
	refs, err := voicenotes.Scan(s.cfg.Repo.Root())
	if err != nil {
		return false, err
	}
	var notes []string
	for _, r := range refs {
		if r.Voice == task.Voice {
			notes = append(notes, r.Note)
		}
	}
	now := s.cfg.Now()
	task.Reason = ""
	for _, n := range notes {
		changed, err := s.cfg.Repo.LastChange(ctx, n)
		if err != nil {
			return false, err
		}
		if now.Sub(changed) < s.cfg.Calm {
			s.wait(task, "note modifiée il y a moins de "+minutes(s.cfg.Calm))
			return true, s.cfg.Store.Put(*task, now)
		}
	}

	result := task.Result()
	quote := Quote(result.Segments)
	paths := []string{voicenotes.TranscriptPath(task.Voice)}
	switch {
	case len(notes) == 0:
		task.Reason = "ligne {{Voice}} retirée de la note : seul le fichier de transcription est écrit"
	case strings.TrimSpace(quote) == "":
		task.Reason = "aucune parole : seul le fichier de transcription est écrit"
	}
	for _, n := range notes {
		file := s.abs(n)
		info, err := os.Stat(file)
		if err != nil {
			return false, err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return false, err
		}
		text, count := voicenotes.Insert(string(data), task.Voice, quote)
		if count == 0 {
			continue // Transcription vide : seul le fichier de transcription part.
		}
		if err := atomicfile.Write(file, []byte(text), info.Mode().Perm()); err != nil {
			return false, err
		}
		paths = append(paths, n)
	}
	if err := voicenotes.NewTranscript(task.Voice, task.Engine, result, now).Write(s.cfg.Repo.Root(), task.Voice); err != nil {
		return false, err
	}
	subject := path.Base(task.Voice)
	if len(notes) > 0 {
		subject = notes[0]
	}
	if err := s.cfg.Repo.Commit(ctx, paths, "Transcription : "+subject); err != nil {
		return false, err
	}
	return false, nil
}

// Quote rend le texte de la citation : les passages, mot pour mot, avec un
// paragraphe à chaque silence d'au moins [ParagraphGap].
func Quote(segments []transcribe.Segment) string {
	var b strings.Builder
	var last time.Duration
	for i, s := range segments {
		t := strings.TrimSpace(s.Text)
		if t == "" {
			continue
		}
		switch {
		case b.Len() == 0:
		case i > 0 && s.Start-last >= ParagraphGap:
			b.WriteString("\n\n")
		default:
			b.WriteString(" ")
		}
		b.WriteString(t)
		last = s.End
	}
	return b.String()
}

func (s *Service) abs(rel string) string {
	return filepath.Join(s.cfg.Repo.Root(), filepath.FromSlash(rel))
}

func (s *Service) exists(rel string) bool {
	_, err := os.Lstat(s.abs(rel))
	return err == nil
}
