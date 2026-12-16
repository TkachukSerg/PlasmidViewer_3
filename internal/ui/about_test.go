package ui

// Headless coverage of the «О программе» / «About» modal dialog and its
// trigger tab (about.go): activating the final settings tab opens the
// modal credit dialog over the window (the native Fyne dialog pattern of
// recinfo.go), the dialog carries the embedded image and the exact
// localized two paragraphs with the requested dismiss caption in both
// languages, the dismiss tap closes only the dialog, the strip returns to
// the previously selected ordinary tab so the next click reopens the
// dialog, and no credit information ever shows inline behind the dialog.

import (
	"bytes"
	"image/png"
	"reflect"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/TkachukSerg/PlasmidViewer_3/internal/aboutres"
)

// The exact credit texts the dialog must show, mirrored from the locale
// tables (locale.go): the Russian title doubles as the Russian tab caption
// (SettingsTabAbout), the English one as the English caption; the dismiss
// captions are the exact requested labels «Закрыть» / «Cancel».
const (
	aboutTitleRU     = "О программе"
	aboutDevelopedRU = "Автор — Сергей Ткачук. Программа выпущена под лицензией MIT."
	aboutThanksRU    = "Спасибо команде Fyne за библиотеку графического интерфейса, а Тимоти Стайлзу и участникам проекта Poly — за библиотеку для работы с последовательностями ДНК."
	aboutCloseRU     = "Закрыть"

	aboutTitleEN     = "About"
	aboutDevelopedEN = "Developed by Sergey Tkachuk. Released under the MIT License."
	aboutThanksEN    = "Thanks to the Fyne team for the GUI toolkit and to Timothy Stiles and the Poly contributors for the DNA sequence library."
	aboutCloseEN     = "Cancel"
)

// overlayRoot returns the dialog content shown over w. fyne wraps overlays
// in its internal OverlayContainer, which is not nameable outside the fyne
// module, but its public Content field carries the PopUp (or the dialog
// content directly); the reflection reaches it (fyne pinned to v2.8.4),
// the same way the overlayTexts helper of locale_phase3_test.go does. It
// returns nil when no dialog is over the window.
func overlayRoot(w fyne.Window) fyne.CanvasObject {
	top := w.Canvas().Overlays().Top()
	if top == nil {
		return nil
	}
	rv := reflect.ValueOf(top)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	field := rv.FieldByName("Content")
	if !field.IsValid() {
		return nil
	}
	obj, _ := field.Interface().(fyne.CanvasObject)
	if obj == nil {
		return nil
	}
	if popup, ok := obj.(*widget.PopUp); ok {
		return popup.Content
	}
	return obj
}

// overlayWalk visits every label, button and image of the dialog shown
// over w, in tree order.
func overlayWalk(w fyne.Window, fn func(fyne.CanvasObject)) {
	root := overlayRoot(w)
	if root == nil {
		return
	}
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch v := o.(type) {
		case *widget.Label:
			fn(v)
		case *widget.Button:
			fn(v)
		case *canvas.Image:
			fn(v)
		case *fyne.Container:
			for _, child := range v.Objects {
				walk(child)
			}
		case *container.Scroll:
			walk(v.Content)
		}
	}
	walk(root)
}

// overlayButtonWithText returns the dialog's button with the given caption
// shown over w, or nil when no dialog is shown or it carries no such
// button.
func overlayButtonWithText(w fyne.Window, caption string) *widget.Button {
	var found *widget.Button
	overlayWalk(w, func(o fyne.CanvasObject) {
		if b, ok := o.(*widget.Button); ok && b.Text == caption {
			found = b
		}
	})
	return found
}

// overlayImageResources returns the resource bytes of every image of the
// dialog shown over w, in tree order.
func overlayImageResources(w fyne.Window) [][]byte {
	var out [][]byte
	overlayWalk(w, func(o fyne.CanvasObject) {
		if img, ok := o.(*canvas.Image); ok && img.Resource != nil {
			out = append(out, img.Resource.Content())
		}
	})
	return out
}

// aboutTabIndex is the index of the «О программе» trigger tab: the last
// item of the settings strip.
func aboutTabIndex(ctl *Controls) int { return len(ctl.SettingsTabs.tabs.Items) - 1 }

// paneTexts collects the label texts inside the settings tab pane at the
// given index — the inline content behind the dialog, which the trigger
// tab must keep empty.
func paneTexts(ctl *Controls, index int) []string {
	var out []string
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch v := o.(type) {
		case *widget.Label:
			out = append(out, v.Text)
		case *fyne.Container:
			for _, child := range v.Objects {
				walk(child)
			}
		case *container.Scroll:
			walk(v.Content)
		}
	}
	walk(ctl.SettingsTabs.tabs.Items[index].Content)
	return out
}

