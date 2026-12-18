// Package dockerui renders the SSH session container management panel.
package dockerui

import (
	"strconv"
	"strings"

	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/docker"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

const (
	dockerPanelWidth float32 = 360
	dockerPadH       float32 = 8
)

var compactGhostPad = gui.PadVH(2, 4)

// DockerPanel is the container/image column between the terminal and
// the tool rail for a connected SSH session.
func DockerPanel(w *gui.Window, ctrl *app.Controller, tab *app.Tab) gui.View {
	th := gui.CurrentTheme()
	sessID := tab.SessID
	snap := ctrl.DockerSnapshot(sessID)

	header := gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "docker-header-" + tab.ID,
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(4, 0, 4, 0),
		Content: headerContent(th, ctrl, tab, snap),
	}))

	sections := gui.TabBar(gui.TabBarCfg{
		ID:       "docker-section-" + tab.ID,
		Selected: string(snap.Section),
		Sizing:   gui.FillFit,
		Items: []gui.TabBarItem{
			{ID: string(docker.SectionContainers), Label: i18n.T("docker.section.containers")},
			{ID: string(docker.SectionImages), Label: i18n.T("docker.section.images")},
		},
		OnSelect: func(id string, ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.SetDockerSection(ctx.Window, sessID, docker.PanelSection(id))
		},
	})

	search := gui.Input(gui.InputCfg{
		ID:          "docker-search-" + tab.ID,
		Text:        snap.Query,
		Placeholder: i18n.T("docker.search_placeholder"),
		Sizing:      gui.FillFit,
		OnTextChanged: func(v string, ctx gui.EventCtx) {
			ctrl.SetDockerQuery(ctx.Window, sessID, v)
		},
	})

	var body gui.View
	switch {
	case !snap.Probed && snap.Busy != "":
		body = hintText(th, snap.Busy)
	case snap.Probed && snap.Runtime == docker.RuntimeNone:
		body = hintText(th, i18n.T("docker.no_runtime"))
	case snap.Section == docker.SectionImages:
		body = imagesBody(w, ctrl, tab, snap, th)
	default:
		body = containersBody(w, ctrl, tab, snap, th)
	}

	content := []gui.View{header, sections, search}
	if snap.Err != "" {
		content = append(content, gui.Text(gui.TextCfg{
			ID:        "docker-err-" + tab.ID,
			Text:      snap.Err,
			TextStyle: th.TextStyleError,
			Mode:      gui.TextModeWrap,
			Sizing:    gui.FillFit,
		}))
	}
	if snap.Probed && snap.Busy != "" {
		content = append(content, gui.Text(gui.TextCfg{
			ID:        "docker-status-" + tab.ID,
			Text:      snap.Busy,
			TextStyle: th.TextStyleSecondary,
			Mode:      gui.TextModeWrap,
			Sizing:    gui.FillFit,
		}))
	}
	content = append(content, body)

	// Width is owned by the parent session-tool Sidebar; Fill avoids
	// Fixed-360 crowding while the Sidebar is mid-slide.
	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "docker-panel-" + tab.ID,
		Sizing:  gui.FillFill,
		Color:   th.ColorPanel,
		Padding: gui.NewPadding(dockerPadH, dockerPadH, dockerPadH, dockerPadH),
		Spacing: gui.SpacingTight,
		Content: content,
	}))
}

