package grok

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ErrInvalidSetting reports a setting whose value the factory cannot read.
var ErrInvalidSetting = errors.New("invalid grok setting")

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
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{
			Kind:        grokName,
			DisplayName: "Grok",
			Logo:        "grok",
			Category:    contracts.CategoryBackend,
			Status:      contracts.StatusLive,
			Config: []contracts.Setting{
				{Key: settingCmd, Env: envCmd, Help: "base command to run Grok Build", Default: defaultCmd},
				{Key: settingModel, Env: "GROK_MODEL", Help: "model override"},
				{Key: settingEffort, Env: "GROK_EFFORT", Help: "reasoning effort override: low, medium, high or xhigh"},
				{Key: settingDir, Env: "GROK_DIR", Help: "working directory"},
				{Key: settingResume, Help: "session id to resume, fed by the host at construction, never set by an operator"},
				{Key: settingEnv, Help: "per-session env injected at spawn (K=V per line); host-supplied, never from the environment"},
			},
			Models:       Models(),
			Capabilities: contracts.Capabilities{Gate: contracts.GrainTool},
		},
		Declaration: backendDeclaration(),
		Setup:       setupDeclaration(),
		Catalog:     setupCatalog{},
		UI:          uiFolder{},
		Discover:    discover,
		Probe:       probe,
		Limits:      limits,
		Backend: func(ctx context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
			effort, err := effortSetting(cfg)
			if err != nil {
				return nil, err
			}
			return NewBackend(ctx, Config{
				Cmd:      cfg.Get(settingCmd),
				Model:    cfg.Get(settingModel),
				Effort:   effort,
				Dir:      cfg.Get(settingDir),
				ResumeID: cfg.Get(settingResume),
				Env:      contracts.ParseEnvSetting(cfg.Get(settingEnv)),
			})
		},
	})
}

func effortSetting(cfg contracts.PluginConfig) (string, error) {
	effort := strings.TrimSpace(cfg.Get(settingEffort))
	if effort == "" || slices.Contains(Efforts(), effort) {
		return effort, nil
	}
	return "", fmt.Errorf("%w: effort=%q, want one of %s", ErrInvalidSetting, effort, strings.Join(Efforts(), ", "))
}
