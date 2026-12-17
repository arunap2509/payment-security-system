package constants

import "time"

const (
	ServiceName = "decision-router"
	TracerName  = "github.com/arunap2509/payment-security-system/services/decision-router"

	DefaultGRPCAddr        = ":9091"
	DefaultDynamoLimit     = 100 * time.Millisecond
	DefaultRedisLimit      = 25 * time.Millisecond
	DefaultMLTimeout       = 50 * time.Millisecond
	DefaultCacheTTL        = 24 * time.Hour
	PolicyCacheTTL         = 5 * time.Second
	DefaultMLClassifierURL = "http://localhost:8000"
	MLScorePath            = "/v1/score"
	ScorerModeHeuristic    = "heuristic"

	TableCardTokenIndex = "CardTokenIndex"
	AttrCardToken       = "card_token"
	AttrAccountToken    = "account_token"
	AttrHomeRegion      = "home_region"

	RedisPrefixCardToken      = "cti:"
	RedisPrefixTx             = "tx:"
	RedisPrefixVelocityCount  = "vel:cnt:"
	RedisPrefixVelocitySpend  = "vel:spd:"
	RedisPrefixGeo            = "geo:"
	RedisKeyBlockedMCCs       = "cfg:blocked_mccs"
	RedisKeyDenylistMerchants = "cfg:denylist_merchants"
	RedisKeyBlockedRegions    = "cfg:blocked_regions"
	RedisKeyRuleThresholds    = "cfg:rule_thresholds"

	ChannelPOS  = "POS"
	ChannelECOM = "ECOM"

	VerdictApprove            = "APPROVE"
	VerdictGrayZone           = "GRAY_ZONE"
	VerdictDecline            = "DECLINE"
	VerdictDeclineUnknownCard = "DECLINE_UNKNOWN_CARD"

	GrayZoneScoreMin = int32(50)
	DeclineScoreMin  = int32(81)
	HardRuleScore    = int32(95)

	MaxSwipes10Min     int64   = 5
	MaxSpend1HourMinor int64   = 500000
	MaxSingleTxMinor   int64   = 2500000
	MaxTravelSpeedKmh  float64 = 900.0

	TxIdempotencyTTL     = 10 * time.Minute
	VelocityCountWindowS = 600
	VelocitySpendWindowS = 3600
	GeoStateTTLSeconds   = 86400

	DefaultBlockedMCCGambling = "7995"
)
