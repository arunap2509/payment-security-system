package scorer

import (
	"context"
	"testing"
)

func TestHeuristicScorer(t *testing.T) {
	s := NewHeuristicScorer()

	t.Run("low-risk POS swipe scores below 50", func(t *testing.T) {
		score, err := s.Score(context.Background(), FeatureVector{
			AmountMinor: 2500,
			Channel:     "POS",
			Swipes10Min: 1,
		})
		if err != nil || score >= 50 {
			t.Fatalf("score = %d, err = %v; want < 50", score, err)
		}
	})

	t.Run("moderate-risk high-amount ECOM swipe lands in gray zone 50..80", func(t *testing.T) {
		score, err := s.Score(context.Background(), FeatureVector{
			AmountMinor: 150000,
			Channel:     "ECOM",
			Swipes10Min: 4,
		})
		if err != nil || score < 50 || score > 80 {
			t.Fatalf("score = %d, err = %v; want 50..80", score, err)
		}
	})

	t.Run("very high-amount ECOM burst scores above 80", func(t *testing.T) {
		score, err := s.Score(context.Background(), FeatureVector{
			AmountMinor:     450000,
			Channel:         "ECOM",
			Swipes10Min:     5,
			Spend1HourMinor: 450000,
		})
		if err != nil || score <= 80 {
			t.Fatalf("score = %d, err = %v; want > 80", score, err)
		}
	})
}
