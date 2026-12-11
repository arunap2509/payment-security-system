package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/config"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/telemetry"
)

type cardEntry struct {
	accountToken string
	homeRegion   string
}

type gatewayStubServer struct {
	sovereignv1.UnimplementedGlobalGatewayStubServer
	mu    sync.RWMutex
	cards map[string]cardEntry
	delay time.Duration
}

func (s *gatewayStubServer) RegisterCardToken(_ context.Context, req *sovereignv1.RegisterCardTokenRequest) (*sovereignv1.RegisterCardTokenResponse, error) {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	s.mu.Lock()
	s.cards[req.GetCardToken()] = cardEntry{
		accountToken: req.GetAccountToken(),
		homeRegion:   req.GetHomeRegion(),
	}
	s.mu.Unlock()

	return &sovereignv1.RegisterCardTokenResponse{
		Registered: true,
		Status:     constants.StatusRegistered,
	}, nil
}

func (s *gatewayStubServer) AuthorizeTransaction(_ context.Context, _ *sovereignv1.AuthorizeTransactionRequest) (*sovereignv1.AuthorizeTransactionResponse, error) {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	return &sovereignv1.AuthorizeTransactionResponse{
		Verdict:   constants.VerdictApprove,
		RiskScore: 90,
	}, nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()

	shutdownTracer, err := telemetry.InitTracer(ctx, constants.ServiceNameGWStub, cfg.OTLPEndpoint)
	if err != nil {
		log.Fatalf("init tracer: %v", err)
	}
	defer func() {
		sCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		_ = shutdownTracer(sCtx)
	}()

	lis, err := net.Listen("tcp", cfg.StubAddr)
	if err != nil {
		log.Fatalf("listen %s: %v", cfg.StubAddr, err)
	}

	srv := grpc.NewServer(grpc.StatsHandler(otelgrpc.NewServerHandler()))
	sovereignv1.RegisterGlobalGatewayStubServer(srv, &gatewayStubServer{
		cards: make(map[string]cardEntry),
		delay: cfg.StubDelay,
	})

	errCh := make(chan error, 1)
	go func() {
		log.Printf("gw-stub listening on %s (delay=%s)", cfg.StubAddr, cfg.StubDelay)
		if err := srv.Serve(lis); err != nil {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatalf("serve gw-stub: %v", err)
		}
	case <-ctx.Done():
		log.Println("shutting down gw-stub gracefully...")
		srv.GracefulStop()
	}
}
