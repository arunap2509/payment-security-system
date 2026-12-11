package collector

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/anonymizer"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/vault"
)

// GatewayClient abstracts the Region 2 gRPC boundary (e4).
type GatewayClient interface {
	RegisterCardToken(ctx context.Context, in *sovereignv1.RegisterCardTokenRequest, opts ...grpc.CallOption) (*sovereignv1.RegisterCardTokenResponse, error)
	AuthorizeTransaction(ctx context.Context, in *sovereignv1.AuthorizeTransactionRequest, opts ...grpc.CallOption) (*sovereignv1.AuthorizeTransactionResponse, error)
}

// Handler serves sovereign ingress HTTP endpoints.
type Handler struct {
	tokenizer  anonymizer.Tokenizer
	vault      vault.Repository
	gateway    GatewayClient
	homeRegion string
}

// NewHandler constructs a Handler wired to an HSM tokenizer, PII vault, and e4 gateway client.
func NewHandler(tokenizer anonymizer.Tokenizer, v vault.Repository, gw GatewayClient, homeRegion string) *Handler {
	if homeRegion == "" {
		homeRegion = constants.DefaultHomeRegion
	}
	return &Handler{
		tokenizer:  tokenizer,
		vault:      v,
		gateway:    gw,
		homeRegion: homeRegion,
	}
}

// HandleEnroll processes POST /v1/enroll (Control Plane).
func (h *Handler) HandleEnroll(w http.ResponseWriter, r *http.Request) {
	var req EnrollRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: constants.ErrInvalidRequest, Message: "invalid json body"})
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
		HolderName:     strings.TrimSpace(req.HolderName.Expose()),
		PhoneE164:      strings.TrimSpace(req.PhoneE164.Expose()),
		Email:          strings.TrimSpace(req.Email.Expose()),
		FCMDeviceToken: strings.TrimSpace(req.FCMDeviceToken.Expose()),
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
	for _, ch := range rawCard {
		if !unicode.IsDigit(ch) {
			return "card_number must contain digits only"
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
