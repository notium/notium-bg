package gui

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	fynelang "fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/settings"
)

// setSystemLanguage fixe la langue du système le temps d'un test.
func setSystemLanguage(t *testing.T, l Lang) {
	t.Helper()
	old := systemLanguage
	systemLanguage = func() Lang { return l }
	t.Cleanup(func() { systemLanguage = old })
}

// textsOf rend tous les textes de [o], même cachés.
func textsOf(o fyne.CanvasObject) []string {
	switch o := o.(type) {
	case *fyne.Container:
		var list []string
		for _, c := range o.Objects {
			list = append(list, textsOf(c)...)
		}
		return list
	case *container.Scroll:
		return textsOf(o.Content)
	case *widget.Label:
		return []string{o.Text}
	case *widget.Button:
		return []string{o.Text}
	case *widget.Hyperlink:
		return []string{o.Text}
	case *widget.Select:
		return o.Options
	}
	return nil
}

func menuText(v *View) string { return strings.Join(textsOf(v.homePage.menu), "|") }

// Demande de Bertrand du 24/12/2026 : une icône à gauche de « Dépôts »,
// « Réglages » et « Journal ».
func TestMenusHaveAnIcon(t *testing.T) {
	v, _ := repoView(t)
	if got := menuText(v); got != "Dépôts|Réglages|Journal" {
		t.Errorf("menus %q", got)
	}
	for _, o := range v.homePage.menu.Objects {
		if b := o.(*widget.Button); b.Icon == nil || b.IconPlacement != widget.ButtonIconLeadingText {
			t.Errorf("%s sans icône à gauche", b.Text)
		}
	}
}

// Demande de Bertrand du 24/12/2026 : la fenêtre suit la langue du système,
// sauf si une langue est choisie dans les réglages.
func TestWindowFollowsTheSystemLanguageUnlessChosen(t *testing.T) {
	for _, c := range []struct {
		system Lang
		chosen string
		want   string
	}{
		{English, "", "Repositories|Settings|Log"},
		{French, "", "Dépôts|Réglages|Journal"},
		{English, "fr", "Dépôts|Réglages|Journal"},
		{French, "en", "Repositories|Settings|Log"},
		{English, "de", "Repositories|Settings|Log"}, // Valeur inconnue : comme sans choix.
	} {
		setSystemLanguage(t, c.system)
		v, paths := repoView(t)
		if err := settings.Write(paths.Settings, settings.Settings{Language: c.chosen}); err != nil {
			t.Fatal(err)
		}
		v.Refresh()
		if got := menuText(v); got != c.want {
			t.Errorf("système %s, choix %q : %q", c.system, c.chosen, got)
		}
		if v.language.Selected != v.lang.name() {
			t.Errorf("système %s, choix %q : %q affiché", c.system, c.chosen, v.language.Selected)
		}
	}
}

// Demande de Bertrand du 24/12/2026 : l'anglais par défaut si le système n'est ni
// en anglais ni en français.
func TestLanguageOfTheSystem(t *testing.T) {
	for locale, want := range map[string]Lang{"en": English, "en-US": English, "EN-GB": English, "fr": French, "fr-CA": French, "de-DE": English, "es": English, "und": English, "": English} {
		if got := languageOf(locale); got != want {
			t.Errorf("%q : %q", locale, got)
		}
	}
}

