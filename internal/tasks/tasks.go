// Package tasks garde l'état local des transcriptions : une tâche par
// enregistrement, son statut, et les tronçons déjà transcrits pour reprendre
// après un arrêt (CA-BG-5).
//
// L'état est un fichier JSON privé (0600), écrit de façon atomique après
// chaque changement. Il est jetable : sans lui, Notium BG retrouve dans le
// dépôt les enregistrements sans fichier de transcription et recommence leur
// transcription ; seul le travail en cours est perdu.
package tasks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/notium/notium-bg/internal/atomicfile"
	"github.com/notium/notium-bg/internal/transcribe"
)

// Status est l'état d'une tâche.
type Status string

const (
	// Todo : à transcrire, ou transcription commencée et interrompue.
	Todo Status = "à faire"
	// Running : transcription en cours.
	Running Status = "en cours"
	// Waiting : transcrite, en attente que la note soit calme ou que l'envoi
	// réussisse.
	Waiting Status = "en attente"
	// Done : citation et fichier de transcription envoyés.
	Done Status = "terminée"
	// Failed : échec répété ; la raison dit pourquoi.
	Failed Status = "en échec"
	// Dropped : l'enregistrement n'est plus cité par aucune note, ou a été
	// transcrit ailleurs.
	Dropped Status = "abandonnée"
)

// MaxAttempts est le nombre d'échecs de transcription au-delà duquel une
// tâche reste en échec.
const MaxAttempts = 3

// Chunk est un tronçon transcrit.
type Chunk struct {
	// End est la fin du tronçon, en échantillons 16 kHz depuis le début.
	End      int                  `json:"end"`
	Segments []transcribe.Segment `json:"segments"`
}

