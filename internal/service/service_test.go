package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/chunk"
	"github.com/notium/notium-bg/internal/gitrepo"
	"github.com/notium/notium-bg/internal/gitrepo/gittest"
	"github.com/notium/notium-bg/internal/journal"
	"github.com/notium/notium-bg/internal/tasks"
	"github.com/notium/notium-bg/internal/transcribe"
	"github.com/notium/notium-bg/internal/voicenotes"
)

const (
	voice    = ".notium_voice/2026/12/19/20261219_090000_000001.ogg"
	note     = "Courses.md"
	noteText = "# Courses\n\nAcheter du pain.\n{{Voice}}({{notium_voice}}/2026/12/19/20261219_090000_000001.ogg)\n"
)

// fakeEngine rend, pour chaque tronçon, « Seconde N. » où N est la seconde
// où commence le tronçon (voir [load]).
type fakeEngine struct {
	mu     sync.Mutex
	starts []int
	silent bool
	// fail est appelée avant chaque tronçon ; une erreur l'interrompt.
	fail func(call int) error
}

func (e *fakeEngine) Name() string { return "faux moteur" }
func (e *fakeEngine) Close() error { return nil }
func (e *fakeEngine) Transcribe(ctx context.Context, pcm []float32, opts transcribe.Options) (transcribe.Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.fail != nil {
		if err := e.fail(len(e.starts)); err != nil {
			return transcribe.Result{}, err
		}
	}
	start := int(pcm[0]*1000 + 0.5)
	e.starts = append(e.starts, start)
	lang := opts.Language
	if lang == "" {
		lang = "fr"
	}
	r := transcribe.Result{Language: lang, LanguageConfidence: 0.97}
	if !e.silent {
		r.Segments = []transcribe.Segment{{Start: 0, End: time.Second, Text: fmt.Sprintf(" Seconde %d.", start)}}
	}
	return r, nil
}

func (e *fakeEngine) calls() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]int(nil), e.starts...)
}

// load lit un faux enregistrement : le fichier contient sa durée en
// secondes, et chaque échantillon vaut sa seconde / 1000.
func load(path string) ([]float32, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sec, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, err
	}
	pcm := make([]float32, sec*chunk.SampleRate)
	for i := range pcm {
		pcm[i] = float32(i/chunk.SampleRate) / 1000
	}
	return pcm, nil
}

// logger garde le journal pour vérifier qu'il ne nomme rien (CA-BG-9).
type logger struct {
	mu    sync.Mutex
	lines []string
}

func (l *logger) Info(event, detail string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, event+" "+detail)
}
func (l *logger) Error(event string, err error) {
	l.Info(event, journal.DescribeError(err))
}

func (l *logger) checkPrivate(t *testing.T) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.lines {
		for _, secret := range []string{"Courses", "Seconde", "20261219_090000", ".md", ".ogg"} {
			if strings.Contains(line, secret) {
				t.Errorf("le journal contient %q : %s", secret, line)
			}
		}
	}
}

type env struct {
	t      *testing.T
	phone  *gittest.Phone
	remote string
	repo   *gitrepo.Repo
	state  string
	engine *fakeEngine
	log    *logger
	now    time.Time
}

func newEnv(t *testing.T, files map[string]string) *env {
	remote, phone := gittest.NewRemote(t, files)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	repo, err := gitrepo.Open(context.Background(), remote, filepath.Join(t.TempDir(), "depot"))
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, phone: phone, remote: remote, repo: repo,
		state: filepath.Join(t.TempDir(), "taches.json"), engine: &fakeEngine{}, log: &logger{},
		now: time.Now().Add(DefaultCalm + time.Minute)}
}

func (e *env) service(repo Repository) (*Service, *tasks.Store) {
	store, err := tasks.Open(e.state)
	if err != nil {
		e.t.Fatal(err)
	}
	if repo == nil {
		repo = e.repo
	}
	return New(Config{
		Repo: repo, Store: store, Log: e.log, Load: load,
		OpenEngine: func() (transcribe.Engine, error) { return e.engine, nil },
		Now:        func() time.Time { return e.now },
	}), store
}

func (e *env) run(repo Repository) *tasks.Store {
	e.t.Helper()
	s, store := e.service(repo)
	if err := s.RunOnce(context.Background()); err != nil {
		e.t.Fatal(err)
	}
	return store
}

