package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func NewRouter(cfg config.Config, logger *slog.Logger, payCycleSvc *service.PayCycleService) http.Handler {
	_ = payCycleSvc // Wired for Phase 4B REST handlers
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]any{
			"status":    "ok",
			"service":   "paysplit-api",
			"env":       cfg.AppEnv,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]any{
			"api_version": "v1",
			"currency":    "NGN",
			"unit":        "kobo",
		})
	})

	var handler http.Handler = mux
	handler = RequestLogger(logger)(handler)
	handler = CORS(cfg.FrontendOrigin)(handler)
	handler = Recoverer(logger)(handler)
	return handler
}
