// Package clipimg reads image bytes from the system clipboard without CGO.
package clipimg

import (
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"

	_ "golang.org/x/image/webp"
)

// HasImage reports whether the clipboard currently advertises an image format.
// It does not decode pixels; callers should still handle ReadImage errors.
func HasImage() bool {
	return platformHasImage()
}

// ReadImage returns clipboard image bytes and a normalized MIME type
// (image/png, image/jpeg, image/webp, or image/gif). DIB bitmaps are
// re-encoded as PNG. An empty clipboard or unsupported format returns an error.
func ReadImage() (data []byte, mime string, err error) {
	data, mime, err = platformReadImage()
	if err != nil {
		return nil, "", err
	}
	mime = normalizeImageMIME(mime)
	if mime == "" {
		return nil, "", fmt.Errorf("unsupported clipboard image type")
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("empty clipboard image")
	}
	return data, mime, nil
}

func normalizeImageMIME(mime string) string {
	mime = strings.TrimSpace(strings.ToLower(mime))
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	if mime == "image/jpg" {
		mime = "image/jpeg"
	}
	switch mime {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		return mime
	default:
		return ""
	}
}

// encodePNG encodes img as PNG bytes.
func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// sniffImageMIME detects png/jpeg/gif/webp from magic bytes.
func sniffImageMIME(data []byte) string {
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png"
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "image/jpeg"
	}
	if len(data) >= 6 && (bytes.Equal(data[:6], []byte("GIF87a")) || bytes.Equal(data[:6], []byte("GIF89a"))) {
		return "image/gif"
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return "image/webp"
	}
	return ""
}

// decodeToPNG re-encodes arbitrary image bytes as PNG when the source is a
// decoded bitmap or a format we want normalized.
func decodeToPNG(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return encodePNG(img)
}

// ensureAllowedImage returns data/mime if already an allowed format, or
// re-encodes via the image package when sniff fails but decode works.
func ensureAllowedImage(data []byte, mimeHint string) (out []byte, mime string, err error) {
	if mime := sniffImageMIME(data); mime != "" {
		return data, mime, nil
	}
	if mime := normalizeImageMIME(mimeHint); mime != "" {
		// Trust the hint only when decode succeeds for that family.
		switch mime {
		case "image/png":
			if _, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
				return data, mime, nil
			}
		case "image/jpeg":
			if _, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil {
				return data, mime, nil
			}
		case "image/gif":
			if _, err := gif.DecodeConfig(bytes.NewReader(data)); err == nil {
				return data, mime, nil
			}
		}
	}
	pngData, err := decodeToPNG(data)
	if err != nil {
		return nil, "", err
	}
	return pngData, "image/png", nil
}
