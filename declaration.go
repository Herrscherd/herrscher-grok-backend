package grok

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	grokCodeXAIKeyVariable = "GROK_CODE_XAI_API_KEY"
	xaiProvider            = "xai"
	xaiBaseURLSuffix       = "/v1"
	grokUsageName          = "Grok"
	grokUsageGlyph         = "𝕏"
	grokUsageTone          = 0xe6e6e6
	grokUsageOrder         = 3
	grokSignedInPrefix     = "You are logged in with "
	grokUsingAPIKeyPrefix  = "You are using XAI_API_KEY."
	grokNotSignedInPrefix  = "You are not authenticated."
)

func backendDeclaration() *contracts.BackendDeclaration {
	return &contracts.BackendDeclaration{
		Login: contracts.LoginDeclaration{
			Command: []string{defaultCmd, "login"},
			Form:    contracts.LoginBrowser,
		},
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
		LoginStatus:   grokLoginStatus{},
		StatusEnvDrop: []string{xaiKeyVariable, grokCodeXAIKeyVariable},
		Workspace:     workspacePreparer{},
		Owned: contracts.OwnedPaths{
			Worktree:    []string{hookFileRelative, agentsFileRelative},
			Overwritten: []string{hookFileRelative, agentsFileRelative},
		},
	}
}

type grokLoginStatus struct{}

func (grokLoginStatus) SignedIn(output []byte) (bool, error) {
	text := strings.TrimSpace(string(output))
	switch {
	case strings.HasPrefix(text, grokSignedInPrefix), strings.HasPrefix(text, grokUsingAPIKeyPrefix):
		return true, nil
	case strings.HasPrefix(text, grokNotSignedInPrefix):
		return false, nil
	}
	return false, contracts.ErrLoginStatusUnrecognised
}
