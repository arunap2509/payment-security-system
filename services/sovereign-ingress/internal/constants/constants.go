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
	VerdictDeclineStandInLimit   = "DECLINE_STANDIN_LIMIT"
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
	DefaultFlociTimeout        = 100 * time.Millisecond
	DefaultDownstreamTimeout   = 290 * time.Millisecond
	DefaultStandInLimitTimeout = 20 * time.Millisecond
	IngressSLACap              = 400 * time.Millisecond
	ControlPlaneSLACap         = 2 * time.Second
	HTTPReadHeaderTimeout      = 5 * time.Second

	// In-country stand-in cap (POS outage fallback)
	RedisPrefixStandIn         = "standin:"
	StandInWindowSeconds       = 3600
	StandInMaxSwipes     int64 = 3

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

// StandInMaxSpendMinor defines cumulative 1-hour stand-in spend ceilings per card_token.
var StandInMaxSpendMinor = map[string]int64{
	"USD": 20000,
	"INR": 1700000,
	"EUR": 18400,
}

// StandInBlockedMCCs lists high-risk/cash-equivalent MCCs never eligible for offline stand-in.
var StandInBlockedMCCs = map[string]bool{
	"6011": true, // ATM / Cash Disbursement
	"4829": true, // Wire Transfer Money Orders
	"6051": true, // Quasi-Cash / Crypto
	"7995": true, // Gambling
}
