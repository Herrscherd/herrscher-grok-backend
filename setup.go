package grok

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os/exec"
	"path"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	setupFieldKey  = "key"
	setupKeyPrefix = "grok.setup."
	setupOrder     = 3
)

var errSetupSignedOut = errors.New("grok is not signed in")

//go:embed setup
var setupFiles embed.FS

type setupCatalog struct{}

func (setupCatalog) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	file, err := setupFiles.Open(path.Join("setup", name))
	if err != nil {
		return nil, fmt.Errorf("setup catalog: %w", err)
	}
	return file, nil
}

func setupDeclaration() *contracts.SetupDeclaration {
	return &contracts.SetupDeclaration{
		Module: "github.com/Herrscherd/herrscher-grok-backend",
		About:  setupKeyPrefix + "about",
		Order:  setupOrder,
		Trial:  func(prompt string) []string { return []string{defaultCmd, "-p", prompt, "--no-auto-update"} },
		Screen: &contracts.SetupScreen{
			Title: setupKeyPrefix + "question",
			Modes: []contracts.SetupMode{
				{
					Form:  contracts.LoginBrowser,
					Label: setupKeyPrefix + "account",
					Hint:  setupKeyPrefix + "account_hint",
					Check: contracts.SetupCheck{Run: checkSetupLogin},
				},
				{
					Form:   contracts.LoginKey,
					Fields: []contracts.SetupField{{Key: setupFieldKey, Env: xaiKeyVariable, Hint: setupKeyPrefix + "key_hint", Secret: true, Required: true}},
					Check:  contracts.SetupCheck{Reads: []string{setupFieldKey}, Run: checkSetupKey},
				},
			},
		},
	}
}

func setupAccount(ctx context.Context, probe contracts.SetupProbe) (string, error) {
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

func checkSetupLogin(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	account, err := setupAccount(ctx, probe)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return contracts.SetupResult{State: contracts.SetupCommandMissing, Name: defaultCmd}
	case err != nil:
		return contracts.SetupResult{State: contracts.SetupSignedOut}
	}
	return contracts.SetupResult{State: contracts.SetupSignedIn, Name: account}
}

func checkSetupKey(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	key := probe.Values[setupFieldKey]
	if strings.TrimSpace(key) == "" {
		return contracts.SetupResult{State: contracts.SetupKeyEmpty}
	}
	status, err := probe.GetJSON(ctx, xaiBaseURL+"/v1/api-key", http.Header{"Authorization": {"Bearer " + key}}, nil)
	switch {
	case err != nil:
		return contracts.SetupResult{Err: err}
	case status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusBadRequest:
		return contracts.SetupResult{State: contracts.SetupKeyRefused}
	case status != http.StatusOK:
		return contracts.SetupResult{Err: contracts.ErrSetupStatus}
	}
	if _, err := setupAccount(ctx, probe); err == nil {
		return contracts.SetupResult{Message: contracts.SetupMessage{Key: setupKeyPrefix + "key_shadowed"}}
	}
	return contracts.SetupResult{State: contracts.SetupKeyAccepted}
}
