package journal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newJournal(t *testing.T, c *clock, opts ...Option) (*Journal, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "journal")
	j, err := New(dir, append([]Option{WithClock(c.now)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return j, dir
}

func TestOneFilePerDayMostRecentFirst(t *testing.T) {
	c := &clock{time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	j, _ := newJournal(t, c)
	j.Info("démarrage", "")
	c.t = c.t.Add(time.Hour)
	j.Info("synchronisation", "3 commits")
	c.t = c.t.Add(24 * time.Hour)
	j.Info("démarrage", "")

	if got := j.Days(); strings.Join(got, ",") != "2026-12-19,2026-12-18" {
		t.Fatalf("Days() = %v", got)
	}
	entries, err := j.Read("2026-12-18")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Event != "synchronisation" || entries[0].Detail != "3 commits" {
		t.Fatalf("Read() = %+v", entries)
	}
}

func TestKeepsSevenDays(t *testing.T) {
	c := &clock{time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	j, _ := newJournal(t, c)
	for range 10 {
		j.Info("démarrage", "")
		c.t = c.t.AddDate(0, 0, 1)
	}
	days := j.Days()
	if len(days) != 7 || days[0] != "2026-12-10" || days[6] != "2026-12-04" {
		t.Fatalf("Days() = %v, attendu les 7 derniers jours", days)
	}
}

func TestFilesNeverExceedMaxBytes(t *testing.T) {
	c := &clock{time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	const max = 400
	j, dir := newJournal(t, c, WithMaxBytes(max))
	for i := range 100 {
		j.Info("tâche terminée", fmt.Sprintf("tâche %d", i))
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 5 {
		t.Errorf("%d fichiers, attendu 5 (le fichier du jour et 4 archives)", len(files))
	}
	for _, f := range files {
		info, _ := f.Info()
		if info.Size() > max {
			t.Errorf("%s fait %d octets, plus que %d", f.Name(), info.Size(), max)
		}
	}
	entries, _ := j.Read("2026-12-18")
	if len(entries) == 0 || len(entries) >= 100 {
		t.Errorf("%d lignes lues : le quota du jour devait arrêter l'écriture", len(entries))
	}
}

func TestFilesAreReservedToTheUser(t *testing.T) {
	c := &clock{time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	j, dir := newJournal(t, c)
	j.Info("démarrage", "")
	info, err := os.Stat(filepath.Join(dir, "2026-12-18.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 && runtime.GOOS != "windows" { // Windows n'a pas ces droits.
		t.Errorf("droits %v, attendu 0600", perm)
	}
}

// CA-BG-9 : les journaux ne contiennent ni texte transcrit ni nom de note.
func TestCABG9ErrorsNeverNameANote(t *testing.T) {
	c := &clock{time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	j, dir := newJournal(t, c)

	_, statErr := os.Stat("/notes/Courses/20261218_223305_123456.md")
	j.Error("lecture de la note", statErr)
	j.Error("décodage", errors.New("ogg: page invalide dans .notium_voice/2026/12/18/20261218_223305_123456.ogg"))
	j.Error("écriture", fmt.Errorf("rename %q: %w", "Liste de courses.md.tmp", os.ErrExist))

	j.Error("renommage", &os.LinkError{Op: "rename", Old: `C:\notes\Famille\.x.tmp-1`, New: `C:\notes\Famille\x.md`, Err: os.ErrPermission})

	data, err := os.ReadFile(filepath.Join(dir, "2026-12-18.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"Famille", "20261218_223305_123456", "Courses", "Liste de"} {
		if strings.Contains(string(data), leak) {
			t.Errorf("le journal contient %q :\n%s", leak, data)
		}
	}
	if !strings.Contains(string(data), "<fichier>") {
		t.Errorf("les noms de fichiers devaient être remplacés par <fichier> :\n%s", data)
	}
}

// Plusieurs dépôts (demande de Bertrand du 22/12/2026) : chaque ligne indique
// le nom court du dépôt concerné, et les erreurs restent filtrées (CA-BG-9).
func TestCABG9RepositoryNameOnEachLine(t *testing.T) {
	j, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := j.ForRepo("mes-notes")
	r.Info("envoi", "tâche 0a : envoyée")
	r.Error("passage", errors.New(`ouverture de "Rendez-vous.md"`))
	j.Info("arrêt", "")
	entries, err := j.Read(j.Days()[0])
	if err != nil || len(entries) != 3 {
		t.Fatalf("%v, %v", entries, err)
	}
	for _, e := range entries {
		if want := map[string]string{"envoi": "mes-notes", "passage": "mes-notes", "arrêt": ""}[e.Event]; e.Repo != want {
			t.Errorf("%s : dépôt %q", e.Event, e.Repo)
		}
		if strings.Contains(e.Detail, "Rendez-vous") {
			t.Errorf("nom de note au journal : %q", e.Detail)
		}
	}
}
