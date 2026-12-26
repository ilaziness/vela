package settings

import (
	"strconv"
	"strings"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/secret"
	"github.com/ilaziness/vela/internal/vaultcheck"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/fonts"
	"github.com/ilaziness/vela/ui/vaultprompt"
)

func panelGeneral(d *Deps, st *State) gui.View {
	theme := fonts.CanonicalThemeName(st.General.Theme)
	lang := strings.TrimSpace(st.General.Language)
	if lang == "" {
		lang = i18n.Language()
	}
	langOpts := []gui.SelectOption{
		{Label: i18n.T("settings.language.en"), Value: i18n.LangEn},
		{Label: i18n.T("settings.language.zh-CN"), Value: i18n.LangZhCN},
		{Label: i18n.T("settings.language.zh-TW"), Value: i18n.LangZhTW},
	}
	fontSize := ""
	if st.General.FontSize > 0 {
		fontSize = strconv.Itoa(st.General.FontSize)
	}
	idleMinutes := ""
	if st.General.IdleLockMinutes > 0 {
		idleMinutes = strconv.Itoa(st.General.IdleLockMinutes)
	}

	rows := []gui.View{
		gui.Select(gui.SelectCfg{
			ID:       "settings-theme",
			Label:    i18n.T("settings.general.theme"),
			Selected: []string{theme},
			Items:    gui.ThemeRegisteredNames(),
			Sizing:   gui.FillFit,
			OnSelect: func(vals []string, ctx gui.EventCtx) {
				ctx.Consume()
				if len(vals) > 0 {
					gui.State[State](ctx.Window).General.Theme = vals[0]
				}
			},
		}),
		gui.Select(gui.SelectCfg{
			ID:       "settings-lang",
			Label:    i18n.T("settings.general.language"),
			Selected: []string{lang},
			Options:  langOpts,
			Sizing:   gui.FillFit,
			OnSelect: func(vals []string, ctx gui.EventCtx) {
				ctx.Consume()
				if len(vals) > 0 {
					gui.State[State](ctx.Window).General.Language = vals[0]
				}
			},
		}),
		formRow("settings-font", i18n.T("settings.general.font"), st.General.Font,
			i18n.T("settings.general.font_placeholder"), false, func(v string) {
				st.General.Font = v
			}),
		formRow("settings-font-size", i18n.T("settings.general.font_size"), fontSize,
			i18n.T("settings.general.font_size_placeholder"), false, func(v string) {
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err == nil {
					st.General.FontSize = n
				}
			}),
		pathBrowseRow(
			"settings-userdata",
			i18n.T("settings.general.user_data_dir"),
			st.General.UserDataDir,
			i18n.T("settings.general.user_data_dir_placeholder"),
			i18n.T("dialog.select_dir"),
			func(ctx gui.EventCtx) {
				ctx.Consume()
				start := gui.State[State](ctx.Window).General.UserDataDir
				if start == "" {
					start = d.Store.LastDialogDir()
				}
				ctx.Window.InWindowFolderDialog(gui.NativeFolderDialogCfg{
					Title:    i18n.T("settings.general.user_data_dir"),
					StartDir: start,
					OnDone: func(res gui.NativeDialogResult, win *gui.Window) {
						if res.Status != gui.DialogOK || len(res.Paths) == 0 {
							return
						}
						d.Store.RememberDialogPath(res.Paths[0].Path)
						gui.State[State](win).General.UserDataDir = res.Paths[0].Path
					},
				})
			},
		),
		switchRow("settings-idle-lock", i18n.T("settings.general.idle_lock"), st.General.IdleLock, func(gui.EventCtx) {
			st.General.IdleLock = !st.General.IdleLock
			if st.General.IdleLock && st.General.IdleLockMinutes == 0 {
				st.General.IdleLockMinutes = config.DefaultIdleLockMinutes
			}
		}),
	}
	if st.General.IdleLock {
		rows = append(rows, formRow("settings-idle-lock-minutes",
			i18n.T("settings.general.idle_lock_minutes"), idleMinutes,
			i18n.T("settings.general.idle_lock_minutes_placeholder"), false, func(v string) {
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err == nil {
					st.General.IdleLockMinutes = n
				}
			}))
	}
	rows = append(rows,
		switchRow("settings-frameless", i18n.T("settings.general.frameless"), st.General.Frameless, func(gui.EventCtx) {
			st.General.Frameless = !st.General.Frameless
		}),
		switchRow("settings-auto-check-update", i18n.T("settings.general.auto_check_update"), st.General.AutoCheckUpdate, func(gui.EventCtx) {
			st.General.AutoCheckUpdate = !st.General.AutoCheckUpdate
		}),
		saveBtn("settings-general-save", i18n.T("common.save"), st.Busy, func(ctx gui.EventCtx) {
			ctx.Consume()
			saveGeneral(ctx.Window, d)
		}),
	)
	return panelScrollColumn(navGeneral, i18n.T("settings.general.title"), rows)
}

