package settings

import (
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/go-gui-org/go-gui/gui"

	"uuid"

	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/ai/tool"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/mcpserver"
	"github.com/ilaziness/vela/internal/usererr"
	"github.com/ilaziness/vela/ui/layout"
)

const aiTabFadeAnimID = "settings-ai-tab-fade"

func panelAI(w *gui.Window, d *Deps, st *State) gui.View {
	tabs := []gui.TabBarItem{
		{ID: aiTabGeneral, Label: i18n.T("settings.ai.tab_general")},
		{ID: aiTabTools, Label: i18n.T("settings.ai.tab_tools")},
		{ID: aiTabMCP, Label: i18n.T("settings.ai.open_mcp")},
		{ID: aiTabMCPServer, Label: i18n.T("settings.ai.tab_mcp_server")},
		{ID: aiTabSkills, Label: i18n.T("settings.ai.open_skills")},
	}
	var body gui.View
	switch st.AITab {
	case aiTabTools:
		body = aiToolsBody(w, d, st)
	case aiTabMCP:
		body = aiMCPBody(d, st)
	case aiTabSkills:
		body = aiSkillsBody(d, st)
	case aiTabMCPServer:
		body = aiMCPServerBody(d, st)
	default:
		body = aiGeneralBody(d, st)
	}
	// Only the section body fades; the tab bar stays put so the selection
	// does not flicker while the content arrives. It yields while the
	// outer nav fade runs: nested fades would multiply and darken the
	// panel against the rest of the settings body.
	layout.FadeUnder(w, navFadeAnimID, aiTabFadeAnimID, st.AITab, &st.AITabKey, &st.AITabFade)
	body = layout.Fade(layout.FadeAlpha(w, aiTabFadeAnimID, st.AITabFade), gui.FillFit, body)
	return panelScrollColumn(navAI, i18n.T("settings.ai.title"), []gui.View{
		gui.TabBar(gui.TabBarCfg{
			ID:       "settings-ai-tabs",
			Selected: st.AITab,
			Items:    tabs,
			OnSelect: func(id string, ctx gui.EventCtx) {
				ctx.Consume()
				s := gui.State[State](ctx.Window)
				s.AITab = id
				if id == aiTabMCP || id == aiTabSkills {
					refreshLists(s, d)
				}
				if id == aiTabMCPServer && d.Agent != nil {
					s.MCPStatus = d.Agent.MCPServerStatus()
				}
			},
		}),
		body,
	})
}

func aiGeneralBody(d *Deps, st *State) gui.View {
	c := &st.AI
	rows := []gui.View{
		switchRow("settings-ai-enable", i18n.T("settings.ai.enable"), c.Enabled, func(gui.EventCtx) { c.Enabled = !c.Enabled }),
		formRowHelp("settings-ai-temp", i18n.T("settings.ai.temperature"),
			strconv.FormatFloat(c.Temperature, 'f', -1, 64), "",
			i18n.T("settings.ai.temperature_help"), false, func(v string) {
				if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					c.Temperature = n
				}
			}),
		formRowHelp("settings-ai-tokens", i18n.T("settings.ai.max_tokens"),
			strconv.Itoa(c.MaxTokens), "",
			i18n.T("settings.ai.max_tokens_help"), false, func(v string) {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					c.MaxTokens = n
				}
			}),
		switchRow("settings-ai-echo", i18n.T("settings.ai.echo_commands"), c.EchoSSHCommands, func(gui.EventCtx) {
			c.EchoSSHCommands = !c.EchoSSHCommands
		}),
		saveBtn("settings-ai-save", i18n.T("common.save"), st.Busy, func(ctx gui.EventCtx) {
			ctx.Consume()
			saveAIGeneral(ctx.Window, d)
		}),
		aiProvidersSection(d, st),
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingMedium,
		Content: rows,
	}))
}

func aiProvidersSection(d *Deps, st *State) gui.View {
	th := gui.CurrentTheme()
	header := gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing: gui.FillFit,
		VAlign: gui.VAlignMiddle,
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      i18n.T("settings.ai.providers_title"),
				TextStyle: th.TextStyleBody.Bold(),
				Sizing:    gui.FillFit,
			}),
			gui.Button(gui.ButtonCfg{
				ID:       "settings-ai-provider-add",
				Variant:  gui.ButtonSecondary,
				Disabled: st.Busy,
				A11YCfg:  gui.A11YCfg{A11YLabel: i18n.T("settings.ai.provider_add")},
				Content: []gui.View{
					gui.Text(gui.TextCfg{
						Text:      gui.IconPlus,
						TextStyle: th.TextStyleIconSmall,
					}),
				},
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					s := gui.State[State](ctx.Window)
					s.AIProviders = append(s.AIProviders, AIProviderDraft{
						Config: ai.ProviderConfig{
							ID:       uuid.New().String(),
							Provider: ai.ProviderOpenAI,
						},
						Expanded: true,
						IsNew:    true,
					})
				},
			}),
		},
	}))

	items := []gui.View{header}
	if len(st.AIProviders) == 0 {
		items = append(items, gui.Label(i18n.T("settings.ai.provider_empty"), th.TextStyleSecondary))
	}
	for i := range st.AIProviders {
		items = append(items, aiProviderRow(d, st, i))
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Content: items,
	}))
}

