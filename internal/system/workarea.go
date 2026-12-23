package system

import (
	"math"
	"os"
	"strconv"
	"strings"
)

// 启动居中：go-gui 建窗时不给位置（Windows 用 CW_USEDEFAULT、无边框时贴左上角，
// macOS 落在 (0,0)），这里按主屏工作区自行算居中坐标，交给 Window.SetPosition。
// Linux 上 SetPosition 会先按默认位置显示再跳转，视觉上会闪一下，因此不做居中。

const deviceScaleEnv = "GOGUI_DEVICE_SCALE"

// centeredPosition 把 width×height 的盒居中放进工作区（workX, workY, workW, workH）。
// 盒大于工作区时贴工作区左上角，不产生负偏移。
func centeredPosition(workX, workY, workW, workH, width, height int) (x, y int) {
	return workX + max(0, (workW-width)/2), workY + max(0, (workH-height)/2)
}

// deviceScale 返回建窗尺寸用的缩放。GOGUI_DEVICE_SCALE 有合法值时整值覆盖平台值：
// go-gui 建窗时的物理尺寸也经过这个覆盖，两边口径不一致居中就会偏。
func deviceScale(platform float64) float64 {
	if s, ok := parseDeviceScale(os.Getenv(deviceScaleEnv)); ok {
		return s
	}
	return platform
}

// parseDeviceScale 与 go-gui 的 devscale 同口径：有限数且落在 [0.25, 8] 才算设置，
// 其它值一概忽略并回退到平台缩放。
func parseDeviceScale(v string) (float64, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0.25 || f > 8 {
		return 0, false
	}
	return f, true
}