// TestAboutTabActivationOpensDialogRussian drives the actual trigger: from
// an ordinary selected tab with live state, activating the «О программе»
// tab opens the modal credit dialog over the window with the exact Russian
// texts and the «Закрыть» dismiss button, the strip returns to the
// previously selected ordinary tab with its state intact, the trigger pane
// carries no inline credit text, the dismiss tap closes only the dialog —
// never the app — and the next click reopens it on the then-current
// ordinary tab.
func TestAboutTabActivationOpensDialogRussian(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))
	ctrl.SetWindow(w)
	ctl.Settings.Open(0)
	w.Canvas().Capture()

	// Park on an ordinary tab with live state: the restore target.
	ctl.SettingsTabs.SelectTab(SettingsTabJump)
	ctl.JumpEntry.SetText("1")
	w.Canvas().Capture()

	// Activate the trigger tab.
	ctl.SettingsTabs.SelectTab(SettingsTabAbout)
	w.Canvas().Capture()

	if w.Canvas().Overlays().Top() == nil {
		t.Fatal("activating the «О программе» tab did not open the dialog over the window")
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabJump {
		t.Fatalf("shown tab %q: activation must restore the previously selected ordinary tab", got)
	}
	for _, want := range []string{aboutTitleRU, aboutDevelopedRU, aboutThanksRU, aboutCloseRU} {
		if !overlayHasText(w, want) {
			t.Errorf("the dialog must show %q", want)
		}
	}
	// The embedded image rides in the dialog.
	imgs := overlayImageResources(w)
	if len(imgs) != 1 || !bytes.Equal(imgs[0], aboutres.DNAPlasmidMapPNG()) {
		t.Fatalf("dialog images %d: the dialog must carry the embedded aboutres image exactly once", len(imgs))
	}
	// No duplicated inline credit information behind the modal: the
	// trigger pane itself is empty.
	if texts := paneTexts(ctl, aboutTabIndex(ctl)); len(texts) != 0 {
		t.Fatalf("the trigger pane carries inline texts %v: the credit information must live only in the dialog", texts)
	}

	// The dismiss tap closes only the dialog: the window content, the
	// restored tab and its state survive, and the app keeps running.
	btn := overlayButtonWithText(w, aboutCloseRU)
	if btn == nil {
		t.Fatalf("the dialog carries no «%s» dismiss button", aboutCloseRU)
	}
	test.Tap(btn)
	if w.Canvas().Overlays().Top() != nil {
		t.Fatal("the dismiss tap did not close the dialog")
	}
	if !ctl.SettingsItem.Open {
		t.Fatal("the dismiss must not collapse the settings area")
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabJump {
		t.Fatalf("shown tab %q after the dismiss: the restore must survive", got)
	}
	if ctl.JumpEntry.Text != "1" {
		t.Fatal("the dismissed dialog must not reset the restored pane's state")
	}

	// The next click reopens the dialog, restoring the then-current
	// ordinary tab («Слои» below).
	ctl.SettingsTabs.SelectTab(SettingsTabLayers)
	ctl.SettingsTabs.SelectTab(SettingsTabAbout)
	w.Canvas().Capture()
	if w.Canvas().Overlays().Top() == nil {
		t.Fatal("the About tab must reopen on the next click")
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabLayers {
		t.Fatalf("shown tab %q: the reopen must restore the previously selected ordinary tab", got)
	}
	if got := overlayButtonWithText(w, aboutCloseRU); got == nil {
		t.Fatal("the reopened dialog must carry the «Закрыть» dismiss button")
	}
	test.Tap(overlayButtonWithText(w, aboutCloseRU))
	if w.Canvas().Overlays().Top() != nil {
		t.Fatal("the second dismiss did not close the dialog")
	}
}

// TestAboutTabActivationOpensDialogEnglish mirrors the trigger scenario on
// the English startup default: the dialog opens over the window with the
// exact English texts and the «Cancel» dismiss caption, the strip returns
// to the previously selected ordinary tab and the Cancel tap closes only
// the dialog.
func TestAboutTabActivationOpensDialogEnglish(t *testing.T) {
	ctrl := NewController(annFixture())
	w := test.NewApp().NewWindow("about-en-dialog")
	content, ctl := NewContentControls(ctrl, testFaces(t))
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()
	ctrl.SetWindow(w)
	ctl.Settings.Open(0)
	w.Canvas().Capture()

	ctl.SettingsTabs.SelectTab("Jump")
	w.Canvas().Capture()

	ctl.SettingsTabs.SelectTab("About")
	w.Canvas().Capture()

	if w.Canvas().Overlays().Top() == nil {
		t.Fatal("activating the About tab did not open the dialog over the window")
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != "Jump" {
		t.Fatalf("shown tab %q: activation must restore the previously selected ordinary tab", got)
	}
	for _, want := range []string{aboutTitleEN, aboutDevelopedEN, aboutThanksEN, aboutCloseEN} {
		if !overlayHasText(w, want) {
			t.Errorf("the dialog must show %q", want)
		}
	}
	if texts := paneTexts(ctl, aboutTabIndex(ctl)); len(texts) != 0 {
		t.Fatalf("the trigger pane carries inline texts %v: the credit information must live only in the dialog", texts)
	}

	btn := overlayButtonWithText(w, aboutCloseEN)
	if btn == nil {
		t.Fatalf("the dialog carries no «%s» dismiss button", aboutCloseEN)
	}
	test.Tap(btn)
	if w.Canvas().Overlays().Top() != nil {
		t.Fatal("the Cancel tap did not close the dialog")
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != "Jump" {
		t.Fatalf("shown tab %q after the dismiss: the restore must survive", got)
	}

	// The next click reopens the dialog in the current language.
	ctl.SettingsTabs.SelectTab("About")
	w.Canvas().Capture()
	if w.Canvas().Overlays().Top() == nil {
		t.Fatal("the About tab must reopen on the next click")
	}
	if !overlayHasText(w, aboutCloseEN) {
		t.Fatal("the reopened dialog must carry the «Cancel» dismiss button")
	}
	test.Tap(overlayButtonWithText(w, aboutCloseEN))
}

// TestAboutTabActivationDoesNotStackDialogs pins the re-entrancy guards:
// activating the trigger tab while its dialog is still open (only a
// programmatic selection can reach that state — the modal dialog blocks
// the tab strip underneath it) neither stacks a second dialog nor leaves
// the strip stuck on the trigger tab.
func TestAboutTabActivationDoesNotStackDialogs(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))
	ctrl.SetWindow(w)
	ctl.Settings.Open(0)
	ctl.SettingsTabs.SelectTab(SettingsTabView)
	w.Canvas().Capture()

	ctl.SettingsTabs.SelectTab(SettingsTabAbout)
	w.Canvas().Capture()
	if w.Canvas().Overlays().Top() == nil {
		t.Fatal("the first activation must open the dialog")
	}
	// A second activation while the dialog is open.
	ctl.SettingsTabs.SelectTab(SettingsTabAbout)
	w.Canvas().Capture()

	if got := len(w.Canvas().Overlays().List()); got != 1 {
		t.Fatalf("overlay stack %d: a second activation must not stack another dialog", got)
	}
	if got := ctl.SettingsTabs.SelectedTab(); got != SettingsTabView {
		t.Fatalf("shown tab %q: the strip must stay restored on the ordinary tab", got)
	}
	test.Tap(overlayButtonWithText(w, aboutCloseRU))
	if w.Canvas().Overlays().Top() != nil {
		t.Fatal("the dismiss did not close the dialog")
	}
}

// TestAboutDialogContentLocalizedBothLanguages pins the dialog body in
// both languages: the exact credit paragraph texts, word wrapping, the
// embedded image wiring (the aboutres bytes byte-identical, a valid PNG
// with positive dimensions — the user-supplied «DNA Plasmid Map.png»
// content is never modified), the aspect-preserving contain fill and the
// reserved image height, and the body clamped inside the dialog bounds so
// it scrolls instead of overflowing on small windows.
func TestAboutDialogContentLocalizedBothLanguages(t *testing.T) {
	for _, tc := range []struct {
		lang     Language
		develop  string
		thanks   string
		dismiss  string
		tabAbout string
	}{
		{LanguageRussian, aboutDevelopedRU, aboutThanksRU, aboutCloseRU, aboutTitleRU},
		{LanguageEnglish, aboutDevelopedEN, aboutThanksEN, aboutCloseEN, aboutTitleEN},
	} {
		if got := tc.lang.Text(TextAboutDeveloped); got != tc.develop {
			t.Errorf("language %v: paragraph 1 drifted: %q", tc.lang, got)
		}
		if got := tc.lang.Text(TextAboutThanks); got != tc.thanks {
			t.Errorf("language %v: paragraph 2 drifted: %q", tc.lang, got)
		}
		if got := tc.lang.Text(TextAboutClose); got != tc.dismiss {
			t.Errorf("language %v: the dismiss caption drifted: %q, want %q", tc.lang, got, tc.dismiss)
		}
		if got := tc.lang.Text(TextTabAbout); got != tc.tabAbout {
			t.Errorf("language %v: the tab caption/title drifted: %q, want %q", tc.lang, got, tc.tabAbout)
		}

		c := newAboutContent(tc.lang)
		if c.para1.Text != tc.develop {
			t.Errorf("language %v: paragraph 1 = %q", tc.lang, c.para1.Text)
		}
		if c.para2.Text != tc.thanks {
			t.Errorf("language %v: paragraph 2 = %q", tc.lang, c.para2.Text)
		}
		if c.para1.Wrapping != fyne.TextWrapWord || c.para2.Wrapping != fyne.TextWrapWord {
			t.Errorf("language %v: the credit paragraphs must wrap by word", tc.lang)
		}
		img := c.image
		if img.Resource == nil {
			t.Fatalf("language %v: the dialog image must load the embedded resource", tc.lang)
		}
		if got := img.Resource.Name(); got != aboutImageResourceName {
			t.Errorf("language %v: resource name %q, want %q", tc.lang, got, aboutImageResourceName)
		}
		if !bytes.Equal(img.Resource.Content(), aboutres.DNAPlasmidMapPNG()) {
			t.Errorf("language %v: the dialog image must carry the embedded aboutres bytes unchanged", tc.lang)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(aboutres.DNAPlasmidMapPNG()))
		if err != nil {
			t.Fatalf("the embedded image must be a valid PNG: %v", err)
		}
		if cfg.Width <= 0 || cfg.Height <= 0 {
			t.Fatalf("embedded image dimensions %dx%d must be positive", cfg.Width, cfg.Height)
		}
		if img.FillMode != canvas.ImageFillContain {
			t.Errorf("language %v: fill mode %v: the image must keep its aspect ratio (contain)", tc.lang, img.FillMode)
		}
		if min := img.MinSize(); min.Width != 0 || min.Height != aboutDialogImageHeight {
			t.Errorf("language %v: image min size %v: the height must be reserved and the width left free for the contained aspect", tc.lang, min)
		}
		min := c.scroll.MinSize()
		if min.Width < aboutDialogMinSize.Width || min.Width > aboutDialogMaxSize.Width ||
			min.Height < aboutDialogMinSize.Height || min.Height > aboutDialogMaxSize.Height {
			t.Errorf("language %v: dialog body min size %v outside the bounds %v..%v", tc.lang, min, aboutDialogMinSize, aboutDialogMaxSize)
		}
		if c.root != fyne.CanvasObject(c.scroll) {
			t.Errorf("language %v: the dialog root must be the scrolling body", tc.lang)
		}
	}
}

// TestAboutDialogFitsSmallWindow checks the dialog against the small
// acceptance window: in both languages the dialog MinSize stays inside
// 800×600, and the caps leave room for the dialog title and the dismiss
// button with the dialog centered on screen — the same budget the «О
// записи» dialog uses (recinfo.go).
func TestAboutDialogFitsSmallWindow(t *testing.T) {
	ctrl := NewController(annFixture())
	w := test.NewApp().NewWindow("about-size")
	content, _ := NewContentControls(ctrl, testFaces(t))
	w.SetContent(content)
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	w.Canvas().Capture()

	for _, lang := range []Language{LanguageEnglish, LanguageRussian} {
		ctrl.SetLanguage(lang)
		dlg := NewAboutDialog(ctrl, w)
		if size := dlg.MinSize(); size.Width > 800 || size.Height > 600 {
			t.Fatalf("language %v: dialog min size %v overflows 800×600", lang, size)
		}
	}
	if aboutDialogMaxSize.Width > 520 || aboutDialogMaxSize.Height > 440 {
		t.Fatalf("dialog caps %v leave too little room for the dialog chrome in 800×600", aboutDialogMaxSize)
	}
}

// TestAboutDialogUsesCurrentLanguageOnOpen pins the open-time language:
// the dialog is built in the interface language current when the trigger
// tab activates, not in the language the window was built in.
func TestAboutDialogUsesCurrentLanguageOnOpen(t *testing.T) {
	w, ctrl, ctl := newTabsWindow(t, annFixture(), fyne.NewSize(800, 600))
	ctrl.SetWindow(w)
	ctl.Settings.Open(0)
	w.Canvas().Capture()

	// The window opens in Russian; switch to English and activate the
	// trigger: the dialog must carry the English texts.
	ctl.Language.SetSelected("English")
	w.Canvas().Capture()
	ctl.SettingsTabs.SelectTab("About")
	w.Canvas().Capture()
	if !overlayHasText(w, aboutDevelopedEN) || !overlayHasText(w, aboutCloseEN) {
		t.Fatal("the dialog must open in the language current at activation")
	}
	test.Tap(overlayButtonWithText(w, aboutCloseEN))

	// And back: Russian again.
	ctl.Language.SetSelected("Русский")
	w.Canvas().Capture()
	ctl.SettingsTabs.SelectTab(SettingsTabAbout)
	w.Canvas().Capture()
	if !overlayHasText(w, aboutDevelopedRU) || !overlayHasText(w, aboutCloseRU) {
		t.Fatal("the dialog must open in the language current at activation")
	}
	test.Tap(overlayButtonWithText(w, aboutCloseRU))
}
