package grok

import "testing"

func TestBackendDeclarationIsValid(t *testing.T) {
	if err := backendDeclaration().Validate(); err != nil {
		t.Fatalf("declaration does not validate: %v", err)
	}
}

func TestBackendDeclarationDeclaresNoStatus(t *testing.T) {
	if status := backendDeclaration().Status; status != nil {
		t.Fatalf("status = %v, want none: grok has no verifiable auth subcommand", status)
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
		"signed in":    {output: "You are logged in with a@example.test", wantSigned: true},
		"api key":      {output: "You are using XAI_API_KEY.\n", wantSigned: true},
		"not signed":   {output: "You are not authenticated.", wantSigned: false},
		"unrecognised": {output: "hello", wantErr: true},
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
