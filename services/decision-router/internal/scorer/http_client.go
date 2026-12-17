package scorer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/constants"
)

type scoreRequest struct {
	AmountMinor     int64  `json:"amount_minor"`
	Channel         string `json:"channel"`
	MCC             string `json:"mcc"`
	Swipes10Min     int64  `json:"swipes_10m"`
	Spend1HourMinor int64  `json:"spend_1h_minor"`
	HourOfDay       int    `json:"hour_of_day"`
}

type scoreResponse struct {
	RiskScore    int32   `json:"risk_score"`
	Probability  float64 `json:"probability"`
	ModelBackend string  `json:"model_backend"`
}

// HTTPClient calls the FastAPI ml-classifier /v1/score endpoint using a shared connection pool.
type HTTPClient struct {
	endpoint string
	client   *http.Client
	timeout  time.Duration
}

// NewHTTPClient constructs an HTTPClient with a tuned persistent HTTP transport.
func NewHTTPClient(baseURL string, timeout time.Duration) *HTTPClient {
	if timeout <= 0 {
		timeout = constants.DefaultMLTimeout
	}
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
	}
	return &HTTPClient{
		endpoint: strings.TrimRight(baseURL, "/") + constants.MLScorePath,
		client:   &http.Client{Transport: transport},
		timeout:  timeout,
	}
}

// Score sends Zero-PII features to ml-classifier and returns the 0-100 risk score.
func (c *HTTPClient) Score(ctx context.Context, fv FeatureVector) (int32, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	body, err := json.Marshal(scoreRequest{
		AmountMinor:     fv.AmountMinor,
		Channel:         fv.Channel,
		MCC:             fv.MCC,
		Swipes10Min:     fv.Swipes10Min,
		Spend1HourMinor: fv.Spend1HourMinor,
		HourOfDay:       fv.HourOfDay,
	})
	if err != nil {
		return 0, fmt.Errorf("marshal ml score request: %w", err)
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("build ml score request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(reqCtx, propagation.HeaderCarrier(req.Header))

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("call ml-classifier: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("ml-classifier returned status %d", resp.StatusCode)
	}

	var out scoreResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out); err != nil {
		return 0, fmt.Errorf("decode ml score response: %w", err)
	}
	return out.RiskScore, nil
}
