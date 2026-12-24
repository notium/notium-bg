package gui

import (
	"fmt"
	"image/color"
	neturl "net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/github"
	"github.com/notium/notium-bg/internal/repos"
)

// setupWidth est la largeur des textes de l'assistant.
const setupWidth = 500

// renderSetup montre l'écran courant de l'assistant. Il est reconstruit à chaque
// changement, et dans la nouvelle langue si elle change.
func (v *View) renderSetup() {
	if v.setupPage == nil {
		return
	}
	v.setupPage.Objects = nil
	if v.setup != nil {
		v.setupPage.Add(v.setupContent())
	}
	v.setupPage.Refresh()
}

func (v *View) setupContent() fyne.CanvasObject {
	s, l := v.setup, v.lang
	title, progress := l.T("Relier vos notes", "Link your notes"), ""
	switch {
	case s.step == stepUnlinked:
		title = l.T("Espaces des notes", "Note spaces")
	case s.reconnect != "":
		title = l.T("Rétablir l'accès", "Restore access")
	case s.step == stepAddress, s.step == stepKey:
		title = l.T("Configuration manuelle", "Manual setup")
	}
	if s.reconnect == "" && s.step != stepUnlinked {
		n := 3
		switch s.step {
		case stepIntro:
			n = 1
		case stepService:
			n = 2
		}
		progress = fmt.Sprintf(l.T("Étape %d sur 3", "Step %d of 3"), n)
	}
	column := container.New(&columnLayout{maxWidth: setupWidth, spacing: 4, middle: true}, v.setupStep()...)
	return v.newPageBack(title, newCaption(progress), container.NewVScroll(column), v.setupBack)
}

func (v *View) setupStep() []fyne.CanvasObject {
	switch v.setup.step {
	case stepIntro:
		return v.introStep()
	case stepService:
		return v.serviceStep()
	case stepCode:
		return v.codeStep()
	case stepInstall:
		return v.installStep()
	case stepSpaces:
		return v.spacesStep()
	case stepNoSpace:
		return v.noSpaceStep()
	case stepAddress:
		return v.addressStep()
	case stepKey:
		return v.keyStep()
	case stepFailed:
		return v.failedStep()
	case stepDone:
		return v.doneStep()
	case stepUnlinked:
		return v.unlinkedStep()
	}
	return v.workingStep()
}

func heading(text string, align fyne.TextAlign) *widget.Label {
	h := widget.NewLabelWithStyle(text, align, fyne.TextStyle{Bold: true})
	h.SizeName = theme.SizeNameHeadingText
	h.Wrapping = fyne.TextWrapWord
	return h
}

func paragraph(text string, align fyne.TextAlign) *widget.Label {
	p := widget.NewLabelWithStyle(text, align, fyne.TextStyle{})
	p.Wrapping = fyne.TextWrapWord
	return p
}

// quiet est un paragraphe secondaire.
func quiet(text string, align fyne.TextAlign) *widget.Label {
	p := paragraph(text, align)
	p.Importance = widget.LowImportance
	return p
}

// rich est un paragraphe dont un morceau sur deux est en gras.
func rich(align fyne.TextAlign, parts ...string) *widget.RichText {
	t := widget.NewRichText()
	for i, part := range parts {
		t.Segments = append(t.Segments, &widget.TextSegment{Text: part, Style: widget.RichTextStyle{
			Alignment: align, Inline: true, SizeName: theme.SizeNameText, ColorName: theme.ColorNameForeground,
			TextStyle: fyne.TextStyle{Bold: i%2 == 1}}})
	}
	t.Wrapping = fyne.TextWrapWord
	return t
}

func primary(text string, icon fyne.Resource, tapped func()) *widget.Button {
	b := widget.NewButtonWithIcon(text, icon, tapped)
	b.Importance = widget.HighImportance
	return b
}

func centered(objects ...fyne.CanvasObject) fyne.CanvasObject {
	return container.NewCenter(container.NewHBox(objects...))
}

func toTheRight(objects ...fyne.CanvasObject) fyne.CanvasObject {
	return container.NewBorder(nil, nil, nil, container.NewHBox(objects...))
}

