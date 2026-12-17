package collector

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

// StandInLimiter enforces a cumulative per-card_token stand-in cap in in-country Redis.
type StandInLimiter interface {
	AllowStandIn(ctx context.Context, cardToken, currency string, amountMinor, maxSwipes, maxSpendMinor int64) (bool, error)
}

// RedisStandInLimiter implements StandInLimiter with an atomic Redis Lua script.
type RedisStandInLimiter struct {
	rdb *redis.Client
}

// NewRedisStandInLimiter constructs a RedisStandInLimiter.
func NewRedisStandInLimiter(rdb *redis.Client) *RedisStandInLimiter {
	return &RedisStandInLimiter{rdb: rdb}
}

var standInLua = redis.NewScript(`
local key = KEYS[1]
local amount = tonumber(ARGV[1])
local maxSwipes = tonumber(ARGV[2])
local maxSpend = tonumber(ARGV[3])
local ttl = tonumber(ARGV[4])

local curCnt = tonumber(redis.call("HGET", key, "cnt") or "0")
local curSpd = tonumber(redis.call("HGET", key, "spd") or "0")

if (curCnt + 1) > maxSwipes or (curSpd + amount) > maxSpend then
	return 0
end

local newCnt = redis.call("HINCRBY", key, "cnt", 1)
redis.call("HINCRBY", key, "spd", amount)
if newCnt == 1 then
	redis.call("EXPIRE", key, ttl)
end
return 1
`)

// AllowStandIn atomically checks and updates the 1h cumulative stand-in cap for cardToken.
func (l *RedisStandInLimiter) AllowStandIn(ctx context.Context, cardToken, currency string, amountMinor, maxSwipes, maxSpendMinor int64) (bool, error) {
	if l == nil || l.rdb == nil {
		return false, fmt.Errorf("in-country redis limiter not configured")
	}

	rCtx, cancel := context.WithTimeout(ctx, constants.DefaultStandInLimitTimeout)
	defer cancel()

	key := constants.RedisPrefixStandIn + currency + ":" + cardToken
	res, err := standInLua.Run(rCtx, l.rdb, []string{key},
		amountMinor,
		maxSwipes,
		maxSpendMinor,
		constants.StandInWindowSeconds,
	).Int64()
	if err != nil {
		return false, fmt.Errorf("stand-in lua: %w", err)
	}
	return res == 1, nil
}
