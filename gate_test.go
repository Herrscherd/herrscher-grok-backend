package grok

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-backend-kit/child"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const gatedBin = "/opt/it's/herrscher"

type gatedFake struct {
	stub   string
	marker string
}

func gatedStub(t *testing.T, hooks string) gatedFake {
	t.Helper()
	return gatedStubPrinting(t, `{"hooks":`+hooks+`}`)
}

func gatedStubPrinting(t *testing.T, inspected string) gatedFake {
	t.Helper()
	dir := t.TempDir()
	marker := filepath.Join(dir, "turn-ran")
	listing := filepath.Join(dir, "inspect.json")
	if err := os.WriteFile(listing, []byte(inspected), 0o600); err != nil {
		t.Fatal(err)
	}
	stub := writeStubScript(t, `if [ "$1" = inspect ]; then cat '`+listing+`'; exit 0; fi
cat > /dev/null
touch '`+marker+`'
printf '{"type":"end","stopReason":"end_turn","sessionId":"s"}\n'`)
	return gatedFake{stub: stub, marker: marker}
}

func gateEnv(t *testing.T, mode string) {
	t.Helper()
	t.Setenv(contracts.EnvApprovalsMode, mode)
	t.Setenv(contracts.EnvApprovalsSession, "gated")
	t.Setenv(contracts.EnvApprovalsBin, gatedBin)
}

func projectHook(t *testing.T, target string, disabled bool) string {
	t.Helper()
	hook := map[string]any{"event": "pre_tool_use", "target": target, "matcher": "*", "disabled": disabled, "source": map[string]string{"type": "project"}}
	data, err := json.Marshal([]any{hook})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const gatedCommand = `'/opt/it'\''s/herrscher' approve hook`

func TestAGatedTurnRunsWhenGrokLoadsTheHook(t *testing.T) {
	gateEnv(t, "ask")
	fake := gatedStub(t, projectHook(t, gatedCommand, false))
	if turn := respond(t, newStubBackend(t, Config{Cmd: fake.stub}), "hi"); turn.err != nil {
		t.Fatalf("err = %v, want the turn to run", turn.err)
	}
	if !fileExists(fake.marker) {
		t.Fatal("the turn did not run")
	}
}

func TestAGatedTurnIsRefusedWhenTheHookIsNotLoaded(t *testing.T) {
	tests := map[string]struct {
		hooks  string
		reason GateReason
	}{
		"no hook":       {hooks: `[]`, reason: GateHookMissing},
		"disabled hook": {hooks: projectHook(t, gatedCommand, true), reason: GateHookDisabled},
		"another bin":   {hooks: projectHook(t, "'/usr/bin/herrscher' approve hook", false), reason: GateHookOtherBinary},
		"unreadable":    {hooks: `not json`, reason: GateInspectUnreadable},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			gateEnv(t, "strict")
			fake := gatedStub(t, test.hooks)
			turn := respond(t, newStubBackend(t, Config{Cmd: fake.stub}), "hi")
			refused, isRefused := errors.AsType[*GateError](turn.err)
			if !isRefused || refused.Reason != test.reason || !errors.Is(turn.err, ErrGateNotLoaded) {
				t.Fatalf("err = %v, want a gate refusal for %s", turn.err, test.reason)
			}
			if fileExists(fake.marker) {
				t.Fatal("the turn ran without its approval hook")
			}
		})
	}
}

func TestAGatedTurnIsRefusedUnderAManagedHooksOnlyPolicy(t *testing.T) {
	gateEnv(t, "ask")
	hooks := projectHook(t, gatedCommand, false)
	fake := gatedStub(t, hooks+`,"permissions":{"enforced":[{"setting":"nonManagedHooks","source":"/etc/grok/requirements.toml"}]}`)
	turn := respond(t, newStubBackend(t, Config{Cmd: fake.stub}), "hi")
	if refused, isRefused := errors.AsType[*GateError](turn.err); !isRefused || refused.Reason != GateManagedHooksOnly {
		t.Fatalf("err = %v, want a refusal: grok lists the hook but skips it at dispatch", turn.err)
	}
	if fileExists(fake.marker) {
		t.Fatal("the turn ran while grok skips the approval hook")
	}
}

