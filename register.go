package grok

import (
	"context"
	"strings"

	"github.com/Herrscherd/herrscher-backend-kit/assets"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const (
	settingCmd    = "cmd"
	settingModel  = "model"
	settingEffort = "effort"
	settingDir    = "dir"
	settingResume = "resume"
	settingEnv    = "env"
	envCmd        = "GROK_CMD"
	grokName      = "grok"
	envGrokHome   = "GROK_HOME"
	grokDirName   = ".grok"
)

func init() {
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{
			Kind:        grokName,
			DisplayName: "Grok",
			Logo:        "grok",
			Category:    contracts.CategoryBackend,
			Status:      contracts.StatusLive,
			Maker:       "xAI",
			Access:      contracts.AccessBoth,
			Config: []contracts.Setting{
				{Key: settingCmd, Env: envCmd, Help: "base command to run Grok Build", Default: defaultCmd},
				{Key: settingModel, Env: "GROK_MODEL", Help: "model override"},
				{Key: settingEffort, Env: "GROK_EFFORT", Help: "reasoning effort override, one the model supports"},
				{Key: settingDir, Env: "GROK_DIR", Help: "working directory"},
				{Key: settingResume, Help: "session id to resume, fed by the host at construction, never set by an operator"},
				{Key: settingEnv, Help: "per-session env injected at spawn (K=V per line); host-supplied, never from the environment"},
			},
			Capabilities: contracts.Capabilities{Gate: contracts.GrainTool},
		},
		Declaration: backendDeclaration(),
		Setup:       setupDeclaration(),
		Catalog:     assets.Folder{Files: setupFiles, Name: "setup"},
		UI:          assets.Folder{Files: uiFiles, Name: "ui"},
		Discover:    discover,
		Probe:       probe,
		Limits:      limits,
		Backend: func(ctx context.Context, cfg contracts.PluginConfig) (backend.Backend, error) {
			return NewBackend(ctx, Config{
				Cmd:      cfg.Get(settingCmd),
				Model:    cfg.Get(settingModel),
				Effort:   strings.TrimSpace(cfg.Get(settingEffort)),
				Dir:      cfg.Get(settingDir),
				ResumeID: cfg.Get(settingResume),
				Env:      backend.ParseEnvSetting(cfg.Get(settingEnv)),
			})
		},
	})
}