// notice ajoute à [list] ce qui n'a pas marché, s'il y a lieu.
func (v *View) withNotice(list []fyne.CanvasObject, align fyne.TextAlign) []fyne.CanvasObject {
	if v.setup.notice == nil {
		return list
	}
	n := paragraph(v.setup.notice(v.lang), align)
	n.Importance = widget.DangerImportance
	return append(list, n)
}

// withBusy ajoute à [list] une barre qui avance pendant une vérification.
func (v *View) withBusy(list []fyne.CanvasObject) []fyne.CanvasObject {
	if v.setup.busy {
		return append(list, widget.NewProgressBarInfinite())
	}
	return list
}

// open ouvre [address] dans le navigateur.
func (v *View) open(address string) {
	u, err := neturl.Parse(address)
	if err == nil {
		err = v.openURL(u)
	}
	if err != nil && v.setup != nil {
		v.notify(func(l Lang) string {
			return l.T("Impossible d'ouvrir le navigateur. Adresse : ", "The browser could not be opened. Address: ") + address
		})
	}
}

func (v *View) introStep() []fyne.CanvasObject {
	l := v.lang
	return []fyne.CanvasObject{
		heading(l.T("Vos notes vocales deviennent du texte", "Your voice notes become text"), fyne.TextAlignCenter),
		paragraph(l.T("Notium BG récupère vos notes en ligne, transcrit vos notes vocales sur cet ordinateur, puis ajoute le texte dans la note, sous l'enregistrement.",
			"Notium BG fetches your notes online, transcribes your voice notes on this computer, then adds the text to the note, below the recording."), fyne.TextAlignCenter),
		paragraph(l.T("Vos enregistrements ne sont envoyés à aucun service de transcription.", "Your recordings are not sent to any transcription service."), fyne.TextAlignCenter),
		paragraph(l.T("Avant de commencer, activez la synchronisation dans Notium, sur votre téléphone ou votre ordinateur.",
			"Before you start, turn on sync in Notium, on your phone or your computer."), fyne.TextAlignCenter),
		centered(primary(l.T("Continuer", "Continue"), nil, func() { v.restartSetup(stepService) })),
	}
}

