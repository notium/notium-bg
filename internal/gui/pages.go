package gui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/notium/notium-bg/internal/tasks"
)

// pageName est une page de la fenêtre. Toutes s'ouvrent depuis l'accueil et y
// reviennent par « Retour ».
type pageName int

const (
	pageHome pageName = iota
	pageTasks
	pageRepos
	pageSettings
	pageSetup // assistant de configuration
)

// show ouvre la page [name].
func (v *View) show(name pageName) {
	if name != pageSetup {
		v.closeSetup()
	}
	v.page = name
	for n, content := range v.pages {
		setVisible(content, n == name)
	}
}

// newPage met en page [content] sous un titre, avec « Retour » et, à droite,
// une action ou un résumé.
func (v *View) newPage(title string, right, content fyne.CanvasObject) fyne.CanvasObject {
	return v.newPageBack(title, right, content, func() { v.show(pageHome) })
}

// newPageBack est [View.newPage] dont « Retour » lance [tapped].
func (v *View) newPageBack(title string, right, content fyne.CanvasObject, tapped func()) fyne.CanvasObject {
	back := widget.NewButtonWithIcon(v.lang.T("Retour", "Back"), theme.NavigateBackIcon(), tapped)
	name := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	name.SizeName = theme.SizeNameSubHeadingText
	header := container.NewBorder(nil, nil, container.NewHBox(container.NewCenter(back), name), nil)
	if right != nil {
		header.Add(container.NewBorder(nil, nil, nil, container.NewCenter(right)))
	}
	top := container.NewVBox(container.NewPadded(header), widget.NewSeparator(), newGap(4))
	return container.NewBorder(top, nil, nil, nil, container.NewPadded(content))
}

// settingsContent est la page « Réglages ».
func (v *View) settingsContent() fyne.CanvasObject {
	l := v.lang
	box := container.New(&columnLayout{}, v.languageContent(), widget.NewSeparator(), v.calmContent())
	if v.PublicKey != "" {
		box.Add(widget.NewSeparator())
		box.Add(newSetting(l.T("Clé SSH de ", "SSH key of ")+v.Name,
			l.T("Pour les dépôts configurés à la main. À ajouter au compte qui héberge vos notes.", "For repositories set up manually. Add it to the account that hosts your notes."), v.keyButtons()))
	}
	box.Add(widget.NewSeparator())
	box.Add(v.updateContent())
	return v.newPage(l.T("Réglages", "Settings"), nil, container.NewVScroll(container.New(&columnLayout{}, newCard(box))))
}

// entry est une ligne de la page « Transcriptions » : un titre de groupe, ou
// une note vocale si [title] est vide.
type entry struct {
	title string
	row   Row
}

// groups regroupe les états, dans l'ordre de [Rows].
var groups = []struct {
	fr, en string
	states []tasks.Status
}{
	{"En cours et à venir", "In progress and upcoming", []tasks.Status{tasks.Running, tasks.Todo, tasks.Waiting}},
	{"En échec", "Failed", []tasks.Status{tasks.Failed}},
	{"Terminées", "Done", []tasks.Status{tasks.Done}},
	{"Abandonnées", "Dropped", []tasks.Status{tasks.Dropped}},
}

// entriesOf place un titre avant chaque groupe de [rows] ; un groupe vide n'en
// a pas.
func entriesOf(l Lang, rows []Row) []entry {
	var list []entry
	for _, g := range groups {
		var in []entry
		for _, s := range g.states {
			for _, r := range rows {
				if r.Status == s {
					in = append(in, entry{row: r})
				}
			}
		}
		if len(in) > 0 {
			list = append(append(list, entry{title: fmt.Sprintf("%s (%d)", l.T(g.fr, g.en), len(in))}), in...)
		}
	}
	return list
}

func (v *View) newTaskList() {
	v.summary = newCaption("")
	v.empty = widget.NewLabel(v.lang.T("Les notes vocales enregistrées avec Notium apparaîtront ici.", "Voice notes recorded with Notium will appear here."))
	v.empty.Alignment = fyne.TextAlignCenter
	v.list = widget.NewList(func() int { return len(v.entries) }, v.newItem, v.fill)
	v.list.OnSelected = func(widget.ListItemID) { v.list.UnselectAll() }
}

func (v *View) tasksContent() fyne.CanvasObject {
	return v.newPage("Transcriptions", v.summary, container.NewStack(v.empty, v.list))
}

func (v *View) refreshList() {
	v.entries = entriesOf(v.lang, v.rows)
	setVisible(v.empty, len(v.entries) == 0)
	heading, row := v.newItem().(*item).heights()
	for i, e := range v.entries {
		if e.title != "" {
			v.list.SetItemHeight(i, heading)
		} else {
			v.list.SetItemHeight(i, row)
		}
	}
	v.list.Refresh()
}

// item est le gabarit d'une ligne : [heading] pour un titre, [box] pour une
// note vocale.
type item struct {
	widget.BaseWidget
	heading              *widget.Label
	title, detail, state *widget.Label
	progress             *widget.ProgressBar
	bar                  *fyne.Container
	retry                *widget.Button
	// top et texts sont remises en page quand leur contenu change.
	top, texts, box *fyne.Container
}

func (it *item) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(it.heading, it.box))
}

// heights rend la hauteur d'un titre et celle d'une note vocale.
func (it *item) heights() (heading, row float32) {
	return it.heading.MinSize().Height, it.box.MinSize().Height
}

func (v *View) newItem() fyne.CanvasObject {
	it := &item{
		heading:  newCaption(""),
		title:    widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detail:   newCaption(""),
		state:    newCaption(""),
		progress: widget.NewProgressBar(),
		retry:    widget.NewButton(v.lang.T("Réessayer", "Retry"), nil),
	}
	it.heading.TextStyle.Bold = true
	it.heading.Hide()
	it.state.Truncation = fyne.TextTruncateEllipsis
	it.title.Truncation = fyne.TextTruncateEllipsis
	it.detail.Truncation = fyne.TextTruncateEllipsis
	it.detail.Alignment = fyne.TextAlignTrailing
	it.bar = progressBox(it.progress)
	it.top = container.NewBorder(nil, nil, nil, container.NewHBox(it.bar, it.retry), it.title)
	it.texts = container.New(splitLayout{}, it.state, it.detail)
	it.box = container.New(&columnLayout{spacing: -8}, it.top, it.texts)
	it.ExtendBaseWidget(it)
	return it
}

func (v *View) fill(id widget.ListItemID, o fyne.CanvasObject) {
	if id < 0 || id >= len(v.entries) {
		return
	}
	e, it := v.entries[id], o.(*item)
	setVisible(it.heading, e.title != "")
	setVisible(it.box, e.title == "")
	if e.title != "" {
		it.heading.SetText(e.title)
		return
	}
	r := e.row
	it.title.SetText(r.Title)
	it.detail.SetText(r.Detail)
	it.state.Importance = statusImportance(r.Status)
	if r.Status == tasks.Running {
		it.state.Importance = widget.MediumImportance // Le bleu se lit mal en petit.
	}
	it.state.SetText(r.State)
	it.progress.SetValue(max(0, r.Progress))
	setVisible(it.bar, r.Progress >= 0)
	it.retry.OnTapped = func() { v.Retry(r) }
	setVisible(it.retry, r.CanRetry)
	it.top.Refresh()
	it.texts.Refresh()
}
