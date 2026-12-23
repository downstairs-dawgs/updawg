package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/downstairs-dawgs/updawg/internal/cli"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cli.Root().ExecuteContext(ctx); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.Cause(ctx)) {
			return
		}
		code := cli.ExitCode(err)
		json.NewEncoder(os.Stderr).Encode(map[string]any{"v": 1, "error": map[string]any{"code": code, "message": err.Error(), "retryable": code == 75}})
		os.Exit(code)
	}
}
