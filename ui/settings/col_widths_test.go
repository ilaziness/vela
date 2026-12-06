package settings

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/ssh"
)

func TestKnownHostsKeyNaturalNoEllipsisGap(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	keyData := strings.Repeat("A", 104)
	full := "ecdsa-sha2-nistp256 " + keyData
	st := &State{
		loaded: true,
		KnownHosts: []ssh.KnownHostEntry{{
			Host:        "172.20.10.13:22",
			KeyType:     "ecdsa-sha2-nistp256",
			Fingerprint: "SHA256:zP1AxqSgoSoAETKEvFZnVKTK00sWqKLrHh9soZa9k5c",
			KeyData:     keyData,
		}},
	}
	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  1400,
		Height: 600,
		State:  st,
		OnInit: func(w *gui.Window) {
			w.SetView(func(w *gui.Window) gui.View {
				return panelKnownHosts(w, &Deps{}, gui.State[State](w))
			})
		},
	})
	png := filepath.Join(t.TempDir(), "known-hosts.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	tableIDs := win.ResolveID("settings-known-hosts-table")
	if len(tableIDs) == 0 {
		t.Fatal("table id missing")
	}
	body, ok := root.FindByID(gui.ScopeID(tableIDs[0], "scroll"))
	if !ok || body == nil || len(body.Children) == 0 {
		t.Fatal("table body missing")
	}
	var cells []*gui.Layout
	for i := range body.Children[0].Children {
		c := &body.Children[0].Children[i]
		if c.Shape != nil && c.Shape.A11YRole == gui.AccessRoleGridCell {
			cells = append(cells, c)
		}
	}
	if len(cells) < 5 {
		t.Fatalf("cells=%d, want 5", len(cells))
	}
	keyCell, actCell := cells[3], cells[4]
	t.Logf("key x=%.1f w=%.1f act x=%.1f w=%.1f fullLen=%d",
		keyCell.Shape.X, keyCell.Shape.Width, actCell.Shape.X, actCell.Shape.Width, len([]rune(full)))

	gap := actCell.Shape.X - (keyCell.Shape.X + keyCell.Shape.Width)
	if gap > 2 {
		t.Fatalf("gap between key and actions=%.1f, want ~0", gap)
	}
	if keyCell.Shape.Width < 500 {
		t.Fatalf("key cell width=%.1f looks truncated for a full ECDSA line", keyCell.Shape.Width)
	}
}
