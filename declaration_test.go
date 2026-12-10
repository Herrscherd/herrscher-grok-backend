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
