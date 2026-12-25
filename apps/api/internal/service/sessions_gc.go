package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// JobNameSessionsGC is the periodic job that reaps expired sessions (#881).
const JobNameSessionsGC = "sessions.gc"

// maxSessionsGCBatchSize caps batch_size at uint32 so Pagination.Limit cannot
// wrap to an unbounded page.
const maxSessionsGCBatchSize = math.MaxUint32

// expiredRowRetention keeps an expired row for a while, so that who comes back
// a little late still learns that their request expired, not that it never was.
const expiredRowRetention = 24 * time.Hour

// SessionsGCConfig controls the sessions.gc sweeper (ADR 065).
type SessionsGCConfig struct {
	Enabled   bool          `mapstructure:"enabled"`
	Period    time.Duration `mapstructure:"period"`
	BatchSize int           `mapstructure:"batch_size"`
}

// DefaultSessionsGCConfig returns ADR 065 / plan defaults for sessions.gc.
func DefaultSessionsGCConfig() SessionsGCConfig {
	return SessionsGCConfig{
		Enabled:   true,
		Period:    time.Minute,
		BatchSize: 100,
	}
}

// ApplySessionsGCDefaults fills zero Period and BatchSize from defaults.
// Enabled is left as-is (viper SetDefault owns the boot default).
// BatchSize above math.MaxUint32 is capped so uint32(Limit) cannot wrap.
func ApplySessionsGCDefaults(cfg SessionsGCConfig) SessionsGCConfig {
	def := DefaultSessionsGCConfig()
	if cfg.Period <= 0 {
		cfg.Period = def.Period
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = def.BatchSize
	}
	if cfg.BatchSize > maxSessionsGCBatchSize {
		cfg.BatchSize = maxSessionsGCBatchSize
	}
	return cfg
}

func (c SessionsGCConfig) Validate() error {
	if c.Period < 0 {
		return fmt.Errorf("session.gc.period must not be negative")
	}
	if c.BatchSize < 0 {
		return fmt.Errorf("session.gc.batch_size must not be negative")
	}
	if c.BatchSize > maxSessionsGCBatchSize {
		return fmt.Errorf("session.gc.batch_size must be <= %d", maxSessionsGCBatchSize)
	}
	return nil
}

// SessionsGC is the sessions.gc Perform handler: filter-delete expired
// sessions, emit session.expired (system actor), and delete the authorization
// requests, refresh grants and claim challenges that expired, draining batches
// until a short page or the context ends. A refresh grant outlives the session
// (ADR 082) and goes by its own expiry.
//
// It does not import internal/jobs (jobs already imports service); the server
// wraps Perform as a jobs.Handler at RegisterWorker.
type SessionsGC struct {
	pool      StatementPool
	batchSize int
}

// NewSessionsGC builds a reaper that deletes expired sessions in pages of
// cfg.BatchSize until a page returns fewer than that limit.
func NewSessionsGC(pool StatementPool, cfg SessionsGCConfig) *SessionsGC {
	cfg = ApplySessionsGCDefaults(cfg)
	return &SessionsGC{pool: pool, batchSize: cfg.BatchSize}
}

// Perform deletes what expired: the sessions, then the sign-in rows nothing
// reads any more. Idempotent under at-least-once.
func (g *SessionsGC) Perform(ctx context.Context) error {
	if err := g.expireSessions(ctx); err != nil {
		return err
	}
	stmts := g.pool.Statements()
	for _, rows := range []struct {
		name   string
		delete func(ctx context.Context, before time.Time, limit uint32) (int64, error)
	}{
		{"authorization requests", stmts.DeleteAuthRequestsExpiredBefore},
		{"refresh grants", stmts.DeleteRefreshGrantsExpiredBefore},
		{"claim challenges", stmts.DeleteChallengesExpiredBefore},
	} {
		if err := g.dropExpired(ctx, rows.name, rows.delete); err != nil {
			return err
		}
	}
	return nil
}

// dropExpired deletes the rows that expired longer than expiredRowRetention
// ago, in batches of batchSize. They leave without an event: whatever they
// allowed ended when they expired.
func (g *SessionsGC) dropExpired(ctx context.Context, name string, deleteBatch func(ctx context.Context, before time.Time, limit uint32) (int64, error)) error {
	before := time.Now().Add(-expiredRowRetention)
	total := int64(0)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		deleted, err := deleteBatch(ctx, before, uint32(g.batchSize))
		if err != nil {
			return fmt.Errorf("sessions.gc delete %s: %w", name, err)
		}
		total += deleted
		if deleted < int64(g.batchSize) {
			break
		}
	}
	if total > 0 {
		zlog.Info(ctx, "sessions.gc: deleted expired "+name, slog.Int64("deleted", total))
	}
	return nil
}

// expireSessions deletes expired sessions in batches of batchSize via DeleteSessions,
// emits Path B session.expired, and logs the total deleted count. Stops when
// a batch returns fewer than batchSize rows or ctx is done. Refresh grants
// that have not expired are left in place (ADR 082).
//
// The pick filter uses the host clock; DeleteSessions rechecks expiry on the
// dialect clock (Postgres NOW() / SQLite nowUnixNano) so a skewed-ahead
// worker cannot permanently delete a session ExchangeSession just renewed.
func (g *SessionsGC) expireSessions(ctx context.Context) error {
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		now := time.Now().UTC()
		var deleted []*domain.Session
		err := g.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
			stmts := tx.Statements()
			var err error
			deleted, err = stmts.DeleteSessions(ctx, &database.ListOptions[domain.SessionField]{
				Filter: database.LessThan(database.Col(domain.SessionFieldExpiresAt), now),
				Pagination: database.Page[domain.SessionField]{
					Limit: uint32(g.batchSize),
					OrderBy: database.OrderBy[domain.SessionField]{
						Columns: []database.Column[domain.SessionField]{
							database.Col(domain.SessionFieldExpiresAt),
							database.Col(domain.SessionFieldID),
						},
					},
				},
			})
			if err != nil {
				return fmt.Errorf("sessions.gc delete expired: %w", err)
			}
			for _, session := range deleted {
				if err := emitSessionExpired(ctx, stmts, session); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		total += len(deleted)
		if len(deleted) < g.batchSize {
			break
		}
	}
	zlog.Info(ctx, "sessions.gc: deleted sessions", slog.Int("deleted", total))
	return nil
}

func emitSessionExpired(ctx context.Context, stmts EventStatements, session *domain.Session) error {
	actorType := domain.EventActorTypeSystem
	sid := session.ID
	userID := ""
	if session.UserID != nil {
		userID = *session.UserID
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeSessionExpired,
		Category:   domain.EventCategorySession,
		ProjectID:  session.ProjectID,
		EntityType: "session",
		EntityID:   session.ID,
		UserID:     userID,
		SessionID:  &sid,
		ActorType:  &actorType,
		Payload:    domain.SessionExpiredPayload{},
	})
}
