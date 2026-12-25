package settings

import (
	"sync"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/chrome"
)

var (
	mu          sync.Mutex
	settingsWin *gui.Window
	opening     bool
)

// Open shows the settings window; creates one if needed (singleton).
func Open(d *Deps) {
	mu.Lock()
	if settingsWin != nil {
		w := settingsWin
		mu.Unlock()
		w.Show()
		return
	}
	if opening {
		mu.Unlock()
		return
	}
	opening = true
	mu.Unlock()

	deps := d
	frameless := deps.Store.Config.General.Frameless
	var stopMCPWatch func()
	d.App.OpenWindow(gui.WindowCfg{
		Title:       i18n.T("header.settings"),
		Width:       960,
		Height:      720,
		IconPNG:     d.IconPNG,
		State:       &State{Frameless: frameless},
		Decorations: chrome.Decoration(frameless),
		OnInit: func(w *gui.Window) {
			chrome.Center(w)
			mu.Lock()
			settingsWin = w
			opening = false
			mu.Unlock()
			st := gui.State[State](w)
			st.ensureLoaded(deps)
			if deps.Agent != nil {
				stopMCPWatch = deps.Agent.AddMCPChangeListener(func() {
					w.QueueCommand(func(win *gui.Window) { syncMCPRuntime(win, deps) })
				})
			}
			syncMCPRuntime(w, deps)
			w.SetView(func(win *gui.Window) gui.View {
				return Root(win, deps)
			})
			w.OnEvent = func(e *gui.Event, win *gui.Window) {
				handleKeybindCapture(e, win, deps)
			}
		},
		OnCloseRequest: func(w *gui.Window) {
			if stopMCPWatch != nil {
				stopMCPWatch()
				stopMCPWatch = nil
			}
			mu.Lock()
			if settingsWin == w {
				settingsWin = nil
			}
			opening = false
			mu.Unlock()
			w.Close()
		},
	})
}

// syncMCPRuntime mirrors the saved enable switch and live listener state
// into the settings window after a rail toggle or background start.
func syncMCPRuntime(w *gui.Window, d *Deps) {
	if w == nil || d == nil {
		return
	}
	st := gui.State[State](w)
	if d.Store != nil && d.Store.Config != nil {
		st.AI.MCPServer.Enabled = d.Store.Config.AI.MCPServer.Enabled
	}
	if d.Agent != nil {
		st.MCPStatus = d.Agent.MCPServerStatus()
	}
	w.InvalidateLayout()
}

func refreshTitle(w *gui.Window) {
	w.SetTitle(i18n.T("header.settings"))
}
