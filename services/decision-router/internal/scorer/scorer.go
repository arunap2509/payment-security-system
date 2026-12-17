package scorer

import (
	"context"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/constants"
)

// FeatureVector carries Zero-PII transaction + velocity features for risk scoring.
type FeatureVector struct {
	AmountMinor     int64
	Channel         string
	MCC             string
	Swipes10Min     int64
	Spend1HourMinor int64
	HourOfDay       int
}

// Scorer abstracts risk model inference (heuristic baseline now; Go leaves / ONNX later).
type Scorer interface {
	Score(ctx context.Context, fv FeatureVector) (int32, error)
}

// HeuristicScorer provides deterministic 0-100 scoring until an ML model is trained.
type HeuristicScorer struct{}

// NewHeuristicScorer constructs a HeuristicScorer.
func NewHeuristicScorer() *HeuristicScorer {
	return &HeuristicScorer{}
}

// Score computes a bounded 0-100 risk score.
func (h *HeuristicScorer) Score(_ context.Context, fv FeatureVector) (int32, error) {
	var score int32 = 10
	if fv.Channel == constants.ChannelECOM {
		score += 15
	}
	if fv.AmountMinor >= 100000 {
		score += 25
	}
	if fv.AmountMinor >= 300000 {
		score += 20
	}
	if fv.Swipes10Min >= 4 {
		score += 15
	}
	if fv.Spend1HourMinor >= 300000 {
		score += 15
	}
	if score > 100 {
		score = 100
	}
	return score, nil
}
