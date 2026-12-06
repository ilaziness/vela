package settings

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/layout"
)

const (
	knownHostsActW float32 = 72
	// Cap displayed authorized_keys length; ECDSA/Ed25519 fit fully,
	// longer RSA lines truncate (full blob is still in known_hosts file).
	knownHostsKeyMaxRunes = 400
)

func panelKnownHosts(w *gui.Window, d *Deps, st *State) gui.View {
	th := gui.CurrentTheme()
	rows := []gui.TableRowCfg{
		gui.TR([]gui.TableCellCfg{
			thNatural(i18n.T("settings.known_hosts.col_host")),
			thNatural(i18n.T("settings.known_hosts.col_type")),
			thNatural(i18n.T("settings.known_hosts.col_fingerprint")),
			thNatural(i18n.T("settings.known_hosts.col_key")),
			thW(i18n.T("settings.known_hosts.col_actions"), knownHostsActW),
		}),
	}
	if len(st.KnownHosts) == 0 {
		rows = append(rows, gui.TR([]gui.TableCellCfg{
			tdNatural(i18n.T("settings.known_hosts.empty"), 0),
			tdNatural("", 0),
			tdNatural("", 0),
			tdNatural("", 0),
			tdW("", knownHostsActW),
		}))
	}
	for i := range st.KnownHosts {
		e := st.KnownHosts[i]
		host, keyType := e.Host, e.KeyType
		rows = append(rows, gui.TR([]gui.TableCellCfg{
			tdNatural(e.Host, 0),
			tdNatural(e.KeyType, 0),
			tdNatural(e.Fingerprint, 0),
			tdNatural(e.KeyType+" "+e.KeyData, knownHostsKeyMaxRunes),
			actionCellW(gui.Button(gui.ButtonCfg{
				ID:      "settings-kh-del-" + host + "-" + keyType,
				Variant: gui.ButtonGhost,
				Label:   i18n.T("common.delete"),
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					deleteKnownHost(ctx.Window, d, host, keyType)
				},
			}), knownHostsActW),
		}))
	}

	hintRow := gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing: gui.FillFit,
		VAlign: gui.VAlignMiddle,
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      i18n.T("settings.known_hosts.hint"),
				TextStyle: th.TextStyleSecondary,
				Sizing:    gui.FillFit,
			}),
			gui.Button(gui.ButtonCfg{
				ID:       "settings-kh-clear-all",
				Variant:  gui.ButtonGhost,
				Label:    i18n.T("settings.known_hosts.clear_all"),
				Disabled: len(st.KnownHosts) == 0,
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					clearKnownHosts(ctx.Window, d)
				},
			}),
		},
	}))

	return panelColumn(i18n.T("settings.known_hosts.title"), []gui.View{
		hintRow,
		settingsTable("settings-known-hosts-table", rows),
	})
}

func clearKnownHosts(w *gui.Window, d *Deps) {
	dangerConfirmDialog(w,
		i18n.T("settings.known_hosts.clear_all_title"),
		i18n.T("settings.known_hosts.clear_all_body"),
		"",
		func(win *gui.Window) { confirmClearKnownHosts(win, d) })
}

func confirmClearKnownHosts(w *gui.Window, d *Deps) {
	go func() {
		err := d.SSH.ClearKnownHosts()
		w.QueueCommand(func(w2 *gui.Window) {
			if err != nil {
				toastErr(w2, err)
				return
			}
			refreshLists(gui.State[State](w2), d)
			toastOK(w2, i18n.T("settings.known_hosts.cleared"))
		})
	}()
}

func deleteKnownHost(w *gui.Window, d *Deps, host, keyType string) {
	dangerConfirmDialog(w,
		i18n.T("settings.known_hosts.delete_title"),
		i18n.T("settings.known_hosts.delete_body"),
		host+" ("+keyType+")",
		func(win *gui.Window) { confirmDeleteKnownHost(win, d, host, keyType) })
}

func confirmDeleteKnownHost(w *gui.Window, d *Deps, host, keyType string) {
	go func() {
		err := d.SSH.DeleteKnownHost(host, keyType)
		w.QueueCommand(func(w2 *gui.Window) {
			if err != nil {
				toastErr(w2, err)
				return
			}
			refreshLists(gui.State[State](w2), d)
			toastOK(w2, i18n.T("settings.known_hosts.deleted"))
		})
	}()
}
