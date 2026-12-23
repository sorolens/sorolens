package middleware

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
)

// MetricsAuthConfig controls who may scrape GET /metrics on the public API
// listener (issue #775).
type MetricsAuthConfig struct {
	// MetricsPublic, when "true", serves GET /metrics on the public API port
	// without authentication (issue #775). Use it only when that port is not
	// reachable from the internet; by default /metrics is admin-only.
	MetricsPublic bool
	// MetricsToken, when set, lets a Prometheus scraper read GET /metrics on
	// the public API port with "Authorization: Bearer <token>" instead of an
	// admin credential (issue #775).
	MetricsToken string
}

// MetricsAuth gates the metrics endpoint. By default only admins (an admin
// user or an admin:* API key) may read it; a configured scrape token is
// accepted as well, and Public turns the gate off. Rejections answer 403 so
// probing callers cannot tell the endpoint exists. Operators who prefer an
// unauthenticated private listener can also set METRICS_PORT, which is never
// exposed through this router.
func MetricsAuth(cfg MetricsAuthConfig, logger *slog.Logger) func(http.Handler) http.Handler {
	adminOnly := RequireRoleOrForbidden(logger, RoleAdmin)
	return func(next http.Handler) http.Handler {
		if cfg.MetricsPublic {
			return next
		}
		gated := adminOnly(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg.MetricsToken != "" {
				auth := r.Header.Get("Authorization")
				if after, ok := strings.CutPrefix(auth, "Bearer "); ok &&
					subtle.ConstantTimeCompare([]byte(after), []byte(cfg.MetricsToken)) == 1 {
					next.ServeHTTP(w, r)
					return
				}
			}
			gated.ServeHTTP(w, r)
		})
	}
}
