package ui

// The «О программе» / «About» modal dialog (settings_tabs.go): the final
// settings tab is a trigger — activating it opens this dialog over the
// main window (the native Fyne dialog pattern of recinfo.go: a modal
// dialog.NewCustom parented to the window, never an OS window that can
// disappear behind) and the strip returns to the previously selected
// ordinary tab, so the credit information lives only in the dialog and
// never inline behind it. The dialog carries the embedded DNA plasmid map
// image, the author/license line and the toolkit and library
// acknowledgements, built in the interface language current at open time.
//
// The image is embedded at build time (internal/aboutres) so the packaged
// binary shows the dialog without any runtime working-directory dependency;
// it is drawn with canvas.ImageFillContain, which keeps the image aspect
// inside whatever space the dialog gives it. The credit paragraphs are
// word-wrapping labels and the whole body scrolls inside the dialog, so
// the content stays readable on small windows; the body size is clamped
// like the «О записи» card (recinfo.go) so the dialog fits a standard
// 800×600 window together with its title and dismiss button. The dismiss
// button (TextAboutClose — «Cancel» / «Закрыть») closes only the dialog,
// never the app.

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_2/internal/aboutres"
)

// aboutImageResourceName is the resource name the embedded image bytes are
// wrapped in for canvas.Image.
const aboutImageResourceName = "dna-plasmid-map.png"

// aboutDialogImageHeight is the logical height the embedded image reserves
// inside the dialog; the contained drawing keeps the image aspect inside
// it (the embedded bitmap is 3:2, so the reserved height also caps the
// drawn width the dialog needs).
const aboutDialogImageHeight = 180.0

// aboutDialogMinSize keeps the dialog readable, and aboutDialogMaxSize
// caps it so the dialog stays comfortably inside an 800×600 window
// together with the dialog title and the dismiss button — the same sizing
// budget the «О записи» card uses (recinfo.go). The height floor reserves
// the image plus both wrapped paragraphs at the minimum body width: a
// label's MinSize height underestimates its wrapped height at the chosen
// width, so the floor is what keeps the whole credit stack visible without
// scrolling on the standard window. Content beyond the caps scrolls inside
// the dialog instead of growing it, which keeps the dialog usable on
// smaller windows.
var aboutDialogMinSize = fyne.NewSize(320, 320)
var aboutDialogMaxSize = fyne.NewSize(520, 440)

// aboutContent is the dialog body: the embedded image above the two credit
// paragraphs, inside one vertical scroller. The widgets are built per open
// in the current interface language (NewAboutDialog).
type aboutContent struct {
	image  *canvas.Image
	para1  *widget.Label
	para2  *widget.Label
	scroll *container.Scroll
	root   fyne.CanvasObject
}

// newAboutContent builds the dialog body in the interface language l: the
// embedded image with the aspect-preserving contain fill, the two credit
// paragraphs as word-wrapping labels, all inside one vertical scroller
// sized within the dialog bounds so the dialog stays readable and fits the
// 800×600 acceptance window.
func newAboutContent(l Language) *aboutContent {
	c := &aboutContent{
		image: canvas.NewImageFromResource(fyne.NewStaticResource(aboutImageResourceName, aboutres.DNAPlasmidMapPNG())),
		para1: widget.NewLabel(l.Text(TextAboutDeveloped)),
		para2: widget.NewLabel(l.Text(TextAboutThanks)),
	}
	c.image.FillMode = canvas.ImageFillContain
	// The width stays free: the dialog gives the image the full body width
	// and the contained drawing centres the aspect-correct bitmap in it.
	c.image.SetMinSize(fyne.NewSize(0, aboutDialogImageHeight))
	c.para1.Wrapping = fyne.TextWrapWord
	c.para2.Wrapping = fyne.TextWrapWord

	box := container.NewVBox(c.image, c.para1, c.para2)
	c.scroll = container.NewVScroll(box)
	// Size the scroller from the content the way the «О записи» card does:
	// the widest paragraph drives the width (the image width stays free),
	// the image plus both paragraphs the height; both clamp into the dialog
	// bounds — the height floor above reserves the full wrapped stack — so
	// the dialog scrolls instead of overflowing on small windows.
	wid := c.para1.MinSize().Width
	if w := c.para2.MinSize().Width; w > wid {
		wid = w
	}
	hei := c.image.MinSize().Height + c.para1.MinSize().Height + c.para2.MinSize().Height
	wid = clampDialogDim(wid, aboutDialogMinSize.Width, aboutDialogMaxSize.Width)
	hei = clampDialogDim(hei, aboutDialogMinSize.Height, aboutDialogMaxSize.Height)
	c.scroll.SetMinSize(fyne.NewSize(wid, hei))
	c.root = c.scroll
	return c
}

// NewAboutDialog builds the «О программе» modal dialog over w in the
// controller's current interface language: the embedded image and the two
// credit paragraphs, titled with the localized tab caption and dismissed
// by the TextAboutClose button («Cancel» / «Закрыть»), which closes only
// the dialog. The dialog blocks the window while open, so the next click
// on the trigger tab can only happen after it is dismissed.
func NewAboutDialog(ctrl *Controller, w fyne.Window) dialog.Dialog {
	l := ctrl.Language()
	return dialog.NewCustom(l.Text(TextTabAbout), l.Text(TextAboutClose), newAboutContent(l).root, w)
}
