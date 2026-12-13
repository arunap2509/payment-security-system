package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/app"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/collector"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/config"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/telemetry"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		log.Printf("sovereign-ingress exited with error: %v", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg := config.Load()
	if err := cfg.ValidateIngress(); err != nil {
		return err
	}

	shutdownTracer, err := telemetry.InitTracer(ctx, constants.ServiceNameIngress, cfg.OTLPEndpoint)
	if err != nil {
		return fmt.Errorf("init tracer: %w", err)
	}
	defer func() {
		sCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		_ = shutdownTracer(sCtx)
	}()

	deps, err := app.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("init dependencies: %w", err)
	}
	defer deps.Close()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           collector.NewRouter(deps.Handler),
		ReadHeaderTimeout: constants.HTTPReadHeaderTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("sovereign-ingress listening on %s (gw=%s, floci=%s)", cfg.HTTPAddr, cfg.GatewayAddr, cfg.FlociEndpoint)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
	case <-ctx.Done():
		log.Println("shutting down sovereign-ingress gracefully...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
	}
	return nil
}
