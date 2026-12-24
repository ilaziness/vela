package chrome

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/ui/icons"
	"github.com/ilaziness/vela/ui/layout"
)

// macOS traffic-light metrics and canonical colors.
// File is look_mac.go (not *_darwin.go) so all GOOS compile every look.
const (
	darwinLightSize    float32 = 12
	darwinGlyphSize    float32 = 11 // 圆点去掉 0.5px 描边后的内容区
	darwinHitWidth     float32 = 20 // 12px disc + 4px each side → 8px visual gap
	darwinClusterInset float32 = 12
	darwinClose                = 0xFF5F57
	darwinMin                  = 0xFEBC2E
	darwinMax                  = 0x28C840
	// 原生圆点带一圈略深的细描边。
	darwinCloseBorder = 0xE0443E
	darwinMinBorder   = 0xDEA123
	darwinMaxBorder   = 0x1AAB29
	// 悬停字形为按钮色叠 50% 黑，与原生一致。
	darwinCloseGlyph = 0x80302C
	darwinMinGlyph   = 0x7F5E17
	darwinMaxGlyph   = 0x146420
)

func drawDarwin(w *gui.Window) gui.View {
	return gui.Interactive("chrome-controls", func(is gui.InteractionState) gui.View {
		showGlyphs := is.Hovered
		return gui.Row(layout.Flush(gui.ContainerCfg{
			ID:      "chrome-controls",
			Sizing:  gui.FitFill,
			VAlign:  gui.VAlignMiddle,
			Padding: gui.NewPadding(0, 0, 0, darwinClusterInset),
			Content: []gui.View{
				darwinLight("chrome-close", closeLabel(), darwinClose, darwinCloseBorder,
					showGlyphs, icons.CaptionMacCloseIcon(darwinGlyphCfg(darwinCloseGlyph)), onClose),
				darwinLight("chrome-min", minimizeLabel(), darwinMin, darwinMinBorder,
					showGlyphs, icons.CaptionMacMinimizeIcon(darwinGlyphCfg(darwinMinGlyph)), onMinimize),
				darwinLight("chrome-max", maximizeLabel(w), darwinMax, darwinMaxBorder,
					showGlyphs, icons.CaptionMacMaximizeIcon(darwinGlyphCfg(darwinMaxGlyph)), onMaximize),
			},
		}))
	})
}

func darwinGlyphCfg(color int) icons.CaptionIconCfg {
	return icons.CaptionIconCfg{Size: darwinGlyphSize, Color: gui.Hex(color)}
}

func darwinLight(id, label string, fill, border int, showGlyph bool, glyph gui.View, onClick func(gui.EventCtx)) gui.View {
	disc := []gui.View{}
	if showGlyph {
		disc = append(disc, glyph)
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      id,
		Sizing:  gui.FixedFill,
		Width:   darwinHitWidth,
		HAlign:  gui.HAlignCenter,
		VAlign:  gui.VAlignMiddle,
		OnClick: onClick,
		A11YCfg: gui.A11YCfg{A11YLabel: label},
		Content: []gui.View{
			gui.Column(layout.Flush(gui.ContainerCfg{
				ID:          id + "-disc",
				Sizing:      gui.FixedFixed,
				Width:       darwinLightSize,
				Height:      darwinLightSize,
				Radius:      gui.RadiusPx(darwinLightSize / 2),
				Color:       gui.Hex(fill),
				SizeBorder:  gui.BorderPx(0.5),
				ColorBorder: gui.Hex(border),
				HAlign:      gui.HAlignCenter,
				VAlign:      gui.VAlignMiddle,
				Content:     disc,
			})),
		},
	}))
}