func (e *env) commits() []string {
	return strings.Split(gittest.Git(e.t, e.remote, "log", "--format=%an|%s", "main"), "\n")
}

func recording(seconds int) map[string]string {
	return map[string]string{note: noteText, voice: strconv.Itoa(seconds)}
}

// CA-BG-1 : un enregistrement commité sans transcription reçoit une citation
// juste sous sa ligne {{Voice}}, dans un commit distinct.
func TestCABG1QuoteUnderTheVoiceLineInItsOwnCommit(t *testing.T) {
	e := newEnv(t, recording(10))
	e.run(nil)

	e.phone.Pull()
	want := strings.Replace(noteText, "000001.ogg)\n", "000001.ogg)\n> Seconde 0.\n", 1)
	if got := e.phone.Read(note); got != want {
		t.Errorf("note :\n%s\nattendu :\n%s", got, want)
	}
	tr, err := voicenotes.ReadTranscript(filepath.Join(e.phone.Dir, voicenotes.TranscriptPath(voice)))
	if err != nil || tr.Text != "Seconde 0." || tr.Engine != "faux moteur" || tr.Language != "fr" {
		t.Errorf("fichier de transcription %+v, %v", tr, err)
	}
	commits := e.commits()
	if len(commits) != 2 || commits[0] != "Notium BG|Transcription : Courses.md" {
		t.Errorf("commits %q", commits)
	}
	files := gittest.Git(t, e.phone.Dir, "show", "--name-only", "--format=", "origin/main")
	if files != note+"\n"+voicenotes.TranscriptPath(voice) && files != voicenotes.TranscriptPath(voice)+"\n"+note {
		t.Errorf("fichiers du commit : %q", files)
	}
	e.log.checkPrivate(t)
}

// CA-BG-2 : un enregistrement qui a déjà son fichier de transcription n'est
// jamais retranscrit, même si la citation a été effacée.
func TestCABG2ErasedQuoteIsNeverRewritten(t *testing.T) {
	e := newEnv(t, recording(10))
	e.run(nil)
	e.phone.Pull()
	e.phone.Commit("Citation effacée", map[string]string{note: noteText})

	e.now = time.Now().Add(time.Hour)
	e.run(nil)
	if n := len(e.engine.calls()); n != 1 {
		t.Errorf("%d transcriptions, attendu 1", n)
	}
	if commits := e.commits(); len(commits) != 3 || !strings.HasPrefix(commits[0], "Notium|") {
		t.Errorf("commits %q", commits)
	}
}

// CA-BG-3 (dans le service) : la citation n'enlève ni ne change rien, même
// au milieu de la note.
func TestCABG3QuoteInTheMiddleOfANote(t *testing.T) {
	text := "# Courses\r\n{{Voice}}({{notium_voice}}/2026/12/19/20261219_090000_000001.ogg)\r\nAcheter du pain.\r\n"
	e := newEnv(t, map[string]string{note: text, voice: "10"})
	e.run(nil)
	e.phone.Pull()
	want := "# Courses\r\n{{Voice}}({{notium_voice}}/2026/12/19/20261219_090000_000001.ogg)\r\n> Seconde 0.\r\n\r\nAcheter du pain.\r\n"
	if got := e.phone.Read(note); got != want {
		t.Errorf("note %q", got)
	}
}

// CA-BG-4 : une note modifiée depuis moins de 10 minutes n'est pas touchée.
// L'enregistrement est transcrit tout de suite, la citation attend.
func TestCABG4RecentNoteIsNotTouched(t *testing.T) {
	e := newEnv(t, recording(10))
	e.now = time.Now()
	store := e.run(nil)
	if commits := e.commits(); len(commits) != 1 {
		t.Fatalf("commits %q", commits)
	}
	task, _ := store.Get(voice)
	if task.Status != tasks.Waiting || !task.Complete {
		t.Errorf("tâche %+v", task)
	}

	e.now = time.Now().Add(DefaultCalm + time.Second)
	e.run(nil)
	if commits := e.commits(); len(commits) != 2 {
		t.Errorf("commits %q", commits)
	}
	if n := len(e.engine.calls()); n != 1 {
		t.Errorf("%d transcriptions, attendu 1 : la transcription est gardée", n)
	}
}

