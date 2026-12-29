package grok

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const agentAnswer = `{"jsonrpc":"2.0","method":"notice","params":{}}
{"jsonrpc":"2.0","id":1,"result":{"_meta":{"modelState":{"currentModelId":"grok-9","availableModels":[` +
	`{"modelId":"grok-9","name":"Grok 9","_meta":{"totalContextTokens":500000,"reasoningEfforts":[{"value":"high","default":true},{"value":"medium"},{"value":"low"}]}},` +
	`{"modelId":"grok-9-fast","name":"Grok 9 Fast"},` +
	`{"modelId":"grok-9","name":"Grok 9 again"}]}}}}`

func fakeAgent(t *testing.T, answer string) string {
	t.Helper()
	return fakeGrok(t, signedInListing, `[ "$1 $2" = "agent stdio" ] || exit 9
read -r request
case "$request" in *'"method":"initialize"'*) ;; *) exit 8;; esac
printf '%s\n' '`+answer+`'
cat > /dev/null`)
}

func discoverWith(t *testing.T, command string) ([]contracts.ModelSpec, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	return discover(ctx, plugin.DiscoveryAccess{Getenv: envWith(command)})
}

func TestDiscoverReadsTheModelsOfTheAgent(t *testing.T) {
	specs, err := discoverWith(t, fakeAgent(t, agentAnswer))
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 2 {
		t.Fatalf("specs = %+v, want two", specs)
	}
	current, fast := specs[0], specs[1]
	if current.ID != "grok-9" || current.Label != "Grok 9" || current.ContextWindow != 500_000 || !current.Default {
		t.Fatalf("current model = %+v", current)
	}
	if !slices.Equal(current.Efforts, []string{"low", "medium", "high"}) {
		t.Fatalf("efforts = %q, want the lowest first", current.Efforts)
	}
	if fast.ID != "grok-9-fast" || fast.Default || fast.Efforts != nil || fast.Route != contracts.RouteNative {
		t.Fatalf("second model = %+v", fast)
	}
}

func TestDiscoverReportsAnAgentThatNamesNoModel(t *testing.T) {
	tests := []struct {
		name   string
		answer string
	}{
		{name: "refused", answer: `{"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"boom"}}`},
		{name: "too long", answer: `'"$(head -c 1100000 /dev/zero | tr '\0' x)"'`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := discoverWith(t, fakeAgent(t, test.answer)); !errors.Is(err, ErrModelsUnanswered) {
				t.Fatalf("err = %v, want ErrModelsUnanswered", err)
			}
		})
	}
	if _, err := discoverWith(t, writeStubScript(t, "read -r request; exit 0")); !errors.Is(err, ErrModelsUnanswered) {
		t.Fatalf("err = %v, want ErrModelsUnanswered from an agent that ends early", err)
	}
	if _, err := discoverWith(t, filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("a missing binary lists no error")
	}
}

func TestDiscoverReportsASignedOutCLIInsteadOfItsBuiltInList(t *testing.T) {
	specs, err := discoverWith(t, fakeGrok(t, signedOutList, `echo '`+agentAnswer+`'; cat > /dev/null`))
	if !errors.Is(err, plugin.ErrSignedOut) || specs != nil {
		t.Fatalf("signed out = %+v, %v; want ErrSignedOut", specs, err)
	}
}

func TestDiscoverRunsNothingUnderAGatewayOnlyHost(t *testing.T) {
	specs, err := discover(t.Context(), plugin.DiscoveryAccess{Policy: contracts.PolicyGatewayOnly, Getenv: envWith("/nonexistent")})
	if err != nil || specs != nil {
		t.Fatalf("gateway only = %v, %v; want nothing without running the CLI", specs, err)
	}
}

func TestDiscoverAsksTheAgentInTheEnvironmentOfTheAccount(t *testing.T) {
	record := filepath.Join(t.TempDir(), "home")
	stub := fakeGrok(t, signedInListing, recordHome(record)+`
read -r request
printf '%s\n' '`+agentAnswer+`'`)
	if _, err := discover(t.Context(), plugin.DiscoveryAccess{Getenv: accountEnvWith(stub)}); err != nil {
		t.Fatal(err)
	}
	assertAccountHome(t, record)
}