func aiProviderSummary(cfg ai.ProviderConfig) string {
	label := ai.ProviderLabel(cfg.Provider)
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return label + " · " + i18n.T("settings.ai.provider_new")
	}
	return label + " · " + model
}

func aiProviderRow(d *Deps, st *State, idx int) gui.View {
	th := gui.CurrentTheme()
	item := &st.AIProviders[idx]
	id := item.Config.ID
	summary := aiProviderSummary(item.Config)
	chevron := gui.IconDropRight
	if item.Expanded {
		chevron = gui.IconDropDown
	}

	headRow := gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		VAlign:  gui.VAlignMiddle,
		Content: []gui.View{
			gui.Button(gui.ButtonCfg{
				ID:      "settings-ai-provider-toggle-" + strconv.Itoa(idx),
				Variant: gui.ButtonGhost,
				Sizing:  gui.FillFit,
				HAlign:  gui.Some(gui.HAlignStart),
				Content: []gui.View{
					gui.Row(layout.Flush(gui.ContainerCfg{
						Sizing:  gui.FitFit,
						Spacing: gui.SpacingSmall,
						VAlign:  gui.VAlignMiddle,
						Content: []gui.View{
							gui.Text(gui.TextCfg{
								Text:      chevron,
								TextStyle: th.TextStyleIconSmall,
							}),
							gui.Text(gui.TextCfg{
								Text:      summary,
								TextStyle: th.TextStyleBody,
							}),
						},
					})),
				},
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					s := gui.State[State](ctx.Window)
					if idx < len(s.AIProviders) && s.AIProviders[idx].Config.ID == id {
						s.AIProviders[idx].Expanded = !s.AIProviders[idx].Expanded
					}
				},
			}),
			gui.Button(gui.ButtonCfg{
				ID:       "settings-ai-provider-del-" + strconv.Itoa(idx),
				Variant:  gui.ButtonGhost,
				Disabled: st.Busy,
				A11YCfg:  gui.A11YCfg{A11YLabel: i18n.T("common.delete")},
				Content: []gui.View{
					gui.Text(gui.TextCfg{
						Text:      gui.IconTrash,
						TextStyle: th.TextStyleIconSmall,
					}),
				},
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					s := gui.State[State](ctx.Window)
					if idx >= len(s.AIProviders) || s.AIProviders[idx].Config.ID != id {
						return
					}
					if s.AIProviders[idx].IsNew {
						s.AIProviders = append(s.AIProviders[:idx], s.AIProviders[idx+1:]...)
						return
					}
					dangerConfirmDialog(
						ctx.Window,
						i18n.T("settings.ai.provider_delete_title"),
						i18n.T("settings.ai.provider_delete_body"),
						summary,
						func(win *gui.Window) {
							deleteAIProvider(win, d, id)
						},
					)
				},
			}),
		},
	}))

	cardContent := []gui.View{headRow}
	if item.Expanded {
		providers := ai.GetAllProviders()
		opts := make([]gui.SelectOption, 0, len(providers))
		for _, p := range providers {
			opts = append(opts, gui.SelectOption{Label: p.Label, Value: p.Name})
		}
		c := &item.Config
		form := gui.Column(layout.Flush(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingMedium,
			Padding: gui.NewPadding(4, 0, 0, 0),
			Content: []gui.View{
				gui.Select(gui.SelectCfg{
					ID:       "settings-ai-provider-type-" + strconv.Itoa(idx),
					Label:    i18n.T("settings.ai.provider"),
					Selected: []string{string(c.Provider)},
					Options:  opts,
					Sizing:   gui.FillFit,
					OnSelect: func(vals []string, ctx gui.EventCtx) {
						ctx.Consume()
						if len(vals) == 0 {
							return
						}
						s := gui.State[State](ctx.Window)
						if idx < len(s.AIProviders) && s.AIProviders[idx].Config.ID == id {
							s.AIProviders[idx].Config.Provider = ai.Provider(vals[0])
						}
					},
				}),
				formRow("settings-ai-provider-model-"+strconv.Itoa(idx), i18n.T("settings.ai.model"), c.Model,
					i18n.T("settings.ai.model_placeholder"), false, func(v string) { c.Model = v }),
				formRow("settings-ai-provider-endpoint-"+strconv.Itoa(idx), i18n.T("settings.ai.endpoint"), c.Endpoint,
					i18n.T("settings.ai.endpoint_placeholder"), false, func(v string) { c.Endpoint = v }),
				formRow("settings-ai-provider-key-"+strconv.Itoa(idx), i18n.T("settings.ai.api_key"), c.APIKey,
					secretPlaceholder(c.APIKey, c.APIKeyEncrypted, i18n.T("settings.ai.api_key")),
					true, func(v string) { c.APIKey = v }),
				saveBtn("settings-ai-provider-save-"+strconv.Itoa(idx), i18n.T("common.save"), st.Busy, func(ctx gui.EventCtx) {
					ctx.Consume()
					saveAIProvider(ctx.Window, d, id)
				}),
			},
		}))
		cardContent = append(cardContent, form)
	}

	return gui.Column(layout.Flush(gui.ContainerCfg{
		ID:          "settings-ai-provider-row-" + strconv.Itoa(idx),
		Sizing:      gui.FillFit,
		Spacing:     gui.SpacingSmall,
		Padding:     gui.PadVH(8, 10),
		Color:       th.ColorPanel,
		ColorBorder: th.ColorBorder,
		SizeBorder:  gui.BorderPx(1),
		Radius:      gui.RadiusSmall,
		Content:     cardContent,
	}))
}

