package sftpui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gui-org/go-edit/edit"
	"github.com/go-gui-org/go-edit/edit/buffer"
	"github.com/go-gui-org/go-edit/edit/highlight"
	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
	"github.com/go-gui-org/go-gui/gui/svg"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
)

func TestViewerModalNilWithoutViewer(t *testing.T) {
	st := &app.State{}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1280, Height: 800, State: st})
	if v := ViewerModal(w, &app.Controller{}, st); v != nil {
		t.Fatal("ViewerModal should be nil without an open viewer")
	}
}

func TestViewerModalLoadingAndReadOnlyEditor(t *testing.T) {
	i18n.SetLanguage("zh-CN")
	const winW, winH = 1280, 800
	var src strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&src, "line %d: package main // long content for scrolling\n", i)
	}

	st := &app.State{SFTPViewer: &app.SFTPViewerState{
		SessionID: "s1",
		Path:      "/srv/app/main.go",
		Name:      "main.go",
		Loading:   true,
		EditorID:  "sftp-viewer-editor-1",
	}}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: winW, Height: winH, State: st})
	w.SetSvgParser(svg.New())
	ctrl := &app.Controller{}
	w.OnEvent = func(e *gui.Event, win *gui.Window) {
		ctrl.HandleViewerEvent(win, e, st)
	}
	view := func(win *gui.Window) gui.View {
		if v := ViewerModal(win, ctrl, st); v != nil {
			return v
		}
		return gui.Column(gui.ContainerCfg{Sizing: gui.FillFill})
	}

	root := w.TestRender(view)
	if root.Shape == nil || root.Shape.Width != winW || root.Shape.Height != winH {
		t.Fatalf("scrim shape = %v, want full window %dx%d", root.Shape, winW, winH)
	}
	modal := mustLayoutByLeaf(t, w, root, "sftp-viewer")
	assertNear(t, "modal width", modal.Shape.Width, float32(winW)*viewerModalWidthRatio)
	assertNear(t, "modal height", modal.Shape.Height, float32(winH)*viewerModalHeightRatio)
	assertNear(t, "modal x", modal.Shape.X, (float32(winW)-float32(winW)*viewerModalWidthRatio)/2)
	assertNear(t, "modal y", modal.Shape.Y, (float32(winH)-float32(winH)*viewerModalHeightRatio)/2)
	if len(w.ResolveID("sftp-viewer-loading-spin")) == 0 {
		t.Fatal("loading spinner missing")
	}
	th := gui.CurrentTheme()
	if got := viewerEditorFont(th).Size; got != viewerEditorFontSize {
		t.Fatalf("editor font size = %v, want %v", got, viewerEditorFontSize)
	}
	if got := viewerFilenameStyle(th).Color; got != th.TextStyleBody.Color {
		t.Fatalf("filename color = %v, want body color %v", got, th.TextStyleBody.Color)
	}
	if err := soft.RenderToPNG(w, 2, filepath.Join(t.TempDir(), "loading.png")); err != nil {
		t.Fatalf("render loading modal: %v", err)
	}

	buf, err := buffer.Load(strings.NewReader(src.String()))
	if err != nil {
		t.Fatal(err)
	}
	buf.Props.FilePath = "/srv/app/main.go"
	var decos []buffer.DecorationProvider
	if hl := highlight.New(buf, "", nil); hl != nil {
		decos = []buffer.DecorationProvider{hl}
	}
	st.SFTPViewer.Loading = false
	st.SFTPViewer.Buffer = buf
	st.SFTPViewer.Decorations = decos

	root = w.TestRender(view)
	for _, leaf := range []string{
		"sftp-viewer-name", "sftp-viewer-path", "sftp-viewer-readonly", "tipbtn-sftp-viewer-close",
	} {
		if len(w.ResolveID(leaf)) == 0 {
			t.Fatalf("%s missing", leaf)
		}
	}
	editor := mustLayoutByLeaf(t, w, root, "sftp-viewer-editor-1")
	if editor.Shape.Width <= 0 || editor.Shape.Height <= 0 {
		t.Fatalf("editor shape = %v", editor.Shape)
	}
	assertNear(t, "editor width", editor.Shape.Width, modal.Shape.Width-2)
	assertNear(t, "editor height", editor.Shape.Height, modal.Shape.Height-viewerHeaderH-2)
	if err := soft.RenderToPNG(w, 2, filepath.Join(t.TempDir(), "viewer.png")); err != nil {
		t.Fatalf("render viewer modal: %v", err)
	}

	ids := w.ResolveID("sftp-viewer-editor-1")
	if len(ids) == 0 {
		t.Fatal("editor effective id missing")
	}
	editorID := ids[0]
	if want := "sftp-viewer" + gui.IDSep + "sftp-viewer-editor-1"; editorID != want {
		t.Fatalf("editor effective id = %q, want %q", editorID, want)
	}
	beforeVersion := buf.Version()
	beforeLines := buf.LineCount()
	if err := w.TestType(editorID, "should not be inserted"); err != nil {
		t.Fatalf("type into read-only editor: %v", err)
	}
	if err := w.TestKey(editorID, gui.KeyBackspace, 0); err != nil {
		t.Fatalf("backspace in read-only editor: %v", err)
	}
	if buf.Version() != beforeVersion || buf.LineCount() != beforeLines {
		t.Fatal("read-only editor mutated the buffer")
	}

	if err := w.TestKey(editorID, gui.KeyPageDown, 0); err != nil {
		t.Fatalf("pagedown in editor: %v", err)
	}
	line, _, ok := edit.CursorPos(w, "sftp-viewer-editor-1")
	if !ok || line == 0 {
		t.Fatalf("pagedown did not scroll editor: line=%d ok=%v", line, ok)
	}

	if err := w.TestKey(editorID, gui.KeyEscape, 0); err != nil {
		t.Fatalf("escape in editor: %v", err)
	}
	if st.SFTPViewer != nil {
		t.Fatal("Escape did not close the viewer modal")
	}

	st.SFTPViewer = &app.SFTPViewerState{
		SessionID: "s1",
		Path:      "/srv/app/main.go",
		Name:      "main.go",
		EditorID:  "sftp-viewer-editor-2",
		Buffer:    buf,
	}
	root = w.TestRender(view)
	closeIDs := w.ResolveID("tipbtn-sftp-viewer-close")
	if len(closeIDs) == 0 {
		t.Fatal("close button effective id missing")
	}
	closeLy, ok := root.FindByID(closeIDs[0])
	if !ok {
		t.Fatalf("close button layout %q missing", closeIDs[0])
	}
	cx := closeLy.Shape.X + closeLy.Shape.Width/2
	cy := closeLy.Shape.Y + closeLy.Shape.Height/2
	w.EventFn(&gui.Event{Type: gui.EventMouseDown, MouseButton: gui.MouseLeft, MouseX: cx, MouseY: cy})
	w.EventFn(&gui.Event{Type: gui.EventMouseUp, MouseButton: gui.MouseLeft, MouseX: cx, MouseY: cy})
	if st.SFTPViewer != nil {
		t.Fatal("close button did not close the viewer modal")
	}
}

