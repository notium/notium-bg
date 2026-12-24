package gui

import (
	"context"
	"errors"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/notium/notium-bg/internal/settings"
	"github.com/notium/notium-bg/internal/updates"
)

// urlApp retient les pages ouvertes.
type urlApp struct {
	fyne.App
	opened []string
}

func (a *urlApp) OpenURL(u *url.URL) error {
	a.opened = append(a.opened, u.String())
	return nil
}

// updateView rend une fenêtre de la version [installed] et de quoi lancer une
// vérification attendue : check rafraîchit la fenêtre et rend le nombre de
// requêtes faites depuis le début.
func updateView(t *testing.T, installed string, latest func() (updates.Version, error)) (v *View, app *urlApp, check func() int) {
	t.Helper()
	v, _ = calmView(t)
	app = &urlApp{App: v.app}
	v.app, v.Installed = app, installed
	reads := 0
	results := make(chan func())
	v.latest = func(context.Context) (updates.Version, error) {
		reads++
		return latest()
	}
	v.do = func(f func()) { results <- f }
	return v, app, func() int {
		t.Helper()
		v.Refresh()
		if v.updating {
			select {
			case f := <-results:
				f()
			case <-time.After(10 * time.Second):
				t.Fatal("vérification sans fin")
			}
		}
		return reads
	}
}

func found(text string) func() (updates.Version, error) {
	return func() (updates.Version, error) {
		v, _ := updates.Parse(text)
		return v, nil
	}
}

func broken() (updates.Version, error) { return updates.Version{}, errors.New("panne") }

// setNow fixe l'heure de la fenêtre le temps d'un test.
func setNow(t *testing.T, at time.Time) {
	old := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = old })
}

func TestCABG10NewVersionIsAnnounced(t *testing.T) {
	v, app, check := updateView(t, "1.1.0", found("1.2.0"))
	if reads := check(); reads != 1 {
		t.Errorf("%d requêtes", reads)
	}
	notice := v.update.notice
	if !notice.Visible() || notice.Text != "Version 1.2.0 disponible" {
		t.Errorf("annonce %v %q", notice.Visible(), notice.Text)
	}
	notice.OnTapped()
	if !slices.Equal(app.opened, []string{"https://notium.org/"}) {
		t.Errorf("ouvert %q", app.opened)
	}
	// La fenêtre se rafraîchit toutes les 2 secondes, mais ne vérifie qu'une
	// fois par jour, et garde l'annonce dans l'autre langue.
	v.language.SetSelected("English")
	if reads := check(); reads != 1 || v.update.notice.Text != "Version 1.2.0 available" || !v.update.notice.Visible() {
		t.Errorf("%d requêtes, %q", reads, v.update.notice.Text)
	}
	v.update.notice.OnTapped()
	if app.opened[1] != "https://notium.org/en/" {
		t.Errorf("ouvert %q", app.opened)
	}
	setNow(t, now().Add(24*time.Hour))
	if reads := check(); reads != 2 {
		t.Errorf("le lendemain : %d requêtes", reads)
	}
}

// Demande de Bertrand du 24/12/2026 : l'annonce est en blanc, sans gras.
func TestNoticeIsPlainText(t *testing.T) {
	v, _, check := updateView(t, "1.1.0", found("1.2.0"))
	check()
	if v.update.notice.TextStyle.Bold {
		t.Error("annonce en gras")
	}
	links := plainLinks{Theme()}
	if links.Color(theme.ColorNameHyperlink, theme.VariantDark) != links.Color(theme.ColorNameForeground, theme.VariantDark) {
		t.Error("annonce d'une autre couleur que le texte")
	}
}

// Demande de Bertrand du 24/12/2026 : une icône de lien suit l'annonce, et
// ouvre la même page.
func TestNoticeHasLinkIcon(t *testing.T) {
	v, app, check := updateView(t, "1.1.0", found("1.2.0"))
	if v.update.icon.Visible() {
		t.Error("icône sans annonce")
	}
	check()
	if !v.update.icon.Visible() {
		t.Error("annonce sans icône")
	}
	v.update.icon.Tapped(nil)
	if !slices.Equal(app.opened, []string{"https://notium.org/"}) {
		t.Errorf("pages ouvertes : %v", app.opened)
	}
}

