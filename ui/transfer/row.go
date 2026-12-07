package transferui

import (
	"fmt"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/transfer"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

// transferRow is one queue entry: name, path, status, full-width progress bar.
func transferRow(ctrl *app.Controller, tab *app.Tab, p transfer.ProgressData, idx int) gui.View {
	th := gui.CurrentTheme()
	sessID := tab.SessID
	name := transferDisplayName(p)
	pct := transferPercent(p)
	status := transferStatusText(p)

	w := ctrl.Window()
	name = layout.Ellipsize(name, 240, func(s string) float32 {
		return w.TextWidth(s, th.TextStyleBody)
	})
	fullPath := transferPathText(p)
	pathText := layout.Ellipsize(fullPath, 280, func(s string) float32 {
		return w.TextWidth(s, th.TextStyleSecondary)
	})

	// Icon color: use different color for upload vs download. The style
	// keeps the Feather icon family; only the color changes.
	iconStyle := th.TextStyleIconSmall
	if p.TransferType == transfer.TypeUpload {
		iconStyle.Color = th.TextStyleSuccess.Color
	} else {
		iconStyle.Color = th.TextStyleWarning.Color
	}

	var actions []gui.View
	if !p.Done {
		actions = append(actions, miniBtn(fmt.Sprintf("transfer-t%d-cancel", idx), gui.IconClose, i18n.T("common.cancel"), func(ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.SFTPCancelTransfer(ctx.Window, sessID, p.ID)
		}))
	} else {
		if p.Error != "" {
			actions = append(actions, miniBtn(fmt.Sprintf("transfer-t%d-retry", idx), gui.IconSync, i18n.T("common.retry"), func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.SFTPRetryTransfer(ctx.Window, sessID, p.ID)
			}))
		}
		actions = append(actions, miniBtn(fmt.Sprintf("transfer-t%d-dismiss", idx), gui.IconClose, i18n.T("transfer.dismiss"), func(ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.SFTPDismissTransfer(ctx.Window, sessID, p.ID)
		}))
	}

	top := gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingMedium,
		Content: []gui.View{
			gui.Column(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingTight,
				Content: []gui.View{
					gui.Row(layout.Flush(gui.ContainerCfg{
						Sizing:  gui.FillFit,
						VAlign:  gui.VAlignMiddle,
						Spacing: gui.SpacingTight,
						Content: []gui.View{
							gui.Text(gui.TextCfg{Text: transferTypeIcon(p.TransferType), TextStyle: iconStyle, Sizing: gui.FitFit}),
							layout.TipText(fmt.Sprintf("transfer-t%d-name", idx), transferNameTip(p), name, th.TextStyleBody),
						},
					})),
					layout.TipText(fmt.Sprintf("transfer-t%d-path", idx), fullPath, pathText, th.TextStyleSecondary),
				},
			})),
			gui.Column(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FitFit,
				Spacing: gui.SpacingTight,
				HAlign:  gui.HAlignRight,
				Content: []gui.View{
					gui.Text(gui.TextCfg{Text: status, TextStyle: th.TextStyleSecondary, Sizing: gui.FitFit}),
					gui.Row(layout.Flush(gui.ContainerCfg{
						Sizing:  gui.FitFit,
						VAlign:  gui.VAlignMiddle,
						Spacing: gui.SpacingTight,
						Content: actions,
					})),
				},
			})),
		},
	}))

	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      fmt.Sprintf("transfer-t%d", idx),
		Sizing:  gui.FillFixed,
		Height:  68,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(6, 0, 6, 0),
		Content: []gui.View{
			top,
			gui.ProgressBar(gui.ProgressBarCfg{
				ID:         fmt.Sprintf("transfer-t%d-bar", idx),
				Percent:    pct,
				Sizing:     gui.FillFit,
				Height:     6,
				TextShow:   false,
				Indefinite: !p.Done && p.TotalSize <= 0,
			}),
		},
	}))
}

// miniBtn is a ghost icon button with a hover tooltip.
func miniBtn(id, icon, tip string, onClick func(gui.EventCtx)) gui.View {
	return gui.Interactive(id, func(is gui.InteractionState) gui.View {
		th := gui.CurrentTheme()
		content := []gui.View{
			gui.Button(gui.ButtonCfg{
				ID:            id + "-btn",
				Variant:       gui.ButtonGhost,
				FocusDisabled: true,
				Padding:       compactGhostPad,
				Content: []gui.View{
					gui.Text(gui.TextCfg{Text: icon, TextStyle: th.TextStyleIconSmall}),
				},
				OnClick: onClick,
			}),
		}
		if is.Hovered && tip != "" {
			content = append(content, layout.Tooltip(id+"-tip", tip,
				gui.FloatBottomCenter, gui.FloatTopCenter, 0, 4))
		}
		return gui.Row(layout.Flush(gui.ContainerCfg{
			ID:      id,
			Sizing:  gui.FillFit,
			VAlign:  gui.VAlignMiddle,
			Content: content,
		}))
	})
}
