package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/anonymizer"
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

	t.Run("non-ASCII Unicode digits in card_number return 400", func(t *testing.T) {
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, &stubGateway{}, constants.DefaultHomeRegion)
		body := `{"holder_name":"Arun","phone_e164":"+91","email":"a@b.com","card_number":"१२३४५६"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		h.HandleEnroll(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("oversized body returns 413 and trailing JSON returns 400", func(t *testing.T) {
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, &stubGateway{}, constants.DefaultHomeRegion)

		oversized := `{"holder_name":"` + strings.Repeat("a", 70*1024) + `","phone_e164":"+91","email":"a@b.com","card_number":"4111111111111111"}`
		rec1 := httptest.NewRecorder()
		h.HandleEnroll(rec1, httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(oversized)))
		if rec1.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("oversized status = %d, want 413", rec1.Code)
		}

		trailing := validBody + `{"extra":true}`
		rec2 := httptest.NewRecorder()
		h.HandleEnroll(rec2, httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(trailing)))
		if rec2.Code != http.StatusBadRequest {
			t.Fatalf("trailing json status = %d, want 400", rec2.Code)
		}
	})
}

type blockingVault struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingVault) Upsert(_ context.Context, rec vault.IdentityInput) (string, error) {
	close(b.started)
	<-b.release
	return rec.AccountToken, nil
}

func TestHandleEnrollBulkheadLimit(t *testing.T) {
	bv := &blockingVault{started: make(chan struct{}), release: make(chan struct{})}
	h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, bv, &stubGateway{}, constants.DefaultHomeRegion)
	h.enrollSem = make(chan struct{}, 1)

	validBody := `{"holder_name":"Arun","phone_e164":"+919876543210","email":"arun@example.com","card_number":"4111111111111111"}`

	done := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		h.HandleEnroll(rec, httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(validBody)))
		done <- rec.Code
	}()

	<-bv.started

	// Second concurrent enroll must fail fast with 503 while first is blocked.
	rec2 := httptest.NewRecorder()
	h.HandleEnroll(rec2, httptest.NewRequest(http.MethodPost, "/v1/enroll", bytes.NewBufferString(validBody)))
	if rec2.Code != http.StatusServiceUnavailable {
		close(bv.release)
		t.Fatalf("saturated enroll status = %d, want 503", rec2.Code)
	}

	// Authorize path must remain unaffected while enroll bulkhead is full.
	authBody := `{"tx_id":"11111111-1111-4111-8111-111111111111","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","channel":"POS"}`
	recAuth := httptest.NewRecorder()
	h.HandleAuthorize(recAuth, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(authBody)))
	if recAuth.Code != http.StatusOK {
		close(bv.release)
		t.Fatalf("authorize during enroll saturation status = %d, want 200", recAuth.Code)
	}

	close(bv.release)
	if code := <-done; code != http.StatusCreated {
		t.Fatalf("first enroll status = %d, want 201", code)
	}
}

func TestNewHandlerRejectsTypedNil(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected NewHandler to panic on typed-nil tokenizer")
		}
	}()
	var nilHSM *anonymizer.FlociHSMTokenizer
	_ = NewHandler(nilHSM, &stubVault{}, &stubGateway{}, constants.DefaultHomeRegion)
}
