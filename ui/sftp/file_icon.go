package sftpui

import (
	"path/filepath"
	"strings"

	"github.com/go-gui-org/go-gui/gui"
)

// fileIcon picks a Feather glyph and theme status color for a list row.
// Colors stay on Success/Warning so they still read on ColorSelect.
func fileIcon(th gui.Theme, name string, isDir bool) (glyph string, color gui.Color) {
	if isDir {
		return gui.IconFolderOpen, th.TextStyleWarning.Color
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return gui.IconFileImage, th.TextStyleSuccess.Color
	case ".mp3", ".wav", ".flac", ".aac", ".ogg", ".m4a":
		return gui.IconFileAudio, th.TextStyleSuccess.Color
	case ".mp4", ".mkv", ".avi", ".mov", ".webm":
		return gui.IconFileMovie, th.TextStyleWarning.Color
	case ".zip", ".tar", ".gz", ".tgz", ".bz2", ".xz", ".7z", ".rar":
		return gui.IconFileZip, th.TextStyleWarning.Color
	case ".doc", ".docx":
		return gui.IconFileWord, th.TextStyleSuccess.Color
	case ".xls", ".xlsx", ".csv":
		return gui.IconFileExcel, th.TextStyleSuccess.Color
	case ".ppt", ".pptx":
		return gui.IconFilePowerpoint, th.TextStyleWarning.Color
	case ".go", ".py", ".js", ".ts", ".tsx", ".jsx", ".rs", ".c", ".h", ".cpp", ".cc",
		".java", ".kt", ".swift", ".rb", ".php", ".cs", ".json", ".yaml", ".yml",
		".toml", ".xml", ".html", ".htm", ".css", ".scss", ".md", ".sql":
		return gui.IconCode, th.TextStyleSuccess.Color
	case ".sh", ".bash", ".zsh", ".ps1", ".bat", ".cmd":
		return gui.IconTerminal, th.TextStyleSuccess.Color
	case ".pem", ".key", ".pub", ".crt", ".cer":
		return gui.IconKey, th.TextStyleWarning.Color
	case ".pdf", ".txt", ".rtf", ".log":
		return gui.IconDocument, th.TextStyleSuccess.Color
	case ".url", ".lnk":
		return gui.IconLink, th.TextStyleSuccess.Color
	default:
		return gui.IconFile, th.TextStyleSuccess.Color
	}
}
