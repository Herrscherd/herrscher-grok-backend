package grok

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher-backend-kit/child"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	acpInitializeID   = 1
	acpInitialize     = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{}}}` + "\n"
	acpFrameMax       = 1 << 20
	acpFrameChunkSize = 64 << 10
	agentWaitDelay    = 2 * time.Second
)

// ErrModelsUnanswered reports a grok agent that ended or refused before it named its models.
var ErrModelsUnanswered = errors.New("grok agent did not answer the initialize request")

type acpFrame struct {
	ID     *int      `json:"id"`
	Result acpResult `json:"result"`
	Error  *acpError `json:"error"`
}

type acpError struct {
	Message string `json:"message"`
}

type acpResult struct {
	Meta struct {
		ModelState acpModelState `json:"modelState"`
	} `json:"_meta"`
}

type acpModelState struct {
	CurrentModelID  string     `json:"currentModelId"`
	AvailableModels []acpModel `json:"availableModels"`
}

type acpModel struct {
	ModelID string       `json:"modelId"`
	Name    string       `json:"name"`
	Meta    acpModelMeta `json:"_meta"`
}

type acpModelMeta struct {
	TotalContextTokens int         `json:"totalContextTokens"`
	ReasoningEfforts   []acpEffort `json:"reasoningEfforts"`
}

type acpEffort struct {
	Value string `json:"value"`
}

func listAgentModels(ctx context.Context, base, env []string) ([]contracts.ModelSpec, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := child.Command{Argv: append(slices.Clone(base), "agent", "stdio"), Env: env}.Cmd(ctx)
	cmd.WaitDelay = agentWaitDelay
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("open grok agent stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open grok agent stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start grok agent: %w", err)
	}
	state, askErr := askModelState(stdin, stdout)
	callerErr := ctx.Err()
	cancel()
	waitErr := cmd.Wait()
	if askErr != nil {
		return nil, fmt.Errorf("list grok models: %w", errors.Join(askErr, callerErr, waitErr))
	}
	return specsFromAgent(state), nil
}

func askModelState(stdin io.Writer, stdout io.Reader) (acpModelState, error) {
	if _, err := io.WriteString(stdin, acpInitialize); err != nil {
		return acpModelState{}, fmt.Errorf("write initialize: %w", err)
	}
	lines := bufio.NewScanner(stdout)
	lines.Buffer(make([]byte, 0, acpFrameChunkSize), acpFrameMax)
	for lines.Scan() {
		var frame acpFrame
		if json.Unmarshal(lines.Bytes(), &frame) != nil || frame.ID == nil || *frame.ID != acpInitializeID {
			continue
		}
		if frame.Error != nil {
			return acpModelState{}, fmt.Errorf("%w: %s", ErrModelsUnanswered, frame.Error.Message)
		}
		return frame.Result.Meta.ModelState, nil
	}
	return acpModelState{}, errors.Join(ErrModelsUnanswered, lines.Err())
}

func specsFromAgent(state acpModelState) []contracts.ModelSpec {
	specs := make([]contracts.ModelSpec, 0, len(state.AvailableModels))
	seen := make(map[string]bool, len(state.AvailableModels))
	for index := range state.AvailableModels {
		model := &state.AvailableModels[index]
		if model.ModelID == "" || seen[model.ModelID] {
			continue
		}
		seen[model.ModelID] = true
		specs = append(specs, contracts.ModelSpec{
			ID:            model.ModelID,
			Label:         model.Name,
			Arg:           model.ModelID,
			Efforts:       lowestFirst(model.Meta.ReasoningEfforts),
			Route:         contracts.RouteNative,
			ContextWindow: model.Meta.TotalContextTokens,
			Default:       model.ModelID == state.CurrentModelID,
		})
	}
	return specs
}

func lowestFirst(highestFirst []acpEffort) []string {
	var names []string
	for _, effort := range slices.Backward(highestFirst) {
		if effort.Value != "" {
			names = append(names, effort.Value)
		}
	}
	return names
}