// aiToolsBody is the tools tab: one accordion card per Genkit tool group,
// so the settings read as separate sections instead of one flat form. The
// save button stays outside the cards and persists all tool settings.
func aiToolsBody(w *gui.Window, d *Deps, st *State) gui.View {
	rows := []gui.View{
		aiToolSection(w, st, "filesystem", i18n.T("settings.ai.tools.local_files"), func() gui.View {
			return aiToolFilesystemBody(d, st)
		}),
		aiToolSection(w, st, tool.WebSearch, i18n.T("settings.ai.search_title"), func() gui.View {
			return aiToolSearchBody(st)
		}),
		saveBtn("settings-ai-tools-save", i18n.T("common.save"), st.Busy, func(ctx gui.EventCtx) {
			ctx.Consume()
			saveAI(ctx.Window, d)
		}),
	}
	return toolColumn(rows)
}

// toolColumn stacks tool settings rows with the shared compact spacing.
func toolColumn(rows []gui.View) gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Content: rows,
	}))
}

// aiToolSection wraps one tool group's settings in an accordion card. The
// header shows only the friendly group name; the panel itself supplies the
// disclosure arrow and the hover tint.
func aiToolSection(w *gui.Window, st *State, key, title string, body func() gui.View) gui.View {
	th := gui.CurrentTheme()
	animID := "settings-ai-accordion-" + key
	return layout.Accordion(w, layout.AccordionCfg{
		ID:     "settings-ai-tool-" + key,
		AnimID: animID,
		Card:   st.AIToolCards[key],
		Head: gui.Text(gui.TextCfg{
			Text:      title,
			TextStyle: th.TextStyleBody.Bold(),
			Sizing:    gui.FillFit,
		}),
		Body:        body,
		Padding:     gui.PadVH(8, 10),
		Radius:      gui.RadiusSmall,
		BodyPadding: gui.NewPadding(0, th.PaddingSmall.Right, 6, th.PaddingSmall.Left),
		// The header is a mouse target: keeping it focusable leaves an accent
		// focus ring around the clicked row.
		FocusDisabled: true,
		OnToggle: func(ctx gui.EventCtx) {
			ctx.Consume()
			layout.ToggleAccordion(ctx.Window, animID, toolCard(gui.State[State](ctx.Window), key))
		},
	})
}

// toolCard lazily creates the accordion state of one tool panel; a missing
// entry means the panel has never been toggled and rests collapsed.
func toolCard(st *State, key string) *layout.AccordionCard {
	if st.AIToolCards == nil {
		st.AIToolCards = map[string]*layout.AccordionCard{}
	}
	c, ok := st.AIToolCards[key]
	if !ok {
		c = &layout.AccordionCard{}
		st.AIToolCards[key] = c
	}
	return c
}

