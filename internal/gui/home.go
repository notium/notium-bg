package gui

import (
	"fmt"
	"math"
	"reflect"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/repos"
	"github.com/notium/notium-bg/internal/tasks"
)

// Mood est la situation montrée en grand sur la page d'accueil.
type Mood int

const (
	MoodDone    Mood = iota // tout est transcrit
	MoodRunning             // une transcription avance
	MoodWaiting             // rien n'avance, mais tout n'est pas fini
	MoodFailed              // un dépôt ou une transcription est en échec
	MoodStopped             // le service est arrêté
	MoodSetup               // aucun espace relié
)

// homeRows est le nombre de notes vocales montrées sur la page d'accueil ;
// les autres sont dans la page « Transcriptions ».
const homeRows = 3

// Home est ce que montre la page d'accueil.
type Home struct {
	Mood  Mood
	Title string
	Text  string
	// Progress est l'avancée entre 0 et 1, avec [MoodRunning].
	Progress float64
	// Command est la commande qui démarre le service, à recopier ; Start
	// propose plutôt un bouton (Windows).
	Command string
	Start   bool
	// AddRepo, SeeRepos, SeeKey et Details sont les boutons montrés.
	AddRepo, SeeRepos, SeeKey, Details bool
	// Reconnect est l'adresse de l'espace dont l'accès est à rétablir.
	Reconnect string

	// Status est la ligne du haut, StatusMood sa couleur.
	Status     string
	StatusMood Mood

	Rows []Row
	// Footer résume ce que Rows ne montre pas ; All mène à la liste complète.
	Footer string
	All    bool
}

