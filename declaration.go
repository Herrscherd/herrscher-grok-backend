package grok

import (
	"github.com/Herrscherd/herrscher-backend-kit/workspace"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	grokCodeXAIKeyVariable = "GROK_CODE_XAI_API_KEY"
	xaiProvider            = "xai"
	xaiBaseURLSuffix       = "/v1"
	xaiBaseURL             = "https://api.x.ai"
	xaiTelemetryName       = "x_ai"
	grokUsageName          = "Grok"
	grokUsageGlyph         = "𝕏"
	grokUsageTone          = 0xe6e6e6
	grokUsageOrder         = 3
	grokSignedInPrefix     = "You are logged in with "
	loginIssuer            = "x.ai"
)

func backendDeclaration() *contracts.BackendDeclaration {
	return &contracts.BackendDeclaration{
		Login: contracts.LoginDeclaration{
			Command: []string{defaultCmd, "login"},
			Form:    contracts.LoginBrowser,
			Issuer:  loginIssuer,
		},
		Status: []string{defaultCmd, "models"},
		Home: contracts.HomeDeclaration{
			Env: envGrokHome,
			Dir: grokDirName,
		},
		Gateway: contracts.GatewayEnv{
			BaseURLEnv:    envAPIBaseURL,
			TokenEnv:      xaiKeyVariable,
			Provider:      xaiProvider,
			BaseURLSuffix: xaiBaseURLSuffix,
		},
		Usage: contracts.UsageDeclaration{
			Name:  grokUsageName,
			Glyph: grokUsageGlyph,
			Tone:  grokUsageTone,
			Order: grokUsageOrder,
		},
		Upstream: contracts.UpstreamDeclaration{
			BaseURL:   xaiBaseURL,
			Auth:      contracts.GatewayAuthBearer,
			Telemetry: xaiTelemetryName,
		},
		Approval:      approvalAliases(),
		LoginStatus:   grokLoginStatus{},
		StatusEnvDrop: []string{xaiKeyVariable, grokCodeXAIKeyVariable},
		Workspace:     workspacePreparer{},
		Owned: contracts.OwnedPaths{
			Worktree:    []string{hookFileRelative, workspace.AgentsFile},
			Overwritten: []string{hookFileRelative, workspace.AgentsFile},
		},
	}
}

func approvalAliases() map[string]string {
	return map[string]string{
		"run_terminal_command": "Bash",
		"read_file":            "Read",
		"hashline_read":        "Read",
		"search_replace":       "Edit",
		"hashline_edit":        "Edit",
		"write":                "Write",
		"grep":                 "Grep",
		"hashline_grep":        "Grep",
		"list_dir":             "LS",
		"todo_write":           "TodoWrite",
		"spawn_subagent":       "Task",
		"web_fetch":            "WebFetch",
		"web_search":           "WebSearch",
	}
}

type grokLoginStatus struct{}

func (grokLoginStatus) SignedIn(output []byte) (bool, error) {
	switch parseLoginState(string(output)) {
	case loginSession, loginAPIKey:
		return true, nil
	case loginNone:
		return false, nil
	case loginUnknown:
	}
	return false, contracts.ErrLoginStatusUnrecognised
}
