package session

import (
	"sort"
	"strings"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/command"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

const commandsPanelWidth float32 = 360

const (
	cmdNodeCatPrefix = "cat:"
	cmdNodeCmdSep    = "\x1f"
	cmdNodeCmdPrefix = "cmd:"
)

// CommandsPanel is the command-library column shown between the
// terminal and the tool rail. Clicking a leaf inserts the command into
// the active terminal without submitting it.
func CommandsPanel(ctrl *app.Controller, tab *app.Tab) gui.View {
	th := gui.CurrentTheme()
	all := ctrl.CommandsSnapshot()
	nodes := commandsTreeNodes(all)

	header := gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "commands-header-" + tab.ID,
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(0, 6, 0, 2),
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      i18n.T("session.commands.title"),
				TextStyle: th.TextStyleLabel,
				Sizing:    gui.FillFit,
			}),
		},
	}))

	var body gui.View
	if len(nodes) == 0 {
		body = gui.Text(gui.TextCfg{
			Text:      i18n.T("session.commands.empty"),
			TextStyle: th.TextStyleSecondary,
			Sizing:    gui.FillFit,
		})
	} else {
		body = gui.Tree(gui.TreeCfg{
			ID:     "commands-tree-" + tab.ID,
			Sizing: gui.FillFill,
			Indent: 12,
			Nodes:  nodes,
			OnSelect: func(id string, ctx gui.EventCtx) {
				ctx.Consume()
				cmd := lookupCommand(all, id)
				if cmd == "" {
					return
				}
				ctrl.InsertCommand(ctx.Window, tab.ID, cmd)
			},
		})
	}

	// Width is owned by the parent session-tool Sidebar; Fill avoids
	// Fixed-360 crowding while the Sidebar is mid-slide.
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "commands-panel-" + tab.ID,
		Sizing:  gui.FillFill,
		Color:   th.ColorPanel,
		Padding: gui.PaddingSmall,
		Spacing: gui.SpacingTight,
		Content: []gui.View{header, body},
	}))
}

// commandsTreeNodes flattens All() into category → command tree nodes.
func commandsTreeNodes(all map[string][]command.Info) []gui.TreeNodeCfg {
	if len(all) == 0 {
		return nil
	}
	cats := make([]string, 0, len(all))
	for cat := range all {
		cats = append(cats, cat)
	}
	sort.Strings(cats)

	nodes := make([]gui.TreeNodeCfg, 0, len(cats))
	for _, cat := range cats {
		src := all[cat]
		cmds := append([]command.Info(nil), src...)
		sort.Slice(cmds, func(i, j int) bool { return cmds[i].Name < cmds[j].Name })
		kids := make([]gui.TreeNodeCfg, 0, len(cmds))
		for _, c := range cmds {
			text := c.Name
			if c.IsCustom {
				text += " *"
			}
			icon := gui.IconTerminal
			if c.IsCustom {
				icon = gui.IconPencil
			}
			kids = append(kids, gui.TreeNodeCfg{
				ID:   cmdNodeCmdPrefix + cat + cmdNodeCmdSep + c.Name,
				Text: text,
				Icon: icon,
			})
		}
		nodes = append(nodes, gui.TreeNodeCfg{
			ID:    cmdNodeCatPrefix + cat,
			Text:  cat,
			Icon:  gui.IconFolder,
			Nodes: kids,
		})
	}
	return nodes
}

func lookupCommand(all map[string][]command.Info, id string) string {
	if !strings.HasPrefix(id, cmdNodeCmdPrefix) {
		return ""
	}
	rest := strings.TrimPrefix(id, cmdNodeCmdPrefix)
	cat, name, ok := strings.Cut(rest, cmdNodeCmdSep)
	if !ok {
		return ""
	}
	for _, info := range all[cat] {
		if info.Name == name {
			return info.Command
		}
	}
	return ""
}