func TestViewerModalLoadingEscapeCloses(t *testing.T) {
	st := &app.State{SFTPViewer: &app.SFTPViewerState{
		SessionID: "s1",
		Path:      "/srv/t.txt",
		Name:      "t.txt",
		Loading:   true,
		EditorID:  "sftp-viewer-editor-1",
	}}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 800, Height: 600, State: st})
	w.SetSvgParser(svg.New())
	ctrl := &app.Controller{}
	w.OnEvent = func(e *gui.Event, win *gui.Window) {
		ctrl.HandleViewerEvent(win, e, st)
	}
	view := func(win *gui.Window) gui.View {
		if v := ViewerModal(win, ctrl, st); v != nil {
			return v
		}
		return gui.Column(gui.ContainerCfg{Sizing: gui.FillFill})
	}
	w.TestRender(view)
	ids := w.ResolveID("sftp-viewer")
	if len(ids) == 0 {
		t.Fatal("viewer modal id missing")
	}
	if err := w.TestFocus(ids[0]); err != nil {
		t.Fatalf("focus viewer modal: %v", err)
	}
	if err := w.TestKey(ids[0], gui.KeyEscape, 0); err != nil {
		t.Fatalf("escape in loading viewer: %v", err)
	}
	if st.SFTPViewer != nil {
		t.Fatal("Escape did not close the loading viewer modal")
	}
}

