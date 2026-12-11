package collector

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/arunap2509/payment-security-system/services/sovereign-ingress/internal/constants"
)

// NewRouter builds the chi HTTP router for sovereign-ingress endpoints.
func NewRouter(h *Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	r.With(middleware.Timeout(constants.ControlPlaneSLACap)).Post("/v1/enroll", h.HandleEnroll)
	r.With(middleware.Timeout(constants.IngressSLACap)).Post("/v1/payments/authorize", h.HandleAuthorize)
	return otelhttp.NewHandler(r, constants.ServiceNameIngress)
}
