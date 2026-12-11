package collector

import "github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/redact"

// EnrollRequest is the inbound HTTP payload for POST /v1/enroll.
type EnrollRequest struct {
	HolderName     redact.RedactedString `json:"holder_name"`
	PhoneE164      redact.RedactedString `json:"phone_e164"`
	Email          redact.RedactedString `json:"email"`
	FCMDeviceToken redact.RedactedString `json:"fcm_device_token,omitempty"`
	CardNumber     redact.RedactedString `json:"card_number"`
	HomeRegion     string                `json:"home_region,omitempty"`
}

// EnrollResponse is the outbound HTTP payload for POST /v1/enroll.
type EnrollResponse struct {
	AccountToken string `json:"account_token"`
	CardToken    string `json:"card_token"`
	Status       string `json:"status"`
}

// AuthorizeRequest is the inbound HTTP payload for POST /v1/payments/authorize.
type AuthorizeRequest struct {
	TxID        string                `json:"tx_id"`
	CardNumber  redact.RedactedString `json:"card_number,omitempty"`
	WalletToken redact.RedactedString `json:"wallet_token,omitempty"`
	AmountMinor int64                 `json:"amount_minor"`
	Currency    string                `json:"currency"`
	MerchantID  string                `json:"merchant_id"`
	MCC         string                `json:"mcc"`
	GeoLat      float64               `json:"geo_lat"`
	GeoLon      float64               `json:"geo_lon"`
	Channel     string                `json:"channel"`
}

// AuthorizeResponse is the outbound HTTP payload for POST /v1/payments/authorize.
type AuthorizeResponse struct {
	TxID      string `json:"tx_id"`
	CardToken string `json:"card_token"`
	Verdict   string `json:"verdict"`
	RiskScore int32  `json:"risk_score,omitempty"`
}

// ErrorResponse is the standard error payload returned by event-collector.
type ErrorResponse struct {
	Error   string `json:"error"`
	Verdict string `json:"verdict,omitempty"`
	Message string `json:"message,omitempty"`
}
