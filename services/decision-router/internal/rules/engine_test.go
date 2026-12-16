package rules

import "testing"

func TestEvaluate(t *testing.T) {
	cfg := DefaultPolicyConfig()
	cfg.BlockedMCCs["7995"] = true
	cfg.DenylistMerchants["mrc_compromised_01"] = true
	cfg.BlockedRegions["KP"] = true

	t.Run("allows normal swipe under velocity, amount, and travel limits", func(t *testing.T) {
		res := Evaluate(
			TxInput{MerchantID: "mrc_1", HomeRegion: "IN", AmountMinor: 5000, MCC: "5411", GeoLat: 12.9716, GeoLon: 77.5946, NowUnix: 2000},
			VelocityState{Swipes10Min: 2, Spend1HourMinor: 10000, HasPrevGeo: true, PrevLat: 12.9716, PrevLon: 77.5946, PrevUnix: 1000},
			cfg,
		)
		if !res.Allowed || res.Reason != "" {
			t.Fatalf("expected allowed, got %+v", res)
		}
	})

	t.Run("blocks prohibited MCC", func(t *testing.T) {
		res := Evaluate(
			TxInput{MerchantID: "mrc_1", HomeRegion: "IN", AmountMinor: 5000, MCC: "7995", NowUnix: 2000},
			VelocityState{Swipes10Min: 1, Spend1HourMinor: 1000},
			cfg,
		)
		if res.Allowed || res.Reason != "blocked_mcc" {
			t.Fatalf("expected blocked_mcc, got %+v", res)
		}
	})

	t.Run("blocks denylisted merchant", func(t *testing.T) {
		res := Evaluate(
			TxInput{MerchantID: "mrc_compromised_01", HomeRegion: "IN", AmountMinor: 5000, MCC: "5411", NowUnix: 2000},
			VelocityState{Swipes10Min: 1, Spend1HourMinor: 1000},
			cfg,
		)
		if res.Allowed || res.Reason != "blocked_merchant" {
			t.Fatalf("expected blocked_merchant, got %+v", res)
		}
	})

	t.Run("blocks sanctioned region", func(t *testing.T) {
		res := Evaluate(
			TxInput{MerchantID: "mrc_1", HomeRegion: "KP", AmountMinor: 5000, MCC: "5411", NowUnix: 2000},
			VelocityState{Swipes10Min: 1, Spend1HourMinor: 1000},
			cfg,
		)
		if res.Allowed || res.Reason != "blocked_region" {
			t.Fatalf("expected blocked_region, got %+v", res)
		}
	})

	t.Run("blocks single transaction above max_single_tx_minor", func(t *testing.T) {
		res := Evaluate(
			TxInput{MerchantID: "mrc_1", HomeRegion: "IN", AmountMinor: 3000000, MCC: "5411", NowUnix: 2000},
			VelocityState{Swipes10Min: 1, Spend1HourMinor: 3000000},
			cfg,
		)
		if res.Allowed || res.Reason != "max_single_tx_exceeded" {
			t.Fatalf("expected max_single_tx_exceeded, got %+v", res)
		}
	})

	t.Run("respects dynamic max_swipes_10m threshold override", func(t *testing.T) {
		custom := cfg
		custom.MaxSwipes10Min = 2
		res := Evaluate(
			TxInput{MerchantID: "mrc_1", HomeRegion: "IN", AmountMinor: 5000, MCC: "5411", NowUnix: 2000},
			VelocityState{Swipes10Min: 3, Spend1HourMinor: 5000},
			custom,
		)
		if res.Allowed || res.Reason != "velocity_count_exceeded" {
			t.Fatalf("expected velocity_count_exceeded, got %+v", res)
		}
	})

	t.Run("blocks hourly spend limit", func(t *testing.T) {
		res := Evaluate(
			TxInput{MerchantID: "mrc_1", HomeRegion: "IN", AmountMinor: 5000, MCC: "5411", NowUnix: 2000},
			VelocityState{Swipes10Min: 2, Spend1HourMinor: 600000},
			cfg,
		)
		if res.Allowed || res.Reason != "velocity_spend_exceeded" {
			t.Fatalf("expected velocity_spend_exceeded, got %+v", res)
		}
	})

	t.Run("blocks impossible travel from Bangalore to Tokyo in 10 minutes", func(t *testing.T) {
		res := Evaluate(
			TxInput{MerchantID: "mrc_1", HomeRegion: "IN", AmountMinor: 5000, MCC: "5411", GeoLat: 35.6762, GeoLon: 139.6503, NowUnix: 1600},
			VelocityState{Swipes10Min: 2, Spend1HourMinor: 5000, HasPrevGeo: true, PrevLat: 12.9716, PrevLon: 77.5946, PrevUnix: 1000},
			cfg,
		)
		if res.Allowed || res.Reason != "impossible_travel" {
			t.Fatalf("expected impossible_travel, got %+v", res)
		}
	})
}