// aiToolFilesystemBody holds the allowlist for the local file tools
// (read_local_file / write_local_file / list_local_directory).
func aiToolFilesystemBody(d *Deps, st *State) gui.View {
	c := &st.AI
	th := gui.CurrentTheme()
	rows := []gui.View{
		gui.Label(i18n.T("settings.ai.filesystem_help"), th.TextStyleSecondary),
	}
	if len(c.Filesystem.AllowedDirs) == 0 {
		rows = append(rows, gui.Label(i18n.T("settings.ai.filesystem_empty"), th.TextStyleSecondary))
	}
	for i, dir := range c.Filesystem.AllowedDirs {
		path := dir
		idx := i
		rows = append(rows, gui.Row(layout.Flush(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingSmall,
			VAlign:  gui.VAlignMiddle,
			Content: []gui.View{
				gui.Text(gui.TextCfg{
					Text:      path,
					TextStyle: th.TextStyleBody,
					Sizing:    gui.FillFit,
				}),
				gui.Button(gui.ButtonCfg{
					ID:      "settings-ai-dir-del-" + strconv.Itoa(idx),
					Variant: gui.ButtonGhost,
					A11YCfg: gui.A11YCfg{A11YLabel: i18n.T("common.delete")},
					Content: []gui.View{
						gui.Text(gui.TextCfg{
							Text:      gui.IconClose,
							TextStyle: th.TextStyleIconSmall,
						}),
					},
					OnClick: func(ctx gui.EventCtx) {
						ctx.Consume()
						removeAllowedDir(gui.State[State](ctx.Window), path)
					},
				}),
			},
		})))
	}
	rows = append(rows, gui.Button(gui.ButtonCfg{
		ID:      "settings-ai-add-dir",
		Variant: gui.ButtonSecondary,
		Label:   i18n.T("settings.ai.filesystem_add"),
		OnClick: func(ctx gui.EventCtx) {
			ctx.Consume()
			ctx.Window.InWindowFolderDialog(gui.NativeFolderDialogCfg{
				Title:    i18n.T("settings.ai.filesystem_title"),
				StartDir: d.Store.LastDialogDir(),
				OnDone: func(res gui.NativeDialogResult, win *gui.Window) {
					if res.Status != gui.DialogOK || len(res.Paths) == 0 {
						return
					}
					d.Store.RememberDialogPath(res.Paths[0].Path)
					if err := addAllowedDir(gui.State[State](win), res.Paths[0].Path); err != nil {
						toastErr(win, err)
					}
				},
			})
		},
	}))
	return toolColumn(rows)
}

// aiToolSearchBody holds the web_search tool settings: provider and API key.
func aiToolSearchBody(st *State) gui.View {
	c := &st.AI
	searchOpts := []gui.SelectOption{{Label: i18n.T("settings.ai.search_none"), Value: ""}}
	for _, p := range tool.GetAllSearchProviders() {
		searchOpts = append(searchOpts, gui.SelectOption{Label: p.Label, Value: string(p.Name)})
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingMedium,
		Content: []gui.View{
			gui.Select(gui.SelectCfg{
				ID:       "settings-ai-search",
				Label:    i18n.T("settings.ai.search_provider"),
				Selected: []string{string(c.WebSearch.Provider)},
				Options:  searchOpts,
				Sizing:   gui.FillFit,
				OnSelect: func(vals []string, ctx gui.EventCtx) {
					ctx.Consume()
					if len(vals) > 0 {
						gui.State[State](ctx.Window).AI.WebSearch.Provider = tool.SearchProvider(vals[0])
					}
				},
			}),
			formRow("settings-ai-search-key", i18n.T("settings.ai.api_key"), c.WebSearch.APIKey,
				secretPlaceholder(c.WebSearch.APIKey, c.WebSearch.APIKeyEncrypted, i18n.T("settings.ai.api_key")),
				true, func(v string) {
					c.WebSearch.APIKey = v
				}),
		},
	}))
}

func addAllowedDir(st *State, path string) error {
	abs, err := tool.ValidateAllowedDir(path)
	if err != nil {
		return err
	}
	for _, existing := range st.AI.Filesystem.AllowedDirs {
		if sameDirPath(existing, abs) {
			return nil
		}
	}
	st.AI.Filesystem.AllowedDirs = append(st.AI.Filesystem.AllowedDirs, abs)
	return nil
}

func removeAllowedDir(st *State, path string) {
	out := st.AI.Filesystem.AllowedDirs[:0]
	for _, d := range st.AI.Filesystem.AllowedDirs {
		if !sameDirPath(d, path) {
			out = append(out, d)
		}
	}
	st.AI.Filesystem.AllowedDirs = out
}

