package grok

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func registeredGrokPlugin(t *testing.T) plugin.Plugin {
	t.Helper()
	plugins := plugin.Default.Plugins()
	for index := range plugins {
		if plugins[index].Manifest.Kind == grokName {
			return plugins[index]
		}
	}
	t.Fatalf("the grok plugin is not registered")
	return plugin.Plugin{}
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
	declared := registeredGrokPlugin(t)
	if err := contracts.ValidateManifestFacts(declared.Manifest); err != nil {
		t.Fatalf("manifest refused: %v", err)
	}
	if err := plugin.ValidateModelTexts(declared.Catalog, specsFromAgent(grokFixtureModels())); err != nil {
		t.Fatalf("model texts refused by the real catalog: %v", err)
	}
}

func TestGrokModelsCarryNoInventedText(t *testing.T) {
	specs := specsFromAgent(grokFixtureModels())
	if len(specs) != 2 {
		t.Fatalf("got %d models, want 2", len(specs))
	}
	for index := range specs {
		spec := specs[index]
		if spec.Description != "" || spec.Role != "" {
			t.Fatalf("%s: description %q, role %q; want none", spec.ID, spec.Description, spec.Role)
		}
	}
}
