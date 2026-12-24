// Package updates cherche le numéro de la dernière version publiée sur
// notium.org, une fois par jour, pour que la fenêtre l'annonce. Le service ne
// s'en sert jamais.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/notium/notium-bg/internal/atomicfile"
)

const (
	// URL est lue par toutes les versions installées, pendant des années : ne
	// jamais la changer.
	URL = "https://notium.org/latest/notium-bg.txt"
	// Interval sépare deux tentatives, réussies ou non.
	Interval = 24 * time.Hour
	// FailedDays est le nombre de jours d'échec avant de le signaler.
	FailedDays = 7

	timeout  = 10 * time.Second
	maxBytes = 1024
)

// Version est un numéro x.y.z.
type Version [3]int

var pattern = regexp.MustCompile(`^([0-9]{1,6})\.([0-9]{1,6})\.([0-9]{1,6})$`)

// Parse lit un numéro x.y.z ; tout autre texte est refusé, « dev » et
// « 1.2.0-essai.4 » compris.
func Parse(text string) (Version, bool) {
	m := pattern.FindStringSubmatch(text)
	if m == nil {
		return Version{}, false
	}
	var v Version
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

// NewerThan compare nombre par nombre : 1.10.0 est plus récente que 1.9.0.
func (v Version) NewerThan(w Version) bool { return slices.Compare(v[:], w[:]) > 0 }

// Latest lit le numéro à l'adresse [url]. La requête ne dit rien du poste ni
// de la version installée. Toute réponse autre qu'un numéro de version est une
// erreur.
func Latest(ctx context.Context, url string) (Version, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Version{}, err
	}
	request.Header.Set("User-Agent", "Notium BG")
	client := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 3 {
			return errors.New("redirection refusée")
		}
		r.Header.Del("Referer")
		return nil
	}}
	response, err := client.Do(request)
	if err != nil {
		return Version{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Version{}, fmt.Errorf("réponse %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return Version{}, err
	}
	if len(data) > maxBytes {
		return Version{}, errors.New("réponse trop longue")
	}
	// Seule la première ligne compte, pour pouvoir compléter le fichier plus
	// tard.
	first, _, _ := strings.Cut(string(data), "\n")
	v, ok := Parse(strings.TrimSpace(first))
	if !ok {
		return Version{}, errors.New("la réponse n'est pas un numéro de version")
	}
	return v, nil
}

// State est ce que gardent les vérifications, dans un fichier que seule la
// fenêtre lit et écrit.
type State struct {
	// Attempt est l'heure de la dernière tentative, réussie ou non.
	Attempt time.Time `json:"attempt,omitzero"`
	// Latest est la dernière version lue.
	Latest string `json:"latest,omitempty"`
	// Failed sont les jours d'échec (AAAA-MM-JJ) depuis la dernière réussite.
	Failed []string `json:"failed,omitempty"`
}

// Read lit l'état [path] ; absent ou illisible, il est vide.
func Read(path string) State {
	var s State
	data, err := atomicfile.Read(path)
	if err != nil || json.Unmarshal(data, &s) != nil {
		return State{}
	}
	return s
}

// Write enregistre [s] dans [path].
func Write(path string, s State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, append(data, '\n'), 0o600)
}

// Forget supprime l'état [path].
func Forget(path string) error {
	if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Due dit s'il est temps de vérifier. Une date dans le futur (horloge changée)
// ne bloque pas la vérification.
func (s State) Due(now time.Time) bool {
	return s.Attempt.IsZero() || s.Attempt.After(now) || now.Sub(s.Attempt) >= Interval
}

// After rend l'état après la tentative de [now].
func (s State) After(now time.Time, latest Version, err error) State {
	if err == nil {
		return State{Attempt: now, Latest: latest.String()}
	}
	failed := slices.Clone(s.Failed)
	if day := now.Local().Format(time.DateOnly); !slices.Contains(failed, day) {
		failed = append(failed, day)
	}
	return State{Attempt: now, Latest: s.Latest, Failed: failed}
}

// Notice dit ce qu'il faut signaler à la version [installed] : une version plus
// récente, ou des échecs pendant [FailedDays] jours différents.
func (s State) Notice(installed Version) (newer Version, available, failing bool) {
	if v, ok := Parse(s.Latest); ok && v.NewerThan(installed) {
		return v, true, false
	}
	return Version{}, false, len(s.Failed) >= FailedDays
}
