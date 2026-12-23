// Command api-gateway is the entry point of the API.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/gateway"
	"github.com/ims-erp/system/internal/service"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "api-gateway: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, log, stop, err := service.Start("api-gateway")
	if err != nil {
		return err
	}
	defer stop()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	handler, err := gateway.New(auth.NewJWTService(&cfg.Auth, log), log, gateway.Options{
		Env: os.Getenv, Origins: cfg.Security.CORSDomain, Requests: cfg.Security.RateLimitRequests, Window: cfg.Security.RateLimitWindow,
	})
	if err != nil {
		return err
	}
	return service.Serve(ctx, cfg, log, handler)
}
