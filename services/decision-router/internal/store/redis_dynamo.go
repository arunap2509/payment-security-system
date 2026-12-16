package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/redis/go-redis/v9"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/constants"
	"github.com/arunap2509/payment-security-system/services/decision-router/internal/rules"
)

// VerdictRecord is the idempotent cached verdict for a tx_id.
type VerdictRecord struct {
	Verdict   string `json:"verdict"`
	RiskScore int32  `json:"risk_score"`
}

// StateStore abstracts Redis + DynamoDB state needed by decision-router.
type StateStore interface {
	GetCachedVerdict(ctx context.Context, txID string) (VerdictRecord, bool, error)
	SaveVerdict(ctx context.Context, txID string, rec VerdictRecord) error
	ResolveCardToken(ctx context.Context, cardToken string) (accountToken string, homeRegion string, found bool, err error)
	GetPolicyConfig(ctx context.Context) (rules.PolicyConfig, error)
	CheckAndUpdateVelocity(ctx context.Context, accountToken string, amountMinor int64, lat, lon float64, nowUnix int64) (rules.VelocityState, error)
}

// DynamoReader abstracts DynamoDB GetItem for CardTokenIndex lookups.
type DynamoReader interface {
	GetItem(ctx context.Context, params *dynamodb.GetItemInput, optFns ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
}

// RedisDynamoStore combines Redis hot state with DynamoDB CardTokenIndex fallback.
type RedisDynamoStore struct {
	rdb    *redis.Client
	ddb    DynamoReader
	policy *PolicyCache
}

// NewRedisDynamoStore constructs a RedisDynamoStore.
func NewRedisDynamoStore(rdb *redis.Client, ddb DynamoReader) *RedisDynamoStore {
	s := &RedisDynamoStore{rdb: rdb, ddb: ddb}
	s.policy = NewPolicyCache(constants.PolicyCacheTTL, s.loadPolicyFromRedis)
	return s
}

var velocityLua = redis.NewScript(`
local cntKey = KEYS[1]
local spdKey = KEYS[2]
local geoKey = KEYS[3]

local amount = tonumber(ARGV[1])
local cntTTL = tonumber(ARGV[2])
local spdTTL = tonumber(ARGV[3])
local lat = ARGV[4]
local lon = ARGV[5]
local nowTs = ARGV[6]
local geoTTL = tonumber(ARGV[7])

local cnt = redis.call("INCR", cntKey)
if cnt == 1 then
	redis.call("EXPIRE", cntKey, cntTTL)
end

local spd = redis.call("INCRBY", spdKey, amount)
if spd == amount then
	redis.call("EXPIRE", spdKey, spdTTL)
end

local prevGeo = redis.call("GET", geoKey)
if not prevGeo then
	prevGeo = ""
end
redis.call("SET", geoKey, lat .. "," .. lon .. "," .. nowTs, "EX", geoTTL)

return {cnt, spd, prevGeo}
`)

// GetCachedVerdict returns an existing verdict for tx_id if present in Redis.
func (s *RedisDynamoStore) GetCachedVerdict(ctx context.Context, txID string) (VerdictRecord, bool, error) {
	rCtx, cancel := context.WithTimeout(ctx, constants.DefaultRedisLimit)
	defer cancel()

	raw, err := s.rdb.Get(rCtx, constants.RedisPrefixTx+txID).Result()
	if errors.Is(err, redis.Nil) {
		return VerdictRecord{}, false, nil
	}
	if err != nil {
		return VerdictRecord{}, false, fmt.Errorf("redis get tx: %w", err)
	}
	var rec VerdictRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return VerdictRecord{}, false, fmt.Errorf("unmarshal cached verdict: %w", err)
	}
	return rec, true, nil
}

// SaveVerdict stores the final verdict for tx_id idempotency.
func (s *RedisDynamoStore) SaveVerdict(ctx context.Context, txID string, rec VerdictRecord) error {
	rCtx, cancel := context.WithTimeout(ctx, constants.DefaultRedisLimit)
	defer cancel()

	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return s.rdb.Set(rCtx, constants.RedisPrefixTx+txID, raw, constants.TxIdempotencyTTL).Err()
}

// ResolveCardToken checks Redis cti:<card_token> first, falling back to DynamoDB CardTokenIndex.
func (s *RedisDynamoStore) ResolveCardToken(ctx context.Context, cardToken string) (string, string, bool, error) {
	rCtx, cancel := context.WithTimeout(ctx, constants.DefaultRedisLimit)
	defer cancel()

	if val, err := s.rdb.Get(rCtx, constants.RedisPrefixCardToken+cardToken).Result(); err == nil && val != "" {
		parts := strings.SplitN(val, "|", 2)
		if len(parts) == 2 {
			return parts[0], parts[1], true, nil
		}
		return parts[0], "", true, nil
	}

	dCtx, dCancel := context.WithTimeout(ctx, constants.DefaultDynamoLimit)
	defer dCancel()

	out, err := s.ddb.GetItem(dCtx, &dynamodb.GetItemInput{
		TableName: aws.String(constants.TableCardTokenIndex),
		Key: map[string]ddbtypes.AttributeValue{
			constants.AttrCardToken: &ddbtypes.AttributeValueMemberS{Value: cardToken},
		},
		ProjectionExpression: aws.String("account_token, home_region"),
	})
	if err != nil {
		return "", "", false, fmt.Errorf("dynamodb get CardTokenIndex: %w", err)
	}
	if len(out.Item) == 0 {
		return "", "", false, nil
	}

	acctAttr, ok := out.Item[constants.AttrAccountToken].(*ddbtypes.AttributeValueMemberS)
	if !ok || acctAttr.Value == "" {
		return "", "", false, nil
	}
	var homeRegion string
	if regAttr, ok := out.Item[constants.AttrHomeRegion].(*ddbtypes.AttributeValueMemberS); ok {
		homeRegion = regAttr.Value
	}

	_ = s.rdb.Set(ctx, constants.RedisPrefixCardToken+cardToken, acctAttr.Value+"|"+homeRegion, constants.DefaultCacheTTL).Err()
	return acctAttr.Value, homeRegion, true, nil
}