func sameDirPath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func aiMCPBody(d *Deps, st *State) gui.View {
	rows := []gui.View{aiMCPActions(d)}
	if len(st.MCPServers) == 0 {
		rows = append(rows, gui.Label(i18n.T("settings.ai.mcp_empty"), gui.CurrentTheme().TextStyleSecondary))
	}
	for i := range st.MCPServers {
		srv := st.MCPServers[i]
		name := srv.Name
		enabled := srv.IsEnabled()
		label := name
		if enabled {
			label += " — " + i18n.T("settings.ai.mcp_on")
		} else {
			label += " — " + i18n.T("settings.ai.mcp_off")
		}
		rows = append(rows, switchListRow("settings-mcp-"+name, label, enabled, func(ctx gui.EventCtx) {
			next := !enabled
			if err := ai.SaveMCPEnabled(d.Store.UserDataDir(), name, next); err != nil {
				toastErr(ctx.Window, err)
				return
			}
			refreshLists(gui.State[State](ctx.Window), d)
		}))
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Content: rows,
	}))
}

// aiMCPServerBody edits the built-in MCP server (streamable HTTP on
// loopback): enable switch, port, optional bearer access key, live status.
func aiMCPServerBody(d *Deps, st *State) gui.View {
	c := &st.AI.MCPServer
	th := gui.CurrentTheme()
	port := c.Port
	if port <= 0 {
		port = ai.DefaultMCPServerPort
	}
	addr := "http://127.0.0.1:" + strconv.Itoa(port) + "/mcp"

	statusText := i18n.T("settings.ai.mcp_server_status_stopped")
	switch {
	case st.MCPStatus.Err != "":
		statusText = i18n.T("settings.ai.mcp_server_status_error") + ": " + st.MCPStatus.Err
	case st.MCPStatus.Running:
		statusText = i18n.T("settings.ai.mcp_server_status_running") + " — " + st.MCPStatus.Addr
	}

	keySet := strings.TrimSpace(c.AccessKey) != "" || strings.TrimSpace(c.AccessKeyHash) != ""
	keyRows := []gui.View{
		formRow("settings-ai-mcpserver-key", i18n.T("settings.ai.mcp_server_access_key"), c.AccessKey,
			secretPlaceholder(c.AccessKey, c.AccessKeyHash, i18n.T("settings.ai.mcp_server_access_key_ph")),
			true, func(v string) {
				c.AccessKey = v
				if strings.TrimSpace(v) != "" {
					st.MCPKeyCleared = false
				}
			}),
	}
	if strings.TrimSpace(c.AccessKeyHash) != "" || st.MCPKeyCleared {
		keyRows = append(keyRows, aiLinkRow(gui.Button(gui.ButtonCfg{
			ID:      "settings-ai-mcpserver-clear-key",
			Variant: gui.ButtonGhost,
			Label:   i18n.T("settings.ai.mcp_server_clear_key"),
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				s := gui.State[State](ctx.Window)
				s.MCPKeyCleared = true
				s.AI.MCPServer.AccessKey = ""
				s.AI.MCPServer.AccessKeyHash = ""
			},
		})))
	}
	if c.Enabled && !keySet {
		keyRows = append(keyRows, gui.Text(gui.TextCfg{
			Text:      i18n.T("settings.ai.mcp_server_risk"),
			TextStyle: th.TextStyleWarning,
			Mode:      gui.TextModeWrap,
			Sizing:    gui.FillFit,
		}))
	}

	// Build config example JSON
	exampleJSON := buildMCPServerExampleJSON(port, keySet)
	exampleLines := strings.Split(exampleJSON, "\n")
	exampleViews := make([]gui.View, 0, len(exampleLines))
	for _, line := range exampleLines {
		exampleViews = append(exampleViews, gui.Label(line, th.TextStyleBody))
	}
	keyRows = append(keyRows,
		gui.Label(i18n.T("settings.ai.mcp_server_example"), th.TextStyleSecondary),
		gui.Column(layout.Flush(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingTight,
			Content: exampleViews,
		})),
		aiLinkRow(gui.Button(gui.ButtonCfg{
			ID:      "settings-ai-mcpserver-copy-example",
			Variant: gui.ButtonGhost,
			Label:   i18n.T("settings.ai.mcp_server_copy_example"),
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				ctx.Window.SetClipboard(exampleJSON)
				toastOK(ctx.Window, i18n.T("common.copied"))
			},
		})),
	)

	portText := ""
	if c.Port > 0 {
		portText = strconv.Itoa(c.Port)
	}
	rows := []gui.View{
		gui.Label(i18n.T("settings.ai.mcp_server_endpoint")+": "+addr, th.TextStyleBody),
		gui.Label(statusText, th.TextStyleSecondary),
		switchRow("settings-ai-mcpserver-enable", i18n.T("settings.ai.mcp_server_enable"), c.Enabled, func(gui.EventCtx) {
			c.Enabled = !c.Enabled
		}),
		formRow("settings-ai-mcpserver-port", i18n.T("settings.ai.mcp_server_port"), portText,
			strconv.Itoa(ai.DefaultMCPServerPort), false, func(v string) {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					c.Port = n
				}
			}),
		gui.Column(layout.Flush(gui.ContainerCfg{
			Sizing:  gui.FillFit,
			Spacing: gui.SpacingSmall,
			Content: keyRows,
		})),
		saveBtn("settings-ai-mcpserver-save", i18n.T("common.save"), st.Busy, func(ctx gui.EventCtx) {
			ctx.Consume()
			saveAI(ctx.Window, d)
		}),
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingMedium,
		Content: rows,
	}))
}

