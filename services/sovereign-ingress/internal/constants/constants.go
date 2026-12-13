package constants

import "time"

const (
	// Payment channels
	ChannelPOS  = "POS"
	ChannelECOM = "ECOM"

	// Default regional metadata
	DefaultHomeRegion = "IN"

	// Token prefixes
	TokenPrefixAccount = "acct_"
	TokenPrefixCardV1  = "crd_v1_"

	// Statuses and verdicts
	StatusEnrolled               = "ENROLLED"
	StatusRegistered             = "REGISTERED"
	VerdictApprove               = "APPROVE"
	VerdictApproveDegraded       = "APPROVE_DEGRADED"
	VerdictDeclineTimeout        = "DECLINE_TIMEOUT"
	VerdictDeclineHSMUnavailable = "DECLINE_HSM_UNAVAILABLE"

	// Error codes & HTTP limits
	ErrInvalidRequest                 = "INVALID_REQUEST"
	ErrHSMUnavailable                 = "HSM_UNAVAILABLE"
	ErrVaultUnavailable               = "VAULT_UNAVAILABLE"
	ErrGatewayError                   = "GATEWAY_UNAVAILABLE"
	ErrRequestCanceled                = "REQUEST_CANCELED"
	ErrServiceBusy                    = "SERVICE_BUSY"
	StatusClientClosedRequest         = 499
	MaxRequestBodyBytes         int64 = 64 << 10
	DefaultEnrollMaxConcurrency       = 64

	// Cryptography & redaction
	RedactedMask      = "[REDACTED]"
	KMSKeySpecAES256  = "AES_256"
	MacAlgorithmHMAC  = "HMAC"
	MinCardNumberLen  = 12
	MaxCardNumberLen  = 19
	AESGCMNonceBytes  = 12
	EnrollStatusReady = "ENROLLED"

	// Timeouts & SLA budgets
	DefaultFlociTimeout      = 100 * time.Millisecond
	DefaultDownstreamTimeout = 290 * time.Millisecond
	IngressSLACap            = 400 * time.Millisecond
	ControlPlaneSLACap       = 2 * time.Second
	HTTPReadHeaderTimeout    = 5 * time.Second

	// OpenTelemetry service names & safe span attribute keys (Zero-PII)
	ServiceNameIngress = "sovereign-ingress"
	ServiceNameGWStub  = "gw-stub"
	TracerName         = "github.com/arunap2509/payment-security-system/services/sovereign-ingress"
	AttrTxID           = "payment.tx_id"
	AttrCardToken      = "payment.card_token"
	AttrChannel        = "payment.channel"
	AttrCurrency       = "payment.currency"
	AttrHomeRegion     = "payment.home_region"
	AttrVerdict        = "payment.verdict"
	AttrFailOpen       = "payment.fail_open"
)

// FailOpenCapsMinor defines per-currency minor-unit ceilings for POS stand-in approval.
var FailOpenCapsMinor = map[string]int64{
	"USD": 10000,
	"INR": 850000,
	"EUR": 9200,
}