func TestViewerModalBlocksUnderlyingPointer(t *testing.T) {
	st := &app.State{SFTPViewer: &app.SFTPViewerState{
		SessionID: "s1",
		Path:      "/srv/t.txt",
		Name:      "t.txt",
		Loading:   true,
		EditorID:  "sftp-viewer-editor-1",
	}}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 1280, Height: 800, State: st})
	w.SetSvgParser(svg.New())
	ctrl := &app.Controller{}
	clicks, wheels, hovers := 0, 0, 0
	under := gui.Column(gui.ContainerCfg{
		ID:     "under",
		Sizing: gui.FillFill,
		OnAnyClick: func(ctx gui.EventCtx) {
			clicks++
			ctx.Consume()
		},
		OnMouseScroll: func(ctx gui.EventCtx) {
			wheels++
			ctx.Consume()
		},
		OnHover: func(gui.EventCtx) {
			hovers++
		},
	})
	view := func(win *gui.Window) gui.View {
		modal := ViewerModal(win, ctrl, st)
		return gui.Stack(gui.ContainerCfg{
			Sizing:  gui.FillFill,
			Content: []gui.View{under, modal},
		})
	}
	w.TestRender(view)

	w.EventFn(&gui.Event{Type: gui.EventMouseMove, MouseX: 10, MouseY: 10})
	w.EventFn(&gui.Event{Type: gui.EventMouseDown, MouseButton: gui.MouseLeft, MouseX: 10, MouseY: 10})
	w.EventFn(&gui.Event{Type: gui.EventMouseUp, MouseButton: gui.MouseLeft, MouseX: 10, MouseY: 10})
	w.EventFn(&gui.Event{Type: gui.EventMouseScroll, MouseX: 10, MouseY: 10, ScrollY: 3})
	w.TestRender(view)
	if clicks != 0 {
		t.Fatalf("click penetrated to underlying layer: %d", clicks)
	}
	if wheels != 0 {
		t.Fatalf("wheel penetrated to underlying layer: %d", wheels)
	}
	if hovers != 0 {
		t.Fatalf("hover penetrated to underlying layer: %d", hovers)
	}
	if st.SFTPViewer == nil {
		t.Fatal("clicking the scrim should not close the viewer")
	}
}

func TestViewerScrimBlocksUnderlyingHoverStyle(t *testing.T) {
	st := &app.State{SFTPViewer: &app.SFTPViewerState{
		SessionID: "s1",
		Path:      "/srv/t.txt",
		Name:      "t.txt",
		Loading:   true,
		EditorID:  "sftp-viewer-editor-1",
	}}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 300, State: st})
	w.SetSvgParser(svg.New())
	ctrl := &app.Controller{}
	under := gui.Column(gui.ContainerCfg{
		ID:     "under",
		Sizing: gui.FillFill,
		Color:  gui.RGB(0, 0, 255),
		Hover:  gui.HoverStyle{Color: gui.RGB(255, 0, 0)},
	})
	view := func(win *gui.Window) gui.View {
		modal := ViewerModal(win, ctrl, st)
		return gui.Stack(gui.ContainerCfg{
			Sizing:  gui.FillFill,
			Content: []gui.View{under, modal},
		})
	}
	w.TestRender(view)
	w.EventFn(&gui.Event{Type: gui.EventMouseMove, MouseX: 5, MouseY: 5})
	w.TestRender(view)
	img, err := soft.RenderToImage(w, 1)
	if err != nil {
		t.Fatal(err)
	}
	px := img.RGBAAt(5, 5)
	if px.R > px.B {
		t.Fatalf("underlying hover color leaked through scrim: %v", px)
	}
}

func mustLayoutByLeaf(t *testing.T, w *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
	t.Helper()
	ids := w.ResolveID(leaf)
	if len(ids) == 0 {
		t.Fatalf("ResolveID(%q) empty", leaf)
	}
	ly, ok := root.FindByID(ids[0])
	if !ok {
		t.Fatalf("layout %q not found", ids[0])
	}
	return ly
}

func assertNear(t *testing.T, name string, got, want float32) {
	t.Helper()
	diff := got - want
	if diff < 0 {
		diff = -diff
	}
	if diff > 1 {
		t.Fatalf("%s = %.2f, want %.2f", name, got, want)
	}
}