// home choisit ce que montre la page d'accueil. Ce qui empêche de transcrire
// passe avant l'avancée du travail.
func (v *View) home() Home {
	l := v.lang
	h := Home{}
	h.Status, h.StatusMood = v.statusLine()
	ownKey := v.PublicKey != ""
	hero := -1 // La ligne montrée en grand, à ne pas répéter dessous.
	count := map[tasks.Status]int{}
	for _, r := range v.rows {
		count[r.Status]++
	}
	n := len(v.failures)
	switch {
	case v.settingsErr != nil:
		h.Mood, h.Title, h.Text = MoodFailed, l.T("Réglages illisibles", "Unreadable settings"), v.settingsErr.Error()
	case len(v.associated) == 0:
		h.Mood, h.Title, h.AddRepo = MoodSetup, l.T("Reliez vos notes Notium", "Link your Notium notes"), true
		h.Text = l.T("Vos notes vocales seront ensuite transcrites sur cet ordinateur.", "Your voice notes will then be transcribed on this computer.")
		if v.leftovers != "" {
			h.Text = v.leftovers
		}
	case !v.running:
		h.Mood, h.Title, h.Text = MoodStopped, l.T("Le service est arrêté", "The service is stopped"), l.T("Les notes vocales ne sont plus transcrites.", "Voice notes are no longer transcribed.")
		if n > 0 {
			h.Title, h.Details = l.T("Service arrêté après un échec", "Service stopped after a failure"), true
			h.Text = failureTitle(l, v.failures[0]) + ". " + h.Text
		}
		if v.Start != nil {
			h.Start = true
		} else {
			h.Command = "systemctl --user start " + v.Unit
			h.Text += l.T(" Pour le démarrer :", " To start it:")
		}
	case n == 1:
		h.Mood, h.Title, h.Text = MoodFailed, failureTitle(l, v.failures[0]), failureText(l, v.failures[0], v.loc, ownKey)
		h.Details = true
		switch f := v.failures[0]; {
		case f.reconnectable():
			h.Reconnect = f.URL
			if len(v.associated) > 1 && f.Account != "" {
				h.Text = l.T("Vos notes en ligne ne sont pas modifiées, et les autres espaces continuent. ", "Your notes online are not changed, and the other spaces continue. ") + reconnectHint(l, f)
			}
		case ownKey && keyRefused(f.Error):
			h.SeeKey = true
		default:
			h.SeeRepos = true
		}
	case n > 1:
		h.Mood, h.Title = MoodFailed, fmt.Sprintf(l.T("%d espaces sur %d en échec", "%d of %d spaces failed"), n, len(v.associated))
		h.Text = l.T("Leurs notes vocales ne sont plus transcrites. Le service réessaie à chaque passage.",
			"Their voice notes are no longer transcribed. The service retries on every run.")
		h.SeeRepos, h.Details = true, true
	case v.Err != nil:
		h.Mood, h.Title, h.Text = MoodFailed, l.T("État des transcriptions illisible", "Unreadable transcription status"), v.Err.Error()
	case count[tasks.Running]+count[tasks.Todo] > 0:
		hero = 0 // [Rows] met en tête ce qui avance.
		r := v.rows[hero]
		h.Mood, h.Title, h.Text, h.Progress = MoodRunning, r.Title, r.State, max(0, r.Progress)
		if r.Detail != "" {
			h.Text += " · " + r.Detail
		}
	case count[tasks.Waiting] > 0:
		c := count[tasks.Waiting]
		h.Mood, h.Title = MoodWaiting, fmt.Sprintf(l.T("%d %s en attente", "%d %s waiting"), c, l.plural(c, "transcription", "transcriptions"))
		h.Text = l.T("Le texte est prêt, mais pas encore ajouté à la note.", "The text is ready, but not yet added to the note.")
	case count[tasks.Failed] > 0:
		c := count[tasks.Failed]
		h.Mood, h.Title = MoodFailed, fmt.Sprintf(l.T("%d %s en échec", "%d %s failed"), c, l.plural(c, "transcription", "transcriptions"))
		h.Text = l.T("« Réessayer » demande un nouvel essai au service.", "“Retry” asks the service for a new attempt.")
	case v.unsynced:
		h.Mood, h.Title, h.Text = MoodWaiting, l.T("En attente du service", "Waiting for the service"), l.T("Il va récupérer vos notes et chercher les notes vocales.", "It will fetch your notes and look for voice notes.")
	case v.emptySpaces == len(v.associated):
		h.Mood, h.Title = MoodWaiting, l.T("En attente de votre première note", "Waiting for your first note")
		h.Text = fmt.Sprintf(l.T("Votre espace %s est relié, mais encore vide. Écrivez une note dans Notium : Notium BG la trouvera tout seul.",
			"Your %s space is linked, but still empty. Write a note in Notium: Notium BG will find it by itself."), repos.Name(v.associated[0], v.associated))
		if v.emptySpaces > 1 {
			h.Text = l.T("Vos espaces sont reliés, mais encore vides. Écrivez une note dans Notium : Notium BG la trouvera tout seul.",
				"Your spaces are linked, but still empty. Write a note in Notium: Notium BG will find it by itself.")
		}
	default:
		h.Mood, h.Title, h.Text = MoodDone, l.T("Tout est transcrit", "Everything is transcribed"), l.T("Les nouvelles notes vocales apparaîtront ici.", "New voice notes will appear here.")
		if len(v.rows) == 0 {
			h.Title, h.Text = l.T("Aucune note vocale", "No voice notes"), l.T("Les notes vocales enregistrées avec Notium apparaîtront ici.", "Voice notes recorded with Notium will appear here.")
		}
	}
	v.fillHomeRows(&h, hero, count)
	return h
}

// fillHomeRows choisit les lignes sous le message principal : d'abord ce qui
// demande une action, puis ce qui avance ; sinon les dernières terminées.
func (v *View) fillHomeRows(h *Home, hero int, count map[tasks.Status]int) {
	if len(v.rows) == 0 {
		return
	}
	l := v.lang
	h.All = true
	pick := func(states ...tasks.Status) (picked []Row) {
		for _, s := range states {
			for i, r := range v.rows {
				if r.Status == s && i != hero {
					picked = append(picked, r)
				}
			}
		}
		return picked
	}
	done := pick(tasks.Done)
	pending := pick(tasks.Failed, tasks.Running, tasks.Waiting, tasks.Todo)
	if len(pending) == 0 {
		h.Rows = done[:min(len(done), homeRows)]
		if hidden := len(done) - len(h.Rows); hidden > 0 {
			h.Footer = fmt.Sprintf(l.T("Et %d %s", "And %d %s"), hidden, l.T(l.plural(hidden, "autre terminée", "autres terminées"), "more done"))
		}
		return
	}
	h.Rows = pending[:min(len(pending), homeRows)]
	if hidden := len(pending) - len(h.Rows); hidden > 0 {
		h.Footer = fmt.Sprintf(l.T("Et %d %s à venir", "And %d %s to come"), hidden, l.T(l.plural(hidden, "autre", "autres"), "more"))
	}
	if n := count[tasks.Done]; n > 0 {
		if h.Footer != "" {
			h.Footer += " · "
		}
		h.Footer += fmt.Sprintf(l.T("%d %s, la dernière %s", "%d %s, the last one %s"), n, l.T(l.plural(n, "terminée", "terminées"), "done"), Ago(l, done[0].Updated, v.loc))
	}
}

