package grok

import contracts "github.com/Herrscherd/herrscher-contracts"

func backendDeclaration() *contracts.BackendDeclaration {
	return &contracts.BackendDeclaration{
		Login: contracts.LoginDeclaration{
			Command: []string{defaultCmd, "login"},
			Form:    contracts.LoginBrowser,
		},
		Status: []string{defaultCmd, "models"},
		Home: contracts.HomeDeclaration{
			Env: envGrokHome,
			Dir: grokDirName,
		},
	}
}
