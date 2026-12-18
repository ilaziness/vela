package dockerui

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"

	"github.com/ilaziness/vela/internal/docker"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/ui/app"
	"github.com/ilaziness/vela/ui/layout"
)

// dockerSidebarHost simulates the session-tool Sidebar owning width.
func dockerSidebarHost(panel gui.View) gui.View {
	return gui.Column(layout.Flush(gui.ContainerCfg{
		Sizing:  gui.FixedFill,
		Width:   dockerPanelWidth,
		Content: []gui.View{panel},
	}))
}

func TestDockerPanelNoRuntime(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)

	ctrl := &app.Controller{}
	ctrl.SeedDockerSnapForTest("sess1", app.DockerSnap{
		Probed:  true,
		Runtime: docker.RuntimeNone,
		Section: docker.SectionContainers,
		Filter:  docker.FilterAll,
	})
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 480,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return dockerSidebarHost(DockerPanel(w, ctrl, tab))
			})
		},
	})
	png := filepath.Join(t.TempDir(), "docker-empty.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	panel := mustFind(t, win, root, "docker-panel-tab1")
	if panel.Shape.Width != dockerPanelWidth {
		t.Fatalf("width=%.1f want %.1f", panel.Shape.Width, dockerPanelWidth)
	}
	_ = mustFind(t, win, root, "docker-title-tab1")
	_ = mustFind(t, win, root, "docker-refresh-tab1")
}

func TestDockerPanelContainerRowAndFilterBounds(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	ctrl := &app.Controller{}
	ctrl.SeedDockerSnapForTest("sess1", app.DockerSnap{
		Probed:  true,
		Runtime: docker.RuntimeDocker,
		Section: docker.SectionContainers,
		Filter:  docker.FilterAll,
		Containers: []docker.Container{{
			ID: "abc123", Name: "web", Image: "nginx:latest",
			State: "running", Status: "Up 1h", Ports: "80:80",
		}},
	})
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 480,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return dockerSidebarHost(DockerPanel(w, ctrl, tab))
			})
		},
	})
	png := filepath.Join(t.TempDir(), "docker-row.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	panel := mustFind(t, win, root, "docker-panel-tab1")
	if panel.Shape.Width != dockerPanelWidth {
		t.Fatalf("width=%.1f want %.1f", panel.Shape.Width, dockerPanelWidth)
	}
	row := mustFind(t, win, root, "docker-ct-abc123")
	if row.Shape.Height < 20 {
		t.Fatalf("row height too small: %.1f", row.Shape.Height)
	}
	status := mustFind(t, win, root, "docker-ct-status-abc123")
	if status.Shape.TC == nil || status.Shape.TC.TextStyle.Color.A == 0 {
		t.Fatal("status icon missing colored text style")
	}

	filter := mustFind(t, win, root, "docker-filter-tab1")
	panelRight := panel.Shape.X + panel.Shape.Width
	filterRight := filter.Shape.X + filter.Shape.Width
	t.Logf("panel x=%.1f w=%.1f filter x=%.1f w=%.1f",
		panel.Shape.X, panel.Shape.Width, filter.Shape.X, filter.Shape.Width)
	if filterRight > panelRight+1 {
		t.Fatalf("filter overflows panel: filterRight=%.1f panelRight=%.1f", filterRight, panelRight)
	}
	if filter.Shape.Width > panel.Shape.Width-dockerPadH {
		t.Fatalf("filter too wide: %.1f", filter.Shape.Width)
	}
	// Compact boxed chips: the theme's default tab padding made the
	// filter taller than the controls above it.
	if filter.Shape.Height > 24 {
		t.Fatalf("filter too tall: %.1f", filter.Shape.Height)
	}
}

func TestDockerPanelRuntimeSwitcher(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	ctrl := &app.Controller{}
	ctrl.SeedDockerSnapForTest("sess1", app.DockerSnap{
		Probed:    true,
		Runtime:   docker.RuntimeDocker,
		Available: []docker.Runtime{docker.RuntimeDocker, docker.RuntimePodman},
		Section:   docker.SectionContainers,
		Filter:    docker.FilterAll,
	})
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 240,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return dockerSidebarHost(DockerPanel(w, ctrl, tab))
			})
		},
	})
	if err := soft.RenderToPNG(win, 2, filepath.Join(t.TempDir(), "docker-runtime.png")); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	switcher := mustFind(t, win, root, "docker-runtime-tab1")
	panel := mustFind(t, win, root, "docker-panel-tab1")
	if switcher.Shape.X+switcher.Shape.Width > panel.Shape.X+panel.Shape.Width+1 {
		t.Fatalf("runtime switcher overflows panel")
	}
	if _, ok := findLeaf(win, root, "docker-title-tab1"); ok {
		t.Fatal("plain title should be hidden when both runtimes exist")
	}
}

