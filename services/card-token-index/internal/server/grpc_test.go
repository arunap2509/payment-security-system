package server

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/arunap2509/payment-security-system/services/card-token-index/internal/constants"
	"github.com/arunap2509/payment-security-system/services/card-token-index/internal/index"
	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
)

type stubStore struct {
	err   error
	entry index.Entry
}

func (s *stubStore) Register(_ context.Context, e index.Entry) error {
	s.entry = e
	return s.err
}

func TestRegisterCardToken(t *testing.T) {
	t.Run("registers valid token and defaults home_region", func(t *testing.T) {
		st := &stubStore{}
		srv := NewGRPCServer(st)

		resp, err := srv.RegisterCardToken(context.Background(), &sovereignv1.RegisterCardTokenRequest{
			CardToken:    "crd_v1_abc",
			AccountToken: "acct_123",
		})
		if err != nil {
			t.Fatalf("RegisterCardToken: %v", err)
		}
		if !resp.Registered || resp.Status != constants.StatusRegistered {
			t.Fatalf("unexpected resp: %+v", resp)
		}
		if st.entry.HomeRegion != constants.DefaultHomeRegion {
			t.Fatalf("home_region = %q, want %q", st.entry.HomeRegion, constants.DefaultHomeRegion)
		}
	})

	t.Run("rejects empty tokens with InvalidArgument", func(t *testing.T) {
		srv := NewGRPCServer(&stubStore{})
		_, err := srv.RegisterCardToken(context.Background(), &sovereignv1.RegisterCardTokenRequest{})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("code = %v, want InvalidArgument", status.Code(err))
		}
	})

	t.Run("returns Unavailable when DynamoDB store fails", func(t *testing.T) {
		srv := NewGRPCServer(&stubStore{err: errors.New("ddb down")})
		_, err := srv.RegisterCardToken(context.Background(), &sovereignv1.RegisterCardTokenRequest{
			CardToken:    "crd_v1_abc",
			AccountToken: "acct_123",
		})
		if status.Code(err) != codes.Unavailable {
			t.Fatalf("code = %v, want Unavailable", status.Code(err))
		}
	})
}
