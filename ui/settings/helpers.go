package settings

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/secret"
	"github.com/ilaziness/vela/internal/usererr"
	"github.com/ilaziness/vela/internal/vaultcheck"
	"github.com/ilaziness/vela/ui/errtext"
	"github.com/ilaziness/vela/ui/layout"
	"github.com/ilaziness/vela/ui/vaultprompt"
)

func formRow(id, label, text, placeholder string, password bool, onChange func(string)) gui.View {
	return gui.Input(gui.InputCfg{
		ID:          id,
		Label:       label,
		Text:        text,
		Placeholder: placeholder,
		IsPassword:  password,
		Sizing:      gui.FillFit,
		OnTextChanged: func(v string, ctx gui.EventCtx) {
			onChange(v)
			ctx.Consume()
		},
	})
}

// secretPlaceholder shows a mask when a value is already stored encrypted
// and the draft plaintext is empty.
func secretPlaceholder(plain, encrypted, fallback string) string {
	if strings.TrimSpace(plain) == "" && strings.TrimSpace(encrypted) != "" {
		return "••••••••"
	}
	return fallback
}

// formRowHelp is formRow plus a secondary helper line under the field.
func formRowHelp(id, label, text, placeholder, help string, password bool, onChange func(string)) gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingTight,
		HAlign:  gui.HAlignStart,
		Content: []gui.View{
			formRow(id, label, text, placeholder, password, onChange),
			gui.Label(help, gui.CurrentTheme().TextStyleSecondary),
		},
	}))
}

// actionsRight right-aligns one or more action buttons (test + save, etc.).
func actionsRight(btns ...gui.View) gui.View {
	return gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		HAlign:  gui.HAlignEnd,
		Content: btns,
	}))
}

// saveBtn right-aligns the primary action.
func saveBtn(id, label string, busy bool, onClick func(gui.EventCtx)) gui.View {
	return actionsRight(gui.Button(gui.ButtonCfg{
		ID:       id,
		Variant:  gui.ButtonPrimary,
		Label:    label,
		Disabled: busy,
		OnClick:  onClick,
	}))
}

// dangerConfirmDialog is the shared delete-confirmation dialog: wrapping
// body text, an optional detail line (e.g. the item name), and
// cancel/delete buttons with the delete action in danger red.
// Dialogs are modal, so the fixed button IDs never coexist.
func dangerConfirmDialog(w *gui.Window, title, body, detail string, onDelete func(*gui.Window)) {
	th := gui.CurrentTheme()
	w.Dialog(gui.DialogCfg{
		DialogType: gui.DialogCustom,
		Title:      title,
		MinWidth:   gui.SomeF(360),
		MaxWidth:   gui.SomeF(560),
		CustomView: func(*gui.Window) gui.View {
			content := []gui.View{
				gui.Text(gui.TextCfg{
					Text:      body,
					TextStyle: th.TextStyleBody,
					Mode:      gui.TextModeWrap,
					Sizing:    gui.FillFit,
				}),
			}
			if detail != "" {
				content = append(content, gui.Text(gui.TextCfg{
					Text:      detail,
					TextStyle: th.TextStyleSecondary,
					Mode:      gui.TextModeWrap,
					Sizing:    gui.FillFit,
				}))
			}
			content = append(content, gui.Row(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingMedium,
				HAlign:  gui.HAlignEnd,
				Content: []gui.View{
					gui.Button(gui.ButtonCfg{
						ID:      "danger-confirm-cancel",
						Variant: gui.ButtonSecondary,
						Label:   i18n.T("common.cancel"),
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							ctx.Window.DialogDismiss()
						},
					}),
					gui.Button(gui.ButtonCfg{
						ID:      "danger-confirm-ok",
						Variant: gui.ButtonDanger,
						Label:   i18n.T("common.delete"),
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							ctx.Window.DialogDismiss()
							onDelete(ctx.Window)
						},
					}),
				},
			})))
			return gui.Column(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingMedium,
				Content: content,
			}))
		},
	})
}

