package grok

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestBackendDeclarationIsValid(t *testing.T) {
	if err := backendDeclaration().Validate(); err != nil {
		t.Fatalf("declaration does not validate: %v", err)
	}
}

func TestBackendDeclarationReadsTheLoginFromItsModelsCommand(t *testing.T) {
	if status := backendDeclaration().Status; !slices.Equal(status, []string{"grok", "models"}) {
		t.Fatalf("status = %v, want grok models, whose output names the login", status)
	}
}

func TestBackendDeclarationRoutesTheXAIPool(t *testing.T) {
	gateway := backendDeclaration().Gateway
	if gateway.BaseURLEnv != "GROK_XAI_API_BASE_URL" || gateway.TokenEnv != "XAI_API_KEY" || gateway.Provider != "xai" || gateway.BaseURLSuffix != "/v1" {
		t.Fatalf("gateway = %+v, want the xAI variables, provider xai and suffix /v1", gateway)
	}
}

func TestBackendDeclarationNamesItsUsage(t *testing.T) {
	usage := backendDeclaration().Usage
	if usage.Name != "Grok" || usage.Glyph != "𝕏" || usage.Tone != 0xe6e6e6 {
		t.Fatalf("usage = %+v, want Grok, 𝕏 and tone 0xe6e6e6", usage)
	}
}

func TestBackendDeclarationDropsTheKeyVariablesForStatus(t *testing.T) {
	drop := backendDeclaration().StatusEnvDrop
	if len(drop) != 2 || drop[0] != "XAI_API_KEY" || drop[1] != "GROK_CODE_XAI_API_KEY" {
		t.Fatalf("StatusEnvDrop = %v, want XAI_API_KEY and GROK_CODE_XAI_API_KEY", drop)
	}
}

func TestGrokLoginStatusReadsItsOutput(t *testing.T) {
	tests := map[string]struct {
		output     string
		wantSigned bool
		wantErr    bool
	}{
		"signed in":      {output: "You are logged in with a@example.test", wantSigned: true},
		"api key":        {output: "You are using XAI_API_KEY.\n", wantSigned: true},
		"not signed":     {output: "You are not authenticated.", wantSigned: false},
		"after a notice": {output: "A new version is available.\n\nYou are not authenticated.\n", wantSigned: false},
		"unrecognised":   {output: "hello", wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			signed, err := grokLoginStatus{}.SignedIn([]byte(tt.output))
			if (err != nil) != tt.wantErr || signed != tt.wantSigned {
				t.Fatalf("SignedIn(%q) = %v, %v; want %v, error %v", tt.output, signed, err, tt.wantSigned, tt.wantErr)
			}
		})
	}
}

func TestBackendDeclarationGuardsItsToolsUnderTheRuleNames(t *testing.T) {
	aliases := backendDeclaration().Approval
	for tool, want := range map[string]string{
		"run_terminal_command": "Bash",
		"write":                "Write",
		"search_replace":       "Edit",
		"hashline_edit":        "Edit",
	} {
		if aliases[tool] != want {
			t.Errorf("alias of %s = %q, want %q: the call would run unasked", tool, aliases[tool], want)
		}
	}
}

func TestBackendDeclarationSendsItsKeysToXAI(t *testing.T) {
	want := contracts.UpstreamDeclaration{BaseURL: "https://api.x.ai", Auth: contracts.GatewayAuthBearer, Telemetry: "x_ai"}
	if got := backendDeclaration().Upstream; got != want {
		t.Fatalf("upstream = %+v, want %+v", got, want)
	}
}
