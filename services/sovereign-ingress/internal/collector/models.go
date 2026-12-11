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

// ErrorResponse is the standard error payload returned by event-collector.
type ErrorResponse struct {
	Error   string `json:"error"`
	Verdict string `json:"verdict,omitempty"`
	Message string `json:"message,omitempty"`
}