// pathBrowseRow is a labelled read-only path + browse button on one baseline.
// Input must not carry Label here: labelled Input is a column, so a sibling
// button would sit beside the label instead of the field.
func pathBrowseRow(id, label, path, placeholder, browseLabel string, onBrowse func(gui.EventCtx)) gui.View {
	th := gui.CurrentTheme()
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		HAlign:  gui.HAlignStart,
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      label,
				TextStyle: th.TextStyleLabel,
			}),
			gui.Row(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingSmall,
				VAlign:  gui.VAlignMiddle,
				Content: []gui.View{
					gui.Input(gui.InputCfg{
						ID:          id,
						Text:        path,
						Placeholder: placeholder,
						ReadOnly:    true,
						Sizing:      gui.FillFit,
					}),
					gui.Button(gui.ButtonCfg{
						ID:      id + "-browse",
						Variant: gui.ButtonSecondary,
						Label:   browseLabel,
						OnClick: onBrowse,
					}),
				},
			})),
		},
	}))
}

func formatFileSize(bytes int64) string {
	if bytes <= 0 {
		return "0 B"
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"KB", "MB", "GB", "TB"}
	if exp >= len(units) {
		exp = len(units) - 1
	}
	return fmt.Sprintf("%.2f %s", float64(bytes)/float64(div), units[exp])
}

func formatDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func toastOK(w *gui.Window, body string) {
	w.Toast(gui.ToastCfg{Body: body, Severity: gui.ToastSuccess, Duration: 2 * time.Second})
}

func toastErr(w *gui.Window, err error) {
	w.Toast(gui.ToastCfg{Body: errtext.Text(err), Severity: gui.ToastError, Duration: 4 * time.Second})
}

func toastInfo(w *gui.Window, body string) {
	w.Toast(gui.ToastCfg{Body: body, Severity: gui.ToastInfo, Duration: 3 * time.Second})
}

func panelColumn(title string, body []gui.View) gui.View {
	th := gui.CurrentTheme()
	content := []gui.View{
		gui.Text(gui.TextCfg{Text: title, TextStyle: th.TextStyleTitle}),
	}
	content = append(content, body...)
	// Extra bottom pad so a FillFill table stops short of the window
	// edge; overflow then scrolls inside the table, not the page.
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Spacing: gui.SpacingMedium,
		Padding: gui.NewPadding(gui.PadMedium, gui.PadMedium, gui.PadLarge, gui.PadMedium),
		HAlign:  gui.HAlignStart,
		VAlign:  gui.VAlignTop,
		Content: content,
	}))
}

// panelScrollColumn is panelColumn for form-only panels: the whole panel
// scrolls vertically so content taller than the window stays reachable.
// Table panels keep panelColumn and let the table body scroll internally.
func panelScrollColumn(id, title string, body []gui.View) gui.View {
	th := gui.CurrentTheme()
	content := []gui.View{
		gui.Text(gui.TextCfg{Text: title, TextStyle: th.TextStyleTitle}),
	}
	content = append(content, body...)
	// Reserve a right gutter so the overlay scrollbar does not cover fields.
	gutter := th.ScrollbarStyle.GapEdge + th.ScrollbarStyle.Size
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:         "settings-scroll-" + id,
		Sizing:     gui.FillFill,
		Scrollable: true,
		ScrollMode: gui.ScrollVerticalOnly,
		Spacing:    gui.SpacingMedium,
		Padding:    gui.NewPadding(gui.PadMedium, gui.PadMedium+gutter, gui.PadLarge, gui.PadMedium),
		HAlign:     gui.HAlignStart,
		VAlign:     gui.VAlignTop,
		Content:    content,
	}))
}

