package grok

import (
	"context"
	"embed"
	"errors"
	"net/http"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const (
	setupFieldKey  = "key"
	setupKeyPrefix = "grok.setup."
	setupOrder     = 3
)

var errSetupSignedOut = errors.New("grok is not signed in")

//go:embed setup
var setupFiles embed.FS

func setupDeclaration() *plugin.SetupDeclaration {
	return &plugin.SetupDeclaration{
		Module: "github.com/Herrscherd/herrscher-grok-backend",
		About:  setupKeyPrefix + "about",
		Order:  setupOrder,
		Trial:  func(prompt string) []string { return []string{defaultCmd, "-p", prompt, "--no-auto-update"} },
		Screen: &plugin.SetupScreen{
			Title: setupKeyPrefix + "question",
			Modes: []plugin.SetupMode{
				{
					Form:  backend.LoginBrowser,
					Label: setupKeyPrefix + "account",
					Hint:  setupKeyPrefix + "account_hint",
					Check: plugin.SetupCheck{Run: checkSetupLogin},
				},
				{
					Form:   backend.LoginKey,
					Fields: []plugin.SetupField{{Key: setupFieldKey, Env: xaiKeyVariable, Hint: setupKeyPrefix + "key_hint", Secret: true, Required: true}},
					Check:  plugin.SetupCheck{Reads: []string{setupFieldKey}, Run: checkSetupKey},
				},
			},
		},
	}
}

func setupAccount(ctx context.Context, probe plugin.SetupProbe) (string, error) {
	out, err := probe.Command(ctx, "", defaultCmd, "models")
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(out)) {
		if account, signedIn := strings.CutPrefix(strings.TrimSpace(line), grokSignedInPrefix); signedIn {
			return strings.TrimSuffix(account, "."), nil
		}
	}
	return "", errSetupSignedOut
}

func checkSetupLogin(ctx context.Context, probe plugin.SetupProbe) plugin.SetupResult {
	account, err := setupAccount(ctx, probe)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return plugin.SetupResult{State: plugin.SetupCommandMissing, Name: defaultCmd}
	case err != nil:
		return plugin.SetupResult{State: plugin.SetupSignedOut}
	}
	return plugin.SetupResult{State: plugin.SetupSignedIn, Name: account}
}

func checkSetupKey(ctx context.Context, probe plugin.SetupProbe) plugin.SetupResult {
	key := probe.Values[setupFieldKey]
	if strings.TrimSpace(key) == "" {
		return plugin.SetupResult{State: plugin.SetupKeyEmpty}
	}
	status, err := probe.GetJSON(ctx, xaiBaseURL+"/v1/api-key", http.Header{"Authorization": {"Bearer " + key}}, nil)
	switch {
	case err != nil:
		return plugin.SetupResult{Err: err}
	case status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusBadRequest:
		return plugin.SetupResult{State: plugin.SetupKeyRefused}
	case status != http.StatusOK:
		return plugin.SetupResult{Err: plugin.ErrSetupStatus}
	}
	if _, err := setupAccount(ctx, probe); err == nil {
		return plugin.SetupResult{Message: plugin.SetupMessage{Key: setupKeyPrefix + "key_shadowed"}}
	}
	return plugin.SetupResult{State: plugin.SetupKeyAccepted}
}
