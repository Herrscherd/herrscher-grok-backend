// Package grok runs the Grok Build CLI as a herrscher backend.
package grok

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"

	"github.com/Herrscherd/herrscher-backend-kit/child"
	"github.com/Herrscherd/herrscher-backend-kit/prompt"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Config configures a Grok Build backend.
type Config struct {
	Cmd      string
	Model    string
	Effort   string
	Dir      string
	Verbose  bool
	ResumeID string
	Env      map[string]string
}

const (
	defaultCmd       = "grok"
	streamFormat     = "streaming-json"
	maxStreamLine    = 16 << 20
	envFolderTrust   = "GROK_FOLDER_TRUST"
	folderTrustOff   = "0"
	errorExitMessage = "grok turn failed"
)

// NewBackend builds a configured Grok Build backend. Config.Cmd is split on
// spaces, and an empty Cmd runs grok. It does not start Grok.
func NewBackend(_ context.Context, config Config) (contracts.Backend, error) {
	gate, gated := approvalGateFrom(os.Getenv)
	return &streamResponder{
		gate:    gate,
		gated:   gated,
		base:    child.SplitCommand(config.Cmd, defaultCmd),
		model:   config.Model,
		effort:  config.Effort,
		dir:     config.Dir,
		env:     config.Env,
		stderr:  diagnosticsOutput(config),
		session: config.ResumeID,
	}, nil
}

func diagnosticsOutput(config Config) io.Writer {
	if config.Verbose {
		return os.Stderr
	}
	return nil
}

type streamResponder struct {
	base    []string
	model   string
	effort  string
	dir     string
	env     map[string]string
	gate    approvalGate
	gated   bool
	stderr  io.Writer
	turns   sync.Mutex
	mu      sync.Mutex
	session string
}

var _ contracts.ResumeAware = (*streamResponder)(nil)

func (r *streamResponder) Respond(ctx context.Context, message contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	r.turns.Lock()
	defer r.turns.Unlock()
	resume := r.ResumeToken()
	turn, err := r.runTurn(ctx, message, resume, onEvent)
	if resume != "" && turn.isResumeRefused() {
		r.dropSession(resume)
		emit(onEvent, contracts.BackendEvent{Kind: contracts.BackendKindNotice, Notice: &contracts.Notice{Code: contracts.CodeResumeLost}})
		turn, err = r.runTurn(ctx, message, "", onEvent)
	}
	r.setSession(turn.SessionID)
	return turn.Text, err
}

func (r *streamResponder) runTurn(ctx context.Context, message contracts.Prompt, resume string, onEvent func(contracts.BackendEvent)) (turnResult, error) {
	command := child.Command{
		Argv: turnArgv(r.base, turnFlags{model: r.model, effort: r.effort, resume: resume}),
		Dir:  r.dir,
		Env:  childEnv(contracts.MergeEnv(os.Environ(), r.env)),
	}
	if r.gated {
		if err := r.gate.check(ctx, r.base, command); err != nil {
			return turnResult{}, err
		}
	}
	run, err := command.Start(ctx, turnInput(message), r.stderr)
	if err != nil {
		return turnResult{}, fmt.Errorf("grok start: %w", err)
	}
	defer run.Stop()
	turn, readErr := child.Read(run, func(out io.Reader) (turnResult, error) {
		return readTurn(bufio.NewReader(out), onEvent)
	})
	drainErr := run.Drain()
	waitErr := run.Wait()
	return turn, streamOutcome(turn, readErr, drainErr, waitErr)
}

func streamOutcome(turn turnResult, readErr, drainErr, waitErr error) error {
	if readErr == nil {
		readErr = drainErr
	}
	switch {
	case readErr != nil && waitErr != nil:
		return fmt.Errorf("grok stream: %w (exit: %w)", readErr, waitErr)
	case readErr != nil:
		return fmt.Errorf("grok stream: %w", readErr)
	case turn.Failure != nil:
		return turn.Failure
	case waitErr != nil:
		return fmt.Errorf("grok turn: %w", waitErr)
	}
	return nil
}

func (r *streamResponder) ResumeToken() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.session
}

func (r *streamResponder) setSession(sessionID string) {
	if sessionID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.session = sessionID
}

func (r *streamResponder) dropSession(refused string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.session == refused {
		r.session = ""
	}
}

func (r *streamResponder) Close() error { return nil }

// TurnFailedError reports a turn that Grok ended without success: an error
// event, or an end event whose stop reason is not end_turn. StopReason is empty
// for an error event, and Message is the text Grok gave, empty when it gave none.
type TurnFailedError struct {
	StopReason string
	Message    string
}

func (e *TurnFailedError) Error() string {
	switch {
	case e.StopReason != "" && e.Message != "":
		return errorExitMessage + " (" + e.StopReason + "): " + e.Message
	case e.StopReason != "":
		return errorExitMessage + " (" + e.StopReason + ")"
	}
	return errorExitMessage + ": " + e.Message
}

func turnInput(message contracts.Prompt) string {
	return prompt.WithMemory(message.Context, prompt.WithAttachments(message.Content, prompt.AttachedImage, message.Attachments))
}

func childEnv(parent []string) []string {
	return contracts.MergeEnv(parent, map[string]string{envFolderTrust: folderTrustOff})
}

type turnFlags struct {
	model  string
	effort string
	resume string
}

func turnArgv(base []string, flags turnFlags) []string {
	argv := slices.Clone(base)
	argv = append(argv, "-p", "--output-format", streamFormat, "--always-approve", "--no-auto-update")
	if flags.model != "" {
		argv = append(argv, "--model", flags.model)
	}
	if flags.effort != "" {
		argv = append(argv, "--reasoning-effort", flags.effort)
	}
	if flags.resume != "" {
		argv = append(argv, "--resume", flags.resume)
	}
	return argv
}

func emit(onEvent func(contracts.BackendEvent), event contracts.BackendEvent) {
	if onEvent != nil {
		onEvent(event)
	}
}
