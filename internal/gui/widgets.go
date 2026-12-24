package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// columnLayout empile ses éléments, chacun sur toute la largeur, ou au plus
// [maxWidth], centrés. À la différence de VBox, il tient compte de la hauteur
// d'un texte replié à cette largeur.
type columnLayout struct {
	maxWidth float32
	// spacing sépare deux éléments ; négatif, il rapproche deux textes, dont
	// les marges s'ajoutent.
	spacing float32
	// middle place le tout au milieu de la hauteur.
	middle bool
}

func (l *columnLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	width := size.Width
	if l.maxWidth > 0 {
		width = min(width, l.maxWidth)
	}
	x, y := (size.Width-width)/2, float32(0)
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		// Un texte replié ne connaît sa hauteur qu'une fois sa largeur fixée.
		o.Resize(fyne.NewSize(width, o.MinSize().Height))
		height := o.MinSize().Height
		o.Resize(fyne.NewSize(width, height))
		o.Move(fyne.NewPos(x, y))
		y += height + l.spacing
	}
	if rest := (size.Height - y + l.spacing) / 2; l.middle && rest > 0 {
		for _, o := range objects {
			o.Move(o.Position().AddXY(0, rest))
		}
	}
}

func (l *columnLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var size fyne.Size
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		if size.Height > 0 {
			size.Height += l.spacing
		}
		m := o.MinSize()
		size.Width = max(size.Width, m.Width)
		size.Height += m.Height
	}
	return size
}

// splitLayout partage une ligne entre deux textes : celui de droite prend la
// place de son contenu, jusqu'à 60 % de la ligne, celui de gauche le reste.
type splitLayout struct{}

func (splitLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	left, right := objects[0], objects[1].(*widget.Label)
	name := right.SizeName
	if name == "" {
		name = theme.SizeNameText
	}
	need := fyne.MeasureText(right.Text, theme.Size(name), right.TextStyle).Width + 2*theme.InnerPadding() + 1
	width := min(need, size.Width*0.6)
	left.Resize(fyne.NewSize(size.Width-width, size.Height))
	left.Move(fyne.NewPos(0, 0))
	right.Resize(fyne.NewSize(width, size.Height))
	right.Move(fyne.NewPos(size.Width-width, 0))
}

func (splitLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	a, b := objects[0].MinSize(), objects[1].MinSize()
	return fyne.NewSize(a.Width+b.Width, max(a.Height, b.Height))
}

// newCard pose [content] sur un fond arrondi, un peu plus clair que la page.
func newCard(content fyne.CanvasObject) *fyne.Container {
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	bg.CornerRadius = 9
	return container.NewStack(bg, container.New(layout.NewCustomPaddedLayout(4, 4, 10, 10), content))
}

// newGap réserve une hauteur vide.
func newGap(height float32) fyne.CanvasObject {
	gap := canvas.NewRectangle(color.Transparent)
	gap.SetMinSize(fyne.NewSize(0, height))
	return gap
}

// newDot est une pastille de couleur ; [setDot] la règle et [dotBox] la place
// à côté d'un texte.
func newDot() *canvas.Circle { return canvas.NewCircle(color.Transparent) }

func dotBox(dot *canvas.Circle) fyne.CanvasObject {
	return container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(10), dot))
}

func setDot(dot *canvas.Circle, i widget.Importance) {
	dot.FillColor = importanceColor(i)
	dot.Refresh()
}

// importanceColor est la couleur d'un [widget.Label] de même importance.
func importanceColor(i widget.Importance) color.Color {
	switch i {
	case widget.LowImportance:
		return theme.Color(theme.ColorNameDisabled)
	case widget.HighImportance:
		return theme.Color(theme.ColorNamePrimary)
	case widget.SuccessImportance:
		return theme.Color(theme.ColorNameSuccess)
	case widget.WarningImportance:
		return theme.Color(theme.ColorNameWarning)
	case widget.DangerImportance:
		return theme.Color(theme.ColorNameError)
	}
	return theme.Color(theme.ColorNameForeground)
}

func withAlpha(c color.Color, a uint8) color.Color {
	r, g, b, _ := c.RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: a}
}

// newCaption est un petit texte secondaire.
func newCaption(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.SizeName = theme.SizeNameCaptionText
	l.Importance = widget.LowImportance
	return l
}

// progressBox donne à une barre d'avancée une largeur fixe.
func progressBox(bar *widget.ProgressBar) *fyne.Container {
	return container.NewCenter(container.NewGridWrap(fyne.NewSize(150, 22), bar))
}

// newSetting est une ligne de page : un titre, son explication et, à droite,
// de quoi agir.
func newSetting(title, help string, control fyne.CanvasObject) fyne.CanvasObject {
	text := newCaption(help)
	text.Wrapping = fyne.TextWrapWord
	return container.NewBorder(nil, nil, nil, container.NewCenter(control),
		container.New(&columnLayout{spacing: -14},
			widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), text))
}

// tapArea rend [content] cliquable en entier, à la souris comme au clavier.
type tapArea struct {
	widget.BaseWidget
	content fyne.CanvasObject
	border  *canvas.Rectangle
	tapped  func()

	hovered, focused bool
}

func newTapArea(content fyne.CanvasObject, tapped func()) *tapArea {
	t := &tapArea{content: content, border: canvas.NewRectangle(color.Transparent), tapped: tapped}
	t.border.CornerRadius = 9
	t.border.StrokeWidth = 1.5
	t.ExtendBaseWidget(t)
	return t
}

func (t *tapArea) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(t.content, t.border))
}

func (t *tapArea) show() {
	t.border.StrokeColor = color.Transparent
	if t.focused {
		t.border.StrokeColor = theme.Color(theme.ColorNamePrimary)
	} else if t.hovered {
		t.border.StrokeColor = theme.Color(theme.ColorNameDisabled)
	}
	t.border.Refresh()
}

func (t *tapArea) Tapped(*fyne.PointEvent)        { t.tapped() }
func (t *tapArea) MouseIn(*desktop.MouseEvent)    { t.hovered = true; t.show() }
func (t *tapArea) MouseMoved(*desktop.MouseEvent) {}
func (t *tapArea) MouseOut()                      { t.hovered = false; t.show() }
func (t *tapArea) Cursor() desktop.Cursor         { return desktop.PointerCursor }
func (t *tapArea) FocusGained()                   { t.focused = true; t.show() }
func (t *tapArea) FocusLost()                     { t.focused = false; t.show() }
func (t *tapArea) TypedRune(r rune) {
	if r == ' ' {
		t.tapped()
	}
}

func (t *tapArea) TypedKey(e *fyne.KeyEvent) {
	if e.Name == fyne.KeyReturn || e.Name == fyne.KeyEnter {
		t.tapped()
	}
}
