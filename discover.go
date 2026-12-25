package grok

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Herrscherd/herrscher-backend-kit/child"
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
	base, env := child.SplitCommand(command, defaultCmd), accountEnv(access.Getenv)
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
	output, err := child.Command{Argv: append(slices.Clone(base), "models"), Env: env}.Capture(ctx, "", child.CaptureLimit)
	if err != nil {
		return false, fmt.Errorf("read the grok login: %w", errors.Join(err, ctx.Err()))
	}
	return parseLoginState(output.Stdout) == loginNone, nil
}
