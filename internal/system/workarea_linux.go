//go:build linux && !android

package system

import (
	"encoding/binary"
	"os"
	"strconv"
	"strings"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const netWorkAreaName = "_NET_WORKAREA"

// Xft.dpi 的可接受区间，与 go-gui 一致：任何客户端都能写 RESOURCE_MANAGER，
// 区间外的值视为未设置（否则物理尺寸会被放大到离谱）。
const (
	minXftDPI = 48
	maxXftDPI = 768
)

// CenterOnPrimaryScreen 返回把给定逻辑尺寸窗口居中到主屏工作区的启动坐标（物理像素）。
// Wayland 会话下顶层窗口位置由合成器决定（xdg_toplevel 没有定位接口），
// 因此只有原生 X11 会话能定位；其余情况 ok 为 false。
func CenterOnPrimaryScreen(logicalWidth, logicalHeight int) (x, y int, ok bool) {
	if os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") == "" {
		return 0, 0, false
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return 0, 0, false
	}
	defer conn.Close()

	screen := xproto.Setup(conn).DefaultScreen(conn)
	scale := deviceScale(xftScale(rootResourceManager(conn, screen.Root)))
	workX, workY, workW, workH, ok := workArea(conn, screen.Root)
	if !ok {
		workW, workH = int(screen.WidthInPixels), int(screen.HeightInPixels)
	}
	x, y = centeredPosition(workX, workY, workW, workH,
		int(float64(logicalWidth)*scale), int(float64(logicalHeight)*scale))
	return x, y, true
}

// workArea 读 EWMH 的 _NET_WORKAREA（每个桌面 4 个 CARDINAL），取第一个桌面。
// 没有该属性或格式不对时 ok 为 false，由调用方回退到根窗口尺寸。
func workArea(conn *xgb.Conn, root xproto.Window) (x, y, w, h int, ok bool) {
	atom, err := xproto.InternAtom(conn, true, uint16(len(netWorkAreaName)), netWorkAreaName).Reply()
	if err != nil || atom.Atom == 0 {
		return 0, 0, 0, 0, false
	}
	prop, err := xproto.GetProperty(conn, false, root, atom.Atom, xproto.GetPropertyTypeAny, 0, 4).Reply()
	if err != nil || prop.Format != 32 || len(prop.Value) < 16 {
		return 0, 0, 0, 0, false
	}
	return int(binary.LittleEndian.Uint32(prop.Value[0:4])),
		int(binary.LittleEndian.Uint32(prop.Value[4:8])),
		int(binary.LittleEndian.Uint32(prop.Value[8:12])),
		int(binary.LittleEndian.Uint32(prop.Value[12:16])),
		true
}

// rootResourceManager 读根窗口的 RESOURCE_MANAGER 字符串（含 Xft.dpi）。
func rootResourceManager(conn *xgb.Conn, root xproto.Window) string {
	prop, err := xproto.GetProperty(conn, false, root, xproto.AtomResourceManager,
		xproto.GetPropertyTypeAny, 0, 1<<16).Reply()
	if err != nil {
		return ""
	}
	return string(prop.Value)
}

// xftScale 把 Xft.dpi 换成 UI 缩放。与 go-gui 同口径：只认 [48, 768] 的整数，
// 读不到或不合法按未设置处理（缩放 1.0）。
func xftScale(resources string) float64 {
	dpi := xftDPI(resources)
	if dpi < minXftDPI || dpi > maxXftDPI {
		return 1
	}
	return float64(dpi) / 96
}

// xftDPI 从 RESOURCE_MANAGER 里取 Xft.dpi 的整数值，缺失或不是整数时返回 0。
func xftDPI(resources string) int {
	const key = "Xft.dpi:"
	idx := strings.Index(resources, key)
	if idx < 0 {
		return 0
	}
	rest := strings.TrimLeft(resources[idx+len(key):], " \t")
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	// "96.5" 这类非整数按未设置处理，与 strconv.Atoi 的结果保持一致。
	if end == 0 || (end < len(rest) && rest[end] == '.') {
		return 0
	}
	dpi, err := strconv.Atoi(rest[:end])
	if err != nil {
		return 0
	}
	return dpi
}
