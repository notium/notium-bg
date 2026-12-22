package gui

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/notium/notium-bg/internal/instance"
	"github.com/notium/notium-bg/internal/settings"
)

const testRepo = "git@github.com:moi/notes.git"

func calmView(t *testing.T) (*View, Paths) {
	v, paths := repoView(t)
	if err := settings.Write(paths.Settings, settings.Settings{Repo: testRepo}); err != nil {
		t.Fatal(err)
	}
	v.Window = v.app.NewWindow("test")
	v.confirmCalm = func(func(bool)) { t.Error("confirmation inattendue") }
	v.Refresh()
	return v, paths
}

func savedCalm(t *testing.T, paths Paths) time.Duration {
	t.Helper()
	s, err := settings.Read(paths.Settings)
	if err != nil {
		t.Fatal(err)
	}
	if s.Repo != testRepo {
		t.Errorf("dépôt associé perdu : %q", s.Repo)
	}
	return s.Calm()
}

// Demande de Bertrand du 22/12/2026 (CA-BG-4) : la fenêtre propose 1, 5 ou
// 10 minutes sans modification, 10 par défaut.
func TestCABG4CalmChoices(t *testing.T) {
	v, paths := calmView(t)
	if want := []string{"1 minute", "5 minutes", "10 minutes (par défaut)"}; !slices.Equal(v.calm.choice.Options, want) {
		t.Errorf("choix %q", v.calm.choice.Options)
	}
	if v.calm.choice.Selected != "10 minutes (par défaut)" {
		t.Errorf("par défaut : %q", v.calm.choice.Selected)
	}
	v.calm.choice.SetSelected("5 minutes")
	if got := savedCalm(t, paths); got != 5*time.Minute {
		t.Errorf("enregistré : %v", got)
	}
	v.Refresh()
	if v.calm.choice.Selected != "5 minutes" {
		t.Errorf("relu : %q", v.calm.choice.Selected)
	}
	v.calm.choice.SetSelected("10 minutes (par défaut)")
	if got := savedCalm(t, paths); got != 10*time.Minute {
		t.Errorf("enregistré : %v", got)
	}
}

// Une minute augmente le risque de conflit : rien n'est enregistré avant la
// confirmation, et un refus revient au délai précédent.
func TestCABG4OneMinuteAsksForConfirmation(t *testing.T) {
	v, paths := calmView(t)
	var answer func(bool)
	v.confirmCalm = func(done func(bool)) { answer = done }

	v.calm.choice.SetSelected("1 minute")
	if answer == nil {
		t.Fatal("pas de confirmation")
	}
	v.Refresh() // La fenêtre se rafraîchit pendant la question.
	if got := savedCalm(t, paths); got != 10*time.Minute || v.calm.choice.Selected != "1 minute" {
		t.Errorf("pendant la question : %v, %q", got, v.calm.choice.Selected)
	}
	answer(false)
	if got := savedCalm(t, paths); got != 10*time.Minute || v.calm.choice.Selected != "10 minutes (par défaut)" {
		t.Errorf("après un refus : %v, %q", got, v.calm.choice.Selected)
	}

	v.calm.choice.SetSelected("1 minute")
	answer(true)
	v.Refresh()
	if got := savedCalm(t, paths); got != time.Minute || v.calm.choice.Selected != "1 minute" {
		t.Errorf("après confirmation : %v, %q", got, v.calm.choice.Selected)
	}
}

func TestConfirmationDialogIsShown(t *testing.T) {
	v, _ := calmView(t)
	v.confirmCalm = v.askCalm
	v.calm.choice.SetSelected("1 minute")
	if v.Window.Canvas().Overlays().Top() == nil {
		t.Error("pas de boîte de dialogue")
	}
}

// Changer de dépôt ou le dissocier garde le délai choisi.
func TestRepositoryChangesKeepTheCalm(t *testing.T) {
	v, paths := calmView(t)
	v.calm.choice.SetSelected("5 minutes")
	if err := v.Dissociate(); err != nil {
		t.Fatal(err)
	}
	if s, _ := settings.Read(paths.Settings); s.Repo != "" || s.Calm() != 5*time.Minute {
		t.Errorf("après dissociation : %+v", s)
	}
}

// Des réglages illisibles ne sont pas écrasés par un changement de délai.
func TestCalmDoesNotReplaceUnreadableSettings(t *testing.T) {
	v, paths := calmView(t)
	os.WriteFile(paths.Settings, []byte("{abîmé"), 0o600)
	v.calm.choice.SetSelected("5 minutes")
	if data, _ := os.ReadFile(paths.Settings); string(data) != "{abîmé" {
		t.Errorf("réglages remplacés : %q", data)
	}
	if v.calm.choice.Selected != "10 minutes (par défaut)" {
		t.Errorf("affiché : %q", v.calm.choice.Selected)
	}
}

// Un délai imposé par NOTIUM_BG_CALM se voit, et le choix est bloqué.
func TestCalmFixedByTheEnvironment(t *testing.T) {
	v, paths := calmView(t)
	unlock, err := instance.Lock(paths.Lock)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	settings.WriteStatus(paths.Status, settings.Status{Repo: testRepo, Checked: time.Now(), FixedCalm: 3 * time.Minute})
	v.Refresh()
	if !v.calm.choice.Disabled() || v.calm.fixed.Text != "Fixé à 3 minutes par NOTIUM_BG_CALM" {
		t.Errorf("bloqué %v, %q", v.calm.choice.Disabled(), v.calm.fixed.Text)
	}
	settings.WriteStatus(paths.Status, settings.Status{Repo: testRepo, Checked: time.Now()})
	v.Refresh()
	if v.calm.choice.Disabled() || v.calm.fixed.Text != "" {
		t.Errorf("après retrait : bloqué %v, %q", v.calm.choice.Disabled(), v.calm.fixed.Text)
	}
}
