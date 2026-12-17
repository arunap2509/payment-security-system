package scorer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPClientScore(t *testing.T) {
	t.Run("posts feature vector to /v1/score and parses risk_score", func(t *testing.T) {
		var got scoreRequest
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/score" || r.Method != http.MethodPost {
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"risk_score":63,"probability":0.63,"model_backend":"xgboost"}`))
		}))
		defer srv.Close()

		c := NewHTTPClient(srv.URL, 200*time.Millisecond)
		score, err := c.Score(context.Background(), FeatureVector{
			AmountMinor:     95000,
			Channel:         "ECOM",
			MCC:             "5732",
			Swipes10Min:     3,
			Spend1HourMinor: 140000,
			HourOfDay:       23,
		})
		if err != nil {
			t.Fatalf("Score: %v", err)
		}
		if score != 63 {
			t.Fatalf("score = %d, want 63", score)
		}
		if got.AmountMinor != 95000 || got.Channel != "ECOM" || got.HourOfDay != 23 {
			t.Fatalf("unexpected payload sent: %+v", got)
		}
	})

	t.Run("fails closed on non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		c := NewHTTPClient(srv.URL, 200*time.Millisecond)
		if _, err := c.Score(context.Background(), FeatureVector{AmountMinor: 5000, Channel: "POS"}); err == nil {
			t.Fatal("expected error on 503 from ml-classifier")
		}
	})
}