// statusLine résume l'état du service et des dépôts, en haut de la page.
func (v *View) statusLine() (string, Mood) {
	l := v.lang
	n, all := len(v.failures), len(v.associated)
	switch {
	case !v.running:
		return l.T("Service arrêté", "Service stopped"), MoodStopped
	case all == 0:
		return l.T("Aucun espace", "No space"), MoodSetup
	case n > 0 && n < all:
		return fmt.Sprintf(l.T("Service actif, %d %s sur %d en échec", "Service active, %d %s out of %d failed"),
			n, l.T(l.plural(n, "espace", "espaces"), l.plural(n, "space", "spaces")), all), MoodFailed
	case n > 0:
		return l.T("Service en échec : notes vocales non transcrites", "Service failing: voice notes are no longer transcribed"), MoodFailed
	case v.unsynced:
		return l.T("Service actif", "Service active"), MoodDone
	case v.emptySpaces == all:
		return l.T("Service actif", "Service active"), MoodWaiting
	case all == 1:
		return l.T("Service actif, espace synchronisé ", "Service active, space synced ") + Ago(l, v.synced, v.loc), MoodDone
	}
	return fmt.Sprintf(l.T("Service actif, %d espaces synchronisés %s", "Service active, %d spaces synced %s"), all, Ago(l, v.synced, v.loc)), MoodDone
}

// importance est la couleur d'une situation.
func (m Mood) importance() widget.Importance {
	switch m {
	case MoodDone:
		return widget.SuccessImportance
	case MoodWaiting, MoodStopped:
		return widget.WarningImportance
	case MoodFailed:
		return widget.DangerImportance
	}
	return widget.HighImportance
}

// homePage est la page d'accueil.
type homePage struct {
	shown Home // dernier état affiché

	dot                               *canvas.Circle
	status                            *widget.Label
	ring                              *ring
	title, text, command              *widget.Label
	start, add, repos, key, details   *widget.Button
	reconnect                         *widget.Button
	commandBox, buttons, column, card *fyne.Container
	rows                              [homeRows]*homeRow
	footer                            *widget.Label
	all                               *widget.Hyperlink
	footerBox                         *fyne.Container
	menu                              *fyne.Container // Espaces, Réglages, Journal
	content                           fyne.CanvasObject
}

func (v *View) newHomePage() {
	l := v.lang
	p := &homePage{dot: newDot(), status: widget.NewLabel(""), ring: newRing()}
	p.status.Truncation = fyne.TextTruncateEllipsis
	p.title = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	p.title.SizeName = theme.SizeNameHeadingText
	p.title.Wrapping = fyne.TextWrapWord
	p.text = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{})
	p.text.Wrapping = fyne.TextWrapWord
	p.command = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Monospace: true})
	p.command.Selectable = true
	p.commandBox = container.NewCenter(newCard(p.command))

	p.start = widget.NewButtonWithIcon(l.T("Démarrer", "Start"), theme.MediaPlayIcon(), v.startInBackground)
	p.add = widget.NewButton(l.T("Commencer", "Start"), v.startSetup)
	p.repos = widget.NewButton(l.T("Voir les espaces", "View spaces"), func() { v.show(pageRepos) })
	p.key = widget.NewButton(l.T("Voir la clé SSH", "View SSH key"), func() { v.show(pageSettings) })
	p.reconnect = widget.NewButton("", func() { v.Reconnect(p.shown.Reconnect) })
	for _, b := range []*widget.Button{p.start, p.add, p.repos, p.key, p.reconnect} {
		b.Importance = widget.HighImportance
	}
	p.details = widget.NewButton(l.T("Détails", "Details"), v.showDetails)
	if v.starting {
		p.start.Disable()
	}
	p.buttons = container.NewCenter(container.NewHBox(p.details, p.start, p.add, p.repos, p.key, p.reconnect))

	list := container.New(&columnLayout{})
	for i := range p.rows {
		p.rows[i] = v.newHomeRow(i > 0)
		list.Add(p.rows[i].content)
	}
	p.card = newCard(list)
	p.footer = widget.NewLabel("")
	p.footer.Importance = widget.LowImportance
	p.footer.Truncation = fyne.TextTruncateEllipsis
	p.all = widget.NewHyperlink(l.T("Tout voir", "View all"), nil)
	p.all.OnTapped = func() { v.show(pageTasks) }
	p.footerBox = container.NewBorder(nil, nil, nil, p.all, p.footer)

	p.column = container.New(&columnLayout{maxWidth: 580},
		newGap(12), container.NewCenter(p.ring), newGap(6),
		container.New(&columnLayout{spacing: -8}, p.title, p.text), p.commandBox, p.buttons, newGap(14), p.card, p.footerBox)

	flat := func(text string, icon fyne.Resource, tapped func()) *widget.Button {
		b := widget.NewButtonWithIcon(text, icon, tapped)
		b.Importance = widget.LowImportance
		return b
	}
	p.menu = container.NewHBox(
		flat(l.T("Espaces", "Spaces"), theme.StorageIcon(), func() { v.show(pageRepos) }),
		flat(l.T("Réglages", "Settings"), theme.SettingsIcon(), func() { v.show(pageSettings) }),
		flat(l.T("Journal", "Log"), theme.DocumentIcon(), func() { _ = v.app.OpenURL(fileURL(v.paths.Journal)) }))
	top := container.NewPadded(container.NewBorder(nil, nil, dotBox(p.dot), p.menu, p.status))
	p.content = container.NewBorder(top, v.noticeContent(), nil, nil, container.NewVScroll(p.column))
	v.homePage = p
}