// headerContent always keeps the refresh button so Busy text cannot
// replace it and shift the panel height (inspect loading stays in the
// expand pane). When both docker and podman were probed, a switcher
// replaces the plain title.
func headerContent(th gui.Theme, ctrl *app.Controller, tab *app.Tab, snap app.DockerSnap) []gui.View {
	busy := snap.Busy != ""
	var title gui.View
	if len(snap.Available) > 1 {
		opts := make([]gui.SegmentOption, 0, len(snap.Available))
		for _, r := range snap.Available {
			opts = append(opts, gui.SegmentOption{
				Label: r.DisplayName(),
				Value: string(r),
			})
		}
		value := string(snap.Runtime)
		if value == "" {
			value = string(snap.Available[0])
		}
		// FitFit switcher inside a FillFit slot keeps refresh on the right.
		title = gui.Row(layout.Flush(gui.ContainerCfg{
			Sizing: gui.FillFit,
			VAlign: gui.VAlignMiddle,
			Content: []gui.View{
				gui.SegmentedControl(gui.SegmentedControlCfg{
					ID:      "docker-runtime-" + tab.ID,
					Value:   value,
					Sizing:  gui.FitFit,
					Options: opts,
					OnSelect: func(v string, ctx gui.EventCtx) {
						ctx.Consume()
						ctrl.SetDockerRuntime(ctx.Window, tab.SessID, docker.Runtime(v))
					},
				}),
			},
		}))
	} else {
		label := i18n.T("docker.title")
		if name := snap.Runtime.DisplayName(); name != "" {
			label = name
		}
		title = gui.Text(gui.TextCfg{
			ID:        "docker-title-" + tab.ID,
			Text:      label,
			TextStyle: th.TextStyleLabel,
			Sizing:    gui.FillFit,
		})
	}
	return []gui.View{
		title,
		gui.Button(gui.ButtonCfg{
			ID:            "docker-refresh-" + tab.ID,
			Variant:       gui.ButtonGhost,
			FocusDisabled: true,
			Padding:       compactGhostPad,
			Disabled:      busy,
			Content: []gui.View{
				gui.Text(gui.TextCfg{Text: gui.IconSync, TextStyle: th.TextStyleIconSmall}),
			},
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				ctrl.RefreshDocker(ctx.Window, tab.SessID)
			},
		}),
	}
}

func containersBody(w *gui.Window, ctrl *app.Controller, tab *app.Tab, snap app.DockerSnap, th gui.Theme) gui.View {
	sessID := tab.SessID
	// FitFit keeps 全部/运行中/其他 at content width so the control does
	// not stretch into the tool rail (FillFit was overflowing).
	filters := gui.TabBar(gui.TabBarCfg{
		ID:       "docker-filter-" + tab.ID,
		Variant:  gui.TabBoxed,
		Selected: string(snap.Filter),
		Sizing:   gui.FitFit,
		// Compact chips: the theme's tab padding is too tall for this
		// narrow sidebar.
		PaddingTab: gui.PadVH(2, 6),
		Items: []gui.TabBarItem{
			{ID: string(docker.FilterAll), Label: i18n.T("docker.filter.all")},
			{ID: string(docker.FilterRunning), Label: i18n.T("docker.filter.running")},
			{ID: string(docker.FilterOther), Label: i18n.T("docker.filter.other")},
		},
		OnSelect: func(id string, ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.SetDockerFilter(ctx.Window, sessID, docker.ContainerFilter(id))
		},
	})

	budget := dockerTextBudget(w, th)
	var rows []gui.View
	for _, c := range snap.Containers {
		if !docker.MatchContainer(c, snap.Query, snap.Filter) {
			continue
		}
		rows = append(rows, containerRow(w, ctrl, tab, snap, c, th, budget))
	}
	if len(rows) == 0 {
		rows = append(rows, hintText(th, i18n.T("docker.containers_empty")))
	}

	list := gui.Column(layout.Flush(gui.ContainerCfg{
		ID:         "docker-container-list-" + tab.ID,
		Sizing:     gui.FillFill,
		Scrollable: true,
		ScrollMode: gui.ScrollVerticalOnly,
		Spacing:    gui.SpacingTight,
		Content:    rows,
	}))
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Spacing: gui.SpacingTight,
		Content: []gui.View{filters, list},
	}))
}

