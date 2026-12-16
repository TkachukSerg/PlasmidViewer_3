package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// splitWideWidth is the logical window width from which the details panel
// sits to the right of the map; narrower windows stack it below.
const splitWideWidth = 900.0

// splitWidePanelFrac and bounds keep the details panel readable.
const (
	splitWidePanelFrac = 0.36
	splitPanelMin      = 320.0
	splitPanelMax      = 520.0
	splitMapHeightFrac = 0.62
)

// splitMapWidth returns the width of the map pane when the split is laid
// out at the given total width: the whole width below splitWideWidth,
// where the details panel stacks below the map, and the width minus the
// clamped details panel above it. The split renderer and the settings
// scale row (content.go) both derive their widths from this rule, so the
// two stay in sync across the split threshold and on window resizing.
func splitMapWidth(totalWidth float32) float32 {
	if totalWidth < splitWideWidth {
		return totalWidth
	}
	panelW := totalWidth * splitWidePanelFrac
	if panelW < splitPanelMin {
		panelW = splitPanelMin
	}
	if panelW > splitPanelMax {
		panelW = splitPanelMax
	}
	return totalWidth - panelW
}

// splitWidget places the map and the details panel side by side in wide
// windows and stacked in narrow ones.
type splitWidget struct {
	widget.BaseWidget
	first  fyne.CanvasObject
	second fyne.CanvasObject
}

// NewSplit arranges map and details according to the available width.
func NewSplit(mapObj, detailsObj fyne.CanvasObject) *splitWidget {
	s := &splitWidget{first: mapObj, second: detailsObj}
	s.ExtendBaseWidget(s)
	return s
}

// CreateRenderer implements fyne.Widget.
func (s *splitWidget) CreateRenderer() fyne.WidgetRenderer {
	return &splitRenderer{owner: s}
}

type splitRenderer struct{ owner *splitWidget }

func (r *splitRenderer) Destroy() {}

func (r *splitRenderer) Layout(size fyne.Size) {
	if size.Width >= splitWideWidth {
		mapW := splitMapWidth(size.Width)
		panelW := size.Width - mapW
		r.owner.first.Resize(fyne.NewSize(mapW, size.Height))
		r.owner.first.Move(fyne.NewPos(0, 0))
		r.owner.second.Resize(fyne.NewSize(panelW, size.Height))
		r.owner.second.Move(fyne.NewPos(mapW, 0))
		return
	}
	mapH := size.Height * splitMapHeightFrac
	r.owner.first.Resize(fyne.NewSize(size.Width, mapH))
	r.owner.first.Move(fyne.NewPos(0, 0))
	r.owner.second.Resize(fyne.NewSize(size.Width, size.Height-mapH))
	r.owner.second.Move(fyne.NewPos(0, mapH))
}

func (r *splitRenderer) MinSize() fyne.Size {
	return fyne.NewSize(splitPanelMin+200, 320)
}

func (r *splitRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.owner.first, r.owner.second}
}

func (r *splitRenderer) Refresh() {}