func aiSkillsBody(d *Deps, st *State) gui.View {
	rows := []gui.View{aiSkillsActions(d)}
	if len(st.Skills) == 0 {
		rows = append(rows, gui.Label(i18n.T("settings.ai.skills_empty"), gui.CurrentTheme().TextStyleSecondary))
	}
	for i := range st.Skills {
		sk := st.Skills[i]
		name := sk.Name
		enabled := sk.Enabled
		label := name
		if enabled {
			label += " — " + i18n.T("settings.ai.skill_on")
		} else {
			label += " — " + i18n.T("settings.ai.skill_off")
		}
		th := gui.CurrentTheme()
		rows = append(rows, switchListRow("settings-skill-"+name, label, enabled, func(ctx gui.EventCtx) {
			next := !enabled
			if err := ai.SetSkillEnabled(d.Store.UserDataDir(), name, next); err != nil {
				toastErr(ctx.Window, err)
				return
			}
			refreshLists(gui.State[State](ctx.Window), d)
		}, layout.IconTipButton(layout.IconTipButtonCfg{
			ID:        "settings-skill-open-" + name,
			Glyph:     gui.IconFolder,
			Tip:       i18n.T("settings.ai.open_skill_dir"),
			Th:        th,
			Variant:   gui.ButtonGhost,
			Icon:      th.TextStyleIconSmall,
			Padding:   gui.PaddingNone,
			Placement: layout.TipBelow,
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				if err := d.Agent.OpenSkillDir(name); err != nil {
					toastErr(ctx.Window, err)
				}
			},
		})))
	}
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Content: rows,
	}))
}

func buildMCPServerExampleJSON(port int, hasKey bool) string {
	endpoint := "http://127.0.0.1:" + strconv.Itoa(port) + "/mcp"
	if hasKey {
		return "{\n" +
			"  \"mcpServers\": {\n" +
			"    \"vela\": {\n" +
			"      \"url\": \"" + endpoint + "\",\n" +
			"      \"headers\": {\n" +
			"        \"Authorization\": \"Bearer <your-key>\"\n" +
			"      }\n" +
			"    }\n" +
			"  }\n" +
			"}"
	}
	return "{\n" +
		"  \"mcpServers\": {\n" +
		"    \"vela\": {\n" +
		"      \"url\": \"" + endpoint + "\"\n" +
		"    }\n" +
		"  }\n" +
		"}"
}

func aiLinkRow(btns ...gui.View) gui.View {
	return gui.Row(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Content: btns,
	}))
}

func aiMCPActions(d *Deps) gui.View {
	return aiLinkRow(
		gui.Button(gui.ButtonCfg{
			ID:      "settings-ai-mcp-open-config",
			Variant: gui.ButtonGhost,
			Label:   i18n.T("settings.ai.open_config"),
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				if err := d.Agent.OpenMCPConfig(); err != nil {
					toastErr(ctx.Window, err)
				}
			},
		}),
		gui.Button(gui.ButtonCfg{
			ID:      "settings-ai-mcp-refresh",
			Variant: gui.ButtonGhost,
			Label:   i18n.T("common.refresh"),
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				w := ctx.Window
				refreshLists(gui.State[State](w), d)
				go func() {
					_, err := d.Agent.ReloadMCPServers()
					w.QueueCommand(func(win *gui.Window) {
						if err != nil {
							toastErr(win, err)
						}
					})
				}()
			},
		}),
	)
}

func aiSkillsActions(d *Deps) gui.View {
	return aiLinkRow(
		gui.Button(gui.ButtonCfg{
			ID:      "settings-ai-skills-open-dir",
			Variant: gui.ButtonGhost,
			Label:   i18n.T("settings.ai.open_dir"),
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				if err := d.Agent.OpenSkillsDir(); err != nil {
					toastErr(ctx.Window, err)
				}
			},
		}),
		gui.Button(gui.ButtonCfg{
			ID:      "settings-ai-skills-refresh",
			Variant: gui.ButtonGhost,
			Label:   i18n.T("common.refresh"),
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				w := ctx.Window
				refreshLists(gui.State[State](w), d)
				go func() {
					err := d.Agent.ReloadSkills()
					w.QueueCommand(func(win *gui.Window) {
						if err != nil {
							toastErr(win, err)
						}
					})
				}()
			},
		}),
	)
}

