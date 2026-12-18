package bookmarks

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/sshkey"
	"github.com/ilaziness/vela/ui/chrome"
)

const (
	tabBasic      = "basic"
	tabConnection = "connection"
	tabAuth       = "auth"
	tabSession    = "session"

	selNone     = ""
	selGroup    = "group"
	selBookmark = "bookmark"
)

// State is per-bookmark-manager-window draft + tree selection.
type State struct {
	Groups []*bookmark.Group
	Keys   []sshkey.Info

	Search string

	// TreeExpanded tracks which group nodes (g:name) are open in the
	// manager sidebar tree.
	TreeExpanded map[string]bool

	SelKind string // group | bookmark | ""
	SelID   string // group name or bookmark id

	Draft    bookmark.Bookmark
	EnvText  string
	TagDraft string
	Editing  bool // right pane shows editor

	HasPassword    bool
	HasKeyPassword bool
	HasProxyPass   bool

	ActiveTab string
	Busy      bool
	Dirty     bool
	Lang      string

	// EditorFade is the right pane's opacity while the pane fades in,
	// and EditorKey is the selection it last showed. TabFade / TabKey do
	// the same for the category tab body.
	EditorFade float32
	EditorKey  string
	TabFade    float32
	TabKey     string

	// Frameless is the decoration mode captured at window creation;
	// BarClicks feeds the title strip's double-click maximize.
	Frameless bool
	BarClicks chrome.ClickTracker

	loaded bool

	// Dialog drafts for import/export/rename/add-group/color.
	ImportGroup          string
	ImportBusy           bool
	ImportError          string
	ImportGen            int    // bumped to ignore late import callbacks after cancel
	ExportGroup          string // "" = all
	ExportIncludeSecrets bool

	DialogName string
	ColorDraft gui.Color

	// ContextKey is the window's context key for SSH prompter registration.
	ContextKey string
}

func (s *State) ensureLoaded() {
	if s.loaded {
		return
	}
	s.ActiveTab = tabBasic
	s.ImportGroup = bookmark.ImportedGroupName
	s.ExportGroup = ""
	if s.TreeExpanded == nil {
		s.TreeExpanded = map[string]bool{}
	}
	s.loaded = true
}

func (s *State) clearSelection() {
	s.SelKind = selNone
	s.SelID = ""
	s.Editing = false
	s.Dirty = false
	s.Draft = bookmark.Bookmark{}
	s.EnvText = ""
	s.TagDraft = ""
	s.HasPassword = false
	s.HasKeyPassword = false
	s.HasProxyPass = false
	s.ActiveTab = tabBasic
}