// refreshHome affiche la situation actuelle. Rien n'est redessiné si elle n'a
// pas changé.
func (v *View) refreshHome() {
	p, h := v.homePage, v.home()
	if reflect.DeepEqual(p.shown, h) {
		return
	}
	p.shown = h
	p.status.SetText(h.Status)
	setDot(p.dot, h.StatusMood.importance())
	p.ring.set(v.lang, h.Mood, h.Progress)
	p.title.SetText(h.Title)
	p.text.SetText(h.Text)
	p.command.SetText(h.Command)
	setVisible(p.commandBox, h.Command != "")
	setVisible(p.start, h.Start)
	setVisible(p.add, h.AddRepo)
	setVisible(p.repos, h.SeeRepos)
	setVisible(p.key, h.SeeKey)
	p.reconnect.SetText(v.reconnectLabel(h.Reconnect))
	setVisible(p.reconnect, h.Reconnect != "")
	setVisible(p.details, h.Details)
	setVisible(p.buttons, h.Start || h.AddRepo || h.SeeRepos || h.SeeKey || h.Reconnect != "" || h.Details)
	setVisible(p.card, len(h.Rows) > 0)
	for i, r := range p.rows {
		setVisible(r.content, i < len(h.Rows))
		if i < len(h.Rows) {
			r.set(v, h.Rows[i])
		}
	}
	p.footer.SetText(h.Footer)
	setVisible(p.footerBox, h.All)
	p.column.Refresh()
	p.content.Refresh()
}

func setVisible(o fyne.CanvasObject, visible bool) {
	if visible {
		o.Show()
	} else {
		o.Hide()
	}
}

// showDetails montre l'échec en entier, avec la réponse de git.
func (v *View) showDetails() {
	if v.Window == nil {
		return
	}
	text := widget.NewLabel(v.Alert())
	text.Wrapping = fyne.TextWrapWord
	text.Selectable = true
	d := dialog.NewCustom(v.lang.T("Détails de l'échec", "Failure details"), v.lang.T("Fermer", "Close"), container.NewVScroll(text), v.Window)
	d.Resize(fyne.NewSize(600, 380))
	d.Show()
}

// homeRow est une note vocale de la page d'accueil.
type homeRow struct {
	dot          *canvas.Circle
	title, brief *widget.Label
	progress     *widget.ProgressBar
	bar          *fyne.Container
	retry        *widget.Button
	// line est remise en page quand ses textes changent de longueur.
	line, texts, content *fyne.Container
}