func TestCABG10NothingWhenUpToDate(t *testing.T) {
	v, _, check := updateView(t, "1.2.0", found("1.2.0"))
	check()
	if v.update.notice.Visible() {
		t.Errorf("annonce %q", v.update.notice.Text)
	}
}

func TestCABG10FailureIsReportedAfterSevenDays(t *testing.T) {
	v, app, check := updateView(t, "1.1.0", broken)
	start := now()
	for i := range 7 {
		setNow(t, start.AddDate(0, 0, i))
		if v.update.notice.Visible() {
			t.Fatalf("signalé après %d jours", i)
		}
		check()
		if reads := check(); reads != i+1 { // Pas de nouvel essai le même jour.
			t.Fatalf("jour %d : %d requêtes", i+1, reads)
		}
	}
	if !v.update.notice.Visible() || v.update.notice.Text != "Vérification des mises à jour impossible" {
		t.Errorf("annonce %q", v.update.notice.Text)
	}
	v.update.notice.OnTapped()
	if !slices.Equal(app.opened, []string{"https://github.com/notium/notium-bg/releases/latest"}) {
		t.Errorf("ouvert %q", app.opened)
	}
}

// L'état est relu à l'ouverture suivante de la fenêtre.
func TestCABG10StateIsReadAgain(t *testing.T) {
	v, _, check := updateView(t, "1.1.0", found("1.2.0"))
	check()
	v.updates = nil
	v.update.notice.Hide()
	if reads := check(); reads != 1 || !v.update.notice.Visible() {
		t.Errorf("%d requêtes, visible %v", reads, v.update.notice.Visible())
	}
}

func TestCABG11DisabledMeansNoRequestAndNoNotice(t *testing.T) {
	v, _, check := updateView(t, "1.1.0", found("1.2.0"))
	if !v.update.choice.Checked {
		t.Error("pas activé par défaut")
	}
	check()
	v.calm.choice.SetSelected("5 minutes")
	v.update.choice.SetChecked(false)
	if v.update.notice.Visible() {
		t.Error("annonce encore visible")
	}
	if _, err := os.Stat(v.updateFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("état gardé : %v", err)
	}
	setNow(t, now().AddDate(0, 0, 3))
	if reads := check(); reads != 1 {
		t.Errorf("%d requêtes", reads)
	}
	s, _ := settings.Read(v.paths.Settings)
	if !s.NoUpdateCheck || s.Calm() != 5*time.Minute || len(s.Repos) != 1 {
		t.Errorf("réglages %+v", s)
	}
	v.update.choice.SetChecked(true)
	if reads := check(); reads != 2 || !v.update.notice.Visible() {
		t.Errorf("réactivé : %d requêtes", reads)
	}
}

func TestCABG11UnpublishedVersionsCheckNothing(t *testing.T) {
	for _, installed := range []string{"", "dev", "1.1.0-essai.4"} {
		v, _, check := updateView(t, installed, found("1.2.0"))
		if reads := check(); reads != 0 || v.update.notice.Visible() {
			t.Errorf("%q : %d requêtes", installed, reads)
		}
	}
}

// Des réglages illisibles ne sont pas écrasés, et rien n'est vérifié.
func TestUpdateChoiceDoesNotReplaceUnreadableSettings(t *testing.T) {
	v, _, check := updateView(t, "1.1.0", found("1.2.0"))
	if err := os.WriteFile(v.paths.Settings, []byte("{abîmé"), 0o600); err != nil {
		t.Fatal(err)
	}
	if reads := check(); reads != 0 {
		t.Errorf("%d requêtes", reads)
	}
	v.update.choice.SetChecked(false)
	if data, _ := os.ReadFile(v.paths.Settings); string(data) != "{abîmé" || !v.update.choice.Checked {
		t.Errorf("réglages %q, choix %v", data, v.update.choice.Checked)
	}
}
