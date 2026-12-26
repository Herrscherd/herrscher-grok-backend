package grok

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func registeredGrokPlugin(t *testing.T) contracts.Plugin {
	t.Helper()
	for _, plugin := range contracts.Default.Plugins() {
		if plugin.Manifest.Kind == grokName {
			return plugin
		}
	}
	t.Fatalf("the grok plugin is not registered")
	return contracts.Plugin{}
}

func grokFixtureModels() acpModelState {
	return acpModelState{
		CurrentModelID:  "grok-4.7",
		AvailableModels: []acpModel{{ModelID: "grok-4.7", Name: "Grok 4.7"}, {ModelID: "grok-4.7-fast", Name: "Grok 4.7 Fast"}},
	}
}

func TestGrokManifestDeclaresItsMakerAndAccess(t *testing.T) {
	manifest := registeredGrokPlugin(t).Manifest
	if manifest.Maker != "xAI" || manifest.Access != contracts.AccessBoth {
		t.Fatalf("maker %q, access %q; want xAI, both", manifest.Maker, manifest.Access)
	}
}

func TestGrokManifestAndCatalogPassTheContractChecks(t *testing.T) {
	plugin := registeredGrokPlugin(t)
	if err := contracts.ValidateManifestFacts(plugin.Manifest); err != nil {
		t.Fatalf("manifest refused: %v", err)
	}
	if err := contracts.ValidateModelTexts(plugin.Catalog, specsFromAgent(grokFixtureModels())); err != nil {
		t.Fatalf("model texts refused by the real catalog: %v", err)
	}
}

func TestGrokModelsCarryNoInventedText(t *testing.T) {
	specs := specsFromAgent(grokFixtureModels())
	if len(specs) != 2 {
		t.Fatalf("got %d models, want 2", len(specs))
	}
	for _, spec := range specs {
		if spec.Description != "" || spec.Role != "" {
			t.Fatalf("%s: description %q, role %q; want none", spec.ID, spec.Description, spec.Role)
		}
	}
}
