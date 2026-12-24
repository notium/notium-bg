// Package settings tient les fichiers partagés par la fenêtre de suivi et le
// service :
//
//   - les réglages (les dépôts des notes associés, le délai sans
//     modification, la langue de la fenêtre), écrits par la fenêtre et lus par le service à chaque
//     passage : c'est le seul endroit où les dépôts sont enregistrés ;
//   - l'état du service pour chaque dépôt (dernière synchronisation, erreur
//     d'accès), écrit par le service et lu par la fenêtre.
//
// Chaque fichier n'a qu'un seul auteur, sauf pour [ImportRepo], au démarrage
// du service ; les écritures sont atomiques.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/notium/notium-bg/internal/atomicfile"
	"github.com/notium/notium-bg/internal/repos"
)

// Settings sont les réglages modifiables depuis la fenêtre.
type Settings struct {
	// Repos sont les adresses des dépôts des notes, les mêmes que dans
	// Notium, sans doublon ; vide, aucun dépôt n'est associé. Toujours écrit,
	// même vide : voir [ImportRepo].
	Repos []string `json:"repos"`
	// GitHub donne, par adresse, le compte GitHub qui a servi à relier un espace
	// par l'assistant. Un dépôt configuré à la main n'y est pas.
	GitHub map[string]string `json:"github,omitempty"`
	// CalmMinutes est le délai sans modification, en minutes, avant d'écrire
	// dans une note : l'une des valeurs de [CalmChoices]. Se lit par
	// [Settings.Calm].
	CalmMinutes int `json:"calm_minutes,omitempty"`
	// Language est la langue choisie pour la fenêtre, [French] ou [English] ;
	// vide, elle suit celle du système. Le service ne s'en sert pas.
	Language string `json:"language,omitempty"`
	// NoUpdateCheck désactive la vérification des nouvelles versions par la
	// fenêtre, activée par défaut. Le service ne s'en sert pas.
	NoUpdateCheck bool `json:"no_update_check,omitempty"`
}

// French et English sont les langues de la fenêtre.
const (
	French  = "fr"
	English = "en"
)

// DefaultCalm est le délai sans modification par défaut.
const DefaultCalm = 10 * time.Minute

// CalmChoices sont les délais proposés dans la fenêtre.
var CalmChoices = []time.Duration{time.Minute, 5 * time.Minute, DefaultCalm}

// Calm rend le délai sans modification réglé ; absent ou inconnu, c'est
// [DefaultCalm], le plus prudent.
func (s Settings) Calm() time.Duration {
	calm := time.Duration(s.CalmMinutes) * time.Minute
	if slices.Contains(CalmChoices, calm) {
		return calm
	}
	return DefaultCalm
}

// Read lit les réglages [path] ; un fichier absent donne des réglages vides.
// Le dépôt unique des réglages écrits jusqu'à la 0.5.0 (« repo ») devient le
// premier de la liste.
func Read(path string) (Settings, error) {
	var f struct {
		Settings
		Repo string `json:"repo"`
	}
	if err := readJSON(path, &f); err != nil {
		return Settings{}, err
	}
	s := f.Settings
	if s.Repos == nil {
		s.Repos = []string{f.Repo}
	}
	s.Repos = repos.Clean(s.Repos)
	return s, nil
}

// Write enregistre [s] dans [path].
func Write(path string, s Settings) error {
	s.Repos = repos.Clean(s.Repos)
	accounts := map[string]string{}
	for url, account := range s.GitHub {
		if slices.Contains(s.Repos, url) {
			accounts[url] = account
		}
	}
	s.GitHub = accounts
	return writeJSON(path, s)
}

// ImportRepo enregistre le dépôt [repo] dans les réglages [path] s'ils n'ont
// encore jamais dit quels dépôts suivre, et dit s'il l'a fait. Un dépôt associé
// ou dissocié depuis la fenêtre n'est jamais remplacé.
func ImportRepo(path, repo string) (bool, error) {
	if strings.TrimSpace(repo) == "" {
		return false, nil
	}
	var known struct {
		Repo  *string   `json:"repo"` // jusqu'à la 0.5.0
		Repos *[]string `json:"repos"`
	}
	if err := readJSON(path, &known); err != nil || known.Repo != nil || known.Repos != nil {
		return false, err
	}
	s, err := Read(path)
	if err != nil {
		return false, err
	}
	s.Repos = []string{repo}
	return true, Write(path, s)
}

// Status est l'état du service pour un dépôt, vu par la fenêtre.
type Status struct {
	// Repo est l'adresse du dépôt.
	Repo string `json:"repo,omitempty"`
	// Checked est l'heure du dernier passage.
	Checked time.Time `json:"checked"`
	// Synced est l'heure de la dernière synchronisation réussie avec Repo.
	Synced time.Time `json:"synced,omitzero"`
	// Empty dit que le dépôt est encore vide : il attend la première note.
	Empty bool `json:"empty,omitempty"`
	// Error dit pourquoi le dernier passage a échoué ; vide s'il a réussi.
	Error string `json:"error,omitempty"`
	// Failures compte les passages en échec à la suite, depuis FailingSince.
	Failures     int       `json:"failures,omitempty"`
	FailingSince time.Time `json:"failing_since,omitzero"`
}

// ReadStatus lit l'état [path] ; un fichier absent donne un état vide.
func ReadStatus(path string) (Status, error) {
	var s Status
	err := readJSON(path, &s)
	return s, err
}

// WriteStatus enregistre [s] dans [path].
func WriteStatus(path string, s Status) error {
	return writeJSON(path, s)
}

func readJSON(path string, v any) error {
	data, err := atomicfile.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, append(data, '\n'), 0o600)
}
