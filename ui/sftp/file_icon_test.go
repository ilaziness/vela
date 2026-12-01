package sftpui

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestFileIcon(t *testing.T) {
	th := gui.CurrentTheme()
	cases := []struct {
		name  string
		isDir bool
		glyph string
		color gui.Color
	}{
		{"docs", true, gui.IconFolderOpen, th.TextStyleWarning.Color},
		{"photos.png", true, gui.IconFolderOpen, th.TextStyleWarning.Color},
		{"README", false, gui.IconFile, th.TextStyleSuccess.Color},
		{"photo.PNG", false, gui.IconFileImage, th.TextStyleSuccess.Color},
		{"pic.webp", false, gui.IconFileImage, th.TextStyleSuccess.Color},
		{"track.mp3", false, gui.IconFileAudio, th.TextStyleSuccess.Color},
		{"clip.mkv", false, gui.IconFileMovie, th.TextStyleWarning.Color},
		{"bundle.tgz", false, gui.IconFileZip, th.TextStyleWarning.Color},
		{"archive.7z", false, gui.IconFileZip, th.TextStyleWarning.Color},
		{"report.docx", false, gui.IconFileWord, th.TextStyleSuccess.Color},
		{"sheet.CSV", false, gui.IconFileExcel, th.TextStyleSuccess.Color},
		{"deck.pptx", false, gui.IconFilePowerpoint, th.TextStyleWarning.Color},
		{"main.go", false, gui.IconCode, th.TextStyleSuccess.Color},
		{"config.yaml", false, gui.IconCode, th.TextStyleSuccess.Color},
		{"run.sh", false, gui.IconTerminal, th.TextStyleSuccess.Color},
		{"id_rsa.pem", false, gui.IconKey, th.TextStyleWarning.Color},
		{"notes.pdf", false, gui.IconDocument, th.TextStyleSuccess.Color},
		{"site.url", false, gui.IconLink, th.TextStyleSuccess.Color},
		{"mystery.xyz", false, gui.IconFile, th.TextStyleSuccess.Color},
	}
	for _, tc := range cases {
		glyph, color := fileIcon(th, tc.name, tc.isDir)
		if glyph != tc.glyph {
			t.Errorf("fileIcon(%q, %v) glyph = %q, want %q", tc.name, tc.isDir, glyph, tc.glyph)
		}
		if !color.Eq(tc.color) {
			t.Errorf("fileIcon(%q, %v) color = %v, want %v", tc.name, tc.isDir, color, tc.color)
		}
	}
}
