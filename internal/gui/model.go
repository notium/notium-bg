// Package gui est l'interface de suivi de Notium BG : une fenêtre Fyne qui
// montre les transcriptions restantes, en cours et terminées, et pourquoi
// une tâche attend ou a échoué.
//
// L'interface est séparée du service : elle lit l'état des tâches et le
// verrou du service, et n'écrit que des demandes de relance. Elle peut être
// ouverte et fermée sans toucher au travail en cours.
package gui

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/notium/notium-bg/internal/chunk"
	"github.com/notium/notium-bg/internal/tasks"
)

// RepoTasks sont les tâches d'un dépôt.
type RepoTasks struct {
	// Name est le nom du dépôt à montrer ; vide s'il n'y en a qu'un.
	Name string
	// State est le fichier de ces tâches.
	State string
	Tasks []tasks.Task
}

// Row est une ligne de la liste des tâches.
type Row struct {
	ID string
	// TaskFile est le fichier de la tâche : deux dépôts peuvent avoir des tâches
	// de même identifiant.
	TaskFile string
	Title    string
	Detail   string
	Status   tasks.Status
	// State est l'état en clair, avec la raison s'il y en a une.
	State string
	// Brief est l'état en quelques mots, pour la page d'accueil.
	Brief string
	// Updated est le dernier changement d'état.
	Updated time.Time
	// Progress est l'avancée entre 0 et 1, ou -1 s'il n'y a pas de barre.
	Progress float64
	CanRetry bool
}

// order range les états : ce qui avance d'abord, ce qui est fini ensuite.
var order = map[tasks.Status]int{
	tasks.Running: 0, tasks.Todo: 1, tasks.Waiting: 2, tasks.Failed: 3, tasks.Done: 4, tasks.Dropped: 5,
}

// Rows prépare les lignes des tâches de [lists], tous dépôts confondus, les
// heures en [loc].
func Rows(lists []RepoTasks, loc *time.Location) []Row {
	type entry struct {
		tasks.Task
		repo *RepoTasks
	}
	var sorted []entry
	for i := range lists {
		for _, t := range lists[i].Tasks {
			sorted = append(sorted, entry{t, &lists[i]})
		}
	}
	sort.SliceStable(sorted, func(a, b int) bool {
		if order[sorted[a].Status] != order[sorted[b].Status] {
			return order[sorted[a].Status] < order[sorted[b].Status]
		}
		if sorted[a].Status == tasks.Done || sorted[a].Status == tasks.Dropped {
			return sorted[a].Updated.After(sorted[b].Updated) // Les plus récentes d'abord.
		}
		return path.Base(sorted[a].Voice) < path.Base(sorted[b].Voice) // Les plus anciennes d'abord.
	})
	rows := make([]Row, 0, len(sorted))
	for _, e := range sorted {
		r := row(e.Task, loc)
		r.TaskFile = e.repo.State
		if e.repo.Name != "" {
			r.Detail = strings.TrimSuffix(e.repo.Name+" · "+r.Detail, " · ")
		}
		rows = append(rows, r)
	}
	return rows
}

func row(t tasks.Task, loc *time.Location) Row {
	recorded, dated := RecordedAt(t.Voice)
	r := Row{ID: t.ID, Status: t.Status, Updated: t.Updated, Progress: -1, CanRetry: t.Status == tasks.Failed}

	r.Title = strings.TrimSuffix(path.Base(t.Note), ".md")
	if t.Note == "" {
		r.Title = "Note vocale"
	}

	var detail []string
	if dated {
		detail = append(detail, recordedText(recorded.In(loc)))
	}
	if t.Duration > 0 {
		detail = append(detail, Duration(t.Duration))
	}
	switch t.Language {
	case "fr":
		detail = append(detail, "français")
	case "en":
		detail = append(detail, "anglais")
	}
	r.Detail = strings.Join(detail, " · ")

	r.State = stateText(t.Status)
	if (t.Status == tasks.Running || t.Status == tasks.Todo) && t.Duration > 0 && !t.Complete {
		done := time.Duration(t.Done()) * time.Second / chunk.SampleRate
		r.Progress = min(1, float64(done)/float64(t.Duration))
	}
	if t.Status == tasks.Done || t.Status == tasks.Dropped {
		r.State += " " + Ago(t.Updated, loc)
	}
	r.Brief = r.State
	switch t.Status {
	case tasks.Running:
		r.Brief = "En cours"
	case tasks.Waiting, tasks.Failed:
		if t.Reason != "" {
			r.Brief = capitalize(t.Reason)
		}
	}
	if t.Reason != "" {
		r.State += " : " + t.Reason
	}
	return r
}

func stateText(s tasks.Status) string {
	switch s {
	case tasks.Running:
		return "Transcription en cours"
	case tasks.Todo:
		return "À transcrire"
	case tasks.Waiting:
		return "Transcrite, en attente"
	case tasks.Done:
		return "Terminée"
	case tasks.Failed:
		return "En échec"
	case tasks.Dropped:
		return "Abandonnée"
	}
	return string(s)
}

// recordedText écrit la date d'un enregistrement, avec l'année si ce n'est pas
// celle en cours : « 22/12 à 19:00 ».
func recordedText(t time.Time) string {
	if t.Year() == now().In(t.Location()).Year() {
		return t.Format("02/01 à 15:04")
	}
	return t.Format("02/01/2006 à 15:04")
}

// RecordedAt lit l'heure d'enregistrement dans le nom donné par Notium,
// AAAAMMJJ_HHMMSS_NNNNNN.ogg, en UTC.
func RecordedAt(voice string) (time.Time, bool) {
	name := path.Base(voice)
	if len(name) < len("20060102_150405") {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("20060102_150405", name[:15], time.UTC)
	return t, err == nil
}

// Duration écrit une durée en minutes et secondes : « 1 min 05 s ».
func Duration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d min %02d s", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%d h %02d min", int(d.Hours()), int(d.Minutes())%60)
}

// now est remplacée dans les tests.
var now = time.Now

// Ago écrit le moment [t] : « à 14:05 » le jour même, sinon la date.
func Ago(t time.Time, loc *time.Location) string {
	t, n := t.In(loc), now().In(loc)
	if t.YearDay() == n.YearDay() && t.Year() == n.Year() {
		return "à " + t.Format("15:04")
	}
	return "le " + t.Format("02/01 à 15:04")
}

// Summary compte les tâches par état, pour l'en-tête.
func Summary(list []tasks.Task) string {
	counts := map[tasks.Status]int{}
	for _, t := range list {
		counts[t.Status]++
	}
	var parts []string
	add := func(n int, one, many string) {
		switch {
		case n == 1:
			parts = append(parts, "1 "+one)
		case n > 1:
			parts = append(parts, fmt.Sprintf("%d %s", n, many))
		}
	}
	add(counts[tasks.Running], "en cours", "en cours")
	add(counts[tasks.Todo], "à transcrire", "à transcrire")
	add(counts[tasks.Waiting], "en attente", "en attente")
	add(counts[tasks.Failed], "en échec", "en échec")
	add(counts[tasks.Done], "terminée", "terminées")
	if len(parts) == 0 {
		return "Aucune note vocale à transcrire pour l'instant."
	}
	return strings.Join(parts, " · ")
}