// withVault runs fn once the process vault has a password.
// If locked, shows the shared window-modal unlock dialog (see vaultprompt).
func withVault(w *gui.Window, d *Deps, reason string, fn func()) {
	cfg := vaultprompt.UnlockCfg{
		Vault:       d.Vault,
		UserDataDir: d.Store.UserDataDir(),
		Reason:      reason,
		OnUnlocked: func(*gui.Window) {
			fn()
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

func encryptOrKeep(d *Deps, plain, incomingEnc, previousEnc string) (string, error) {
	plain = strings.TrimSpace(plain)
	if plain != "" {
		pw, err := d.Vault.Get()
		if err != nil {
			return "", usererr.Coded("error.password_not_entered", "Password not entered")
		}
		enc, err := secret.Encrypt(pw, plain)
		if err != nil {
			return "", err
		}
		_ = secret.EnsureVerifier(d.Store.UserDataDir(), pw)
		return enc, nil
	}
	if strings.TrimSpace(incomingEnc) != "" {
		return strings.TrimSpace(incomingEnc), nil
	}
	return strings.TrimSpace(previousEnc), nil
}

func switchRow(id, label string, on bool, toggle func(gui.EventCtx)) gui.View {
	return gui.Switch(gui.SwitchCfg{
		ID:       id,
		Label:    label,
		Selected: on,
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			toggle(ctx)
		},
	})
}

// switchListRow is a list-row toggle: only the switch pill is clickable,
// the label text is plain display. extra views sit between them.
func switchListRow(id, label string, on bool, toggle func(gui.EventCtx), extra ...gui.View) gui.View {
	th := gui.CurrentTheme()
	content := make([]gui.View, 0, len(extra)+2)
	content = append(content, gui.Switch(gui.SwitchCfg{
		ID:       id,
		Selected: on,
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			toggle(ctx)
		},
		A11YCfg: gui.A11YCfg{A11YLabel: label},
	}))
	content = append(content, extra...)
	content = append(content, gui.Text(gui.TextCfg{
		Text:      label,
		TextStyle: th.TextStyleBody,
		Sizing:    gui.FillFit,
	}))
	return gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		VAlign:  gui.VAlignMiddle,
		Content: content,
	}))
}

// settingsNavWidth is the settings left-nav column width (nav.go).
const settingsNavWidth float32 = 180

// tableCharPx approximates body glyph width for Value probes and
// ellipsis. Table measures cell.Value only — Content is ignored.
const tableCharPx float32 = 8

// settingsTableInnerWidth is the width available for table columns
// inside the settings content pane (window − nav − rule − pad −
// table scrollbar gutter).
func settingsTableInnerWidth(w *gui.Window) float32 {
	ww, _ := w.WindowSize()
	if ww < 1 {
		ww = 960
	}
	// panelColumn: PadMedium left/right (bottom is PadLarge, irrelevant here).
	pad := float32(gui.PadMedium) * 2
	sb := gui.DefaultScrollbarStyle.Size + float32(gui.PadXSmall)
	inner := float32(ww) - settingsNavWidth - 1 - pad - sb
	if inner < 320 {
		return 320
	}
	return inner
}

// resolveColWidths starts from per-column minimums. When the pane is
// narrower than the mins sum, columns shrink proportionally so the
// table still fills the width. Leftover width is shared by the flexIdxs
// columns proportionally to their minimums (long-content columns like
// key data get more than short ones). gui.Table has no flex columns.
func resolveColWidths(w *gui.Window, mins []float32, flexIdxs ...int) []float32 {
	out := append([]float32(nil), mins...)
	var sum float32
	for _, m := range out {
		sum += m
	}
	if sum <= 0 {
		return out
	}
	// gui.Table adds CellPadding (theme PaddingTwoFive = 10px) to every
	// column on top of the Value probe — subtract it per column or the
	// table overflows the pane on the right.
	avail := settingsTableInnerWidth(w) -
		float32(len(mins))*gui.PaddingTwoFive.Width()
	switch {
	case avail < sum:
		scale := avail / sum
		for i := range out {
			out[i] *= scale
		}
	default:
		// Leftover width is shared by flex columns proportionally to
		// their minimums (long-content columns get more than short ones).
		var flexSum float32
		for _, idx := range flexIdxs {
			if idx >= 0 && idx < len(out) {
				flexSum += out[idx]
			}
		}
		if flexSum <= 0 {
			break
		}
		leftover := avail - sum
		for _, idx := range flexIdxs {
			if idx >= 0 && idx < len(out) {
				out[idx] += leftover * out[idx] / flexSum
			}
		}
	}
	return out
}

// widthProbe is what gui.Table measures for column width. Cells that
// render via Content still need a Value probe (action buttons, etc.).
func widthProbe(px float32) string {
	n := int(px / tableCharPx)
	if n < 2 {
		n = 2
	}
	return strings.Repeat("0", n)
}

func truncChars(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func maxCharsFor(width float32) int {
	n := int(width / tableCharPx)
	if n < 4 {
		return 4
	}
	return n
}

// cellVCenter vertically centers cell Content. go-gui table cells are
// top-aligned Columns with no VAlign knob; wrapping FillFill+Middle
// keeps labels aligned with taller action buttons in the same row.
func cellVCenter(content gui.View) gui.View {
	return gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		VAlign:  gui.VAlignMiddle,
		Content: []gui.View{content},
	}))
}

