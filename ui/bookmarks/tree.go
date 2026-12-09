package bookmarks

import (
	"strings"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/layout"
)

const (
	bmTreeIndent    float32 = 12
	bmTreeIconSlot  float32 = 14
	bmTreeIconSize  float32 = 13
	bmTreeDotSize   float32 = 8
	bmTreeDotRadius float32 = bmTreeDotSize / 2
	bmTreeRowPadV   float32 = 2
	bmTreeRowPadH   float32 = 5
	// Label sits 2px down: the text layout box is taller than the ink,
	// so a middle-aligned row otherwise reads high.
	bmTreeLabelNudge float32 = 2
)

// TreeCfg configures the shared two-level bookmark tree (group → bookmark).
// Mouse-only: no keyboard nav / virtualization (by design vs gui.Tree).
type TreeCfg struct {
	ID string
	// EmptyHint is shown when Groups is empty and Query is blank.
	EmptyHint  string
	Groups     []*bookmark.Group
	Query      string
	Expanded   map[string]bool
	SelectedID string
	OpenIDs    map[string]struct{}
	// IsDoubleClick reports a second click on the same node id. Required
	// when OnActivate is set; nil skips activation.
	IsDoubleClick func(nodeID string) bool
	OnSelect      func(nodeID string, ctx gui.EventCtx)
	OnActivate    func(nodeID string, ctx gui.EventCtx)
}

// Tree renders a searchable two-level bookmark list.
// Callers must pass a non-nil Expanded map so toggles persist.
func Tree(cfg TreeCfg) gui.View {
	filtered := filterGroups(cfg.Groups, cfg.Query)
	if len(filtered) == 0 {
		th := gui.CurrentTheme()
		msg := i18n.T("bookmark.no_match")
		if strings.TrimSpace(cfg.Query) == "" && cfg.EmptyHint != "" {
			msg = cfg.EmptyHint
		}
		return gui.Column(layout.Flush(gui.ContainerCfg{
			ID:     cfg.ID,
			Sizing: gui.FillFill,
			Content: []gui.View{
				gui.Label(msg, th.TextStyleSecondary),
			},
		}))
	}

	th := gui.CurrentTheme()
	rows := make([]gui.View, 0, 32)
	for _, g := range filtered {
		if g == nil {
			continue
		}
		gid := nodeGroup(g.Name)
		expanded := cfg.Expanded[gid]
		rows = append(rows, treeGroupRow(cfg, th, gid, displayGroupName(g.Name), expanded))
		if !expanded {
			continue
		}
		for _, b := range g.Bookmarks {
			rows = append(rows, treeBookmarkRow(cfg, th, b))
		}
	}

	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:         cfg.ID,
		Sizing:     gui.FillFill,
		Scrollable: true,
		ScrollMode: gui.ScrollVerticalOnly,
		Clip:       true,
		Content:    rows,
	}))
}

func treeGroupRow(cfg TreeCfg, th gui.Theme, gid, label string, expanded bool) gui.View {
	arrow := gui.IconDropRight + " "
	if expanded {
		arrow = gui.IconDropDown + " "
	}
	bg := gui.ColorTransparent
	if cfg.SelectedID == gid {
		bg = th.ColorActive
	}
	rowID := cfg.ID + "-row-" + gid
	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      rowID,
		Sizing:  gui.FillFit,
		Padding: gui.NewPadding(bmTreeRowPadV, bmTreeRowPadH, bmTreeRowPadV, bmTreeRowPadH),
		Spacing: gui.NoSpacing,
		VAlign:  gui.VAlignMiddle,
		Color:   bg,
		Radius:  gui.RadiusSmall,
		Hover:   gui.HoverStyle{Color: th.ColorHover, Cursor: gui.CursorPointingHand},
		A11YCfg: gui.A11YCfg{A11YLabel: label},
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			cfg.Expanded[gid] = !expanded
			if cfg.OnSelect != nil {
				cfg.OnSelect(gid, ctx)
			}
		},
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      arrow,
				MinWidth:  bmTreeIconSlot,
				TextStyle: th.TextStyleIconSmall,
			}),
			iconSlot(gui.Text(gui.TextCfg{
				Text:      gui.IconFolder,
				TextStyle: th.TextStyleIconSmall,
			})),
			treeLabel(label, th.TextStyleDef),
		},
	}))
}

func treeBookmarkRow(cfg TreeCfg, th gui.Theme, b bookmark.Bookmark) gui.View {
	bid := nodeBook(b.ID)
	label := treeBookmarkText(b)
	textStyle := bookmarkTreeTextStyle(b)
	if textStyle == (gui.TextStyle{}) {
		textStyle = th.TextStyleDef
	}
	bg := gui.ColorTransparent
	if cfg.SelectedID == bid {
		bg = th.ColorActive
	}
	depthPad := bmTreeIndent + bmTreeRowPadH
	content := []gui.View{
		gui.Text(gui.TextCfg{
			Text:      "  ",
			MinWidth:  bmTreeIconSlot,
			TextStyle: th.TextStyleIconSmall,
		}),
		iconSlot(iconViewFor(b.Icon, bmTreeIconSize)),
	}
	if _, open := cfg.OpenIDs[b.ID]; open {
		content = append(content, iconSlot(openDot(cfg.ID, b.ID, th)))
	}
	content = append(content, treeLabel(label, textStyle))

	rowID := cfg.ID + "-row-" + bid
	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      rowID,
		Sizing:  gui.FillFit,
		Padding: gui.NewPadding(bmTreeRowPadV, bmTreeRowPadH, bmTreeRowPadV, depthPad),
		Spacing: gui.SpacingTight,
		VAlign:  gui.VAlignMiddle,
		Color:   bg,
		Radius:  gui.RadiusSmall,
		Hover:   gui.HoverStyle{Color: th.ColorHover, Cursor: gui.CursorPointingHand},
		A11YCfg: gui.A11YCfg{A11YLabel: label},
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			activated := false
			if cfg.OnActivate != nil && cfg.IsDoubleClick != nil && cfg.IsDoubleClick(bid) {
				cfg.OnActivate(bid, ctx)
				activated = true
			}
			if !activated && cfg.OnSelect != nil {
				cfg.OnSelect(bid, ctx)
			}
		},
		Content: content,
	}))
}

func iconSlot(inner gui.View) gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FixedFill,
		Width:   bmTreeIconSlot,
		HAlign:  gui.HAlignCenter,
		VAlign:  gui.VAlignMiddle,
		Content: []gui.View{inner},
	}))
}

func treeLabel(text string, style gui.TextStyle) gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FitFit,
		Padding: gui.NewPadding(bmTreeLabelNudge, 0, 0, 0),
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: text, TextStyle: style}),
		},
	}))
}

func openDot(treeID, bookmarkID string, th gui.Theme) gui.View {
	return gui.Rectangle(gui.RectangleCfg{
		ID:     treeID + "-dot-" + bookmarkID,
		Sizing: gui.FixedFixed,
		Width:  bmTreeDotSize,
		Height: bmTreeDotSize,
		Radius: bmTreeDotRadius,
		Color:  th.TextStyleSuccess.Color,
	})
}