// dockerTextBudget is the pixel width left for name/summary after the
// status icon and panel padding.
func dockerTextBudget(w *gui.Window, th gui.Theme) float32 {
	if w == nil {
		return dockerPanelWidth - 64
	}
	iconW := w.TextWidth(gui.IconCheckCircle, th.TextStyleIconSmall)
	return dockerPanelWidth - dockerPadH*2 - iconW - float32(th.SpacingTight) - 8
}

func containerRow(w *gui.Window, ctrl *app.Controller, tab *app.Tab, snap app.DockerSnap, c docker.Container, th gui.Theme, budget float32) gui.View {
	sessID := tab.SessID
	expanded := snap.ExpandedID == c.ID
	busy := snap.Busy != ""
	statusStyle := th.TextStyleIconSmall
	statusGlyph := gui.IconMinus
	if c.Running() {
		statusGlyph = gui.IconCheckCircle
		statusStyle.Color = th.TextStyleSuccess.Color
	} else {
		statusStyle.Color = th.TextStyleSecondary.Color
	}
	name := c.Name
	if name == "" {
		name = shortID(c.ID)
	}
	summary := c.Image
	if c.Ports != "" {
		summary = c.Image + " · " + c.Ports
	}

	nameDisp := layout.Ellipsize(name, budget, func(s string) float32 {
		return w.TextWidth(s, th.TextStyleBody)
	})
	sumDisp := layout.Ellipsize(summary, budget, func(s string) float32 {
		return w.TextWidth(s, th.TextStyleSecondary)
	})
	nameTip, sumTip := "", ""
	if nameDisp != name {
		nameTip = name
	}
	if sumDisp != summary {
		sumTip = summary
	}

	header := gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "docker-ct-" + c.ID,
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(4, 0, 2, 0),
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				ID:        "docker-ct-status-" + c.ID,
				Text:      statusGlyph,
				TextStyle: statusStyle,
				Sizing:    gui.FitFit,
			}),
			gui.Column(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingTight,
				Content: []gui.View{
					layout.TipText("docker-ct-name-"+c.ID, nameTip, nameDisp, th.TextStyleBody),
					layout.TipText("docker-ct-sum-"+c.ID, sumTip, sumDisp, th.TextStyleSecondary),
				},
			})),
		},
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			ctrl.ToggleDockerExpand(ctx.Window, sessID, c.ID)
		},
	}))

	// Start / Restart / Stop stay on the list row; logs / shell / delete
	// remain in the expand pane.
	lifecycle := []gui.View{
		ghostBtn("docker-start-"+c.ID, i18n.T("docker.action.start"), busy || c.Running(), func(ctx gui.EventCtx) {
			ctrl.DockerStart(ctx.Window, sessID, c.ID)
		}),
		ghostBtn("docker-restart-"+c.ID, i18n.T("docker.action.restart"), busy, func(ctx gui.EventCtx) {
			ctrl.DockerRestart(ctx.Window, sessID, c.ID)
		}),
		ghostBtn("docker-stop-"+c.ID, i18n.T("docker.action.stop"), busy || !c.Running(), func(ctx gui.EventCtx) {
			ctrl.DockerStop(ctx.Window, sessID, c.ID)
		}),
	}
	actions := gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "docker-lifecycle-" + c.ID,
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(0, 0, 4, iconPadLeft(w, th)),
		Content: lifecycle,
	}))

	content := []gui.View{header, actions}
	if expanded {
		content = append(content, expandPane(ctrl, tab, snap, c, th))
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingTight,
		Content: content,
	}))
}

func iconPadLeft(w *gui.Window, th gui.Theme) float32 {
	if w == nil {
		return 24
	}
	return w.TextWidth(gui.IconCheckCircle, th.TextStyleIconSmall) + float32(th.SpacingTight)
}

