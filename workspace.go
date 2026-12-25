package grok

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-backend-kit/workspace"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	hookFileRelative    = ".grok/hooks/herrscher-approve.json"
	hooksKey            = "hooks"
	matcherKey          = "matcher"
	typeKey             = "type"
	commandKey          = "command"
	commandType         = "command"
	timeoutKey          = "timeout"
	failClosedKey       = "failClosed"
	hookMatchAll        = "*"
	hookTimeoutSeconds  = 900
	preToolUseEvent     = "PreToolUse"
	shellSafeCharacters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%+=:,./-_"
)

var (
	// ErrWorkspaceHook reports a hook that declares no event or no command.
	ErrWorkspaceHook = errors.New("hook declares no event or no command")
	// ErrUnsupportedHook reports a hook on an event Grok Build's hook file cannot express, which is refused rather than dropped.
	ErrUnsupportedHook = errors.New("grok hook file cannot express this event")
)

type workspacePreparer struct{}

func (workspacePreparer) PrepareWorkspace(_ context.Context, session contracts.Workspace) error {
	return workspace.Prepare(session.Dir, func(root *os.Root) error {
		hooks, err := renderHookFile(session.Hooks)
		if err != nil {
			return fmt.Errorf("hook file: %w", err)
		}
		if err := workspace.WriteFile(root, hookFileRelative, hooks); err != nil {
			return fmt.Errorf("hook file: %w", err)
		}
		if err := workspace.WriteAgents(root, session.Instructions.Persona, session.Instructions.User); err != nil {
			return fmt.Errorf("agents: %w", err)
		}
		return nil
	})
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
