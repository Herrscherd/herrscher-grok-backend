package grok

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-backend-kit/assets"
	"github.com/Herrscherd/herrscher-contracts/i18n/i18ntest"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

type setupShell struct {
	reply string
	err   error
	stdin []string
	calls []string
}

func (s *setupShell) command(_ context.Context, stdin string, argv ...string) ([]byte, error) {
	s.calls = append(s.calls, strings.Join(argv, " "))
	s.stdin = append(s.stdin, stdin)
	return []byte(s.reply), s.err
}

type setupSite struct {
	url    string
	header http.Header
	err    error
	status int
}

func (s *setupSite) getJSON(_ context.Context, url string, header http.Header, _ any) (int, error) {
	s.url, s.header = url, header
	return s.status, s.err
}

func TestTheRegisteredSetupIsValid(t *testing.T) {
	plugins := plugin.Default.Plugins()
	found := false
	for index := range plugins {
		if plugins[index].Manifest.Kind != grokName {
			continue
		}
		found = plugins[index].Setup != nil
		if err := plugin.ValidateSetup(&plugins[index]); err != nil {
			t.Fatalf("ValidateSetup = %v, want nil", err)
		}
	}
	if !found {
		t.Fatal("the plugin registers no setup")
	}
	i18ntest.Check(t, assets.Folder{Files: setupFiles, Name: "setup"})
}

func TestSetupLoginReadsTheAccountOfTheCLI(t *testing.T) {
	cases := map[string]struct {
		shell setupShell
		state plugin.SetupState
		name  string
	}{
		"account":    {setupShell{reply: "You are logged in with grok.com.\n\nDefault model: grok-4.7\n"}, plugin.SetupSignedIn, "grok.com"},
		"notice":     {setupShell{reply: "A new version is available.\n\nYou are logged in with grok.com.\n"}, plugin.SetupSignedIn, "grok.com"},
		"signed out": {setupShell{reply: "You are not authenticated.\n"}, plugin.SetupSignedOut, ""},
		"failed":     {setupShell{reply: "You are logged in with grok.com.\n", err: errors.New("exit status 1")}, plugin.SetupSignedOut, ""},
		"no CLI":     {setupShell{err: &exec.Error{Name: defaultCmd, Err: exec.ErrNotFound}}, plugin.SetupCommandMissing, defaultCmd},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := checkSetupLogin(t.Context(), plugin.SetupProbe{Command: tc.shell.command})
			if got.State != tc.state || got.Name != tc.name {
				t.Fatalf("check = %+v, want state %d and name %q", got, tc.state, tc.name)
			}
		})
	}
}

func TestSetupKeyIsCheckedAgainstTheAPI(t *testing.T) {
	signedIn, signedOut := "You are logged in with grok.com.\n", "You are not authenticated.\n"
	cases := map[string]struct {
		site    setupSite
		key     string
		login   string
		state   plugin.SetupState
		message string
		err     error
	}{
		"accepted":               {site: setupSite{status: http.StatusOK}, key: "xai-good", login: signedOut, state: plugin.SetupKeyAccepted},
		"shadowed by the login":  {site: setupSite{status: http.StatusOK}, key: "xai-good", login: signedIn, message: "grok.setup.key_shadowed"},
		"refused":                {site: setupSite{status: http.StatusUnauthorized}, key: "xai-bad", state: plugin.SetupKeyRefused},
		"refused as a bad query": {site: setupSite{status: http.StatusBadRequest}, key: "xai-bad", state: plugin.SetupKeyRefused},
		"outage":                 {site: setupSite{status: http.StatusBadGateway}, key: "xai-good", err: plugin.ErrSetupStatus},
		"empty":                  {key: " ", state: plugin.SetupKeyEmpty},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			shell := setupShell{reply: tc.login}
			got := checkSetupKey(t.Context(), plugin.SetupProbe{Values: map[string]string{setupFieldKey: tc.key}, GetJSON: tc.site.getJSON, Command: shell.command})
			if got.State != tc.state || got.Message.Key != tc.message || !errors.Is(got.Err, tc.err) {
				t.Fatalf("check = %+v, want state %d, message %q, err %v", got, tc.state, tc.message, tc.err)
			}
			if tc.state != plugin.SetupKeyEmpty && (tc.site.url != "https://api.x.ai/v1/api-key" || tc.site.header.Get("Authorization") != "Bearer "+tc.key) {
				t.Fatalf("asked %s with %v", tc.site.url, tc.site.header)
			}
		})
	}
}

func TestSetupTrialAsksThePromptOnce(t *testing.T) {
	if got := strings.Join(setupDeclaration().Trial("hi"), " "); got != "grok -p hi --no-auto-update" {
		t.Fatalf("trial = %q", got)
	}
}
