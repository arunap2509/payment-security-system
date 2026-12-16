package constants

import "time"

const (
	ServiceName = "card-token-index"
	TracerName  = "github.com/arunap2509/payment-security-system/services/card-token-index"

	DefaultGRPCAddr    = ":9092"
	DefaultHomeRegion  = "IN"
	DefaultDynamoLimit = 500 * time.Millisecond
	DefaultCacheTTL    = 24 * time.Hour

	TableCardTokenIndex = "CardTokenIndex"
	AttrCardToken       = "card_token"
	AttrAccountToken    = "account_token"
	AttrHomeRegion      = "home_region"

	RedisPrefixCardToken = "cti:"
	StatusRegistered     = "REGISTERED"
)