func runAISave(
	w *gui.Window,
	d *Deps,
	needsVault, needsEncrypt bool,
	work func() error,
	onSuccess func(*gui.Window, *State),
) {
	st := gui.State[State](w)
	run := func() {
		st.Busy = true
		go func() {
			var err error
			if d != nil && d.Agent != nil {
				err = d.Agent.WithMCPConfigLock(work)
			} else {
				err = work()
			}
			w.QueueCommand(func(win *gui.Window) {
				s := gui.State[State](win)
				s.Busy = false
				if err != nil {
					toastErr(win, err)
					return
				}
				if onSuccess != nil {
					onSuccess(win, s)
				}
				if d.Ctrl != nil {
					d.Ctrl.AgentReloadConfig()
				}
			})
		}()
	}
	if needsVault {
		reason := i18n.T("password.decrypt_api_key")
		if needsEncrypt {
			reason = i18n.T("password.encrypt_api_key")
		}
		withVault(w, d, reason, run)
		return
	}
	run()
}

func activeReloadNeedsVault(d *Deps, cfg ai.Config) bool {
	if !cfg.Enabled || d == nil || d.Store == nil {
		return false
	}
	return cfg.NeedsVaultForProvider(d.Store.AgentProviderID())
}

func saveAIGeneral(w *gui.Window, d *Deps) {
	st := gui.State[State](w)
	draft := st.AI
	merged := d.Store.Config.AI
	merged.Enabled = draft.Enabled
	merged.Temperature = draft.Temperature
	merged.MaxTokens = draft.MaxTokens
	merged.EchoSSHCommands = draft.EchoSSHCommands
	needsVault := merged.Enabled && (activeReloadNeedsVault(d, merged) || strings.TrimSpace(merged.WebSearch.APIKeyEncrypted) != "")

	runAISave(w, d, needsVault, false, func() error {
		d.Store.Config.AI = merged
		return d.Store.Save()
	}, func(win *gui.Window, s *State) {
		s.AI.Enabled = merged.Enabled
		s.AI.Temperature = merged.Temperature
		s.AI.MaxTokens = merged.MaxTokens
		s.AI.EchoSSHCommands = merged.EchoSSHCommands
		toastOK(win, i18n.T("settings.ai.save_success"))
	})
}

