package gui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// linkSVG est un cadre ouvert et une flèche qui en sort. Fyne n'a pas cette
// icône ; celle-ci est dessinée pour Notium BG.
const linkSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">` +
	`<path d="M4 4h7v2H6v12h12v-5h2v7H4z"/><path d="M14 4h6v6h-2V7.4l-8.3 8.3-1.4-1.4L16.6 6H14z"/></svg>`

// linkResource est cette icône, dans la couleur des textes.
func linkResource() fyne.Resource {
	return theme.NewThemedResource(fyne.NewStaticResource("lien.svg", []byte(linkSVG)))
}

// linkIcon montre qu'un texte ouvre une page dans le navigateur, et l'ouvre.
type linkIcon struct {
	widget.BaseWidget
	open func()
}

var _ desktop.Cursorable = (*linkIcon)(nil)

func newLinkIcon(open func()) *linkIcon {
	i := &linkIcon{open: open}
	i.ExtendBaseWidget(i)
	return i
}

// Tapped ouvre la page, comme le texte.
func (i *linkIcon) Tapped(*fyne.PointEvent) { i.open() }

// Cursor est la main, comme sur le texte.
func (i *linkIcon) Cursor() desktop.Cursor { return desktop.PointerCursor }

// CreateRenderer dessine l'icône à la hauteur du texte.
func (i *linkIcon) CreateRenderer() fyne.WidgetRenderer {
	image := canvas.NewImageFromResource(linkResource())
	image.FillMode = canvas.ImageFillContain
	image.SetMinSize(fyne.NewSquareSize(16))
	return widget.NewSimpleRenderer(image)
}