func TestDockerPanelLifecycleOutsideExpand(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	ctrl := &app.Controller{}
	ctrl.SeedDockerSnapForTest("sess1", app.DockerSnap{
		Probed:  true,
		Runtime: docker.RuntimeDocker,
		Section: docker.SectionContainers,
		Filter:  docker.FilterAll,
		Containers: []docker.Container{{
			ID: "abc123", Name: "web", Image: "nginx:latest",
			State: "running", Status: "Up 1h",
			Ports: "0.0.0.0:10080->1935/tcp, 0.0.0.0:18080->8080/tcp, 0.0.0.0:1985->1985/tcp",
		}},
	})
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 480,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return dockerSidebarHost(DockerPanel(w, ctrl, tab))
			})
		},
	})
	if err := soft.RenderToPNG(win, 2, filepath.Join(t.TempDir(), "docker-life.png")); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	_ = mustFind(t, win, root, "docker-lifecycle-abc123")
	_ = mustFind(t, win, root, "docker-start-abc123")
	_ = mustFind(t, win, root, "docker-restart-abc123")
	_ = mustFind(t, win, root, "docker-stop-abc123")
	if _, ok := findLeaf(win, root, "docker-actions-abc123"); ok {
		t.Fatal("detail actions must stay collapsed until expand")
	}
	sum := mustFind(t, win, root, "docker-ct-sum-abc123")
	if sum.Shape.Height > 28 {
		t.Fatalf("summary should be single-line, height=%.1f", sum.Shape.Height)
	}
}

func TestDockerPanelBusyKeepsRefresh(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	ctrl := &app.Controller{}
	ctrl.SeedDockerSnapForTest("sess1", app.DockerSnap{
		Probed:  true,
		Runtime: docker.RuntimeDocker,
		Section: docker.SectionContainers,
		Filter:  docker.FilterAll,
		Busy:    i18n.T("docker.busy.refresh"),
	})
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 240,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return dockerSidebarHost(DockerPanel(w, ctrl, tab))
			})
		},
	})
	if err := soft.RenderToPNG(win, 2, filepath.Join(t.TempDir(), "docker-busy.png")); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	_ = mustFind(t, win, root, "docker-refresh-tab1")
	if _, ok := findLeaf(win, root, "docker-busy-tab1"); ok {
		t.Fatal("busy text must not replace header refresh slot")
	}
}

func TestDockerPanelImageNameEllipsis(t *testing.T) {
	i18n.SetLanguage(i18n.LangEn)
	ctrl := &app.Controller{}
	longName := "docker.io/provectuslabs/kafka-ui-with-a-very-long-repository-path:latest"
	ctrl.SeedDockerSnapForTest("sess1", app.DockerSnap{
		Probed:  true,
		Runtime: docker.RuntimeDocker,
		Section: docker.SectionImages,
		Filter:  docker.FilterAll,
		Images: []docker.Image{{
			ID: "sha256:abc123def456", Repository: "docker.io/provectuslabs/kafka-ui-with-a-very-long-repository-path",
			Tag: "latest", Size: "830MB",
		}},
	})
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 360,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return dockerSidebarHost(DockerPanel(w, ctrl, tab))
			})
		},
	})
	if err := soft.RenderToPNG(win, 2, filepath.Join(t.TempDir(), "docker-img-ellip.png")); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	name := mustFind(t, win, root, "docker-img-name-sha256:abc123def456-0")
	if name.Shape.Height > 28 {
		t.Fatalf("image name should be single-line, height=%.1f", name.Shape.Height)
	}
	_ = longName
}

func TestDockerPanelPullAlignsWithSearch(t *testing.T) {
	i18n.SetLanguage(i18n.LangZhCN)
	ctrl := &app.Controller{}
	ctrl.SeedDockerSnapForTest("sess1", app.DockerSnap{
		Probed:  true,
		Runtime: docker.RuntimeDocker,
		Section: docker.SectionImages,
		Filter:  docker.FilterAll,
		Images: []docker.Image{{
			ID: "sha256:aaa", Repository: "nginx", Tag: "latest", Size: "100MB",
		}},
	})
	tab := &app.Tab{ID: "tab1", SessID: "sess1"}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  400,
		Height: 480,
		State:  &app.State{},
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(w *gui.Window) gui.View {
				return dockerSidebarHost(DockerPanel(w, ctrl, tab))
			})
		},
	})
	if err := soft.RenderToPNG(win, 2, filepath.Join(t.TempDir(), "docker-pull.png")); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	search := mustFind(t, win, root, "docker-search-tab1")
	pull := mustFind(t, win, root, "docker-pull-ref-tab1")
	t.Logf("search.x=%.1f pull.x=%.1f", search.Shape.X, pull.Shape.X)
	if math.Abs(float64(search.Shape.X-pull.Shape.X)) > 2 {
		t.Fatalf("pull input not left-aligned with search: search.x=%.1f pull.x=%.1f",
			search.Shape.X, pull.Shape.X)
	}
}

func mustFind(t *testing.T, win *gui.Window, root *gui.Layout, leaf string) *gui.Layout {
	t.Helper()
	ly, ok := findLeaf(win, root, leaf)
	if !ok {
		t.Fatalf("no layout for leaf %q", leaf)
	}
	return ly
}

func findLeaf(win *gui.Window, root *gui.Layout, leaf string) (*gui.Layout, bool) {
	ids := win.ResolveID(leaf)
	for _, id := range ids {
		if ly, ok := root.FindByID(id); ok && ly.Shape != nil {
			return ly, true
		}
	}
	return nil, false
}
