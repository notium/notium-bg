// Package journal tient le journal de Notium BG, sur le modèle de celui de
// Notium (S15, D-20) : local uniquement, aucun envoi réseau, un fichier JSON
// lignes par jour, 7 jours de conservation, 1 Mo au plus par fichier.
//
// Le journal ne contient jamais de texte transcrit, de contenu ni de nom de
// note : les événements sont des mots fixes et les erreurs passent par
// [DescribeError], qui masque les noms de fichiers.
package journal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Entry est une ligne du journal.
type Entry struct {
	Time  time.Time `json:"t"`
	Level string    `json:"level"`
	// Repo est le nom court du dépôt concerné, jamais son adresse ; vide pour
	// le service lui-même.
	Repo string `json:"repo,omitempty"`
	// Event dit ce qui s'est passé, en mots fixes.
	Event  string `json:"event"`
	Detail string `json:"detail,omitempty"`
}

// Journal écrit dans un dossier local. Ses méthodes sont sûres en parallèle
// et n'échouent jamais : une erreur d'écriture est ignorée, le journal ne
// doit pas bloquer les tâches.
type Journal struct {
	dir            string
	now            func() time.Time
	keepDays       int
	maxBytes       int64
	maxFilesPerDay int

	mu         sync.Mutex
	lastPurged string
}

// Option règle un [Journal].
type Option func(*Journal)

// WithClock remplace l'horloge, pour les tests.
func WithClock(now func() time.Time) Option { return func(j *Journal) { j.now = now } }

// WithMaxBytes change la taille maximale d'un fichier (1 Mo par défaut).
func WithMaxBytes(n int64) Option { return func(j *Journal) { j.maxBytes = n } }

// New crée le dossier [dir] si besoin, avec des droits réservés à
// l'utilisateur.
func New(dir string, opts ...Option) (*Journal, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	j := &Journal{
		dir:            dir,
		now:            time.Now,
		keepDays:       7,
		maxBytes:       1 << 20,
		maxFilesPerDay: 5,
	}
	for _, o := range opts {
		o(j)
	}
	return j, nil
}

// Info ajoute une ligne d'information.
func (j *Journal) Info(event, detail string) {
	j.add(Entry{Time: j.now(), Level: "info", Event: event, Detail: detail})
}

// Error ajoute une ligne d'erreur ; le texte de [err] est filtré par
// [DescribeError].
func (j *Journal) Error(event string, err error) {
	j.add(Entry{Time: j.now(), Level: "error", Event: event, Detail: DescribeError(err)})
}

// ForRepo est le journal [j] pour les événements du dépôt nommé [name].
type ForRepo struct {
	j    *Journal
	name string
}

// ForRepo rend un journal qui indique le dépôt [name] sur chaque ligne.
func (j *Journal) ForRepo(name string) ForRepo { return ForRepo{j, name} }

// Info ajoute une ligne d'information sur le dépôt.
func (r ForRepo) Info(event, detail string) {
	r.j.add(Entry{Time: r.j.now(), Level: "info", Repo: r.name, Event: event, Detail: detail})
}

// Error ajoute une ligne d'erreur sur le dépôt, filtrée par [DescribeError].
func (r ForRepo) Error(event string, err error) {
	r.j.add(Entry{Time: r.j.now(), Level: "error", Repo: r.name, Event: event, Detail: DescribeError(err)})
}

func dayName(t time.Time) string { return t.Format("2006-01-02") }

var filePattern = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})(?:_(\d+))?\.jsonl$`)

func (j *Journal) add(e Entry) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // Garde « <fichier> » lisible.
	if enc.Encode(e) != nil {
		return
	}
	line := buf.Bytes()

	j.mu.Lock()
	defer j.mu.Unlock()

	day := dayName(e.Time)
	if j.lastPurged != day {
		j.purge(e.Time)
		j.lastPurged = day
	}

	path := filepath.Join(j.dir, day+".jsonl")
	if info, err := os.Stat(path); err == nil && info.Size()+int64(len(line)) > j.maxBytes {
		n := j.archives(day)
		if n+1 >= j.maxFilesPerDay {
			return // Quota du jour atteint : les lignes ne sont plus écrites.
		}
		if os.Rename(path, filepath.Join(j.dir, fmt.Sprintf("%s_%d.jsonl", day, n+1))) != nil {
			return
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(line)
	_ = f.Close()
}

// archives compte les fichiers archivés du jour [day].
func (j *Journal) archives(day string) int {
	n := 0
	for _, name := range j.files() {
		if m := filePattern.FindStringSubmatch(name); m != nil && m[1] == day && m[2] != "" {
			if k, _ := strconv.Atoi(m[2]); k > n {
				n = k
			}
		}
	}
	return n
}

// purge supprime les fichiers de plus de keepDays jours.
func (j *Journal) purge(now time.Time) {
	y, m, d := now.Date()
	oldest := dayName(time.Date(y, m, d-(j.keepDays-1), 0, 0, 0, 0, now.Location()))
	for _, name := range j.files() {
		if m := filePattern.FindStringSubmatch(name); m != nil && m[1] < oldest {
			_ = os.Remove(filepath.Join(j.dir, name))
		}
	}
}

func (j *Journal) files() []string {
	entries, err := os.ReadDir(j.dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && filePattern.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// Days rend les jours qui ont un journal, le plus récent en premier.
func (j *Journal) Days() []string {
	seen := map[string]bool{}
	var days []string
	for _, name := range j.files() {
		day := filePattern.FindStringSubmatch(name)[1]
		if !seen[day] {
			seen[day] = true
			days = append(days, day)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(days)))
	return days
}

// Read rend les lignes du jour [day] (AAAA-MM-JJ), la plus récente en
// premier, archives comprises.
func (j *Journal) Read(day string) ([]Entry, error) {
	var names []string
	for _, name := range j.files() {
		if filePattern.FindStringSubmatch(name)[1] == day {
			names = append(names, name)
		}
	}
	var all []Entry
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(j.dir, name))
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		for {
			var e Entry
			if err := dec.Decode(&e); err != nil {
				break // Fin du fichier, ou ligne tronquée par un arrêt brutal.
			}
			all = append(all, e)
		}
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].Time.After(all[b].Time) })
	return all, nil
}

// sensitiveFile repère un nom ou chemin de fichier qui pourrait nommer une
// note ou un enregistrement.
var sensitiveFile = regexp.MustCompile(
	`(?i)[^\s'"` + "`" + `()\[\]{}<>,;]*\.(md|ogg|opus|wav|json|png|jpe?g|gif|webp|heic)\b`)

// DescribeError rend le texte d'une erreur sans nom de fichier de note,
// d'enregistrement ou de transcription (CA-BG-9).
func DescribeError(err error) string {
	if err == nil {
		return ""
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		// Le chemin peut nommer une note même sans extension reconnue.
		return pathErr.Op + " <fichier>: " + mask(pathErr.Err.Error())
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) { // Renommage : deux chemins, sans guillemets.
		return linkErr.Op + " <fichier>: " + mask(linkErr.Err.Error())
	}
	return mask(err.Error())
}

// quoted repère un texte entre guillemets : dans un message d'erreur, c'est
// le plus souvent un chemin.
var quoted = regexp.MustCompile(`"[^"]*"|'[^']*'`)

func mask(s string) string {
	return sensitiveFile.ReplaceAllString(quoted.ReplaceAllString(s, "<fichier>"), "<fichier>")
}