// Demande de Bertrand du 24/12/2026 : la langue est le premier réglage, et le
// choix s'applique aussitôt, sans perdre la page ouverte ni les autres réglages.
func TestLanguageChoiceAppliesAtOnce(t *testing.T) {
	v, paths := calmView(t)
	v.calm.choice.SetSelected("5 minutes")
	v.show(pageSettings)
	texts := textsOf(v.pages[pageSettings])
	if i, j := index(texts, "Langue"), index(texts, "Délai avant de transcrire"); i < 0 || j < i {
		t.Errorf("ordre des réglages %q", texts)
	}

	v.language.SetSelected("English")
	if v.page != pageSettings || !v.pages[pageSettings].Visible() || v.pages[pageHome].Visible() {
		t.Errorf("page %v", v.page)
	}
	if got := menuText(v); got != "Repositories|Settings|Log" || v.language.Selected != "English" {
		t.Errorf("menus %q, choix %q", got, v.language.Selected)
	}
	if h := v.homePage.shown; h.Title != "The service is stopped" || v.homePage.title.Text != h.Title {
		t.Errorf("accueil %+v", h)
	}
	if v.calm.choice.Selected != "5 minutes" || savedCalm(t, paths) != 5*time.Minute {
		t.Errorf("délai %q", v.calm.choice.Selected)
	}
	if got := fynelang.L("Paste") + "|" + fynelang.L("Yes"); got != "Paste|Yes" {
		t.Errorf("textes de Fyne %q", got)
	}

	v.language.SetSelected("Français")
	if got := menuText(v) + "|" + fynelang.L("Paste") + "|" + fynelang.L("Yes"); got != "Dépôts|Réglages|Journal|Coller|Oui" {
		t.Errorf("retour au français : %q", got)
	}
	// Ajouter ou dissocier un dépôt garde la langue choisie.
	if err := v.Dissociate(testRepo); err != nil {
		t.Fatal(err)
	}
	if s, _ := settings.Read(paths.Settings); s.Language != "fr" {
		t.Errorf("langue %q après dissociation", s.Language)
	}
}

func index(list []string, text string) int {
	for i, s := range list {
		if s == text {
			return i
		}
	}
	return -1
}

func TestLanguageDoesNotReplaceUnreadableSettings(t *testing.T) {
	v, paths := calmView(t)
	writeFile(t, paths.Settings, "{abîmé")
	v.language.SetSelected("English")
	if data, _ := os.ReadFile(paths.Settings); string(data) != "{abîmé" {
		t.Errorf("réglages remplacés : %q", data)
	}
	if v.language.Selected != "Français" || v.lang != French {
		t.Errorf("affiché %q", v.language.Selected)
	}
}

// Changer de langue pendant la vérification d'un dépôt n'oublie pas qu'elle est
// en cours, ni ne laisse le bouton désactivé ensuite.
func TestLanguageChangeDuringARepositoryCheck(t *testing.T) {
	v, _ := calmView(t)
	finish, after := make(chan struct{}), make(chan func())
	v.check = func(context.Context, string) error { <-finish; return errors.New("refusé") }
	v.do = func(f func()) { after <- f }
	v.associateInBackground("git@github.com:moi/travail.git")
	v.language.SetSelected("English")
	if !v.repos.busy.Visible() || !v.repos.add.Disabled() {
		t.Error("vérification oubliée")
	}
	close(finish)
	(<-after)()
	if v.repos.busy.Visible() || v.repos.add.Disabled() {
		t.Error("vérification toujours affichée")
	}
}

