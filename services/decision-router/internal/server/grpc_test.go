package server

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/constants"
	"github.com/arunap2509/payment-security-system/services/decision-router/internal/rules"
	"github.com/arunap2509/payment-security-system/services/decision-router/internal/scorer"
	"github.com/arunap2509/payment-security-system/services/decision-router/internal/store"
	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
)

type stubStateStore struct {
	cached     *store.VerdictRecord
	foundCard  bool
	accountTok string
	policy     *rules.PolicyConfig
	velocity   rules.VelocityState
	velErr     error
	saved      *store.VerdictRecord
	velCalls   int
}

func (s *stubStateStore) GetCachedVerdict(_ context.Context, _ string) (store.VerdictRecord, bool, error) {
	if s.cached != nil {
		return *s.cached, true, nil
	}
	return store.VerdictRecord{}, false, nil
}

func (s *stubStateStore) SaveVerdict(_ context.Context, _ string, rec store.VerdictRecord) error {
	s.saved = &rec
	return nil
}

func (s *stubStateStore) ResolveCardToken(_ context.Context, _ string) (string, string, bool, error) {
	if !s.foundCard {
		return "", "", false, nil
	}
	return s.accountTok, "IN", true, nil
}

func (s *stubStateStore) GetPolicyConfig(_ context.Context) (rules.PolicyConfig, error) {
	if s.policy != nil {
		return *s.policy, nil
	}
	cfg := rules.DefaultPolicyConfig()
	cfg.BlockedMCCs["7995"] = true
	return cfg, nil
}

func (s *stubStateStore) CheckAndUpdateVelocity(_ context.Context, _ string, _ int64, _, _ float64, _ int64) (rules.VelocityState, error) {
	s.velCalls++
	return s.velocity, s.velErr
}

type stubScorer struct {
	score int32
	calls int
}

func (s *stubScorer) Score(_ context.Context, _ scorer.FeatureVector) (int32, error) {
	s.calls++
	return s.score, nil
}

func TestAuthorizeTransaction(t *testing.T) {
	baseReq := &sovereignv1.AuthorizeTransactionRequest{
		TxId:        "tx_1",
		CardToken:   "crd_v1_abc",
		AmountMinor: 5000,
		Currency:    "USD",
		Mcc:         "5411",
		Channel:     constants.ChannelPOS,
	}

	t.Run("returns cached verdict without re-running velocity or ML", func(t *testing.T) {
		st := &stubStateStore{cached: &store.VerdictRecord{Verdict: constants.VerdictApprove, RiskScore: 12}}
		sc := &stubScorer{score: 90}
		srv := NewGRPCServer(st, sc)

		resp, err := srv.AuthorizeTransaction(context.Background(), baseReq)
		if err != nil {
			t.Fatalf("AuthorizeTransaction: %v", err)
		}
		if resp.Verdict != constants.VerdictApprove || resp.RiskScore != 12 {
			t.Fatalf("unexpected cached resp: %+v", resp)
		}
		if st.velCalls != 0 || sc.calls != 0 {
			t.Fatalf("expected 0 velocity/scorer calls on idempotent hit, got %d / %d", st.velCalls, sc.calls)
		}
	})

	t.Run("declines unknown card_token", func(t *testing.T) {
		st := &stubStateStore{foundCard: false}
		srv := NewGRPCServer(st, &stubScorer{score: 10})

		resp, err := srv.AuthorizeTransaction(context.Background(), baseReq)
		if err != nil {
			t.Fatalf("AuthorizeTransaction: %v", err)
		}
		if resp.Verdict != constants.VerdictDeclineUnknownCard {
			t.Fatalf("verdict = %q, want %q", resp.Verdict, constants.VerdictDeclineUnknownCard)
		}
	})

	t.Run("hard rule violation short-circuits DECLINE without calling ML", func(t *testing.T) {
		cfg := rules.DefaultPolicyConfig()
		cfg.BlockedMCCs["7995"] = true
		st := &stubStateStore{
			foundCard:  true,
			accountTok: "acct_123",
			policy:     &cfg,
			velocity:   rules.VelocityState{Swipes10Min: 1},
		}
		sc := &stubScorer{score: 10}
		srv := NewGRPCServer(st, sc)

		req := &sovereignv1.AuthorizeTransactionRequest{
			TxId:        "tx_2",
			CardToken:   "crd_v1_abc",
			AmountMinor: 5000,
			Mcc:         "7995",
			Channel:     constants.ChannelPOS,
		}
		resp, err := srv.AuthorizeTransaction(context.Background(), req)
		if err != nil {
			t.Fatalf("AuthorizeTransaction: %v", err)
		}
		if resp.Verdict != constants.VerdictDecline || sc.calls != 0 {
			t.Fatalf("expected short-circuit DECLINE with 0 ML calls, got verdict=%q mlCalls=%d", resp.Verdict, sc.calls)
		}
	})

	t.Run("maps ML score ranges to APPROVE, GRAY_ZONE, and DECLINE", func(t *testing.T) {
		cases := []struct {
			score   int32
			verdict string
		}{
			{25, constants.VerdictApprove},
			{65, constants.VerdictGrayZone},
			{88, constants.VerdictDecline},
		}
		for _, tc := range cases {
			st := &stubStateStore{foundCard: true, accountTok: "acct_123", velocity: rules.VelocityState{Swipes10Min: 1}}
			srv := NewGRPCServer(st, &stubScorer{score: tc.score})
			resp, err := srv.AuthorizeTransaction(context.Background(), baseReq)
			if err != nil {
				t.Fatalf("score %d: %v", tc.score, err)
			}
			if resp.Verdict != tc.verdict {
				t.Fatalf("score %d -> verdict %q, want %q", tc.score, resp.Verdict, tc.verdict)
			}
		}
	})

	t.Run("returns Unavailable when Redis velocity fails", func(t *testing.T) {
		st := &stubStateStore{foundCard: true, accountTok: "acct_123", velErr: errors.New("redis down")}
		srv := NewGRPCServer(st, &stubScorer{score: 10})
		_, err := srv.AuthorizeTransaction(context.Background(), baseReq)
		if status.Code(err) != codes.Unavailable {
			t.Fatalf("code = %v, want Unavailable", status.Code(err))
		}
	})
}