func saveGeneral(w *gui.Window, d *Deps) {
	st := gui.State[State](w)
	g := st.General
	if strings.TrimSpace(g.UserDataDir) == "" {
		w.Toast(gui.ToastCfg{Body: i18n.T("settings.general.user_data_dir_required"), Severity: gui.ToastError})
		return
	}
	// Validate before Normalize: it would clamp FontSize and hide the toast.
	if g.FontSize < 8 || g.FontSize > 72 {
		w.Toast(gui.ToastCfg{Body: i18n.T("settings.general.font_size_range"), Severity: gui.ToastError})
		return
	}
	if g.IdleLock && !config.IdleLockTimeoutOK(g.IdleLockMinutes) {
		w.Toast(gui.ToastCfg{Body: i18n.T("settings.general.idle_lock_minutes_range"), Severity: gui.ToastError})
		return
	}
	g.Normalize()
	g.Theme = fonts.CanonicalThemeName(g.Theme)
	if g.IdleLock {
		ensureIdleLockPassword(w, d, g)
		return
	}
	commitGeneral(w, d, g)
}

// ensureIdleLockPassword makes sure a vault verifier exists before enabling
// idle lock. Existing verifier → save immediately; in-memory vault password →
// EnsureVerifier; otherwise prompt once.
func ensureIdleLockPassword(w *gui.Window, d *Deps, draft config.GeneralConfig) {
	ct, err := secret.LoadVerifierCiphertext(d.Store.UserDataDir())
	if err != nil {
		toastErr(w, err)
		return
	}
	if ct != "" {
		commitGeneral(w, d, draft)
		return
	}
	if pw, err := d.Vault.Get(); err == nil {
		if err := secret.EnsureVerifier(d.Store.UserDataDir(), pw); err != nil {
			toastErr(w, err)
			return
		}
		commitGeneral(w, d, draft)
		return
	}
	cfg := vaultprompt.UnlockCfg{
		Vault:       d.Vault,
		UserDataDir: d.Store.UserDataDir(),
		Reason:      i18n.T("settings.general.idle_lock_password_required"),
		OnUnlocked: func(win *gui.Window) {
			commitGeneral(win, d, draft)
		},
		OnFail: func(win *gui.Window, err error) {
			toastErr(win, err)
		},
	}
	if vaultcheck.HasEncryptedSecrets(d.Store, d.DB) {
		cfg.Probe = func(pw string) bool {
			return vaultcheck.ProbePassword(d.Store, d.DB, pw)
		}
	}
	vaultprompt.Unlock(w, cfg)
}

func commitGeneral(w *gui.Window, d *Deps, draft config.GeneralConfig) {
	st := gui.State[State](w)
	st.Busy = true
	wasFrameless := d.Store.Config.General.Frameless
	go func() {
		err := persistGeneral(d, draft)
		w.QueueCommand(func(win *gui.Window) {
			s := gui.State[State](win)
			s.Busy = false
			if err != nil {
				toastErr(win, err)
				return
			}
			s.General = draft
			i18n.SetLanguage(draft.Language)
			app.ApplyGUILocale()
			if d.OnLanguageChanged != nil {
				d.OnLanguageChanged(draft.Language)
			}
			fonts.Apply(d.Store.Config)
			if d.Ctrl != nil {
				d.Ctrl.SyncIdleLock()
			}
			refreshTitle(win)
			toastOK(win, i18n.T("settings.general.save_success"))
			if draft.Frameless != wasFrameless {
				// Decorations is fixed at window creation, so the
				// new frame style applies on next launch.
				win.Dialog(gui.DialogCfg{
					DialogType: gui.DialogMessage,
					Title:      i18n.T("settings.sync.restart_title"),
					Body:       i18n.T("dialog.frameless_restart"),
				})
			}
		})
	}()
}

func persistGeneral(d *Deps, draft config.GeneralConfig) error {
	if err := d.Store.ApplyUserDataDir(draft.UserDataDir); err != nil {
		return err
	}
	d.Store.Config.General = draft
	return d.Store.Save()
}
