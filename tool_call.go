package grok

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher-backend-kit/toolcall"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	maxLineRunes = 200

	statusCompleted = "completed"
	statusFailed    = "failed"
	rawOutputBash   = "Bash"
	shellToolName   = "run_terminal_command"
	reasonFailed    = "failed"
	reasonTimeout   = "timeout"
)

func summaryKeys() []string {
	return []string{"command", "target_file", "file_path", "path", "target_directory", "pattern", "query", "url", "description"}
}

type toolCallTracker struct {
	toolcall.Tracker
}

func (t *toolCallTracker) start(event *grokEvent, forward func(contracts.BackendEvent)) {
	started := contracts.BackendEvent{Kind: contracts.BackendKindTool}
	if isBoundedName(event.ToolName) {
		started.Tool = event.ToolName
		started.Detail = toolCallSummary(event.RawInput)
	}
	if started.Tool != "" && t.Begin(event.ToolCallID, started.Tool) {
		started.ToolCall = &contracts.ToolCall{ID: event.ToolCallID, Tool: started.Tool, Detail: started.Detail, Command: shellCommand(event), State: contracts.ToolCallStarted}
	}
	forward(started)
	if started.ToolCall != nil {
		t.update(event, forward)
	}
}

func (t *toolCallTracker) update(event *grokEvent, forward func(contracts.BackendEvent)) {
	if event.Status != statusCompleted && event.Status != statusFailed {
		return
	}
	tool, open := t.Finish(event.ToolCallID)
	if !open {
		return
	}
	outcome := toolCallOutcome(event)
	forward(contracts.BackendEvent{Kind: contracts.BackendKindToolDone, ToolCall: &contracts.ToolCall{ID: event.ToolCallID, Tool: tool, State: outcome.state, Error: outcome.reason}})
}

func shellCommand(event *grokEvent) string {
	if event.ToolName != shellToolName {
		return ""
	}
	var command string
	if json.Unmarshal(event.RawInput["command"], &command) != nil {
		return ""
	}
	return command
}

func isBoundedName(name string) bool {
	return name != "" && len(name) <= toolcall.MaxNameBytes
}

func toolCallSummary(input map[string]json.RawMessage) string {
	for _, key := range summaryKeys() {
		var value string
		if json.Unmarshal(input[key], &value) != nil {
			continue
		}
		if line := firstLine(value); line != "" {
			return line
		}
	}
	return ""
}

type toolOutcome struct {
	state  contracts.ToolCallState
	reason string
}

func toolCallOutcome(event *grokEvent) toolOutcome {
	if event.Status == statusFailed {
		return toolOutcome{state: contracts.ToolCallFailed, reason: failureReason(event.Content)}
	}
	if reason, isFailed := shellFailure(event.RawOutput); isFailed {
		return toolOutcome{state: contracts.ToolCallFailed, reason: reason}
	}
	return toolOutcome{state: contracts.ToolCallSucceeded}
}

func failureReason(content []toolContent) string {
	for _, block := range content {
		if line := firstLine(block.Content.Text); line != "" {
			return line
		}
	}
	return reasonFailed
}

type shellOutput struct {
	Type     string      `json:"type"`
	ExitCode json.Number `json:"exit_code"`
	TimedOut bool        `json:"timed_out"`
}

func shellFailure(raw json.RawMessage) (string, bool) {
	var output shellOutput
	if json.Unmarshal(raw, &output) != nil || output.Type != rawOutputBash {
		return "", false
	}
	if output.TimedOut {
		return reasonTimeout, true
	}
	code, err := strconv.ParseInt(output.ExitCode.String(), 10, 32)
	if err != nil || code == 0 {
		return "", false
	}
	return "exit code " + strconv.FormatInt(code, 10), true
}

func firstLine(text string) string {
	for line := range strings.FieldsFuncSeq(text, isLineBreak) {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return truncateRunes(trimmed, maxLineRunes)
		}
	}
	return ""
}

func isLineBreak(char rune) bool {
	return char == '\n' || char == '\r'
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit])
}