func saveAIProvider(w *gui.Window, d *Deps, providerID string) {
	st := gui.State[State](w)
	idx := -1
	for i := range st.AIProviders {
		if st.AIProviders[i].Config.ID == providerID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	draft := st.AIProviders[idx].Config
	draft.Model = strings.TrimSpace(draft.Model)
	draft.Endpoint = strings.TrimSpace(draft.Endpoint)
	if draft.Model == "" {
		toastErr(w, usererr.Coded("settings.ai.provider_model_required", "Model is required"))
		return
	}
	if ai.ProviderNeedsEndpoint(draft.Provider) && draft.Endpoint == "" {
		toastErr(w, usererr.Coded("settings.ai.provider_endpoint_required", "Endpoint is required for this provider"))
		return
	}

	needsSecret := strings.TrimSpace(draft.APIKey) != ""
	needsVault := needsSecret || (d.Store.Config.AI.Enabled && (draft.NeedsVault() || activeReloadNeedsVault(d, d.Store.Config.AI)))
	runAISave(w, d, needsVault, needsSecret, func() error {
		cfg := d.Store.Config.AI
		var prevEnc string
		for _, p := range cfg.Providers {
			if p.ID == draft.ID {
				prevEnc = p.APIKeyEncrypted
				break
			}
		}
		if strings.TrimSpace(draft.APIKey) != "" {
			enc, err := encryptOrKeep(d, draft.APIKey, "", prevEnc)
			if err != nil {
				return err
			}
			draft.APIKeyEncrypted = enc
			draft.APIKey = ""
		} else if draft.APIKeyEncrypted == "" {
			draft.APIKeyEncrypted = prevEnc
		}
		updated := false
		for i := range cfg.Providers {
			if cfg.Providers[i].ID == draft.ID {
				cfg.Providers[i] = draft
				updated = true
				break
			}
		}
		if !updated {
			cfg.Providers = append(cfg.Providers, draft)
		}
		d.Store.Config.AI = cfg
		return d.Store.Save()
	}, func(win *gui.Window, s *State) {
		for i := range s.AIProviders {
			if s.AIProviders[i].Config.ID == draft.ID {
				draft.APIKey = ""
				s.AIProviders[i].Config = draft
				s.AIProviders[i].IsNew = false
				s.AIProviders[i].Expanded = false
				break
			}
		}
		s.AI.Providers = append([]ai.ProviderConfig(nil), d.Store.Config.AI.Providers...)
		toastOK(win, i18n.T("settings.ai.save_success"))
	})
}

func deleteAIProvider(w *gui.Window, d *Deps, providerID string) {
	needsVault := activeReloadNeedsVault(d, d.Store.Config.AI)
	runAISave(w, d, needsVault, false, func() error {
		cfg := d.Store.Config.AI
		next := make([]ai.ProviderConfig, 0, len(cfg.Providers))
		for _, p := range cfg.Providers {
			if p.ID != providerID {
				next = append(next, p)
			}
		}
		cfg.Providers = next
		d.Store.Config.AI = cfg
		return d.Store.Save()
	}, func(win *gui.Window, s *State) {
		filtered := s.AIProviders[:0]
		for _, item := range s.AIProviders {
			if item.Config.ID != providerID {
				filtered = append(filtered, item)
			}
		}
		s.AIProviders = filtered
		s.AI.Providers = append([]ai.ProviderConfig(nil), d.Store.Config.AI.Providers...)
		toastOK(win, i18n.T("settings.ai.provider_deleted"))
	})
}

func saveAI(w *gui.Window, d *Deps) {
	st := gui.State[State](w)
	incoming := st.AI
	mcpKeyCleared := st.MCPKeyCleared
	needsSecret := strings.TrimSpace(incoming.WebSearch.APIKey) != ""
	needsVault := needsSecret ||
		(d.Store.Config.AI.Enabled && (strings.TrimSpace(incoming.WebSearch.APIKeyEncrypted) != "" || activeReloadNeedsVault(d, d.Store.Config.AI)))

	var savedCfg ai.Config
	runAISave(w, d, needsVault, needsSecret, func() error {
		prev := d.Store.Config.AI
		cfg := prev
		cfg.Filesystem = incoming.Filesystem
		cfg.WebSearch = incoming.WebSearch
		cfg.MCPServer = incoming.MCPServer
		var err error
		cfg, err = applyAISecrets(d, cfg, prev)
		if err != nil {
			return err
		}
		cfg.Filesystem.AllowedDirs = tool.SanitizeAllowedDirs(cfg.Filesystem.AllowedDirs)
		if !tool.ValidSearchProvider(cfg.WebSearch.Provider) {
			cfg.WebSearch.Provider = ""
			cfg.WebSearch.APIKey = ""
			cfg.WebSearch.APIKeyEncrypted = ""
		}
		// MCP access key is a bearer token: persist only its hash.
		switch {
		case strings.TrimSpace(cfg.MCPServer.AccessKey) != "":
			cfg.MCPServer.AccessKeyHash = mcpserver.HashAccessKey(cfg.MCPServer.AccessKey)
		case mcpKeyCleared:
			cfg.MCPServer.AccessKeyHash = ""
		case cfg.MCPServer.AccessKeyHash == "":
			cfg.MCPServer.AccessKeyHash = prev.MCPServer.AccessKeyHash
		}
		cfg.MCPServer.AccessKey = ""
		cfg.MCPServer.Normalize()
		d.Store.Config.AI = cfg
		if err := d.Store.Save(); err != nil {
			return err
		}
		savedCfg = cfg
		return nil
	}, func(win *gui.Window, s *State) {
		savedCfg.APIKey = ""
		savedCfg.WebSearch.APIKey = ""
		s.MCPKeyCleared = false
		s.AI = savedCfg
		if d.Agent != nil {
			go func() {
				d.Agent.SyncMCPServer()
				win.QueueCommand(func(w2 *gui.Window) {
					gui.State[State](w2).MCPStatus = d.Agent.MCPServerStatus()
				})
			}()
		}
		toastOK(win, i18n.T("settings.ai.save_success"))
	})
}

func applyAISecrets(d *Deps, cfg, prev ai.Config) (ai.Config, error) {
	if strings.TrimSpace(cfg.WebSearch.APIKey) != "" {
		enc, err := encryptOrKeep(d, cfg.WebSearch.APIKey, "", prev.WebSearch.APIKeyEncrypted)
		if err != nil {
			return cfg, err
		}
		cfg.WebSearch.APIKeyEncrypted = enc
		cfg.WebSearch.APIKey = ""
	} else if cfg.WebSearch.APIKeyEncrypted == "" && cfg.WebSearch.Provider == prev.WebSearch.Provider {
		cfg.WebSearch.APIKeyEncrypted = prev.WebSearch.APIKeyEncrypted
	}
	return cfg, nil
}
