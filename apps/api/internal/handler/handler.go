package handler

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/sorolens/sorolens/apps/api/internal/coldstorage"
	"github.com/sorolens/sorolens/apps/api/internal/graph"
	"github.com/sorolens/sorolens/apps/api/internal/middleware"
	"github.com/sorolens/sorolens/apps/api/internal/store"
)

// APIStore is the combined read/write interface required by the HTTP handlers.
type APIStore interface {
	store.Store
	store.ContractBulkStore
	store.QueryStore
	store.LiveStore
	store.ArchiveStore
	store.WatchdogStore
	store.ContractUpgradeStore
	store.ContractSpecStore
	store.ContractEventSchemaStore
	store.ContractTagStore
	store.ContractNoteStore
	store.HealthScoreStore
	store.APIKeyStore
	store.ReportSubscriptionStore
	store.AlertSubscriptionStore
	store.AlertGroupStore
	store.WatchlistStore
	store.UserStore
	store.PerformanceStore
	store.GroupStore
	store.ContractWasmStore
	store.FailedEventStore
	store.ParkedTransactionStore
	store.GlobalEventStore
	store.ContractVerificationStore
	store.LabelStore
	store.AlertRuleStore
	store.WatchedAccountStore
	store.AuditStore
	store.ExportJobStore
	store.UsageStore
	store.MaintenanceStore
	store.ContractTokenStore
	store.PushSubscriptionStore
	store.EscalationPolicyStore
	store.TTLHistoryStore
	store.DeliveryStore
	store.IdempotencyStore
	store.TokenTransferStore
}

// Pinger is implemented by both the postgres pool and the Redis client.
type Pinger interface {
	Ping(ctx context.Context) error
}

type RedisClient interface {
	Incr(ctx context.Context, key string) (int64, error)
	Expire(ctx context.Context, key string, expiration time.Duration) (bool, error)
}

// ColdEventReader serves events that have been archived out of Postgres into
// cold storage (issue #146). It is satisfied by *coldstorage.Reader. A nil
// Cold disables the fallback, which is the default for local development and
// for deployments that have not configured a cold bucket.
type ColdEventReader interface {
	Events(ctx context.Context, contractID string, from, to uint32, limit int) ([]store.Event, error)
}

// Handler holds shared dependencies for all HTTP handlers.
type Handler struct {
	Store       APIStore
	DB          Pinger
	Redis       Pinger
	RedisClient RedisClient
	Logger      *slog.Logger
	// GraphQL configures the /graphql endpoint (issue #125).
	GraphQL graph.Options
	// Cold is optional; when set, event queries fall back to object storage for
	// ledger ranges that are no longer in Postgres.
	Cold      ColdEventReader
	StreamHub *StreamHub

	// ObjectStore backs asynchronous exports (issue #785) and cold storage.
	ObjectStore coldstorage.ObjectStore
	// ExportSigningKey signs asynchronous export download tokens.
	ExportSigningKey string

	// Verifier rebuilds submitted contract source and compares the resulting
	// Wasm hash against the on-chain hash (issue #263). It is nil on
	// deployments without a build sandbox (for example the Vercel serverless
	// entrypoint), in which case POST /contracts/{id}/verify answers 503.
	Verifier ContractVerifier

	// Cache stores hot GET responses (issue #143). Nil disables caching.
	Cache middleware.ResponseCache
	// CacheTTL is how long a cached response lives. Zero disables caching.
	CacheTTL time.Duration
	// SlackSigningSecret verifies Slack slash command requests (issue #127).
	// Empty disables the Slack command endpoint.
	SlackSigningSecret string
	// Getenv looks up integration configuration (issue #612). Nil means
	// os.Getenv; tests inject a fake environment.
	Getenv func(string) string
	// IntegrationHTTPClient delivers integration test messages (issue #612).
	// Nil means http.DefaultClient.
	IntegrationHTTPClient *http.Client
	// SessionSigner mints and verifies HMAC workspace session tokens
	// (issue #518). Nil or keyless disables POST /api/v1/auth/session and
	// session authentication.
	SessionSigner *middleware.SessionSigner
	// TrustedProxySecret enables identity headers signed by a reverse proxy.
	// Empty disables that identity source.
	TrustedProxySecret string
	// TrustedProxies are the proxy peers allowed to supply X-Forwarded-For.
	TrustedProxies []string
	// RateLimitPerMinute and RateLimitWindow configure anonymous rate limits.
	RateLimitPerMinute int
	RateLimitWindow    time.Duration
	// RequestTimeout caps handling of every /api/v1 route except the SSE
	// stream (issue #154). Zero means middleware.DefaultRequestTimeout.
	RequestTimeout time.Duration
	// StreamTimeout bounds one SSE connection. Zero means
	// middleware.DefaultStreamTimeout.
	StreamTimeout time.Duration

	// ReportSigningKey signs exported SLA reports (issue #266). When empty the
	// reporting handlers fall back to REPORT_SIGNING_KEY; with neither set the
	// reports are emitted unsigned and every response says so.
	ReportSigningKey string

	// RequireAuth enforces authentication mode across all endpoints except health checks.
	RequireAuth bool

	// UsageFlusher flushes API key request counts to persistent storage (issue #792).
	UsageFlusher *middleware.UsageFlusher

	// summaryCacheOnce guards lazy construction of summaryCache, the
	// process-wide memo for composite per-contract dashboard summaries.
	summaryCacheOnce sync.Once
	summaryCacheVal  *SummaryCache
}

// RequestTimeoutOrDefault returns RequestTimeout, or the default when unset.
// Handlers built in tests and the serverless entrypoint leave it zero.
func (h *Handler) RequestTimeoutOrDefault() time.Duration {
	if h.RequestTimeout > 0 {
		return h.RequestTimeout
	}
	return middleware.DefaultRequestTimeout
}

// StreamTimeoutOrDefault returns StreamTimeout, or the default when unset.
func (h *Handler) StreamTimeoutOrDefault() time.Duration {
	if h.StreamTimeout > 0 {
		return h.StreamTimeout
	}
	return middleware.DefaultStreamTimeout
}
