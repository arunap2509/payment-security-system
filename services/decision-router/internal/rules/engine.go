package rules

import (
	"math"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/constants"
)

// TxInput holds transaction attributes needed for deterministic 1ms policy checks.
type TxInput struct {
	MerchantID  string
	HomeRegion  string
	AmountMinor int64
	MCC         string
	GeoLat      float64
	GeoLon      float64
	NowUnix     int64
}

// VelocityState holds atomic Redis velocity and previous geo coordinates for an account_token.
type VelocityState struct {
	Swipes10Min     int64
	Spend1HourMinor int64
	HasPrevGeo      bool
	PrevLat         float64
	PrevLon         float64
	PrevUnix        int64
}

// PolicyConfig holds dynamic deterministic rules and thresholds loaded from Redis.
type PolicyConfig struct {
	BlockedMCCs        map[string]bool
	DenylistMerchants  map[string]bool
	BlockedRegions     map[string]bool
	MaxSwipes10Min     int64
	MaxSpend1HourMinor int64
	MaxSingleTxMinor   int64
	MaxTravelSpeedKmh  float64
}

// DefaultPolicyConfig returns safe fallback policy defaults when Redis config keys are unset.
func DefaultPolicyConfig() PolicyConfig {
	return PolicyConfig{
		BlockedMCCs:        map[string]bool{constants.DefaultBlockedMCCGambling: true},
		DenylistMerchants:  make(map[string]bool),
		BlockedRegions:     make(map[string]bool),
		MaxSwipes10Min:     constants.MaxSwipes10Min,
		MaxSpend1HourMinor: constants.MaxSpend1HourMinor,
		MaxSingleTxMinor:   constants.MaxSingleTxMinor,
		MaxTravelSpeedKmh:  constants.MaxTravelSpeedKmh,
	}
}

// Result is the deterministic policy outcome.
type Result struct {
	Allowed bool
	Reason  string
}

// Evaluate runs fast deterministic rules before calling the ML scorer.
func Evaluate(tx TxInput, state VelocityState, cfg PolicyConfig) Result {
	if cfg.BlockedMCCs[tx.MCC] {
		return Result{Allowed: false, Reason: "blocked_mcc"}
	}
	if cfg.DenylistMerchants[tx.MerchantID] {
		return Result{Allowed: false, Reason: "blocked_merchant"}
	}
	if cfg.BlockedRegions[tx.HomeRegion] {
		return Result{Allowed: false, Reason: "blocked_region"}
	}
	if cfg.MaxSingleTxMinor > 0 && tx.AmountMinor > cfg.MaxSingleTxMinor {
		return Result{Allowed: false, Reason: "max_single_tx_exceeded"}
	}
	if cfg.MaxSwipes10Min > 0 && state.Swipes10Min > cfg.MaxSwipes10Min {
		return Result{Allowed: false, Reason: "velocity_count_exceeded"}
	}
	if cfg.MaxSpend1HourMinor > 0 && state.Spend1HourMinor > cfg.MaxSpend1HourMinor {
		return Result{Allowed: false, Reason: "velocity_spend_exceeded"}
	}
	if state.HasPrevGeo && (tx.GeoLat != 0 || tx.GeoLon != 0) && (state.PrevLat != 0 || state.PrevLon != 0) {
		dt := tx.NowUnix - state.PrevUnix
		if dt > 0 && cfg.MaxTravelSpeedKmh > 0 {
			distKm := haversineKm(state.PrevLat, state.PrevLon, tx.GeoLat, tx.GeoLon)
			speedKmh := distKm / (float64(dt) / 3600.0)
			if speedKmh > cfg.MaxTravelSpeedKmh {
				return Result{Allowed: false, Reason: "impossible_travel"}
			}
		}
	}
	return Result{Allowed: true}
}

func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKm = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLon := (lon2 - lon1) * math.Pi / 180.0
	rLat1 := lat1 * math.Pi / 180.0
	rLat2 := lat2 * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(rLat1)*math.Cos(rLat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(a))
}
