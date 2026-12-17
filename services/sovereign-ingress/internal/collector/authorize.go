package collector

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

// HandleAuthorize processes POST /v1/payments/authorize (Data Plane — zero PII vault calls).
func (h *Handler) HandleAuthorize(w http.ResponseWriter, r *http.Request) {
	var req AuthorizeRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	rawIdentifier, msg := validateAuthorize(req)
	if msg != "" {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: constants.ErrInvalidRequest, Message: msg})
		return
	}

	cardToken, err := h.tokenizer.TokenizeCard(r.Context(), rawIdentifier)
	if err != nil {
		slog.Error("hsm tokenize failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{
			Error:   constants.ErrHSMUnavailable,
			Verdict: constants.VerdictDeclineHSMUnavailable,
		})
		return
	}

	gwCtx, cancel := context.WithTimeout(r.Context(), constants.DefaultDownstreamTimeout)
	defer cancel()

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	channel := strings.ToUpper(strings.TrimSpace(req.Channel))

	span := trace.SpanFromContext(r.Context())
	span.SetAttributes(
		attribute.String(constants.AttrTxID, req.TxID),
		attribute.String(constants.AttrCardToken, cardToken),
		attribute.String(constants.AttrChannel, channel),
		attribute.String(constants.AttrCurrency, currency),
		attribute.String(constants.AttrHomeRegion, h.homeRegion),
	)

	resp, err := h.gateway.AuthorizeTransaction(gwCtx, &sovereignv1.AuthorizeTransactionRequest{
		TxId:        req.TxID,
		CardToken:   cardToken,
		AmountMinor: req.AmountMinor,
		Currency:    currency,
		MerchantId:  strings.TrimSpace(req.MerchantID),
		Mcc:         strings.TrimSpace(req.MCC),
		GeoLat:      req.GeoLat,
		GeoLon:      req.GeoLon,
		Channel:     channel,
		HomeRegion:  h.homeRegion,
	})
	if err != nil {
		if isCanceled(err) {
			slog.Warn("gateway authorize canceled by client", "tx_id", req.TxID)
			writeJSON(w, constants.StatusClientClosedRequest, ErrorResponse{Error: constants.ErrRequestCanceled})
			return
		}
		if isTimeoutOrUnavailable(err) {
			mcc := strings.TrimSpace(req.MCC)
			if canFailOpenPOS(channel, currency, mcc, req.AmountMinor) && h.standIn != nil {
				maxSpend := constants.StandInMaxSpendMinor[currency]
				allowed, standInErr := h.standIn.AllowStandIn(r.Context(), cardToken, currency, req.AmountMinor, constants.StandInMaxSwipes, maxSpend)
				if standInErr == nil {
					if allowed {
						span.SetAttributes(
							attribute.String(constants.AttrVerdict, constants.VerdictApproveDegraded),
							attribute.Bool(constants.AttrFailOpen, true),
						)
						writeJSON(w, http.StatusOK, AuthorizeResponse{
							TxID:      req.TxID,
							CardToken: cardToken,
							Verdict:   constants.VerdictApproveDegraded,
						})
						return
					}
					span.SetAttributes(
						attribute.String(constants.AttrVerdict, constants.VerdictDeclineStandInLimit),
						attribute.Bool(constants.AttrFailOpen, false),
					)
					writeJSON(w, http.StatusOK, AuthorizeResponse{
						TxID:      req.TxID,
						CardToken: cardToken,
						Verdict:   constants.VerdictDeclineStandInLimit,
					})
					return
				}
				slog.Warn("in-country stand-in limiter failed; failing closed", "err", standInErr)
			}
			span.SetAttributes(
				attribute.String(constants.AttrVerdict, constants.VerdictDeclineTimeout),
				attribute.Bool(constants.AttrFailOpen, false),
			)
			writeJSON(w, http.StatusGatewayTimeout, AuthorizeResponse{
				TxID:      req.TxID,
				CardToken: cardToken,
				Verdict:   constants.VerdictDeclineTimeout,
			})
			return
		}
		slog.Error("gateway authorize failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: constants.ErrGatewayError})
		return
	}

	span.SetAttributes(
		attribute.String(constants.AttrVerdict, resp.GetVerdict()),
		attribute.Bool(constants.AttrFailOpen, false),
	)
	writeJSON(w, http.StatusOK, AuthorizeResponse{
		TxID:      req.TxID,
		CardToken: cardToken,
		Verdict:   resp.GetVerdict(),
		RiskScore: resp.GetRiskScore(),
	})
}

func validateAuthorize(req AuthorizeRequest) (string, string) {
	if _, err := uuid.Parse(strings.TrimSpace(req.TxID)); err != nil {
		return "", "tx_id must be a valid UUID"
	}

	rawCard := strings.TrimSpace(req.CardNumber.Expose())
	rawWallet := strings.TrimSpace(req.WalletToken.Expose())
	if rawCard == "" && rawWallet == "" {
		return "", "card_number or wallet_token is required"
	}
	if rawCard != "" && rawWallet != "" {
		return "", "provide either card_number or wallet_token, not both"
	}

	rawIdentifier := rawWallet
	if rawCard != "" {
		if len(rawCard) < constants.MinCardNumberLen || len(rawCard) > constants.MaxCardNumberLen {
			return "", "card_number must be 12-19 digits"
		}
		if !isASCIIDigits(rawCard) {
			return "", "card_number must contain ASCII digits only"
		}
		rawIdentifier = rawCard
	}

	if req.AmountMinor <= 0 {
		return "", "amount_minor must be positive"
	}
	if strings.TrimSpace(req.Currency) == "" {
		return "", "currency is required"
	}
	if strings.TrimSpace(req.MerchantID) == "" {
		return "", "merchant_id is required"
	}

	channel := strings.ToUpper(strings.TrimSpace(req.Channel))
	if channel != constants.ChannelPOS && channel != constants.ChannelECOM {
		return "", "channel must be POS or ECOM"
	}
	return rawIdentifier, ""
}

func canFailOpenPOS(channel, currency, mcc string, amountMinor int64) bool {
	if channel != constants.ChannelPOS {
		return false
	}
	if constants.StandInBlockedMCCs[mcc] {
		return false
	}
	capMinor, ok := constants.FailOpenCapsMinor[currency]
	if !ok {
		return false
	}
	return amountMinor < capMinor
}

func isCanceled(err error) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}
	st, ok := status.FromError(err)
	return ok && st.Code() == codes.Canceled
}

func isTimeoutOrUnavailable(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	return st.Code() == codes.DeadlineExceeded || st.Code() == codes.Unavailable
}
