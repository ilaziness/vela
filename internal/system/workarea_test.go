package system

import "testing"

func TestCenteredPosition(t *testing.T) {
	tests := []struct {
		name          string
		workX, workY  int
		workW, workH  int
		width, height int
		wantX, wantY  int
	}{
		{"常规居中", 0, 0, 1920, 1040, 1600, 900, 160, 70},
		{"工作区带偏移", -1920, 0, 1920, 1040, 1000, 640, -1460, 200},
		{"窗口大于工作区", 0, 0, 1366, 768, 1600, 900, 0, 0},
		{"尺寸相等", 100, 50, 1000, 640, 1000, 640, 100, 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := centeredPosition(tt.workX, tt.workY, tt.workW, tt.workH, tt.width, tt.height)
			if x != tt.wantX || y != tt.wantY {
				t.Fatalf("centeredPosition = (%d, %d), want (%d, %d)", x, y, tt.wantX, tt.wantY)
			}
		})
	}
}

func TestParseDeviceScale(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{"", 0, false},
		{"2", 2, true},
		{" 1.5 ", 1.5, true},
		{"0.25", 0.25, true},
		{"8", 8, true},
		{"0.2", 0, false},
		{"9", 0, false},
		{"abc", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseDeviceScale(tt.value)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Fatalf("parseDeviceScale(%q) = (%v, %v), want (%v, %v)", tt.value, got, ok, tt.want, tt.ok)
		}
	}
}
