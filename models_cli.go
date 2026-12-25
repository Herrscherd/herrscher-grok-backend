package grok

import (
	"os"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-backend-kit/child"
)

const (
	signedInPrefix    = "you are logged in"
	apiKeyPrefix      = "you are using xai_api_key"
	notSignedInPrefix = "you are not authenticated"
	xaiKeyVariable    = "XAI_API_KEY"
	envAPIBaseURL     = "GROK_XAI_API_BASE_URL"
)

type loginState uint8

const (
	loginUnknown loginState = iota
	loginSession
	loginAPIKey
	loginNone
)

func accountEnv(getenv func(string) string) []string {
	names := []string{envGrokHome, xaiKeyVariable, envAPIBaseURL}
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(names, name)
	})
	if getenv == nil {
		getenv = os.Getenv
	}
	for _, name := range names {
		if value := getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	return env
}

func parseLoginState(output string) loginState {
	for line := range strings.Lines(child.StripANSI(output)) {
		text := strings.ToLower(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(text, signedInPrefix):
			return loginSession
		case strings.HasPrefix(text, apiKeyPrefix):
			return loginAPIKey
		case strings.HasPrefix(text, notSignedInPrefix):
			return loginNone
		}
	}
	return loginUnknown
}
