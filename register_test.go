package grok

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func grokPlugin(t *testing.T) plugin.Plugin {
	t.Helper()
	plugins := plugin.Default.Backends()
	for index := range plugins {
		if plugins[index].Manifest.Kind == grokName {
			return plugins[index]
		}
	}
	t.Fatal("the grok plugin is not registered")
	return plugin.Plugin{}
}

func TestManifestDeclaresAValidGatedBackend(t *testing.T) {
	manifest := grokPlugin(t).Manifest
	if manifest.Category != contracts.CategoryBackend || manifest.Capabilities.Gate != contracts.GrainTool {
		t.Fatalf("manifest = %+v, want a backend that gates every tool call", manifest)
	}
}

func TestFactoryLeavesTheEffortToTheCLI(t *testing.T) {
	declared := grokPlugin(t)
	backend, err := declared.Backend(t.Context(), contracts.PluginConfig{Settings: map[string]string{settingEffort: " newest ", settingResume: "sess"}})
	if err != nil {
		t.Fatal(err)
	}
	stream, isStream := backend.(*streamResponder)
	if !isStream || stream.effort != "newest" || stream.ResumeToken() != "sess" {
		t.Fatalf("backend = %+v, want the trimmed effort and the resumed session", backend)
	}
}

func TestManifestDeclaresDisplayIdentity(t *testing.T) {
	for _, p := range plugin.Default.Backends() {
		if p.Manifest.Kind != "grok" {
			continue
		}
		if p.Manifest.DisplayName != "Grok" || p.Manifest.Logo != "grok" {
			t.Fatalf("display identity = %q/%q, want Grok/grok", p.Manifest.DisplayName, p.Manifest.Logo)
		}
		return
	}
	t.Fatal("grok did not self-register into plugin.Default")
}
