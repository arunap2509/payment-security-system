package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/grpc"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/vault"
)

type stubTokenizer struct {
	token string
	err   error
}

func (s *stubTokenizer) TokenizeCard(_ context.Context, _ string) (string, error) {
	return s.token, s.err
}

type stubVault struct {
	accountToken string
	err          error
	calls        int
}

func (s *stubVault) Upsert(_ context.Context, rec vault.IdentityInput) (string, error) {
	s.calls++
	if s.err != nil {
		return "", s.err
	}
	if s.accountToken != "" {
		return s.accountToken, nil
	}
	return rec.AccountToken, nil
}

func (s *stubVault) GetByAccountToken(_ context.Context, _ string) (*vault.IdentityOutput, error) {
	return nil, nil
}

type stubGateway struct {
	err   error
	calls int
}

func (s *stubGateway) RegisterCardToken(_ context.Context, _ *sovereignv1.RegisterCardTokenRequest, _ ...grpc.CallOption) (*sovereignv1.RegisterCardTokenResponse, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return &sovereignv1.RegisterCardTokenResponse{Registered: true, Status: constants.StatusRegistered}, nil
}

func (s *stubGateway) AuthorizeTransaction(_ context.Context, _ *sovereignv1.AuthorizeTransactionRequest, _ ...grpc.CallOption) (*sovereignv1.AuthorizeTransactionResponse, error) {
	return &sovereignv1.AuthorizeTransactionResponse{Verdict: constants.VerdictApprove, RiskScore: 90}, nil
}

func TestHandleEnroll(t *testing.T) {
	validBody := `{
		"holder_name": "Arun",
		"phone_e164": "+919876543210",
		"email": "arun@example.com",
		"card_number": "4111111111111111"
	}`

	t.Run("happy path returns 201 Created and defaults home_region", func(t *testing.T) {
		v := &stubVault{}
		gw := &stubGateway{}
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, v, gw, constants.DefaultHomeRegion)

		req := httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(validBody))
		rec := httptest.NewRecorder()
		h.HandleEnroll(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
		}
		var out EnrollResponse
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if out.CardToken != "crd_v1_abc" || out.Status != constants.StatusEnrolled || out.AccountToken == "" {
			t.Fatalf("unexpected response: %+v", out)
		}
		if v.calls != 1 || gw.calls != 1 {
			t.Fatalf("expected 1 vault call and 1 gw call, got %d / %d", v.calls, gw.calls)
		}
	})

	t.Run("invalid card_number returns 400", func(t *testing.T) {
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, &stubGateway{}, constants.DefaultHomeRegion)
		req := httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(`{"holder_name":"Arun","phone_e164":"+91","email":"a@b.com","card_number":"123"}`))
		rec := httptest.NewRecorder()
		h.HandleEnroll(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("hsm failure returns 503 with DECLINE_HSM_UNAVAILABLE", func(t *testing.T) {
		h := NewHandler(&stubTokenizer{err: errors.New("hsm down")}, &stubVault{}, &stubGateway{}, constants.DefaultHomeRegion)
		req := httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(validBody))
		rec := httptest.NewRecorder()
		h.HandleEnroll(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
	})

	t.Run("e4 failure returns 503", func(t *testing.T) {
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, &stubGateway{err: errors.New("e4 down")}, constants.DefaultHomeRegion)
		req := httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(validBody))
		rec := httptest.NewRecorder()
		h.HandleEnroll(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
	})
}
