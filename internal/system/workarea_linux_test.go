//go:build linux && !android

package system

import "testing"

func TestXftScale(t *testing.T) {
	tests := []struct {
		name      string
		resources string
		want      float64
	}{
		// 与 go-gui 同口径：只认 [48, 768] 的整数。
		{"96 不缩放", "Xft.dpi:\t96\nXft.antialias: 1\n", 1},
		{"144 缩放 1.5", "Xft.dpi:\t144\n", 1.5},
		{"48 下界", "Xft.dpi: 48", 0.5},
		{"768 上界", "Xft.dpi: 768", 8},
		{"越界按未设置", "Xft.dpi: 100000", 1},
		{"低于下界按未设置", "Xft.dpi: 24", 1},
		{"非整数按未设置", "Xft.dpi: 96.5", 1},
		{"缺失按未设置", "Xft.antialias: 1\n", 1},
		{"空串按未设置", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := xftScale(tt.resources); got != tt.want {
				t.Fatalf("xftScale(%q) = %v, want %v", tt.resources, got, tt.want)
			}
		})
	}
}