func thW(label string, width float32) gui.TableCellCfg {
	th := gui.CurrentTheme()
	return gui.TableCellCfg{
		Value:    widthProbe(width),
		HeadCell: true,
		Content: cellVCenter(gui.Text(gui.TextCfg{
			Text:      label,
			TextStyle: th.TextStyleBody.Bold(),
		})),
	}
}

// thNatural sizes the header from its label; data cells that use
// tdNatural set the real column width via measured Value text.
func thNatural(label string) gui.TableCellCfg {
	th := gui.CurrentTheme()
	return gui.TableCellCfg{
		Value:    label,
		HeadCell: true,
		Content: cellVCenter(gui.Text(gui.TextCfg{
			Text:      label,
			TextStyle: th.TextStyleBody.Bold(),
		})),
	}
}

func tdW(value string, width float32) gui.TableCellCfg {
	th := gui.CurrentTheme()
	return gui.TableCellCfg{
		Value: widthProbe(width),
		Content: cellVCenter(gui.Text(gui.TextCfg{
			Text:      truncChars(value, maxCharsFor(width)),
			TextStyle: th.TextStyleBody,
		})),
	}
}

// tdNatural sizes the column from the cell text itself (no widthProbe /
// truncChars mismatch). maxRunes > 0 caps pathological RSA lines.
func tdNatural(value string, maxRunes int) gui.TableCellCfg {
	th := gui.CurrentTheme()
	display := value
	if maxRunes > 0 {
		display = truncChars(value, maxRunes)
	}
	return gui.TableCellCfg{
		Value: display,
		Content: cellVCenter(gui.Text(gui.TextCfg{
			Text:      display,
			TextStyle: th.TextStyleBody,
		})),
	}
}

func actionCellW(content gui.View, width float32) gui.TableCellCfg {
	return gui.TableCellCfg{
		Value:   widthProbe(width),
		Content: cellVCenter(content),
	}
}

func clickCellW(label string, width float32, onClick func(gui.EventCtx)) gui.TableCellCfg {
	th := gui.CurrentTheme()
	return gui.TableCellCfg{
		Value: widthProbe(width),
		Content: cellVCenter(gui.Text(gui.TextCfg{
			Text:      truncChars(label, maxCharsFor(width)),
			TextStyle: th.TextStyleBody,
		})),
		OnClick: onClick,
	}
}

// settingsTable fills the remaining panel (width + height).
//
// go-gui Table rules we follow here:
//   - Sizing FillFill: table chrome fills the content pane (not FixedFit).
//   - FreezeHeader: header stays put; body is FillFill+Scrollable and
//     takes leftover height — no fixed MaxHeight (that left blank space
//     below while the table scrolled early).
//   - Column widths come only from cell.Value probes (see thW/tdW).
//   - Horizontal separators are FillFixed and follow the table chrome,
//     so FillFill tables stretch their rules with the pane.
func settingsTable(id string, rows []gui.TableRowCfg) gui.View {
	return gui.Table(gui.TableCfg{
		ID:           id,
		Data:         rows,
		Sizing:       gui.FillFill,
		FreezeHeader: true,
		BorderStyle:  gui.TableBorderHorizontal,
		SizeBorder:   1,
	})
}

// settingsTableFit sizes width to columns (no pane-stretching rules) and
// fills remaining height with FreezeHeader so the body scrolls vertically
// inside panelColumn — FitFit would grow with rows and get clipped.
func settingsTableFit(id string, rows []gui.TableRowCfg) gui.View {
	return gui.Table(gui.TableCfg{
		ID:           id,
		Data:         rows,
		Sizing:       gui.FitFill,
		FreezeHeader: true,
		BorderStyle:  gui.TableBorderHorizontal,
		SizeBorder:   1,
	})
}

// settingsTableBounded sizes to its rows up to maxH, then scrolls inside the
// table. Use it in scrollable panels so the table does not grow the page.
func settingsTableBounded(id string, rows []gui.TableRowCfg, maxH float32) gui.View {
	return gui.Table(gui.TableCfg{
		ID:           id,
		Data:         rows,
		Sizing:       gui.FitFit,
		MaxHeight:    maxH,
		FreezeHeader: true,
		BorderStyle:  gui.TableBorderHorizontal,
		SizeBorder:   1,
	})
}