func (v *View) serviceStep() []fyne.CanvasObject {
	l := v.lang
	card := func(name, badge, text string, tapped func()) fyne.CanvasObject {
		title := container.NewHBox(widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
		if badge != "" {
			b := newCaption(badge)
			b.Importance = widget.SuccessImportance
			title.Add(container.NewCenter(b))
		}
		return newTapArea(newCard(container.New(&columnLayout{spacing: -8}, title, paragraph(text, fyne.TextAlignLeading))), tapped)
	}
	list := v.withNotice([]fyne.CanvasObject{
		heading(l.T("Où sont vos notes ?", "Where are your notes?"), fyne.TextAlignLeading),
		paragraph(l.T("Choisissez le même service que dans Notium.", "Choose the same service as in Notium."), fyne.TextAlignLeading),
	}, fyne.TextAlignLeading)
	return append(list,
		card("GitHub", l.T("Conseillé", "Recommended"), l.T("Pour les notes que Notium synchronise avec GitHub. Notium BG s'occupe de tout.",
			"For notes that Notium syncs with GitHub. Notium BG takes care of everything."), v.askCode),
		newGap(4),
		card(l.T("Configuration manuelle", "Manual setup"), "", l.T("Pour un autre service, un serveur personnel, ou un espace que vous gérez vous-même.",
			"For another service, a personal server, or a space you manage yourself."), func() { v.restartSetup(stepAddress) }))
}

func (v *View) codeStep() []fyne.CanvasObject {
	s, l := v.setup, v.lang
	code := codeLabel(s.code.User)
	list := []fyne.CanvasObject{heading(l.T("Saisissez ce code sur la page de GitHub, puis acceptez", "Enter this code on the GitHub page, then accept"), fyne.TextAlignCenter)}
	if s.renewed {
		list = append(list, paragraph(l.T("Le code a expiré, en voici un nouveau.", "The code has expired, here is a new one."), fyne.TextAlignCenter))
	}
	list = append(list, container.NewCenter(newCard(code)), newGap(4),
		centered(primary(l.T("Copier le code et ouvrir GitHub", "Copy the code and open GitHub"), linkResource(), func() {
			v.app.Clipboard().SetContent(s.code.User)
			v.open(s.code.Page)
		})))
	return append(v.withNotice(list, fyne.TextAlignCenter),
		quiet(l.T("En attente de votre accord sur GitHub…", "Waiting for your approval on GitHub…"), fyne.TextAlignCenter),
		smallText(l.T("GitHub affichera le nom « Notium ». Notium BG oublie l'accès à votre compte dès que vos notes sont reliées.",
			"GitHub will show the name “Notium”. Notium BG forgets the access to your account as soon as your notes are linked."), fyne.TextAlignCenter))
}

// codeLabel est le code en grand, à sélectionner et à copier comme un texte.
func codeLabel(code string) *widget.Label {
	c := widget.NewLabelWithStyle(code, fyne.TextAlignCenter, fyne.TextStyle{Bold: true, Monospace: true})
	c.SizeName, c.Selectable = sizeNameCode, true
	// Fyne ne donne la taille du texte à la sélection qu'à un rafraîchissement
	// qui suit le premier calcul : sans lui, le surlignage est trop petit et
	// décalé.
	c.MinSize()
	c.Refresh()
	return c
}

func smallText(text string, align fyne.TextAlign) *widget.Label {
	c := newCaption(text)
	c.Alignment, c.Wrapping = align, fyne.TextWrapWord
	return c
}

func (v *View) installStep() []fyne.CanvasObject {
	l := v.lang
	return append(v.withNotice([]fyne.CanvasObject{
		heading(l.T("Dernière autorisation : permettez à Notium d'accéder à votre espace de notes", "Last authorization: allow Notium to access your notes space"), fyne.TextAlignCenter),
		centered(primary(l.T("Ouvrir GitHub", "Open GitHub"), linkResource(), func() { v.open(github.InstallPage) })),
		paragraph(l.T("Sur la page de GitHub, choisissez « All repositories », puis « Install ».", "On the GitHub page, choose “All repositories”, then “Install”."), fyne.TextAlignCenter),
	}, fyne.TextAlignCenter),
		quiet(l.T("En attente de votre accord sur GitHub…", "Waiting for your approval on GitHub…"), fyne.TextAlignCenter))
}

func (v *View) spacesStep() []fyne.CanvasObject {
	s, l := v.setup, v.lang
	var shown []*choice
	for _, c := range s.spaces {
		if s.showAll || c.Name == github.SpaceName && strings.EqualFold(c.Owner, s.login) {
			shown = append(shown, c)
		}
	}
	title := l.T("Quel espace voulez-vous transcrire ?", "Which space do you want to transcribe?")
	if len(shown) > 1 {
		title = l.T("Quels espaces voulez-vous transcrire ?", "Which spaces do you want to transcribe?")
	}
	link := primary("", nil, func() { v.link(s.selectedSpaces()) })
	count := func() {
		n := len(s.selectedSpaces())
		link.SetText(l.T("Relier cet espace", "Link this space"))
		if n > 1 {
			link.SetText(fmt.Sprintf(l.T("Relier %d espaces", "Link %d spaces"), n))
		}
		if n == 0 {
			link.Disable()
		} else {
			link.Enable()
		}
	}
	count()
	box := container.New(&columnLayout{})
	for i, c := range shown {
		if i > 0 {
			box.Add(widget.NewSeparator())
		}
		box.Add(v.choiceRow(c, count))
	}
	list := []fyne.CanvasObject{
		heading(title, fyne.TextAlignLeading),
		rich(fyne.TextAlignLeading, l.T("Compte GitHub : ", "GitHub account: "), s.login),
		newCard(box),
	}
	if hidden := len(s.spaces) - len(shown); hidden > 0 {
		more := widget.NewHyperlink(fmt.Sprintf(l.T("Voir mes autres espaces (%d)", "View my other spaces (%d)"), hidden), nil)
		more.OnTapped = func() {
			s.showAll = true
			v.renderSetup()
		}
		list = append(list, more)
	} else {
		list = append(list, smallText(l.T("Un espace choisi doit contenir des notes Notium. Notium BG le vérifie avant de le relier.",
			"A chosen space must hold Notium notes. Notium BG checks it before linking it."), fyne.TextAlignLeading))
	}
	return append(v.withNotice(list, fyne.TextAlignLeading), toTheRight(link))
}

// choiceRow est un espace du compte, à cocher s'il peut être relié.
func (v *View) choiceRow(c *choice, changed func()) fyne.CanvasObject {
	l := v.lang
	name := c.Name
	if !strings.EqualFold(c.Owner, v.setup.login) {
		name = c.Owner + "/" + c.Name
	}
	title := widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Truncation = fyne.TextTruncateEllipsis
	about, state := l.T("Privé", "Private"), newCaption("")
	switch {
	case !c.Private:
		about = l.T("Public : tout le monde pourrait lire vos notes", "Public: anyone could read your notes")
	case c.Archived:
		about = l.T("Archivé : rien ne peut y être ajouté", "Archived: nothing can be added to it")
	case c.Name == github.SpaceName && strings.EqualFold(c.Owner, v.setup.login):
		about = l.T("Créé par Notium", "Created by Notium")
	}
	check := widget.NewCheck("", nil)
	check.Checked = c.selected
	check.OnChanged = func(on bool) {
		c.selected = on
		changed()
	}
	if !c.available() {
		title.Importance = widget.LowImportance
		check.Disable()
		state.SetText(l.T("Non disponible", "Not available"))
		if c.linked {
			state.Importance = widget.SuccessImportance
			state.SetText(l.T("Déjà relié", "Already linked"))
		}
	}
	box := container.NewStack(check)
	if !c.available() { // La place de la case reste, pour aligner les noms.
		gap := canvas.NewRectangle(color.Transparent)
		gap.SetMinSize(check.MinSize())
		box.Objects = []fyne.CanvasObject{gap}
	}
	texts := container.New(&columnLayout{spacing: -14}, title, newCaption(about))
	return newTapArea(container.NewBorder(nil, nil, container.NewCenter(box), container.NewCenter(state), texts), func() {
		if !check.Disabled() {
			check.SetChecked(!check.Checked)
		}
	})
}

func (v *View) noSpaceStep() []fyne.CanvasObject {
	s, l := v.setup, v.lang
	r := newRing()
	r.set(l, MoodWaiting, 0)
	r.icon.SetResource(theme.NewWarningThemedResource(theme.StorageIcon()))
	list := []fyne.CanvasObject{
		container.NewCenter(r), newGap(6),
		heading(l.T("Activez d'abord la synchronisation dans Notium", "First, turn on sync in Notium"), fyne.TextAlignCenter),
		rich(fyne.TextAlignCenter, l.T("Aucun espace notium-notes sur le compte GitHub ", "No notium-notes space on the GitHub account "), s.login,
			l.T(". Dans Notium, ouvrez « Sauvegarde et synchronisation » et choisissez GitHub, puis réessayez.",
				". In Notium, open “Backup and sync” and choose GitHub, then try again.")),
		centered(widget.NewButton(l.T("Changer de compte", "Change account"), v.askCode),
			primary(l.T("Réessayer", "Try again"), nil, func() {
				v.restartSetup(stepWorking)
				v.findSpaces()
			})),
	}
	if len(s.spaces) > 0 {
		other := widget.NewHyperlinkWithStyle(l.T("Mes notes sont dans un autre espace", "My notes are in another space"), nil, fyne.TextAlignCenter, fyne.TextStyle{})
		other.OnTapped = func() {
			s.step, s.showAll = stepSpaces, true
			v.renderSetup()
		}
		list = append(list, other)
	}
	return list
}

func (v *View) workingStep() []fyne.CanvasObject {
	l := v.lang
	text := l.T("Dialogue avec GitHub…", "Talking to GitHub…")
	switch {
	case len(v.setup.ready) > 0:
		text = l.T("Vérification de l'accès à vos notes…", "Checking the access to your notes…")
	case len(v.setup.selectedSpaces()) > 0:
		text = l.T("Notium BG relie vos notes…", "Notium BG is linking your notes…")
	}
	return []fyne.CanvasObject{paragraph(text, fyne.TextAlignCenter), widget.NewProgressBarInfinite()}
}

func (v *View) failedStep() []fyne.CanvasObject {
	s, l := v.setup, v.lang
	r := newRing()
	r.set(l, MoodFailed, 0)
	list := []fyne.CanvasObject{
		container.NewCenter(r), newGap(6),
		heading(l.T("Vos notes ne sont pas encore reliées", "Your notes are not linked yet"), fyne.TextAlignCenter),
		paragraph(s.failure(l), fyne.TextAlignCenter),
	}
	if s.reconnect != "" {
		list[2].(*widget.Label).Text = l.T("L'accès n'est pas rétabli", "Access is not restored")
	}
	if s.detail != nil {
		list = append(list, smallText(s.detail(l), fyne.TextAlignCenter))
	}
	return append(list, centered(primary(l.T("Réessayer", "Try again"), nil, s.retry)))
}

func (v *View) addressStep() []fyne.CanvasObject {
	s, l := v.setup, v.lang
	entry := widget.NewEntry()
	entry.TextStyle.Monospace = true
	entry.SetPlaceHolder(addressExample(l))
	entry.Text = s.address
	converted := smallText("", fyne.TextAlignLeading)
	next := primary(l.T("Continuer", "Continue"), nil, v.useAddress)
	show := func(text string) {
		url := v.setAddress(text)
		setVisible(converted, url != "")
		converted.SetText(l.T("Notium BG utilisera : ", "Notium BG will use: ") + url)
		if strings.TrimSpace(text) == "" || s.busy {
			next.Disable()
		} else {
			next.Enable()
		}
	}
	show(s.address)
	entry.OnChanged = show
	entry.OnSubmitted = func(string) {
		if !next.Disabled() {
			v.useAddress()
		}
	}
	if s.busy {
		entry.Disable()
	}
	list := []fyne.CanvasObject{
		heading(l.T("Collez l'adresse du dépôt de vos notes", "Paste the address of the repository of your notes"), fyne.TextAlignLeading),
		paragraph(l.T("Le même dépôt que dans Notium. Copiez l'adresse chez votre hébergeur, ou celle de la page dans votre navigateur.",
			"The same repository as in Notium. Copy the address at your host, or the one of the page in your browser."), fyne.TextAlignLeading),
		newCaption(l.T("Adresse", "Address")), entry, converted,
	}
	return append(v.withNotice(v.withBusy(list), fyne.TextAlignLeading), newGap(4), toTheRight(next))
}

func (v *View) keyStep() []fyne.CanvasObject {
	s, l := v.setup, v.lang
	key := widget.NewLabelWithStyle(s.key, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	key.Truncation = fyne.TextTruncateEllipsis
	var copyKey *widget.Button
	copyKey = widget.NewButtonWithIcon(l.T("Copier la clé", "Copy key"), theme.ContentCopyIcon(), func() {
		v.app.Clipboard().SetContent(s.key)
		copyKey.SetText(l.T("Clé copiée", "Key copied"))
	})
	verify := primary(l.T("Vérifier et relier", "Check and link"), nil, v.verifyKey)
	if s.busy {
		verify.Disable()
	}
	buttons := []fyne.CanvasObject{verify}
	if page := keysPage(s.url); page != "" {
		buttons = []fyne.CanvasObject{widget.NewButtonWithIcon(l.T("Ouvrir la page du dépôt", "Open the repository page"), linkResource(), func() { v.open(page) }), verify}
	}
	list := []fyne.CanvasObject{
		heading(l.T("Autorisez cet ordinateur à ouvrir le dépôt", "Allow this computer to open the repository"), fyne.TextAlignLeading),
		paragraph(l.T("1. Copiez cette clé, créée pour ce dépôt seulement.", "1. Copy this key, created for this repository only."), fyne.TextAlignLeading),
		newCard(container.NewBorder(nil, nil, nil, copyKey, key)),
		rich(fyne.TextAlignLeading, l.T("2. Chez votre hébergeur, dans les réglages du dépôt, ajoutez-la aux clés de déploiement, ", "2. At your host, in the settings of the repository, add it to the deploy keys, "),
			l.T("avec le droit d'écriture", "with write access"),
			l.T(". Sans ce droit, les transcriptions ne pourront pas être ajoutées à vos notes.", ". Without it, transcriptions cannot be added to your notes.")),
		paragraph(l.T("3. Vérifiez l'accès.", "3. Check the access."), fyne.TextAlignLeading),
	}
	return append(v.withNotice(v.withBusy(list), fyne.TextAlignLeading), toTheRight(buttons...))
}

// keysPage rend la page où ajouter ou retirer la clé du dépôt [url], ou celle du
// dépôt si son hébergeur n'est pas connu.
func keysPage(url string) string {
	if page := github.KeysPage(url); page != "" {
		return page
	}
	page := repos.WebPage(url)
	if strings.HasPrefix(page, "https://gitlab.com/") {
		page += "/-/settings/repository"
	}
	return page
}

func (v *View) doneStep() []fyne.CanvasObject {
	s, l := v.setup, v.lang
	r := newRing()
	r.set(l, MoodDone, 0)
	title := l.T("Vos notes sont reliées", "Your notes are linked")
	if s.reconnect != "" {
		title = l.T("L'accès est rétabli", "Access is restored")
	}
	box := container.New(&columnLayout{})
	for i, one := range s.done {
		if i > 0 {
			box.Add(widget.NewSeparator())
		}
		dot := newDot()
		setDot(dot, widget.SuccessImportance)
		state := newCaption(l.T("Relié", "Linked"))
		state.Importance = widget.SuccessImportance
		box.Add(container.NewBorder(nil, nil, dotBox(dot), container.NewCenter(state), v.spaceTexts(one.url, one.login)))
	}
	finish := primary(l.T("Terminer", "Finish"), nil, func() { v.show(pageHome) })
	buttons := []fyne.CanvasObject{finish}
	text := l.T("La transcription reprend. Vous pouvez fermer cette fenêtre.", "Transcription resumes. You can close this window.")
	if s.reconnect == "" {
		text = l.T("La transcription commence. Vous pouvez fermer cette fenêtre.", "Transcription starts. You can close this window.")
		buttons = []fyne.CanvasObject{widget.NewButton(l.T("Ajouter un autre espace", "Add another space"), v.startSetup), finish}
	}
	return []fyne.CanvasObject{container.NewCenter(r), newGap(6), heading(title, fyne.TextAlignCenter), newCard(box),
		paragraph(text, fyne.TextAlignCenter), centered(buttons...)}
}

// spaceTexts est le nom d'un espace, puis d'où il vient : son compte GitHub, ou
// son adresse s'il est configuré à la main.
func (v *View) spaceTexts(url, login string) fyne.CanvasObject {
	name := widget.NewLabelWithStyle(repos.Name(url, v.associated), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	name.Truncation = fyne.TextTruncateEllipsis
	from := newCaption(url)
	from.TextStyle.Monospace = true
	if login != "" {
		from = newCaption(login + v.lang.T(", sur GitHub", ", on GitHub"))
	}
	from.Truncation = fyne.TextTruncateEllipsis
	return container.New(&columnLayout{spacing: -14}, name, from)
}

// showUnlinked dit ce qui reste à nettoyer chez l'hébergeur de l'espace [url],
// nommé [name], qui avait sa propre clé.
func (v *View) showUnlinked(url, name, login string) {
	s := v.openSetup()
	s.url, s.key, s.login = url, name, login
	v.restartSetup(stepUnlinked)
}

func (v *View) unlinkedStep() []fyne.CanvasObject {
	s, l := v.setup, v.lang
	clean := l.T("Pour tout nettoyer, supprimez aussi la clé chez votre hébergeur.", "To clean up everything, also delete the key at your host.")
	open := l.T("Ouvrir la page du dépôt", "Open the repository page")
	if s.login != "" {
		clean = fmt.Sprintf(l.T("Pour tout nettoyer, supprimez aussi la clé sur GitHub : « %s ».", "To clean up everything, also delete the key on GitHub: “%s”."), v.keyTitle())
		open = l.T("Ouvrir GitHub", "Open GitHub")
	}
	buttons := []fyne.CanvasObject{widget.NewButton(l.T("Terminer", "Finish"), v.setupBack)}
	if page := keysPage(s.url); page != "" {
		buttons = append(buttons, primary(open, linkResource(), func() { v.open(page) }))
	}
	return append(v.withNotice([]fyne.CanvasObject{
		heading(fmt.Sprintf(l.T("L'espace « %s » est dissocié", "The “%s” space is unlinked"), s.key), fyne.TextAlignCenter),
		paragraph(l.T("Vos notes et les transcriptions déjà ajoutées restent en ligne. Notium BG a supprimé sa copie et sa clé de cet ordinateur.",
			"Your notes and the transcriptions already added stay online. Notium BG has deleted its copy and its key from this computer."), fyne.TextAlignCenter),
		paragraph(clean, fyne.TextAlignCenter),
	}, fyne.TextAlignCenter), centered(buttons...))
}
