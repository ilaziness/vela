package clipimg

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestDibToPNG_BI_RGB24(t *testing.T) {
	const w, h = 2, 2
	hdrSize := uint32(40)
	rowBytes := (w*24 + 31) / 32 * 4
	dib := make([]byte, int(hdrSize)+rowBytes*h)
	binary.LittleEndian.PutUint32(dib[0:4], hdrSize)
	binary.LittleEndian.PutUint32(dib[4:8], uint32(w))
	binary.LittleEndian.PutUint32(dib[8:12], uint32(h))
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 24)
	// bottom-up rows: y=0 is bottom
	// row0 (bottom): red, green
	dib[40+0] = 0
	dib[40+1] = 0
	dib[40+2] = 255
	dib[40+3] = 0
	dib[40+4] = 255
	dib[40+5] = 0
	// row1 (top): blue, white
	off := 40 + rowBytes
	dib[off+0] = 255
	dib[off+1] = 0
	dib[off+2] = 0
	dib[off+3] = 255
	dib[off+4] = 255
	dib[off+5] = 255

	pngData, err := dibToPNG(dib)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, w, h) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	assertRGB(t, img, 0, 0, 0, 0, 255)     // top-left blue
	assertRGB(t, img, 1, 0, 255, 255, 255) // top-right white
	assertRGB(t, img, 0, 1, 255, 0, 0)     // bottom-left red
	assertRGB(t, img, 1, 1, 0, 255, 0)     // bottom-right green
}

func TestSniffImageMIME(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if got := sniffImageMIME(buf.Bytes()); got != "image/png" {
		t.Fatalf("got %q", got)
	}
	if sniffImageMIME([]byte("not-an-image")) != "" {
		t.Fatal("expected empty")
	}
}

func assertRGB(t *testing.T, img image.Image, x, y int, r, g, b uint8) {
	t.Helper()
	cr, cg, cb, _ := img.At(x, y).RGBA()
	got := color.RGBA{uint8(cr >> 8), uint8(cg >> 8), uint8(cb >> 8), 255}
	if got.R != r || got.G != g || got.B != b {
		t.Fatalf("pixel %d,%d = %v, want %d,%d,%d", x, y, got, r, g, b)
	}
}