func expandPane(ctrl *app.Controller, tab *app.Tab, snap app.DockerSnap, c docker.Container, th gui.Theme) gui.View {
	sessID := tab.SessID
	busy := snap.Busy != ""

	details := []gui.View{
		gui.Row(layout.Flush(gui.ContainerCfg{
			ID:      "docker-actions-" + c.ID,
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingTight,
			Content: []gui.View{
				ghostBtn("docker-logs-"+c.ID, i18n.T("docker.action.logs"), busy, func(ctx gui.EventCtx) {
					ctrl.DockerOpenLogs(ctx.Window, sessID, c.ID, c.Name)
				}),
				ghostBtn("docker-exec-"+c.ID, i18n.T("docker.action.exec"), busy || !c.Running(), func(ctx gui.EventCtx) {
					ctrl.DockerOpenShell(ctx.Window, sessID, c.ID, c.Name)
				}),
				ghostBtn("docker-rm-"+c.ID, i18n.T("docker.action.remove"), busy, func(ctx gui.EventCtx) {
					ctrl.DockerRemove(ctx.Window, sessID, c.ID, c.Name)
				}),
			},
		})),
	}
	switch {
	case snap.InspectErr != "":
		details = append(details, gui.Text(gui.TextCfg{
			Text: snap.InspectErr, TextStyle: th.TextStyleError, Mode: gui.TextModeWrap, Sizing: gui.FillFit,
		}))
	case snap.HasInspect:
		ins := snap.Inspect
		details = append(details, detailLine(th, i18n.T("docker.field.image"), ins.Image))
		details = append(details, detailLine(th, i18n.T("docker.field.command"), ins.Command))
		details = append(details, detailLine(th, i18n.T("docker.field.created"), ins.Created))
		details = append(details, detailLine(th, i18n.T("docker.field.restart"), ins.RestartPolicy))
		if len(ins.Ports) > 0 {
			details = append(details, detailLine(th, i18n.T("docker.field.ports"), strings.Join(ins.Ports, "\n")))
		}
		if len(ins.Mounts) > 0 {
			details = append(details, detailLine(th, i18n.T("docker.field.mounts"), strings.Join(ins.Mounts, "\n")))
		}
		if len(ins.Networks) > 0 {
			details = append(details, detailLine(th, i18n.T("docker.field.networks"), strings.Join(ins.Networks, ", ")))
		}
	default:
		details = append(details, hintText(th, i18n.T("docker.inspect_loading")))
	}

	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:      "docker-expand-" + c.ID,
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(8, 0, 8, 4),
		Color:   th.ColorBackground,
		Content: details,
	}))
}

func imagesBody(w *gui.Window, ctrl *app.Controller, tab *app.Tab, snap app.DockerSnap, th gui.Theme) gui.View {
	sessID := tab.SessID
	busy := snap.Busy != ""

	// Same left edge as the search field above: no extra horizontal pad.
	pullRow := gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "docker-pull-row-" + tab.ID,
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Content: []gui.View{
			gui.Input(gui.InputCfg{
				ID:          "docker-pull-ref-" + tab.ID,
				Text:        snap.PullRef,
				Placeholder: i18n.T("docker.pull_placeholder"),
				Sizing:      gui.FillFit,
				Disabled:    busy,
				OnTextChanged: func(v string, ctx gui.EventCtx) {
					ctrl.SetDockerPullRef(ctx.Window, sessID, v)
				},
				OnTextCommit: func(v string, reason gui.InputCommitReason, ctx gui.EventCtx) {
					if reason != gui.InputCommitEnter {
						return
					}
					ctx.Consume()
					ctrl.DockerPull(ctx.Window, sessID, v)
				},
			}),
			gui.Button(gui.ButtonCfg{
				ID:            "docker-prune-" + tab.ID,
				Label:         i18n.T("docker.action.prune"),
				Variant:       gui.ButtonGhost,
				FocusDisabled: true,
				Padding:       compactGhostPad,
				Disabled:      busy,
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					ctrl.DockerPruneImages(ctx.Window, sessID)
				},
			}),
		},
	}))

	budget := dockerImageTextBudget(w, th)
	var rows []gui.View
	for i, img := range snap.Images {
		if !docker.MatchImage(img, snap.Query) {
			continue
		}
		rows = append(rows, imageRow(w, ctrl, tab, img, i, busy, th, budget))
	}
	if len(rows) == 0 {
		rows = append(rows, hintText(th, i18n.T("docker.images_empty")))
	}
	list := gui.Column(layout.Flush(gui.ContainerCfg{
		ID:         "docker-image-list-" + tab.ID,
		Sizing:     gui.FillFill,
		Scrollable: true,
		ScrollMode: gui.ScrollVerticalOnly,
		Spacing:    gui.SpacingTight,
		Content:    rows,
	}))
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Spacing: gui.SpacingTight,
		Content: []gui.View{pullRow, list},
	}))
}

