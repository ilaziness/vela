package agent

import (
	"path/filepath"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/agent"
	"github.com/ilaziness/vela/internal/ai"
	"github.com/ilaziness/vela/internal/config"
	"github.com/ilaziness/vela/internal/i18n"
	agentmodel "github.com/ilaziness/vela/ui/agent/model"
	"github.com/ilaziness/vela/ui/app"
)

func TestComposerModelSelectBeforeSend(t *testing.T) {
	i18n.SetLanguage("zh-CN")
	store := &config.Store{
		Config: &config.Config{
			General: config.GeneralConfig{UserDataDir: t.TempDir()},
			AI: ai.Config{
				Enabled: true,
				Providers: []ai.ProviderConfig{
					{ID: "p1", Provider: ai.ProviderOpenAI, Model: "gpt-4o"},
					{ID: "p2", Provider: ai.ProviderOllama, Model: "llama3.2"},
				},
			},
		},
	}
	svc := agent.New(agent.Deps{Store: store, Logger: zap.NewNop()})
	ctrl := app.NewController(nil, nil, zap.NewNop())
	ctrl.SetAgent(svc)
	st := &app.State{
		AgentOpen:               true,
		AgentSessionID:          "s1",
		AgentChat:               agentmodel.NewChat("s1"),
		AgentSelectedProviderID: "p1",
	}

	win := gui.NewTestWindow(t, gui.WindowCfg{
		Width:  380,
		Height: 520,
		State:  st,
		OnInit: func(w *gui.Window) {
			ctrl.SetWindow(w)
			w.SetView(func(win *gui.Window) gui.View {
				return Panel(win, ctrl)
			})
		},
	})

	png := filepath.Join(t.TempDir(), "agent-model-select.png")
	if err := soft.RenderToPNG(win, 2, png); err != nil {
		t.Fatal(err)
	}
	root := win.TestRender(nil)
	selIDs := win.ResolveID("agent-model-select")
	sendIDs := win.ResolveID("agent-send")
	if len(selIDs) == 0 || len(sendIDs) == 0 {
		t.Fatalf("missing controls: select=%v send=%v", selIDs, sendIDs)
	}
	selLy, ok1 := root.FindByID(selIDs[0])
	sendLy, ok2 := root.FindByID(sendIDs[0])
	if !ok1 || !ok2 {
		t.Fatalf("layout lookup failed: ok1=%v ok2=%v", ok1, ok2)
	}
	if selLy.Shape.Width <= 0 || selLy.Shape.Height <= 0 {
		t.Fatalf("invalid select shape: %+v", selLy.Shape)
	}
	if selLy.Shape.X+selLy.Shape.Width > sendLy.Shape.X {
		t.Fatalf("model select (%+v) should sit to the left of send (%+v)", selLy.Shape, sendLy.Shape)
	}
}
