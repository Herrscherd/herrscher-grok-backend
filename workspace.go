package grok

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	hookFileRelative       = ".grok/hooks/herrscher-approve.json"
	agentsFileRelative     = "AGENTS.md"
	userNotesHeading       = "\n\n# User\n\n"
	hooksKey               = "hooks"
	matcherKey             = "matcher"
	typeKey                = "type"
	commandKey             = "command"
	commandType            = "command"
	timeoutKey             = "timeout"
	failClosedKey          = "failClosed"
	hookMatchAll           = "*"
	hookTimeoutSeconds     = 900
	preToolUseEvent        = "PreToolUse"
	workspaceFileMode      = 0o600
	workspaceDirMode       = 0o700
	workspaceStagingSuffix = ".staging"
	shellSafeCharacters    = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%+=:,./-_"
)

var (
	// ErrWorkspaceDirEmpty reports a workspace prepared with no directory to write into.
	ErrWorkspaceDirEmpty = errors.New("workspace directory is empty")
	// ErrWorkspaceHook reports a hook that declares no event or no command.
	ErrWorkspaceHook = errors.New("hook declares no event or no command")
	// ErrUnsupportedHook reports a hook on an event Grok Build's hook file cannot express, which is refused rather than dropped.
	ErrUnsupportedHook = errors.New("grok hook file cannot express this event")
	// ErrWorkspacePath reports a workspace file that is not a regular file, such as a link or a folder.
	ErrWorkspacePath = errors.New("workspace file is not a regular file")
)

type workspacePreparer struct{}

func (workspacePreparer) PrepareWorkspace(_ context.Context, workspace contracts.Workspace) error {
	if workspace.Dir == "" {
		return ErrWorkspaceDirEmpty
	}
	if err := os.MkdirAll(workspace.Dir, workspaceDirMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(workspace.Dir)
	if err != nil {
		return err
	}
	if err := writeWorkspaceFiles(root, workspace); err != nil {
		return errors.Join(err, root.Close())
	}
	return root.Close()
}

func writeWorkspaceFiles(root *os.Root, workspace contracts.Workspace) error {
	hooks, err := renderHookFile(workspace.Hooks)
	if err != nil {
		return fmt.Errorf("hook file: %w", err)
	}
	if err := writeWorkspaceFile(root, hookFileRelative, hooks); err != nil {
		return fmt.Errorf("hook file: %w", err)
	}
	if err := writeAgents(root, workspace.Instructions); err != nil {
		return fmt.Errorf("agents: %w", err)
	}
	return nil
}

func renderHookFile(hooks []contracts.Hook) ([]byte, error) {
	groups := []map[string]any{}
	for _, hook := range hooks {
		if err := checkHook(hook); err != nil {
			return nil, err
		}
		groups = append(groups, hookGroup(hook))
	}
	return json.MarshalIndent(map[string]any{hooksKey: map[string]any{preToolUseEvent: groups}}, "", "  ")
}

func hookGroup(hook contracts.Hook) map[string]any {
	handler := map[string]any{
		typeKey:    commandType,
		commandKey: commandLine(hook.Command),
		timeoutKey: hookTimeout(hook),
	}
	if hook.FailClosed {
		handler[failClosedKey] = true
	}
	return map[string]any{matcherKey: hookMatchAll, hooksKey: []map[string]any{handler}}
}

func hookTimeout(hook contracts.Hook) int64 {
	if hook.Timeout <= 0 {
		return hookTimeoutSeconds
	}
	return int64((hook.Timeout + time.Second - 1) / time.Second)
}

func checkHook(hook contracts.Hook) error {
	if hook.Event == "" || len(hook.Command) == 0 {
		return ErrWorkspaceHook
	}
	if hook.Event != preToolUseEvent {
		return fmt.Errorf("%w: %s", ErrUnsupportedHook, hook.Event)
	}
	return nil
}

func commandLine(argv []string) string {
	words := []string{quoteWord(argv[0])}
	for _, word := range argv[1:] {
		words = append(words, plainOrQuoted(word))
	}
	return strings.Join(words, " ")
}

func quoteWord(word string) string {
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

func plainOrQuoted(word string) string {
	if isShellSafe(word) {
		return word
	}
	return quoteWord(word)
}

func isShellSafe(word string) bool {
	if word == "" {
		return false
	}
	for index := range len(word) {
		if !strings.ContainsRune(shellSafeCharacters, rune(word[index])) {
			return false
		}
	}
	return true
}

func writeAgents(root *os.Root, instructions contracts.Instructions) error {
	if instructions.Persona == "" && instructions.User == nil {
		return nil
	}
	content := instructions.Persona
	if instructions.User != nil {
		content += userNotesHeading + *instructions.User
	}
	return writeWorkspaceFile(root, agentsFileRelative, []byte(content))
}

func writeWorkspaceFile(root *os.Root, relative string, content []byte) error {
	if err := root.MkdirAll(filepath.Dir(relative), workspaceDirMode); err != nil {
		return err
	}
	if err := refuseNonRegular(root, relative); err != nil {
		return err
	}
	staged := relative + workspaceStagingSuffix
	if err := root.Remove(staged); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeStagedFile(root, staged, content); err != nil {
		return errors.Join(err, root.Remove(staged))
	}
	return root.Rename(staged, relative)
}

func refuseNonRegular(root *os.Root, relative string) error {
	info, err := root.Lstat(relative)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: %w", relative, ErrWorkspacePath)
	}
	return nil
}

func writeStagedFile(root *os.Root, staged string, content []byte) error {
	file, err := root.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, workspaceFileMode)
	if err != nil {
		return err
	}
	if _, err := file.Write(content); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}