// En anglais, aucune page ne garde de français, ni ce qui vient du service.
func TestEnglishWindowHasNoFrench(t *testing.T) {
	setSystemLanguage(t, English)
	list := sample()
	for i := range list { // Les titres des notes restent ceux de l'utilisateur.
		if list[i].Note != "" {
			list[i].Note = "Note.md"
		}
	}
	v, paths := activeView(t, list...)
	v.PublicKey = "ssh-ed25519 AAAA notium-bg"
	v.Content()
	v.Refresh()

	h := v.homePage.shown
	if h.Status != "Service active, repository synced at 16:00" || h.Footer != "1 done, the last one at 15:05" || v.homePage.ring.percent.Text != "50%" {
		t.Errorf("accueil %+v, cercle %q", h, v.homePage.ring.percent.Text)
	}
	if v.rows[1].State != "Transcribed, waiting: note changed less than 10 minutes ago" || v.rows[0].Detail != "19 Dec at 11:00 · 1 min 00 s · English" {
		t.Errorf("lignes %+v", v.rows)
	}
	var texts []string
	check := func() {
		for _, page := range v.pages {
			texts = append(texts, textsOf(page)...)
		}
		for _, r := range v.rows {
			texts = append(texts, r.Title, r.Detail, r.State, r.Brief)
		}
		for _, e := range v.entries {
			texts = append(texts, e.title)
		}
		texts = append(texts, v.Alert())
	}
	check()
	writeStatus(t, paths, settings.Status{Repo: testRepo, Checked: now(), Synced: now().Add(-time.Hour), Failures: 3, FailingSince: now().Add(-48 * time.Hour),
		Error: "synchronisation : git fetch : code 128 (clé SSH refusée ou indisponible) : git@github.com: Permission denied (publickey)."})
	v.Refresh()
	if h := v.homePage.shown; h.Title != "SSH key rejected or unavailable" || !strings.HasPrefix(h.Text, "3 failed runs since 17 Dec at 16:00. Add the SSH key") || !h.SeeKey {
		t.Errorf("accueil en échec %+v", h)
	}
	if a := v.Alert(); !strings.Contains(a, "sync: git fetch: code 128 (SSH key rejected or unavailable): git@github.com: Permission denied (publickey).") {
		t.Errorf("détails %q", a)
	}
	check()
	french := regexp.MustCompile(`[éèêàçùôî«»]| : |(?i)\b(le|la|les|des|une|dépôt|note vocale|service actif)\b`)
	for _, s := range texts {
		if s != "Français" && french.MatchString(s) {
			t.Errorf("texte en français : %q", s)
		}
	}
}

// Les conseils se choisissent sur le message d'origine, même en anglais.
func TestEnglishAssociateExplainsTheFailure(t *testing.T) {
	v, _ := repoView(t)
	v.PublicKey = "ssh-ed25519 AAAA notium-bg"
	v.check = func(context.Context, string) error {
		return errors.New("git ls-remote : code 128 (dépôt introuvable)")
	}
	err := v.Associate(context.Background(), English, testRepo)
	if err == nil || !strings.HasPrefix(err.Error(), "cannot access the repository: git ls-remote: code 128 (repository not found)\n\nCheck the address") {
		t.Errorf("%v", err)
	}
}

// Tout texte que le service écrit pour la fenêtre a sa traduction.
func TestServiceTextsAreTranslated(t *testing.T) {
	for file, patterns := range map[string][]string{
		"../service/service.go":            {`Reason(?:, task\.Chunks)? = (?:tasks\.Dropped, )?"([^"]+)"`, `s\.wait\(task, "([^"]+)"\)`, `Errorf\("([^"%]+) : %w"`},
		"../runner/runner.go":              {`Errorf\("([^"%]+) : %w"`},
		"../gitrepo/gitrepo.go":            {`(?m)^	\{"([^"]+)", \[\]string`, `errors\.New\("git : ([^"]+)"\)`},
		"../audio/load.go":                 {`Errorf\("audio : ([^"]+)"\)`},
		"../audio/ogg/ogg.go":              {`errors\.New\("([^"]+)"\)`},
		"../audio/wav/wav.go":              {`errors\.New\("([^"]+)"\)`},
		"../transcribe/whisper/whisper.go": {`errors\.New\("whisper : ([^"]+)"\)`},
	} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range patterns {
			found := regexp.MustCompile(p).FindAllStringSubmatch(string(source), -1)
			if len(found) == 0 {
				t.Errorf("%s : plus rien pour %s", file, p)
			}
			for _, m := range found {
				for _, part := range strings.Split(m[1], " : ") {
					if translatePart(part) == part {
						t.Errorf("%s : %q sans traduction", file, part)
					}
				}
			}
		}
	}
	for fr, en := range map[string]string{
		"note modifiée il y a moins de 1 minute":               "note changed less than 1 minute ago",
		"décodage : ogg: page invalide à l'octet 12":           "decoding: ogg: invalid page at byte 12",
		"décodage : open <fichier>: no such file or directory": "decoding: open <file>: no such file or directory",
		"message inconnu": "message inconnu",
	} {
		if got := English.service(fr); got != en {
			t.Errorf("%q : %q", fr, got)
		}
		if got := French.service(fr); got != fr {
			t.Errorf("%q changé en français : %q", fr, got)
		}
	}
}
