package shell

import (
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/bookmarks"
)

const sidePanelWidth float32 = 220

// SidePanel is the quick-connect bookmark tree. Width is owned by the
// parent Sidebar (see Root); this fills that animated slot.
func SidePanel(w *gui.Window, ctrl *app.Controller) gui.View {
	st := gui.State[app.State](w)
	th := gui.CurrentTheme()
	return gui.Column(flush(gui.ContainerCfg{
		ID:     "side-panel",
		Sizing: gui.FillFill,
		Color:  th.ColorPanel,
		// 左右用窄内边距：搜索框有 160 的最小宽度下限，
		// 12px 会让这一行挤不下，右侧边距被顶小。
		Padding: gui.NewPadding(10, 8, 10, 8),
		Spacing: gui.SpacingSmall,
		Content: []gui.View{
			gui.Row(flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingSmall,
				VAlign:  gui.VAlignMiddle,
				Content: []gui.View{
					gui.Button(gui.ButtonCfg{
						ID: "qc-refresh", Variant: gui.ButtonSecondary, Sizing: gui.FitFit,
						Disabled:  st.Busy,
						A11YLabel: i18n.T("common.refresh"),
						Content: []gui.View{
							gui.Text(gui.TextCfg{
								Text:      gui.IconSync,
								TextStyle: th.TextStyleIconSmall,
							}),
						},
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							if gui.State[app.State](ctx.Window).Busy {
								return
							}
							ctrl.ReloadBookmarkGroups(ctx.Window)
						},
					}),
					gui.Input(gui.InputCfg{
						ID:          "qc-search",
						Placeholder: i18n.T("bookmark.search_connect_placeholder"),
						Text:        st.SearchQuery,
						Sizing:      gui.FillFit,
						OnTextChanged: func(v string, ctx gui.EventCtx) {
							gui.State[app.State](ctx.Window).SearchQuery = v
							ctx.Consume()
						},
					}),
				},
			})),
			bookmarks.ConnectTree(bookmarks.ConnectTreeCfg{
				Groups:     st.BookmarkGroups,
				Query:      st.SearchQuery,
				Expanded:   st.ConnectTreeExpanded,
				SelectedID: st.ConnectTreeSelected,
				OpenIDs:    ctrl.OpenBookmarkIDs(st),
				IsDoubleClick: func(nodeID string) bool {
					return st.ConnectTreeClicks.DoubleClick(nodeID)
				},
				OnSelect: func(nodeID string) {
					st.ConnectTreeSelected = nodeID
				},
				OnActivate: func(bookmarkID string) {
					ctrl.ConnectBookmark(w, bookmarkID)
				},
			}),
		},
	}))
}
