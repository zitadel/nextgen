package server

import (
	"context"
	"fmt"

	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/postgres"
)

// platformPoolConns bounds each of a cell's pools on the control plane's
// databases (global control plane mode): the reads are a credential, a
// grant question and its keys per request.
const platformPoolConns = 8

// cellPlatform wires a cell in the global control plane mode
// (cell.DefaultPlatform): the control plane's own credential checks and Check
// code over the cell's copy of the control plane's database (switching to
// the primary while the copy is behind), and over the primary alone for the
// second look at a refusal. issuer is the platform project's issuer, empty
// without OAuth. Outside the mode it returns nil and does nothing.
func cellPlatform(ctx context.Context, cfg Config, masterKey *domain.MasterKeys, localKeys service.KeyService, issuer string) (*api.CellPlatform, func(), error) {
	pf := cell.DefaultPlatform()
	if pf == nil {
		return nil, func() {}, nil
	}
	ccfg := cell.Load()
	replica, err := openPlatformDB(ctx, ccfg.PlatformDSN)
	if err != nil {
		return nil, nil, fmt.Errorf("cell platform copy: %w", err)
	}
	primary, err := openPlatformDB(ctx, ccfg.PlatformPrimaryDSN)
	if err != nil {
		_ = replica.Close(ctx)
		return nil, nil, fmt.Errorf("cell platform primary: %w", err)
	}
	closeAll := func() {
		_ = replica.Close(context.Background())
		_ = primary.Close(context.Background())
	}
	reader := service.NewPool(platformReaderPool{replica: replica.(service.Pool), primary: primary.(service.Pool), platform: pf})
	primaryDB := service.NewPool(primary.(service.Pool))

	side := func(db *service.DB) (api.CellPlatformSide, cell.Answerer, error) {
		crypters, err := cache.NewMeteredLRU[service.CrypterCacheKey, op.Crypto](cache.NameCrypter, cfg.Keys.CrypterLRUCacheSize)
		if err != nil {
			return api.CellPlatformSide{}, nil, err
		}
		signing, err := cache.NewMeteredLRU[service.SigningKeyCacheKey, domain.SigningKey](cache.NameSigningKey, cfg.Keys.SigningKeyLRUCacheSize)
		if err != nil {
			return api.CellPlatformSide{}, nil, err
		}
		keys := service.NewKeyService(db, *masterKey, crypters, signing, cache.Disabled[service.SigningKeyCacheKey, []jose.JSONWebKey]{})
		s := api.CellPlatformSide{Tokens: service.NewTokenService(keys, db)}
		if cfg.PersonalAccessTokens.Enabled && cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID {
			s.PersonalAccessTokens = service.NewPersonalAccessTokenService(db, domain.PlatformProjectID, api.PersonScopes)
		}
		if issuer != "" && cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID {
			s.AccessTokens = service.NewAccessTokenVerifier(keys, db, domain.PlatformProjectID, issuer)
		}
		return s, api.CellAuthzAnswerer(db, cfg.Platform.ResolvedProjectID()), nil
	}
	readerSide, readerAnswer, err := side(reader)
	if err != nil {
		closeAll()
		return nil, nil, err
	}
	primarySide, primaryAnswer, err := side(primaryDB)
	if err != nil {
		closeAll()
		return nil, nil, err
	}
	cell.SetPlatformAnswerers(readerAnswer, primaryAnswer)
	return api.NewCellPlatform(cfg.Platform.ResolvedProjectID(), localKeys, readerSide, primarySide), closeAll, nil
}

// openPlatformDB opens a pool on one of the control plane's databases with
// cell.PlatformPoolConfig's short-lived connections: a moved writer is found
// by name again within their lifetime.
func openPlatformDB(ctx context.Context, dsn string) (database.Pool, error) {
	pcfg, err := cell.PlatformPoolConfig(dsn, platformPoolConns)
	if err != nil {
		return nil, err
	}
	pool, err := (postgres.Config{Config: pcfg}).Connect(ctx)
	if err != nil {
		return nil, err
	}
	if _, ok := pool.(service.Pool); !ok {
		_ = pool.Close(ctx)
		return nil, fmt.Errorf("postgres pool %T is no service pool", pool)
	}
	return pool, nil
}

// platformReaderPool reads the cell's copy of the control plane's database,
// or the primary while the copy is unreachable or behind (cell.Platform's
// staleness fuse). It only reads: the cell's role on both is read-only.
type platformReaderPool struct {
	replica, primary service.Pool
	platform         *cell.Platform
}

func (p platformReaderPool) pick(ctx context.Context) service.Pool {
	if p.platform.Source(ctx).Primary {
		return p.primary
	}
	return p.replica
}

func (p platformReaderPool) Transaction(ctx context.Context, fn func(ctx context.Context, tx service.Statementer[service.AllStatements]) error) error {
	return p.pick(ctx).Transaction(ctx, fn)
}

func (p platformReaderPool) Statements() service.AllStatements {
	return p.pick(context.Background()).Statements()
}
