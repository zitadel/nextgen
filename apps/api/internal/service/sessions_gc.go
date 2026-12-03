package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// JobNameSessionsGC is the periodic job that reaps expired sessions (#881).
const JobNameSessionsGC = "sessions.gc"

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
func ApplySessionsGCDefaults(cfg SessionsGCConfig) SessionsGCConfig {
	def := DefaultSessionsGCConfig()
	if cfg.Period <= 0 {
		cfg.Period = def.Period
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = def.BatchSize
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
	return nil
}

// SessionsGC is the sessions.gc Perform handler: filter-delete expired
// sessions (and their refresh grants), emit session.expired (system actor),
// draining batches until a short page or the context ends.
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

// Perform deletes expired sessions in batches of batchSize via DeleteSessions,
// clears refresh grants for each deleted session (ADR 082 §9), emits Path B
// session.expired, and logs the total deleted count. Stops when a batch
// returns fewer than batchSize rows or ctx is done. Idempotent under
// at-least-once.
func (g *SessionsGC) Perform(ctx context.Context) error {
	now := time.Now().UTC()
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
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
				if err := stmts.DeleteRefreshGrantsBySessionID(ctx, session.ProjectID, session.ID); err != nil {
					return fmt.Errorf("sessions.gc delete refresh grants for %s: %w", session.ID, err)
				}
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
