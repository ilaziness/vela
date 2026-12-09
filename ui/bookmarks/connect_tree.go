package bookmarks

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/bookmark"
	"github.com/ilaziness/vela/internal/i18n"
)

// ConnectTreeCfg wires the quick-connect side panel into Tree.
type ConnectTreeCfg struct {
	Groups        []*bookmark.Group
	Query         string
	Expanded      map[string]bool
	SelectedID    string
	OpenIDs       map[string]struct{}
	IsDoubleClick func(nodeID string) bool
	OnSelect      func(nodeID string)
	OnActivate    func(bookmarkID string)
}

// ConnectTree renders the quick-connect bookmark tree.
// Bookmarks connect on double-click (OnActivate); single click only selects.
func ConnectTree(cfg ConnectTreeCfg) gui.View {
	tc := TreeCfg{
		ID:            "qc-tree",
		EmptyHint:     i18n.T("bookmark.connect_empty"),
		Groups:        cfg.Groups,
		Query:         cfg.Query,
		Expanded:      cfg.Expanded,
		SelectedID:    cfg.SelectedID,
		OpenIDs:       cfg.OpenIDs,
		IsDoubleClick: cfg.IsDoubleClick,
	}
	if cfg.OnSelect != nil {
		tc.OnSelect = func(id string, _ gui.EventCtx) {
			cfg.OnSelect(id)
		}
	}
	if cfg.OnActivate != nil {
		tc.OnActivate = func(id string, _ gui.EventCtx) {
			_, key := parseNode(id)
			if key != "" {
				cfg.OnActivate(key)
			}
		}
	}
	return Tree(tc)
}
