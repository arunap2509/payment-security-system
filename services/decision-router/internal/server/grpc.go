package server

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/arunap2509/payment-security-system/services/decision-router/internal/constants"
	"github.com/arunap2509/payment-security-system/services/decision-router/internal/rules"
	"github.com/arunap2509/payment-security-system/services/decision-router/internal/scorer"
	"github.com/arunap2509/payment-security-system/services/decision-router/internal/store"
	sovereignv1 "github.com/arunap2509/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1"
)

// GRPCServer implements AuthorizeTransaction for the Global Core fast path.
type GRPCServer struct {
	sovereignv1.UnimplementedGlobalGatewayStubServer
	store  store.StateStore
	scorer scorer.Scorer
}

// NewGRPCServer constructs a GRPCServer.
func NewGRPCServer(st store.StateStore, sc scorer.Scorer) *GRPCServer {
	return &GRPCServer{store: st, scorer: sc}
}

// AuthorizeTransaction executes idempotency -> token lookup -> 1ms rules + Lua velocity -> ML score -> verdict.
func (s *GRPCServer) AuthorizeTransaction(ctx context.Context, req *sovereignv1.AuthorizeTransactionRequest) (*sovereignv1.AuthorizeTransactionResponse, error) {
	txID := strings.TrimSpace(req.GetTxId())
	cardToken := strings.TrimSpace(req.GetCardToken())
	if txID == "" || cardToken == "" || req.GetAmountMinor() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "tx_id, card_token, and positive amount_minor are required")
	}

	if cached, hit, err := s.store.GetCachedVerdict(ctx, txID); err == nil && hit {
		return &sovereignv1.AuthorizeTransactionResponse{
			Verdict:   cached.Verdict,
			RiskScore: cached.RiskScore,
		}, nil
	}

	accountToken, homeRegion, found, err := s.store.ResolveCardToken(ctx, cardToken)
	if err != nil {
		slog.Error("resolve card_token failed", "err", err)
		return nil, status.Error(codes.Unavailable, "card token lookup failed")
	}
	if !found {
		return &sovereignv1.AuthorizeTransactionResponse{
			Verdict:   constants.VerdictDeclineUnknownCard,
			RiskScore: constants.HardRuleScore,
		}, nil
	}

	velState, err := s.store.CheckAndUpdateVelocity(ctx, accountToken, req.GetAmountMinor(), req.GetGeoLat(), req.GetGeoLon(), time.Now().Unix())
	if err != nil {
		slog.Error("redis velocity failed", "err", err)
		return nil, status.Error(codes.Unavailable, "velocity store unavailable")
	}

	policyCfg, err := s.store.GetPolicyConfig(ctx)
	if err != nil {
		policyCfg = rules.DefaultPolicyConfig()
	}

	effectiveRegion := strings.ToUpper(strings.TrimSpace(req.GetHomeRegion()))
	if effectiveRegion == "" {
		effectiveRegion = strings.ToUpper(strings.TrimSpace(homeRegion))
	}

	ruleRes := rules.Evaluate(
		rules.TxInput{
			MerchantID:  strings.TrimSpace(req.GetMerchantId()),
			HomeRegion:  effectiveRegion,
			AmountMinor: req.GetAmountMinor(),
			MCC:         strings.TrimSpace(req.GetMcc()),
			GeoLat:      req.GetGeoLat(),
			GeoLon:      req.GetGeoLon(),
			NowUnix:     time.Now().Unix(),
		},
		velState,
		policyCfg,
	)
	if !ruleRes.Allowed {
		rec := store.VerdictRecord{Verdict: constants.VerdictDecline, RiskScore: constants.HardRuleScore}
		_ = s.store.SaveVerdict(ctx, txID, rec)
		return &sovereignv1.AuthorizeTransactionResponse{
			Verdict:   rec.Verdict,
			RiskScore: rec.RiskScore,
		}, nil
	}

	score, err := s.scorer.Score(ctx, scorer.FeatureVector{
		AmountMinor:     req.GetAmountMinor(),
		Channel:         strings.ToUpper(strings.TrimSpace(req.GetChannel())),
		MCC:             strings.TrimSpace(req.GetMcc()),
		Swipes10Min:     velState.Swipes10Min,
		Spend1HourMinor: velState.Spend1HourMinor,
		HourOfDay:       time.Now().UTC().Hour(),
	})
	if err != nil {
		slog.Error("ml scorer failed", "err", err)
		return nil, status.Error(codes.Unavailable, "risk scorer unavailable")
	}

	verdict := verdictFromScore(score)
	rec := store.VerdictRecord{Verdict: verdict, RiskScore: score}
	_ = s.store.SaveVerdict(ctx, txID, rec)

	return &sovereignv1.AuthorizeTransactionResponse{
		Verdict:   verdict,
		RiskScore: score,
	}, nil
}

func verdictFromScore(score int32) string {
	switch {
	case score >= constants.DeclineScoreMin:
		return constants.VerdictDecline
	case score >= constants.GrayZoneScoreMin:
		return constants.VerdictGrayZone
	default:
		return constants.VerdictApprove
	}
}
