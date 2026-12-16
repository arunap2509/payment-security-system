package server

import (
	"context"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/arunap2509/payment-security-system/services/card-token-index/internal/constants"
	"github.com/arunap2509/payment-security-system/services/card-token-index/internal/index"
	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
)

// GRPCServer implements RegisterCardToken for the Global Core enrollment registry.
type GRPCServer struct {
	sovereignv1.UnimplementedGlobalGatewayStubServer
	store index.Store
}

// NewGRPCServer constructs a GRPCServer backed by an index.Store.
func NewGRPCServer(store index.Store) *GRPCServer {
	return &GRPCServer{store: store}
}

// RegisterCardToken persists card_token -> account_token in CardTokenIndex.
func (s *GRPCServer) RegisterCardToken(ctx context.Context, req *sovereignv1.RegisterCardTokenRequest) (*sovereignv1.RegisterCardTokenResponse, error) {
	cardToken := strings.TrimSpace(req.GetCardToken())
	accountToken := strings.TrimSpace(req.GetAccountToken())
	if cardToken == "" || accountToken == "" {
		return nil, status.Error(codes.InvalidArgument, "card_token and account_token are required")
	}

	homeRegion := strings.TrimSpace(req.GetHomeRegion())
	if homeRegion == "" {
		homeRegion = constants.DefaultHomeRegion
	}

	if err := s.store.Register(ctx, index.Entry{
		CardToken:    cardToken,
		AccountToken: accountToken,
		HomeRegion:   homeRegion,
	}); err != nil {
		slog.Error("register card token failed", "err", err)
		return nil, status.Error(codes.Unavailable, "card token index unavailable")
	}

	return &sovereignv1.RegisterCardTokenResponse{
		Registered: true,
		Status:     constants.StatusRegistered,
	}, nil
}
