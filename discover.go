package grok

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func discover(ctx context.Context, access contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
	if !access.Policy.Allows(contracts.RouteNative) {
		return nil, nil
	}
	command := ""
	if access.Getenv != nil {
		command = access.Getenv(envCmd)
	}
	return listAgentModels(ctx, baseCommand(command), accountEnv(access.Getenv))
}