func (v *View) newHomeRow(separated bool) *homeRow {
	r := &homeRow{
		dot:      newDot(),
		title:    widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		brief:    widget.NewLabelWithStyle("", fyne.TextAlignTrailing, fyne.TextStyle{}),
		progress: widget.NewProgressBar(),
		retry:    widget.NewButton(v.lang.T("Réessayer", "Retry"), nil),
	}
	r.title.Truncation = fyne.TextTruncateEllipsis
	r.brief.Truncation = fyne.TextTruncateEllipsis
	r.bar = progressBox(r.progress)
	r.texts = container.New(splitLayout{}, r.title, r.brief)
	line := container.NewBorder(nil, nil, dotBox(r.dot), container.NewHBox(r.bar, r.retry),
		r.texts)
	r.line = line
	r.content = container.New(&columnLayout{})
	if separated {
		r.content.Add(widget.NewSeparator())
	}
	r.content.Add(line)
	return r
}

func (r *homeRow) set(v *View, row Row) {
	r.title.SetText(row.Title)
	r.brief.Importance = widget.LowImportance
	if row.Status == tasks.Failed || row.Status == tasks.Waiting {
		r.brief.Importance = statusImportance(row.Status)
	}
	r.brief.SetText(row.Brief)
	setDot(r.dot, statusImportance(row.Status))
	setVisible(r.bar, row.Status == tasks.Running && row.Progress >= 0)
	r.progress.SetValue(max(0, row.Progress))
	r.retry.OnTapped = func() { v.Retry(row) }
	setVisible(r.retry, row.CanRetry)
	r.line.Refresh()
	r.texts.Refresh()
}

func statusImportance(s tasks.Status) widget.Importance {
	switch s {
	case tasks.Running:
		return widget.HighImportance
	case tasks.Waiting:
		return widget.WarningImportance
	case tasks.Failed:
		return widget.DangerImportance
	case tasks.Done:
		return widget.SuccessImportance
	}
	return widget.LowImportance
}

// ringSize est le diamètre du cercle de la page d'accueil.
const ringSize = 150

// ring est le grand cercle : l'avancée d'une transcription, ou un symbole.
type ring struct {
	widget.BaseWidget
	track, arc *canvas.Arc
	percent    *canvas.Text
	icon       *widget.Icon
}

func newRing() *ring {
	r := &ring{
		track:   canvas.NewArc(0, 360, 0.87, theme.Color(theme.ColorNamePrimary)),
		arc:     canvas.NewArc(0, 0, 0.87, theme.Color(theme.ColorNamePrimary)),
		percent: canvas.NewText("", theme.Color(theme.ColorNameForeground)),
		icon:    widget.NewIcon(nil),
	}
	r.arc.CornerRadius = 5
	r.percent.TextStyle.Bold = true
	r.percent.TextSize = 30
	r.ExtendBaseWidget(r)
	return r
}

func (r *ring) CreateRenderer() fyne.WidgetRenderer {
	size := fyne.NewSquareSize(ringSize)
	return widget.NewSimpleRenderer(container.NewGridWrap(size, container.NewStack(r.track, r.arc,
		container.NewCenter(r.percent), container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(72), r.icon)))))
}

func (r *ring) set(l Lang, m Mood, progress float64) {
	accent := importanceColor(m.importance())
	r.track.FillColor = accent
	r.arc.Hide()
	r.percent.Hide()
	r.icon.Show()
	switch m {
	case MoodRunning:
		r.track.FillColor = withAlpha(accent, 0x50)
		r.arc.FillColor = accent
		r.arc.EndAngle = float32(360 * progress)
		setVisible(r.arc, progress > 0)
		r.percent.Text = fmt.Sprintf(l.T("%d %%", "%d%%"), int(math.Floor(100*progress)))
		r.percent.Show()
		r.icon.Hide()
	case MoodDone:
		r.icon.SetResource(theme.NewSuccessThemedResource(theme.ConfirmIcon()))
	case MoodWaiting:
		r.icon.SetResource(theme.NewWarningThemedResource(theme.HistoryIcon()))
	case MoodStopped:
		r.icon.SetResource(theme.NewWarningThemedResource(theme.MediaPauseIcon()))
	case MoodFailed:
		r.icon.SetResource(theme.NewErrorThemedResource(theme.WarningIcon()))
	case MoodSetup:
		r.icon.SetResource(theme.NewPrimaryThemedResource(theme.ContentAddIcon()))
	}
	r.Refresh()
	for _, o := range []fyne.CanvasObject{r.track, r.arc, r.percent} {
		o.Refresh()
	}
}

// oldest rend le plus ancien des deux moments ; zéro ne compte pas.
func oldest(a, b time.Time) time.Time {
	if a.IsZero() || b.Before(a) {
		return b
	}
	return a
}