// CA-BG-5 : arrêt brutal pendant une transcription : au redémarrage, la tâche
// reprend au tronçon suivant, sans doublon dans la note.
func TestCABG5ResumesAtTheNextChunk(t *testing.T) {
	e := newEnv(t, recording(70))
	ctx, stop := context.WithCancel(context.Background())
	e.engine.fail = func(call int) error {
		if call == 1 { // Arrêt pendant le deuxième tronçon.
			stop()
			return ctx.Err()
		}
		return nil
	}
	s, _ := e.service(nil)
	if err := s.RunOnce(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("arrêt : %v", err)
	}
	first := e.engine.calls()

	// Redémarrage : nouvel état lu sur disque, nouveau moteur.
	e.engine = &fakeEngine{}
	e.run(nil)
	resumed := e.engine.calls()
	if len(first) != 1 || first[0] != 0 || len(resumed) == 0 || resumed[0] < 20 {
		t.Fatalf("avant l'arrêt %v, après %v", first, resumed)
	}
	e.phone.Pull()
	got := e.phone.Read(note)
	for _, sec := range append(first, resumed...) {
		if n := strings.Count(got, fmt.Sprintf("Seconde %d.", sec)); n != 1 {
			t.Errorf("« Seconde %d. » présent %d fois :\n%s", sec, n, got)
		}
	}
}

// rejectOnce simule un téléphone qui envoie un commit juste avant Notium BG.
type rejectOnce struct {
	*gitrepo.Repo
	phone  *gittest.Phone
	pushes int
}

func (r *rejectOnce) Push(ctx context.Context) error {
	r.pushes++
	if r.pushes == 1 {
		r.phone.Pull()
		r.phone.Commit("Autre note", map[string]string{"Autre.md": "Écrit sur le téléphone.\n"})
	}
	return r.Repo.Push(ctx)
}

// CA-BG-6 : envoi refusé : Notium BG recommence sur la dernière version
// distante, sans commit de fusion.
func TestCABG6RejectedPushIsRedoneWithoutMerge(t *testing.T) {
	e := newEnv(t, recording(10))
	repo := &rejectOnce{Repo: e.repo, phone: e.phone}
	e.run(repo)

	if repo.pushes != 2 {
		t.Errorf("%d envois, attendu 2", repo.pushes)
	}
	commits := e.commits()
	if len(commits) != 3 || commits[0] != "Notium BG|Transcription : Courses.md" || commits[1] != "Notium|Autre note" {
		t.Errorf("commits %q", commits)
	}
	if merges := gittest.Git(t, e.remote, "rev-list", "--merges", "main"); merges != "" {
		t.Errorf("commit de fusion : %s", merges)
	}
	e.phone.Pull()
	if !strings.Contains(e.phone.Read(note), "> Seconde 0.") || e.phone.Read("Autre.md") != "Écrit sur le téléphone.\n" {
		t.Error("une modification a été perdue")
	}
	e.log.checkPrivate(t)
}

// Un silence ne produit pas de citation, mais le fichier de transcription
// est envoyé : l'enregistrement ne sera plus retranscrit.
func TestSilentRecordingOnlySendsTheTranscript(t *testing.T) {
	e := newEnv(t, recording(10))
	e.engine.silent = true
	e.run(nil)
	e.phone.Pull()
	if got := e.phone.Read(note); got != noteText {
		t.Errorf("note modifiée : %q", got)
	}
	if files := gittest.Git(t, e.phone.Dir, "show", "--name-only", "--format=", "HEAD"); files != voicenotes.TranscriptPath(voice) {
		t.Errorf("fichiers du commit : %q", files)
	}
}

// Une ligne {{Voice}} retirée après la transcription : seul le fichier de
// transcription est écrit, et la tâche le dit (conception, section
// « Insertion »).
func TestRemovedLineStillSendsTheTranscript(t *testing.T) {
	e := newEnv(t, recording(10))
	e.now = time.Now()
	e.run(nil)
	e.phone.Commit("Ligne retirée", map[string]string{note: "# Courses\n"})
	e.now = time.Now().Add(time.Hour)
	store := e.run(nil)
	task, _ := store.Get(voice)
	if task.Status != tasks.Done || !strings.Contains(task.Reason, "seul le fichier de transcription") || task.Note != note {
		t.Errorf("tâche %+v", task)
	}
	if commits := e.commits(); commits[0] != "Notium BG|Transcription : 20261219_090000_000001.ogg" {
		t.Errorf("commits %q", commits)
	}
	e.phone.Pull()
	if got := e.phone.Read(note); got != "# Courses\n" {
		t.Errorf("note modifiée : %q", got)
	}
	if files := gittest.Git(t, e.phone.Dir, "show", "--name-only", "--format=", "HEAD"); files != voicenotes.TranscriptPath(voice) {
		t.Errorf("fichiers du commit : %q", files)
	}
}

