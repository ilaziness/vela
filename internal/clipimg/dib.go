package clipimg

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
)

// dibToImage converts a CF_DIB / CF_DIBV5 payload (BITMAPINFOHEADER + pixels)
// into an image.Image. Supports BI_RGB 24/32 and BI_BITFIELDS 32.
func dibToImage(dib []byte) (image.Image, error) {
	if len(dib) < 40 {
		return nil, fmt.Errorf("dib too short")
	}
	hdrSize := binary.LittleEndian.Uint32(dib[0:4])
	if hdrSize < 40 || int(hdrSize) > len(dib) {
		return nil, fmt.Errorf("invalid dib header size")
	}
	width := int(int32(binary.LittleEndian.Uint32(dib[4:8])))
	heightSigned := int32(binary.LittleEndian.Uint32(dib[8:12]))
	planes := binary.LittleEndian.Uint16(dib[12:14])
	bitCount := binary.LittleEndian.Uint16(dib[14:16])
	compression := binary.LittleEndian.Uint32(dib[16:20])
	if planes != 1 || width <= 0 {
		return nil, fmt.Errorf("unsupported dib geometry")
	}
	topDown := heightSigned < 0
	height := int(heightSigned)
	if height < 0 {
		height = -height
	}
	if height <= 0 {
		return nil, fmt.Errorf("invalid dib height")
	}

	const (
		biRGB       = 0
		biBitfields = 3
	)
	masks := struct{ r, g, b, a uint32 }{0x00ff0000, 0x0000ff00, 0x000000ff, 0xff000000}
	pixelOffset := int(hdrSize)
	switch compression {
	case biRGB:
		if bitCount != 24 && bitCount != 32 {
			return nil, fmt.Errorf("unsupported dib bit count %d", bitCount)
		}
	case biBitfields:
		if bitCount != 32 {
			return nil, fmt.Errorf("unsupported bitfields bit count %d", bitCount)
		}
		// BITMAPINFOHEADER + 3 masks, or BITMAPV4/V5 already includes masks in header.
		if hdrSize == 40 {
			if len(dib) < 40+12 {
				return nil, fmt.Errorf("missing bitfields masks")
			}
			masks.r = binary.LittleEndian.Uint32(dib[40:44])
			masks.g = binary.LittleEndian.Uint32(dib[44:48])
			masks.b = binary.LittleEndian.Uint32(dib[48:52])
			masks.a = 0
			pixelOffset = 52
		} else if hdrSize >= 56 {
			masks.r = binary.LittleEndian.Uint32(dib[40:44])
			masks.g = binary.LittleEndian.Uint32(dib[44:48])
			masks.b = binary.LittleEndian.Uint32(dib[48:52])
			if hdrSize >= 60 {
				masks.a = binary.LittleEndian.Uint32(dib[52:56])
			}
		}
	default:
		return nil, fmt.Errorf("unsupported dib compression %d", compression)
	}
	if pixelOffset > len(dib) {
		return nil, fmt.Errorf("dib pixel offset past end")
	}

	rowBytes := (width*int(bitCount) + 31) / 32 * 4
	need := pixelOffset + rowBytes*height
	if need > len(dib) {
		return nil, fmt.Errorf("dib truncated")
	}

	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		srcY := y
		if !topDown {
			srcY = height - 1 - y
		}
		row := dib[pixelOffset+srcY*rowBytes : pixelOffset+srcY*rowBytes+rowBytes]
		for x := 0; x < width; x++ {
			var r, g, b, a uint8
			switch bitCount {
			case 24:
				i := x * 3
				b, g, r = row[i], row[i+1], row[i+2]
				a = 0xff
			case 32:
				i := x * 4
				pix := binary.LittleEndian.Uint32(row[i : i+4])
				if compression == biRGB {
					b = uint8(pix)
					g = uint8(pix >> 8)
					r = uint8(pix >> 16)
					a = 0xff
				} else {
					r = mask8(pix, masks.r)
					g = mask8(pix, masks.g)
					b = mask8(pix, masks.b)
					if masks.a != 0 {
						a = mask8(pix, masks.a)
					} else {
						a = 0xff
					}
				}
			}
			dst.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return dst, nil
}

func mask8(pix, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	shift := uint(0)
	for m := mask; m != 0 && m&1 == 0; m >>= 1 {
		shift++
	}
	v := (pix & mask) >> shift
	// Scale to 8-bit when mask width < 8.
	bits := uint(0)
	for m := mask >> shift; m != 0; m >>= 1 {
		bits++
	}
	if bits == 0 {
		return 0
	}
	if bits >= 8 {
		return uint8(v)
	}
	return uint8((v * 255) / ((1 << bits) - 1))
}

// dibToPNG converts a CF_DIB payload to PNG bytes.
func dibToPNG(dib []byte) ([]byte, error) {
	img, err := dibToImage(dib)
	if err != nil {
		return nil, err
	}
	return encodePNG(img)
}
