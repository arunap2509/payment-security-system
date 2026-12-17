package collector

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/anonymizer"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/redact"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/vault"
)

// IdentityUpserter is the consumer-defined least-privilege vault contract for ingress (write-only, never decrypts PII).
type IdentityUpserter interface {
	Upsert(ctx context.Context, rec vault.IdentityInput) (string, error)
}

// GatewayClient abstracts the Region 2 gRPC boundary (e4).
type GatewayClient interface {
	RegisterCardToken(ctx context.Context, in *sovereignv1.RegisterCardTokenRequest, opts ...grpc.CallOption) (*sovereignv1.RegisterCardTokenResponse, error)
	AuthorizeTransaction(ctx context.Context, in *sovereignv1.AuthorizeTransactionRequest, opts ...grpc.CallOption) (*sovereignv1.AuthorizeTransactionResponse, error)
}

// Handler serves sovereign ingress HTTP endpoints.
type Handler struct {
	tokenizer  anonymizer.Tokenizer
	vault      IdentityUpserter
	gateway    GatewayClient
	standIn    StandInLimiter
	homeRegion string
	enrollSem  chan struct{}
}

// NewHandler constructs a Handler wired to an HSM tokenizer, PII vault, and e4 gateway client.
func NewHandler(tokenizer anonymizer.Tokenizer, v IdentityUpserter, gw GatewayClient, homeRegion string) *Handler {
	if isNilInterface(tokenizer) || isNilInterface(v) || isNilInterface(gw) {
		panic("collector.NewHandler: tokenizer, vault, and gateway must be non-nil")
	}
	if homeRegion == "" {
		homeRegion = constants.DefaultHomeRegion
	}
	return &Handler{
		tokenizer:  tokenizer,
		vault:      v,
		gateway:    gw,
		homeRegion: homeRegion,
		enrollSem:  make(chan struct{}, constants.DefaultEnrollMaxConcurrency),
	}
}

// WithStandIn attaches an in-country stand-in limiter for POS outage fail-open caps.
func (h *Handler) WithStandIn(limiter StandInLimiter) *Handler {
	h.standIn = limiter
	return h
}

// HandleEnroll processes POST /v1/enroll (Control Plane).
func (h *Handler) HandleEnroll(w http.ResponseWriter, r *http.Request) {
	select {
	case h.enrollSem <- struct{}{}:
		defer func() { <-h.enrollSem }()
	default:
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{
			Error:   constants.ErrServiceBusy,
			Message: "enrollment capacity saturated",
		})
		return
	}

	var req EnrollRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	rawCard := strings.TrimSpace(req.CardNumber.Expose())
	if msg := validateEnroll(req, rawCard); msg != "" {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: constants.ErrInvalidRequest, Message: msg})
		return
	}

	region := strings.TrimSpace(req.HomeRegion)
	if region == "" {
		region = h.homeRegion
	}

	cardToken, err := h.tokenizer.TokenizeCard(r.Context(), rawCard)
	if err != nil {
		slog.Error("hsm tokenize failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{
			Error:   constants.ErrHSMUnavailable,
			Verdict: constants.VerdictDeclineHSMUnavailable,
		})
		return
	}

	candidateAccount := constants.TokenPrefixAccount + uuid.NewString()
	canonicalAccount, err := h.vault.Upsert(r.Context(), vault.IdentityInput{
		AccountToken:   candidateAccount,
		CardToken:      cardToken,
		HomeRegion:     region,
		HolderName:     redact.RedactedString(strings.TrimSpace(req.HolderName.Expose())),
		PhoneE164:      redact.RedactedString(strings.TrimSpace(req.PhoneE164.Expose())),
		Email:          redact.RedactedString(strings.TrimSpace(req.Email.Expose())),
		FCMDeviceToken: redact.RedactedString(strings.TrimSpace(req.FCMDeviceToken.Expose())),
		PANLast4:       rawCard[len(rawCard)-4:],
	})
	if err != nil {
		slog.Error("vault upsert failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: constants.ErrVaultUnavailable})
		return
	}

	gwCtx, cancel := context.WithTimeout(r.Context(), constants.DefaultDownstreamTimeout)
	defer cancel()

	if _, err := h.gateway.RegisterCardToken(gwCtx, &sovereignv1.RegisterCardTokenRequest{
		CardToken:    cardToken,
		AccountToken: canonicalAccount,
		HomeRegion:   region,
	}); err != nil {
		slog.Error("gateway register card token failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: constants.ErrGatewayError})
		return
	}

	writeJSON(w, http.StatusCreated, EnrollResponse{
		AccountToken: canonicalAccount,
		CardToken:    cardToken,
		Status:       constants.StatusEnrolled,
	})
}

func validateEnroll(req EnrollRequest, rawCard string) string {
	if strings.TrimSpace(req.HolderName.Expose()) == "" {
		return "holder_name is required"
	}
	if strings.TrimSpace(req.PhoneE164.Expose()) == "" {
		return "phone_e164 is required"
	}
	if strings.TrimSpace(req.Email.Expose()) == "" {
		return "email is required"
	}
	if len(rawCard) < constants.MinCardNumberLen || len(rawCard) > constants.MaxCardNumberLen {
		return "card_number must be 12-19 digits"
	}
	if !isASCIIDigits(rawCard) {
		return "card_number must contain ASCII digits only"
	}
	return ""
}

func isASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, constants.MaxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, ErrorResponse{Error: constants.ErrInvalidRequest, Message: "request body too large"})
			return false
		}
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: constants.ErrInvalidRequest, Message: "invalid json body"})
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: constants.ErrInvalidRequest, Message: "unexpected trailing json data"})
		return false
	}
	return true
}

func isNilInterface(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return rv.IsNil()
	default:
		return false
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