// dockerImageTextBudget leaves room for the delete button on the right.
func dockerImageTextBudget(w *gui.Window, th gui.Theme) float32 {
	if w == nil {
		return dockerPanelWidth - 96
	}
	btnW := w.TextWidth(i18n.T("docker.action.rmi"), th.TextStyleBody) + 16
	return dockerPanelWidth - dockerPadH*2 - btnW - float32(th.SpacingTight) - 8
}

func imageRow(w *gui.Window, ctrl *app.Controller, tab *app.Tab, img docker.Image, index int, busy bool, th gui.Theme, budget float32) gui.View {
	sessID := tab.SessID
	// Same image id can appear once per tag; index keeps widget ids unique.
	rowKey := img.ID + "-" + strconv.Itoa(index)
	title := img.Ref()
	if img.Dangling() {
		title = shortID(img.ID)
	}
	titleDisp := layout.Ellipsize(title, budget, func(s string) float32 {
		return w.TextWidth(s, th.TextStyleBody)
	})
	titleTip := ""
	if titleDisp != title {
		titleTip = title
	}
	return gui.Row(layout.Flush(gui.ContainerCfg{
		ID:      "docker-img-" + rowKey,
		Sizing:  gui.FillFit,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingTight,
		Padding: gui.NewPadding(4, 0, 4, 0),
		Content: []gui.View{
			gui.Column(layout.Flush(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingTight,
				Content: []gui.View{
					layout.TipText("docker-img-name-"+rowKey, titleTip, titleDisp, th.TextStyleBody),
					gui.Text(gui.TextCfg{Text: img.Size, TextStyle: th.TextStyleSecondary, Sizing: gui.FillFit}),
				},
			})),
			ghostBtn("docker-rmi-"+rowKey, i18n.T("docker.action.rmi"), busy, func(ctx gui.EventCtx) {
				ctrl.DockerRmi(ctx.Window, sessID, img)
			}),
		},
	}))
}

func ghostBtn(id, label string, disabled bool, onClick func(gui.EventCtx)) gui.View {
	return gui.Button(gui.ButtonCfg{
		ID:            id,
		Label:         label,
		Variant:       gui.ButtonGhost,
		FocusDisabled: true,
		Padding:       compactGhostPad,
		Disabled:      disabled,
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			onClick(ctx)
		},
	})
}

func detailLine(th gui.Theme, label, value string) gui.View {
	if strings.TrimSpace(value) == "" {
		value = "—"
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing: gui.FillFit,
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: label, TextStyle: th.TextStyleSecondary, Sizing: gui.FillFit}),
			gui.Text(gui.TextCfg{Text: value, TextStyle: th.TextStyleBody, Mode: gui.TextModeWrap, Sizing: gui.FillFit}),
		},
	}))
}

func hintText(th gui.Theme, text string) gui.View {
	return gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Padding: gui.NewPadding(8, 0, 8, 0),
		Content: []gui.View{
			gui.Label(text, th.TextStyleSecondary),
		},
	}))
}

func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
