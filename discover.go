package grok

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
	base, env := baseCommand(command), accountEnv(access.Getenv)
	signedOut, err := isSignedOut(ctx, base, env)
	if err != nil {
		return nil, err
	}
	if signedOut {
		return nil, contracts.ErrSignedOut
	}
	return listAgentModels(ctx, base, env)
}

func isSignedOut(ctx context.Context, base, env []string) (bool, error) {
	output, err := runBounded(ctx, append(slices.Clone(base), "models"), "", env)
	if err != nil {
		return false, fmt.Errorf("read the grok login: %w", errors.Join(err, ctx.Err()))
	}
	return parseLoginState(output.stdout.data.String()) == loginNone, nil
}