// Une ligne {{Voice}} retirée avant la fin de la transcription : la tâche est
// abandonnée, rien n'est envoyé.
func TestRemovedLineBeforeTranscriptionDropsTheTask(t *testing.T) {
	e := newEnv(t, recording(10))
	e.engine.fail = func(int) error { return errors.New("moteur indisponible") }
	e.run(nil)
	e.phone.Commit("Ligne retirée", map[string]string{note: "# Courses\n"})
	e.engine.fail = nil
	store := e.run(nil)
	task, _ := store.Get(voice)
	if task.Status != tasks.Dropped || len(e.engine.calls()) != 0 {
		t.Errorf("tâche %+v, %d transcriptions", task, len(e.engine.calls()))
	}
	if commits := e.commits(); commits[0] != "Notium|Ligne retirée" {
		t.Errorf("commits %q", commits)
	}
}

// Un enregistrement illisible passe en échec après trois essais, sans
// bloquer les autres.
func TestUnreadableRecordingFailsAfterThreeAttempts(t *testing.T) {
	e := newEnv(t, map[string]string{note: noteText, voice: "pas un nombre"})
	var store *tasks.Store
	for range tasks.MaxAttempts + 1 {
		store = e.run(nil)
	}
	task, _ := store.Get(voice)
	if task.Status != tasks.Failed || task.Attempts != tasks.MaxAttempts || task.Reason == "" {
		t.Errorf("tâche %+v", task)
	}
	e.log.checkPrivate(t)

	// Relance demandée depuis l'interface : un nouvel essai.
	if err := tasks.RequestRetry(e.state, task.ID); err != nil {
		t.Fatal(err)
	}
	store = e.run(nil)
	if task, _ := store.Get(voice); task.Attempts != 1 {
		t.Errorf("après relance : %+v", task)
	}
}

func TestQuoteOpensAParagraphAfterALongSilence(t *testing.T) {
	got := Quote([]transcribe.Segment{
		{Start: 0, End: time.Second, Text: " Un."},
		{Start: 1500 * time.Millisecond, End: 2 * time.Second, Text: " Deux."},
		{Start: 6 * time.Second, End: 7 * time.Second, Text: " Trois."},
	})
	if got != "Un. Deux.\n\nTrois." {
		t.Errorf("%q", got)
	}
}

// refusePush simule un envoi impossible : clé SSH refusée par le serveur.
type refusePush struct{ *gitrepo.Repo }

func (refusePush) Push(context.Context) error {
	return &gitrepo.Error{Command: "push", Code: 128, Cause: "clé SSH refusée ou indisponible",
		Output: "git@github.com: Permission denied (publickey)."}
}

// Bug signalé le 19/12/2026 : une erreur git ne se voyait que dans le
// journal. Un envoi impossible laissait le passage réussi, et la fenêtre
// disait tout va bien : le passage est désormais en échec.
func TestBug20261219PushFailureFailsThePass(t *testing.T) {
	e := newEnv(t, recording(10))
	s, store := e.service(refusePush{e.repo})
	err := s.RunOnce(context.Background())
	if err == nil || !strings.Contains(err.Error(), "envoi : git push : code 128 (clé SSH refusée") {
		t.Fatalf("passage : %v", err)
	}
	if list := store.List(); len(list) != 1 || list[0].Status != tasks.Waiting {
		t.Errorf("tâches %+v", list)
	}
	e.log.checkPrivate(t)
}

func TestCABG4WaitReasonIsWellWritten(t *testing.T) {
	for d, want := range map[time.Duration]string{time.Minute: "1 minute", 5 * time.Minute: "5 minutes"} {
		if got := minutes(d); got != want {
			t.Errorf("%v : %q", d, got)
		}
	}
}

// RunOnce fait un passage complet sur un seul dépôt, comme le package runner.
func (s *Service) RunOnce(ctx context.Context) error {
	voices, err := s.Prepare(ctx)
	if err != nil {
		return err
	}
	for _, v := range voices {
		if err := s.Process(ctx, v); err != nil {
			s.closeEngine()
			return err
		}
	}
	return s.Finish()
}
