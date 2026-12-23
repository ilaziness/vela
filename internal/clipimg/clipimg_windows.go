//go:build windows

package clipimg

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfDib   = 8
	cfDibV5 = 17
)

var (
	user32                      = windows.NewLazySystemDLL("user32.dll")
	kernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	pOpenClipboard              = user32.NewProc("OpenClipboard")
	pCloseClipboard             = user32.NewProc("CloseClipboard")
	pIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	pGetClipboardData           = user32.NewProc("GetClipboardData")
	pRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	pGlobalLock                 = kernel32.NewProc("GlobalLock")
	pGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	pGlobalSize                 = kernel32.NewProc("GlobalSize")

	pngFormatOnce sync.Once
	pngFormatID   uint32
)

func cfPNG() uint32 {
	pngFormatOnce.Do(func() {
		name, err := windows.UTF16PtrFromString("PNG")
		if err != nil {
			return
		}
		r, _, _ := pRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name)))
		pngFormatID = uint32(r)
	})
	return pngFormatID
}

func platformHasImage() bool {
	if id := cfPNG(); id != 0 {
		if r, _, _ := pIsClipboardFormatAvailable.Call(uintptr(id)); r != 0 {
			return true
		}
	}
	if r, _, _ := pIsClipboardFormatAvailable.Call(cfDibV5); r != 0 {
		return true
	}
	if r, _, _ := pIsClipboardFormatAvailable.Call(cfDib); r != 0 {
		return true
	}
	return false
}

func platformReadImage() ([]byte, string, error) {
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return nil, "", fmt.Errorf("open clipboard failed")
	}
	defer func() { _, _, _ = pCloseClipboard.Call() }()

	if id := cfPNG(); id != 0 {
		if data, err := readClipboardHandle(id); err == nil && len(data) > 0 {
			return ensureAllowedImage(data, "image/png")
		}
	}
	if data, err := readClipboardHandle(cfDibV5); err == nil && len(data) > 0 {
		png, err := dibToPNG(data)
		if err != nil {
			return nil, "", err
		}
		return png, "image/png", nil
	}
	if data, err := readClipboardHandle(cfDib); err == nil && len(data) > 0 {
		png, err := dibToPNG(data)
		if err != nil {
			return nil, "", err
		}
		return png, "image/png", nil
	}
	return nil, "", fmt.Errorf("no image on clipboard")
}

func readClipboardHandle(format uint32) ([]byte, error) {
	h, _, _ := pGetClipboardData.Call(uintptr(format))
	if h == 0 {
		return nil, fmt.Errorf("clipboard format %d unavailable", format)
	}
	ptr, _, _ := pGlobalLock.Call(h)
	if ptr == 0 {
		return nil, fmt.Errorf("global lock failed")
	}
	defer func() { _, _, _ = pGlobalUnlock.Call(h) }()
	size, _, _ := pGlobalSize.Call(h)
	if size == 0 {
		return nil, fmt.Errorf("empty clipboard data")
	}
	// Cap to a generous upper bound; AI attach limit is 5 MiB.
	const max = 32 << 20
	if size > max {
		size = max
	}
	buf := make([]byte, size)
	copy(buf, unsafe.Slice((*byte)(unsafe.Pointer(ptr)), size))
	return buf, nil
}
