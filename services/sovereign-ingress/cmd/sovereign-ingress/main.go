package main

import (
	"context"
	"errors"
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

	cfg := config.Load()
	if err := cfg.ValidateIngress(); err != nil {
		log.Fatal(err)
	}

	shutdownTracer, err := telemetry.InitTracer(ctx, constants.ServiceNameIngress, cfg.OTLPEndpoint)
	if err != nil {
		log.Fatalf("init tracer: %v", err)
	}
	defer func() {
		sCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		_ = shutdownTracer(sCtx)
	}()

	deps, err := app.New(ctx, cfg)
	if err != nil {
		log.Fatalf("init dependencies: %v", err)
	}
	defer deps.Close()

	srv := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: collector.NewRouter(deps.Handler),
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
			log.Fatalf("http server: %v", err)
		}
	case <-ctx.Done():
		log.Println("shutting down sovereign-ingress gracefully...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown error: %v", err)
		}
	}
}
