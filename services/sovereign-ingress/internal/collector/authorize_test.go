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

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

type stubAuthGateway struct {
	resp  *sovereignv1.AuthorizeTransactionResponse
	err   error
	calls int
}

type stubStandIn struct {
	allowed bool
	err     error
	calls   int
}

func (s *stubStandIn) AllowStandIn(_ context.Context, _, _ string, _, _, _ int64) (bool, error) {
	s.calls++
	return s.allowed, s.err
}

func (s *stubAuthGateway) RegisterCardToken(_ context.Context, _ *sovereignv1.RegisterCardTokenRequest, _ ...grpc.CallOption) (*sovereignv1.RegisterCardTokenResponse, error) {
	return &sovereignv1.RegisterCardTokenResponse{Registered: true, Status: constants.StatusRegistered}, nil
}

func (s *stubAuthGateway) AuthorizeTransaction(_ context.Context, _ *sovereignv1.AuthorizeTransactionRequest, _ ...grpc.CallOption) (*sovereignv1.AuthorizeTransactionResponse, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	if s.resp != nil {
		return s.resp, nil
	}
	return &sovereignv1.AuthorizeTransactionResponse{Verdict: constants.VerdictApprove, RiskScore: 90}, nil
}

func TestHandleAuthorize(t *testing.T) {
	validTxID := uuid.NewString()

	t.Run("happy path card_number returns 200 APPROVE with 0 vault calls", func(t *testing.T) {
		v := &stubVault{}
		gw := &stubAuthGateway{}
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, v, gw, constants.DefaultHomeRegion)

		body := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","mcc":"5411","geo_lat":12.97,"geo_lon":77.59,"channel":"POS"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		h.HandleAuthorize(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		var out AuthorizeResponse
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if out.TxID != validTxID || out.CardToken != "crd_v1_abc" || out.Verdict != constants.VerdictApprove {
			t.Fatalf("unexpected response: %+v", out)
		}
		if v.calls != 0 || gw.calls != 1 {
			t.Fatalf("expected 0 vault calls and 1 gw call, got %d / %d", v.calls, gw.calls)
		}
	})

	t.Run("happy path wallet_token returns 200 APPROVE with 0 vault calls", func(t *testing.T) {
		v := &stubVault{}
		gw := &stubAuthGateway{}
		h := NewHandler(&stubTokenizer{token: "crd_v1_wal"}, v, gw, constants.DefaultHomeRegion)

		body := `{"tx_id":"` + validTxID + `","wallet_token":"wal_apple_9988","amount_minor":2500,"currency":"INR","merchant_id":"mrc_2","mcc":"5812","channel":"ECOM"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		h.HandleAuthorize(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if v.calls != 0 {
			t.Fatalf("expected 0 vault calls, got %d", v.calls)
		}
	})

	t.Run("invalid payloads return 400", func(t *testing.T) {
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, &stubAuthGateway{}, constants.DefaultHomeRegion)
		cases := []string{
			`{"tx_id":"not-a-uuid","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","channel":"POS"}`,
			`{"tx_id":"` + validTxID + `","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","channel":"POS"}`,
			`{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":0,"currency":"USD","merchant_id":"mrc_1","channel":"POS"}`,
			`{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","channel":"ATM"}`,
		}
		for _, tc := range cases {
			req := httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(tc))
			rec := httptest.NewRecorder()
			h.HandleAuthorize(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("payload %s -> status %d, want 400", tc, rec.Code)
			}
		}
	})

	t.Run("hsm failure returns 503 with 0 gateway calls", func(t *testing.T) {
		gw := &stubAuthGateway{}
		h := NewHandler(&stubTokenizer{err: errors.New("floci down")}, &stubVault{}, gw, constants.DefaultHomeRegion)

		body := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","channel":"POS"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		h.HandleAuthorize(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
		if gw.calls != 0 {
			t.Fatalf("expected 0 gateway calls on HSM failure, got %d", gw.calls)
		}
	})

	t.Run("e4 timeout fails open for POS under cap and fails closed otherwise", func(t *testing.T) {
		gw := &stubAuthGateway{err: status.Error(codes.DeadlineExceeded, "timeout")}
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, gw, constants.DefaultHomeRegion).
			WithStandIn(&stubStandIn{allowed: true})

		// POS under $100 USD cap -> 200 APPROVE_DEGRADED
		posUnder := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","mcc":"5411","channel":"POS"}`
		rec1 := httptest.NewRecorder()
		h.HandleAuthorize(rec1, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(posUnder)))
		if rec1.Code != http.StatusOK {
			t.Fatalf("POS under cap status = %d, want 200", rec1.Code)
		}
		var out1 AuthorizeResponse
		_ = json.NewDecoder(rec1.Body).Decode(&out1)
		if out1.Verdict != constants.VerdictApproveDegraded {
			t.Fatalf("POS under cap verdict = %q, want %q", out1.Verdict, constants.VerdictApproveDegraded)
		}

		// POS at/over $100 USD cap -> 504 DECLINE_TIMEOUT
		posOver := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":10000,"currency":"USD","merchant_id":"mrc_1","mcc":"5411","channel":"POS"}`
		rec2 := httptest.NewRecorder()
		h.HandleAuthorize(rec2, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(posOver)))
		if rec2.Code != http.StatusGatewayTimeout {
			t.Fatalf("POS over cap status = %d, want 504", rec2.Code)
		}

		// ECOM under cap -> 504 DECLINE_TIMEOUT
		ecomUnder := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","mcc":"5411","channel":"ECOM"}`
		rec3 := httptest.NewRecorder()
		h.HandleAuthorize(rec3, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(ecomUnder)))
		if rec3.Code != http.StatusGatewayTimeout {
			t.Fatalf("ECOM under cap status = %d, want 504", rec3.Code)
		}

		// Unknown currency on POS -> 504 DECLINE_TIMEOUT
		unknownCurr := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":500,"currency":"JPY","merchant_id":"mrc_1","mcc":"5411","channel":"POS"}`
		rec4 := httptest.NewRecorder()
		h.HandleAuthorize(rec4, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(unknownCurr)))
		if rec4.Code != http.StatusGatewayTimeout {
			t.Fatalf("unknown currency status = %d, want 504", rec4.Code)
		}

		// High-risk cash-out MCC (6011 ATM) on POS -> 504 DECLINE_TIMEOUT
		blockedMCC := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","mcc":"6011","channel":"POS"}`
		rec5 := httptest.NewRecorder()
		h.HandleAuthorize(rec5, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(blockedMCC)))
		if rec5.Code != http.StatusGatewayTimeout {
			t.Fatalf("blocked stand-in MCC status = %d, want 504", rec5.Code)
		}
	})

	t.Run("cumulative stand-in cap exceeded returns 200 DECLINE_STANDIN_LIMIT and Redis error fails closed", func(t *testing.T) {
		gw := &stubAuthGateway{err: status.Error(codes.DeadlineExceeded, "timeout")}
		posBody := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","mcc":"5411","channel":"POS"}`

		hExceeded := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, gw, constants.DefaultHomeRegion).
			WithStandIn(&stubStandIn{allowed: false})
		rec1 := httptest.NewRecorder()
		hExceeded.HandleAuthorize(rec1, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(posBody)))
		if rec1.Code != http.StatusOK {
			t.Fatalf("stand-in cap exceeded status = %d, want 200", rec1.Code)
		}
		var out1 AuthorizeResponse
		_ = json.NewDecoder(rec1.Body).Decode(&out1)
		if out1.Verdict != constants.VerdictDeclineStandInLimit {
			t.Fatalf("verdict = %q, want %q", out1.Verdict, constants.VerdictDeclineStandInLimit)
		}

		hRedisErr := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, gw, constants.DefaultHomeRegion).
			WithStandIn(&stubStandIn{err: errors.New("redis down")})
		rec2 := httptest.NewRecorder()
		hRedisErr.HandleAuthorize(rec2, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(posBody)))
		if rec2.Code != http.StatusGatewayTimeout {
			t.Fatalf("stand-in redis error status = %d, want 504", rec2.Code)
		}
	})

	t.Run("non-ASCII Unicode digits in card_number return 400", func(t *testing.T) {
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, &stubAuthGateway{}, constants.DefaultHomeRegion)
		body := `{"tx_id":"` + validTxID + `","card_number":"१२३४५६","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","channel":"POS"}`
		rec := httptest.NewRecorder()
		h.HandleAuthorize(rec, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("oversized body returns 413 and trailing JSON returns 400", func(t *testing.T) {
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, &stubAuthGateway{}, constants.DefaultHomeRegion)
		oversized := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"` + strings.Repeat("m", 70*1024) + `","channel":"POS"}`
		rec1 := httptest.NewRecorder()
		h.HandleAuthorize(rec1, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(oversized)))
		if rec1.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("oversized status = %d, want 413", rec1.Code)
		}

		trailing := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","channel":"POS"}{"x":1}`
		rec2 := httptest.NewRecorder()
		h.HandleAuthorize(rec2, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(trailing)))
		if rec2.Code != http.StatusBadRequest {
			t.Fatalf("trailing json status = %d, want 400", rec2.Code)
		}
	})

	t.Run("client disconnect returns 499 instead of 503 gateway error", func(t *testing.T) {
		gw := &stubAuthGateway{err: status.Error(codes.Canceled, "context canceled")}
		h := NewHandler(&stubTokenizer{token: "crd_v1_abc"}, &stubVault{}, gw, constants.DefaultHomeRegion)

		body := `{"tx_id":"` + validTxID + `","card_number":"4111111111111111","amount_minor":5000,"currency":"USD","merchant_id":"mrc_1","channel":"POS"}`
		rec := httptest.NewRecorder()
		h.HandleAuthorize(rec, httptest.NewRequest(http.MethodPost, "/v1/payments/authorize", bytes.NewBufferString(body)))
		if rec.Code != constants.StatusClientClosedRequest {
			t.Fatalf("client cancel status = %d, want %d", rec.Code, constants.StatusClientClosedRequest)
		}
	})
}
