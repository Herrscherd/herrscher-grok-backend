package grok

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-backend-kit/workspace"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const hostApprovalHook = `{
  "hooks": {
    "PreToolUse": [
      {
        "hooks": [
          {
            "command": "'/opt/herrscher/bin/herrscher' approve hook",
            "failClosed": true,
            "timeout": 900,
            "type": "command"
          }
        ],
        "matcher": "*"
      }
    ]
  }
}`

func prepareInto(t *testing.T, dir string, session contracts.Workspace) error {
	t.Helper()
	session.Dir = dir
	return workspacePreparer{}.PrepareWorkspace(context.Background(), session)
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func approvalHook(failClosed bool) contracts.Hook {
	return contracts.Hook{Event: "PreToolUse", Command: []string{"/opt/herrscher/bin/herrscher", "approve", "hook"}, FailClosed: failClosed}
}

func TestHookFileIsTheApprovalHookTheHostWrites(t *testing.T) {
	dir := t.TempDir()
	if err := prepareInto(t, dir, contracts.Workspace{Hooks: []contracts.Hook{approvalHook(true)}}); err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	if got := mustRead(t, filepath.Join(dir, hookFileRelative)); got != hostApprovalHook {
		t.Fatalf("hook file =\n%s\nwant the host's\n%s", got, hostApprovalHook)
	}
}

func TestHookFileCarriesTheTimeoutOfTheHook(t *testing.T) {
	dir := t.TempDir()
	hook := approvalHook(true)
	hook.Timeout = 90 * time.Second
	if err := prepareInto(t, dir, contracts.Workspace{Hooks: []contracts.Hook{hook}}); err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	want := strings.Replace(hostApprovalHook, `"timeout": 900`, `"timeout": 90`, 1)
	if got := mustRead(t, filepath.Join(dir, hookFileRelative)); got != want {
		t.Fatalf("hook file =\n%s\nwant\n%s", got, want)
	}
}

func TestFailClosedHookIsWrittenWithFailClosedTrue(t *testing.T) {
	dir := t.TempDir()
	if err := prepareInto(t, dir, contracts.Workspace{Hooks: []contracts.Hook{approvalHook(true)}}); err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	handler := firstHandler(t, mustRead(t, filepath.Join(dir, hookFileRelative)))
	if handler["failClosed"] != true {
		t.Fatalf("failClosed = %v, want true", handler["failClosed"])
	}
}

func TestHookWithoutFailClosedOmitsTheFlag(t *testing.T) {
	dir := t.TempDir()
	if err := prepareInto(t, dir, contracts.Workspace{Hooks: []contracts.Hook{approvalHook(false)}}); err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	if _, present := firstHandler(t, mustRead(t, filepath.Join(dir, hookFileRelative)))["failClosed"]; present {
		t.Fatal("a hook that does not fail closed carries failClosed")
	}
}

func TestHookOnAnEventTheFileCannotExpressIsRefused(t *testing.T) {
	for _, failClosed := range []bool{true, false} {
		dir := t.TempDir()
		hook := contracts.Hook{Event: "Stop", Command: []string{"guard"}, FailClosed: failClosed}
		err := prepareInto(t, dir, contracts.Workspace{Hooks: []contracts.Hook{hook}})
		if !errors.Is(err, ErrUnsupportedHook) {
			t.Fatalf("fail closed %v: err = %v, want ErrUnsupportedHook", failClosed, err)
		}
		if _, statErr := os.Stat(filepath.Join(dir, hookFileRelative)); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("fail closed %v: a hook file was written for a refused hook: %v", failClosed, statErr)
		}
	}
}

func TestHookWithoutEventOrCommandIsRefused(t *testing.T) {
	for _, hook := range []contracts.Hook{{Command: []string{"guard"}}, {Event: "PreToolUse"}} {
		if err := prepareInto(t, t.TempDir(), contracts.Workspace{Hooks: []contracts.Hook{hook}}); !errors.Is(err, ErrWorkspaceHook) {
			t.Fatalf("hook %+v: err = %v, want ErrWorkspaceHook", hook, err)
		}
	}
}

func TestCommandWordsReadBackAsTheSameArgv(t *testing.T) {
	argv := []string{"/my dir/herrscher", "approve", "hook", "it's", "$HOME", "--rtk"}
	script := "printf '%s\\n' " + workspace.ShellCommand(argv)
	out, err := exec.CommandContext(t.Context(), "sh", "-c", script).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n"), argv; !slices.Equal(got, want) {
		t.Fatalf("shell read back %q, want %q", got, want)
	}
}

func TestAgentsFileCarriesThePersonaAlone(t *testing.T) {
	dir := t.TempDir()
	if err := prepareInto(t, dir, contracts.Workspace{Instructions: contracts.Instructions{Persona: "Tu es Rho."}}); err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	if got := mustRead(t, filepath.Join(dir, workspace.AgentsFile)); got != "Tu es Rho." {
		t.Fatalf("AGENTS.md = %q, want the persona alone", got)
	}
}

func TestAgentsFileAppendsTheUserNotes(t *testing.T) {
	dir := t.TempDir()
	notes := "Préfère le tutoiement."
	if err := prepareInto(t, dir, contracts.Workspace{Instructions: contracts.Instructions{Persona: "Tu es Rho.", User: &notes}}); err != nil {
		t.Fatalf("PrepareWorkspace: %v", err)
	}
	if got, want := mustRead(t, filepath.Join(dir, workspace.AgentsFile)), "Tu es Rho.\n\n# User\n\n"+notes; got != want {
		t.Fatalf("AGENTS.md = %q, want %q", got, want)
	}
}

func TestHookFileLinkedOutOfTheWorkspaceIsRefused(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	victim := filepath.Join(outside, "victim.json")
	mustWrite(t, victim, "original")
	mustWrite(t, filepath.Join(dir, ".grok", "hooks", ".keep"), "")
	if err := os.Symlink(victim, filepath.Join(dir, hookFileRelative)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := prepareInto(t, dir, contracts.Workspace{Hooks: []contracts.Hook{approvalHook(true)}}); err == nil {
		t.Fatal("the hook file was written through a link out of the workspace")
	}
	if got := mustRead(t, victim); got != "original" {
		t.Fatalf("the file outside the workspace was overwritten: %q", got)
	}
}

func TestHookFileLinkedInsideTheWorkspaceIsRefused(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere.json")
	mustWrite(t, target, "original")
	mustWrite(t, filepath.Join(dir, ".grok", "hooks", ".keep"), "")
	if err := os.Symlink("../../elsewhere.json", filepath.Join(dir, hookFileRelative)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := prepareInto(t, dir, contracts.Workspace{Hooks: []contracts.Hook{approvalHook(true)}}); !errors.Is(err, workspace.ErrNotRegular) {
		t.Fatalf("err = %v, want workspace.ErrNotRegular for a link inside the workspace", err)
	}
	if got := mustRead(t, target); got != "original" {
		t.Fatalf("the file the link points to was overwritten: %q", got)
	}
}

func TestGrokFolderLinkedOutOfTheWorkspaceIsRefused(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, ".grok")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := prepareInto(t, dir, contracts.Workspace{Hooks: []contracts.Hook{approvalHook(true)}}); err == nil {
		t.Fatal("the .grok folder was followed out of the workspace")
	}
	if _, err := os.Stat(filepath.Join(outside, "hooks", "herrscher-approve.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a hook file appeared outside the workspace: %v", err)
	}
}

func TestEmptyWorkspaceDirectoryIsRefused(t *testing.T) {
	err := workspacePreparer{}.PrepareWorkspace(context.Background(), contracts.Workspace{})
	if !errors.Is(err, workspace.ErrNoDirectory) {
		t.Fatalf("err = %v, want workspace.ErrNoDirectory", err)
	}
}

func TestOwnedPathsAreTheFilesThePreparerWrites(t *testing.T) {
	want := []string{hookFileRelative, workspace.AgentsFile}
	if got := backendDeclaration().Owned.Worktree; !slices.Equal(got, want) {
		t.Fatalf("Owned.Worktree = %v, want %v", got, want)
	}
}

func firstHandler(t *testing.T, document string) map[string]any {
	t.Helper()
	var parsed struct {
		Hooks map[string][]struct {
			Hooks []map[string]any `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(document), &parsed); err != nil {
		t.Fatalf("hook file is not JSON: %v", err)
	}
	groups := parsed.Hooks["PreToolUse"]
	if len(groups) != 1 || len(groups[0].Hooks) != 1 {
		t.Fatalf("hook file = %s, want one PreToolUse group with one handler", document)
	}
	return groups[0].Hooks[0]
}
