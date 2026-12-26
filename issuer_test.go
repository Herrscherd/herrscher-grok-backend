package grok

import "testing"

func TestDeclarationNamesTheXAILoginIssuer(t *testing.T) {
	if got := backendDeclaration().Login.Issuer; got != "x.ai" {
		t.Fatalf("Login.Issuer = %q, want x.ai", got)
	}
}
