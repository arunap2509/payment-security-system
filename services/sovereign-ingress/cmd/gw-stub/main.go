package main

import (
	"context"
	"log"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"google.golang.org/grpc"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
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
	addr := os.Getenv("GW_STUB_ADDR")
	if addr == "" {
		addr = ":9090"
	}

	var delay time.Duration
	if msStr := os.Getenv("STUB_DELAY_MS"); msStr != "" {
		if ms, err := strconv.Atoi(msStr); err == nil && ms > 0 {
			delay = time.Duration(ms) * time.Millisecond
		}
	}

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen %s: %v", addr, err)
	}

	srv := grpc.NewServer()
	sovereignv1.RegisterGlobalGatewayStubServer(srv, &gatewayStubServer{
		cards: make(map[string]cardEntry),
		delay: delay,
	})

	log.Printf("gw-stub listening on %s (delay=%s)", addr, delay)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve gw-stub: %v", err)
	}
}
