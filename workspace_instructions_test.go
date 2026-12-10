package grok

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestWorkspaceWritesNoAgentsFileWithoutInstructions(t *testing.T) {
	dir := t.TempDir()
	if err := prepareInto(t, dir, contracts.Workspace{}); err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, agentsFileRelative)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s written for a workspace without instructions: %v", agentsFileRelative, err)
	}
}