// GetPolicyConfig returns cached global Risk Ops rules (5s atomic TTL) backed by a single Redis pipeline.
func (s *RedisDynamoStore) GetPolicyConfig(ctx context.Context) (rules.PolicyConfig, error) {
	return s.policy.Get(ctx)
}

func (s *RedisDynamoStore) loadPolicyFromRedis(ctx context.Context) (rules.PolicyConfig, error) {
	rCtx, cancel := context.WithTimeout(ctx, constants.DefaultRedisLimit)
	defer cancel()

	pipe := s.rdb.Pipeline()
	mccsCmd := pipe.SMembers(rCtx, constants.RedisKeyBlockedMCCs)
	merchantsCmd := pipe.SMembers(rCtx, constants.RedisKeyDenylistMerchants)
	regionsCmd := pipe.SMembers(rCtx, constants.RedisKeyBlockedRegions)
	threshCmd := pipe.HGetAll(rCtx, constants.RedisKeyRuleThresholds)
	if _, err := pipe.Exec(rCtx); err != nil {
		return rules.DefaultPolicyConfig(), fmt.Errorf("redis policy pipeline: %w", err)
	}

	cfg := rules.DefaultPolicyConfig()
	for _, m := range mccsCmd.Val() {
		if m != "" {
			cfg.BlockedMCCs[m] = true
		}
	}
	for _, m := range merchantsCmd.Val() {
		if m != "" {
			cfg.DenylistMerchants[m] = true
		}
	}
	for _, r := range regionsCmd.Val() {
		if r != "" {
			cfg.BlockedRegions[r] = true
		}
	}

	thresh := threshCmd.Val()
	if v, err := strconv.ParseInt(thresh["max_swipes_10m"], 10, 64); err == nil && v > 0 {
		cfg.MaxSwipes10Min = v
	}
	if v, err := strconv.ParseInt(thresh["max_spend_1h_minor"], 10, 64); err == nil && v > 0 {
		cfg.MaxSpend1HourMinor = v
	}
	if v, err := strconv.ParseInt(thresh["max_single_tx_minor"], 10, 64); err == nil && v > 0 {
		cfg.MaxSingleTxMinor = v
	}
	if v, err := strconv.ParseFloat(thresh["max_travel_kmh"], 64); err == nil && v > 0 {
		cfg.MaxTravelSpeedKmh = v
	}
	return cfg, nil
}

// CheckAndUpdateVelocity atomically increments 10m swipe count, 1h spend, and updates last geo in Redis.
func (s *RedisDynamoStore) CheckAndUpdateVelocity(ctx context.Context, accountToken string, amountMinor int64, lat, lon float64, nowUnix int64) (rules.VelocityState, error) {
	rCtx, cancel := context.WithTimeout(ctx, constants.DefaultRedisLimit)
	defer cancel()

	res, err := velocityLua.Run(rCtx, s.rdb,
		[]string{
			constants.RedisPrefixVelocityCount + accountToken,
			constants.RedisPrefixVelocitySpend + accountToken,
			constants.RedisPrefixGeo + accountToken,
		},
		amountMinor,
		constants.VelocityCountWindowS,
		constants.VelocitySpendWindowS,
		strconv.FormatFloat(lat, 'f', 6, 64),
		strconv.FormatFloat(lon, 'f', 6, 64),
		nowUnix,
		constants.GeoStateTTLSeconds,
	).Slice()
	if err != nil {
		return rules.VelocityState{}, fmt.Errorf("redis velocity lua: %w", err)
	}
	if len(res) < 3 {
		return rules.VelocityState{}, fmt.Errorf("unexpected velocity lua response length: %d", len(res))
	}

	cnt, _ := res[0].(int64)
	spd, _ := res[1].(int64)
	prevGeoStr, _ := res[2].(string)

	state := rules.VelocityState{
		Swipes10Min:     cnt,
		Spend1HourMinor: spd,
	}
	if prevGeoStr != "" {
		parts := strings.SplitN(prevGeoStr, ",", 3)
		if len(parts) == 3 {
			if pLat, err1 := strconv.ParseFloat(parts[0], 64); err1 == nil {
				if pLon, err2 := strconv.ParseFloat(parts[1], 64); err2 == nil {
					if pTs, err3 := strconv.ParseInt(parts[2], 10, 64); err3 == nil {
						state.HasPrevGeo = true
						state.PrevLat = pLat
						state.PrevLon = pLon
						state.PrevUnix = pTs
					}
				}
			}
		}
	}
	return state, nil
}