// Task est la transcription d'un enregistrement.
type Task struct {
	// ID identifie la tâche dans le journal sans nommer l'enregistrement
	// (CA-BG-9).
	ID    string `json:"id"`
	Voice string `json:"voice"` // chemin relatif au dépôt
	// Note est la note qui cite l'enregistrement, pour l'interface de suivi
	// seulement : elle ne va jamais au journal.
	Note     string    `json:"note,omitempty"`
	Status   Status    `json:"status"`
	Reason   string    `json:"reason,omitempty"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Attempts int       `json:"attempts,omitempty"`
	// Duration est la durée de l'enregistrement, une fois décodé.
	Duration time.Duration `json:"duration,omitempty"`
	// Engine est le moteur des tronçons ; un autre moteur recommence à zéro.
	Engine             string  `json:"engine,omitempty"`
	Language           string  `json:"language,omitempty"`
	LanguageConfidence float32 `json:"language_confidence,omitempty"`
	Chunks             []Chunk `json:"chunks,omitempty"`
	// Complete indique que tous les tronçons sont transcrits.
	Complete bool `json:"complete,omitempty"`
}

// Done rend l'avancée, en échantillons.
func (t *Task) Done() int {
	if len(t.Chunks) == 0 {
		return 0
	}
	return t.Chunks[len(t.Chunks)-1].End
}

// Result rassemble les tronçons.
func (t *Task) Result() transcribe.Result {
	r := transcribe.Result{Language: t.Language, LanguageConfidence: t.LanguageConfidence}
	for _, c := range t.Chunks {
		r.Segments = append(r.Segments, c.Segments...)
	}
	return r
}

// Restart oublie les tronçons transcrits.
func (t *Task) Restart() {
	t.Engine, t.Language, t.LanguageConfidence = "", "", 0
	t.Chunks, t.Complete = nil, false
}

// IDOf rend l'identifiant de la tâche de [voice].
func IDOf(voice string) string {
	h := sha256.Sum256([]byte(voice))
	return hex.EncodeToString(h[:4])
}

// Store est l'état local, sûr pour plusieurs goroutines.
type Store struct {
	path  string
	mu    sync.Mutex
	tasks map[string]*Task // par Voice
}

type file struct {
	Format int     `json:"format"`
	Tasks  []*Task `json:"tasks"`
}

// Open lit l'état [path], ou part d'un état vide s'il n'existe pas.
func Open(path string) (*Store, error) {
	s := &Store{path: path, tasks: map[string]*Task{}}
	data, err := atomicfile.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, os.MkdirAll(filepath.Dir(path), 0o700)
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		// État illisible (écriture d'une ancienne version…) : il est jetable.
		return s, nil
	}
	for _, t := range f.Tasks {
		if t.Status == Running {
			t.Status = Todo // Arrêt brutal pendant la transcription.
		}
		s.tasks[t.Voice] = t
	}
	return s, nil
}

// Get rend une copie de la tâche de [voice], et false si elle n'existe pas.
func (s *Store) Get(voice string) (Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[voice]
	if !ok {
		return Task{}, false
	}
	return t.clone(), true
}

// Ensure rend la tâche de [voice], créée « à faire » si besoin.
func (s *Store) Ensure(voice string, now time.Time) (Task, error) {
	s.mu.Lock()
	t, ok := s.tasks[voice]
	if ok {
		s.mu.Unlock()
		return t.clone(), nil
	}
	t = &Task{ID: IDOf(voice), Voice: voice, Status: Todo, Created: now.UTC(), Updated: now.UTC()}
	s.tasks[voice] = t
	s.mu.Unlock()
	return t.clone(), s.save()
}

// Put enregistre [t].
func (s *Store) Put(t Task, now time.Time) error {
	t.Updated = now.UTC()
	c := t.clone()
	s.mu.Lock()
	s.tasks[t.Voice] = &c
	s.mu.Unlock()
	return s.save()
}

// List rend une copie des tâches, les plus récentes d'abord.
func (s *Store) List() []Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		out = append(out, t.clone())
	}
	sort.Slice(out, func(a, b int) bool {
		if !out[a].Updated.Equal(out[b].Updated) {
			return out[a].Updated.After(out[b].Updated)
		}
		return out[a].Voice < out[b].Voice
	})
	return out
}

// Forget retire les tâches terminées ou abandonnées depuis plus de [age].
func (s *Store) Forget(age time.Duration, now time.Time) error {
	s.mu.Lock()
	n := 0
	for v, t := range s.tasks {
		if (t.Status == Done || t.Status == Dropped) && now.Sub(t.Updated) > age {
			delete(s.tasks, v)
			n++
		}
	}
	s.mu.Unlock()
	if n == 0 {
		return nil
	}
	return s.save()
}

// save écrit l'état ; le verrou couvre la lecture et l'écriture, pour que
// la dernière écriture soit toujours la plus récente.
func (s *Store) save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := file{Format: 1}
	for _, t := range s.tasks {
		c := t.clone()
		f.Tasks = append(f.Tasks, &c)
	}
	sort.Slice(f.Tasks, func(a, b int) bool { return f.Tasks[a].Voice < f.Tasks[b].Voice })
	data, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	return atomicfile.Write(s.path, append(data, '\n'), 0o600)
}

func (t *Task) clone() Task {
	c := *t
	c.Chunks = append([]Chunk(nil), t.Chunks...)
	return c
}

// Read lit l'état [path] sans le modifier, pour l'interface de suivi : une
// tâche « en cours » le reste. Un état absent ou illisible est vide.
func Read(path string) ([]Task, error) {
	data, err := atomicfile.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, nil
	}
	s := &Store{tasks: map[string]*Task{}}
	for _, t := range f.Tasks {
		s.tasks[t.Voice] = t
	}
	return s.List(), nil
}

// retryDir est le dossier des demandes de relance, à côté de l'état.
func retryDir(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), "relancer")
}

// RequestRetry demande au service de relancer la tâche [id] en échec. La
// demande est un fichier vide : l'interface n'écrit jamais l'état elle-même,
// le service reste seul à le faire.
func RequestRetry(statePath, id string) error {
	if len(id) != 8 || strings.Trim(id, "0123456789abcdef") != "" {
		return fmt.Errorf("tâches : identifiant %q invalide", id)
	}
	dir := retryDir(statePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, id), nil, 0o600)
}

// ApplyRetries remet « à faire » les tâches en échec dont la relance a été
// demandée, et efface les demandes.
func (s *Store) ApplyRetries(now time.Time) error {
	dir := retryDir(s.path)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, e := range entries {
		ids[e.Name()] = true
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	for _, t := range s.List() {
		if ids[t.ID] && t.Status == Failed {
			t.Status, t.Attempts, t.Reason = Todo, 0, ""
			if err := s.Put(t, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// Reset oublie toutes les tâches : le dépôt des notes a changé ou a été
// dissocié.
func (s *Store) Reset() error {
	s.mu.Lock()
	s.tasks = map[string]*Task{}
	s.mu.Unlock()
	return s.save()
}