func TestTheGateReadsAnInspectListingPastTheProbeBound(t *testing.T) {
	gateEnv(t, "ask")
	filler := `{"event":"session_start","target":"` + strings.Repeat("x", child.CaptureLimit) + `","source":{"type":"user"}}`
	hooks := projectHook(t, gatedCommand, false)
	fake := gatedStub(t, "["+filler+","+hooks[1:])
	if turn := respond(t, newStubBackend(t, Config{Cmd: fake.stub}), "hi"); turn.err != nil || !fileExists(fake.marker) {
		t.Fatalf("err = %v, want a listing over %d bytes read whole", turn.err, child.CaptureLimit)
	}
}

func paddedListing(t *testing.T, size int) string {
	t.Helper()
	loaded := `{"hooks":` + projectHook(t, gatedCommand, false) + `}`
	return loaded + strings.Repeat(" ", size-len(loaded))
}

func TestTheGateReadsAnInspectListingUpToItsOwnBound(t *testing.T) {
	gateEnv(t, "strict")
	fake := gatedStubPrinting(t, paddedListing(t, maxInspectOutput))
	if turn := respond(t, newStubBackend(t, Config{Cmd: fake.stub}), "hi"); turn.err != nil || !fileExists(fake.marker) {
		t.Fatalf("err = %v, want a listing of %d bytes read whole", turn.err, maxInspectOutput)
	}
}

func TestAGatedTurnIsRefusedWhenTheInspectListingPassesTheBound(t *testing.T) {
	gateEnv(t, "strict")
	fake := gatedStubPrinting(t, paddedListing(t, maxInspectOutput+1))
	turn := respond(t, newStubBackend(t, Config{Cmd: fake.stub}), "hi")
	if refused, isRefused := errors.AsType[*GateError](turn.err); !isRefused || refused.Reason != GateInspectTooLarge {
		t.Fatalf("err = %v, want a gate refusal for %s", turn.err, GateInspectTooLarge)
	}
	if tooLarge, isTooLarge := errors.AsType[*OutputTooLargeError](turn.err); !isTooLarge || tooLarge.Limit != maxInspectOutput {
		t.Fatalf("err = %v, want it to name the bound of %d bytes", turn.err, maxInspectOutput)
	}
	if fileExists(fake.marker) {
		t.Fatal("the turn ran on a listing the gate did not read whole")
	}
}

func TestABypassSessionIsNotGated(t *testing.T) {
	gateEnv(t, "bypass")
	fake := gatedStub(t, `[]`)
	if turn := respond(t, newStubBackend(t, Config{Cmd: fake.stub}), "hi"); turn.err != nil || !fileExists(fake.marker) {
		t.Fatalf("err = %v, want an ungated turn to run", turn.err)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestTheHooksAreInspectedInTheWorkingDirectoryOfTheTurn(t *testing.T) {
	gateEnv(t, "ask")
	dir := t.TempDir()
	stub := writeStubScript(t, leaveMarkInDirectory+"\nexit 1")
	turn := respond(t, newStubBackend(t, Config{Cmd: stub, Dir: dir}), "hi")
	if refused, isRefused := errors.AsType[*GateError](turn.err); !isRefused || refused.Reason != GateInspectFailed {
		t.Fatalf("err = %v, want the failed inspection only", turn.err)
	}
	assertRanIn(t, dir)
}

func TestTheHooksAreInspectedInTheEnvironmentOfTheTurn(t *testing.T) {
	gateEnv(t, "ask")
	record := filepath.Join(t.TempDir(), "home")
	stub := writeStubScript(t, recordHome(record)+"\nexit 1")
	config := Config{Cmd: stub, Env: map[string]string{envGrokHome: accountHome}}
	if turn := respond(t, newStubBackend(t, config), "hi"); !errors.Is(turn.err, ErrGateNotLoaded) {
		t.Fatalf("err = %v, want the failed inspection", turn.err)
	}
	assertAccountHome(t, record)
}
