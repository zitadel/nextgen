package server

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/KimMachineGun/automemlimit/memlimit"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-viper/mapstructure/v2"
	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/ianlancetaylor/jsonschema"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	slogctx "github.com/veqryn/slog-context"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/api"
	oasapi "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/bootstrap/platform"
	"github.com/zitadel/nextgen/internal/build"
	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/errorpage"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/instrumentation/zotel"
	"github.com/zitadel/nextgen/internal/jobs"
	"github.com/zitadel/nextgen/internal/mcp"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/secrets"
	"github.com/zitadel/nextgen/internal/securityheaders"
	"github.com/zitadel/nextgen/internal/server"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/serviceping"
	"github.com/zitadel/nextgen/internal/staticui/console"
	"github.com/zitadel/nextgen/internal/storage/database"
	_ "github.com/zitadel/nextgen/internal/storage/dialect/all"
	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
	"github.com/zitadel/nextgen/internal/storage/dialect/sqlite"
	configdefaults "github.com/zitadel/nextgen/packages/config/defaults"
	"github.com/zitadel/oidc/v3/pkg/op"
)

// flagDisableMasterKeyGeneration is the command-line half of
// server.generate_master_key. It is spelled as the negative because that is
// what an operator reaches for: generation is on by default, and this turns a
// silent "a key was minted for you" into a startup failure.
const flagDisableMasterKeyGeneration = "disable-master-key-generation"

// flagSeed turns seeding at start off. It is on by default: a server started
// by hand has no deploy step that seeded its database.
const flagSeed = "seed"

// flagRequireSchema makes a start fail on a database that lacks a migration
// the build ships, instead of serving queries the schema cannot answer.
const flagRequireSchema = "require-schema"

// clientDocumentCacheSize is how many client metadata documents the server
// keeps. Each is a client that signs people in, of which a deployment sees a
// handful; the bound is for the URLs anyone can make it fetch.
const clientDocumentCacheSize = 1024

// policyRevisionCacheSize bounds the pinned policy revisions kept in memory.
// A project's release pins a handful, so this covers many projects per
// instance; an evicted revision is read again on its next use.
const policyRevisionCacheSize = 4096

// brandingRevisionCacheSize and oauthSettingsRevisionCacheSize bound the
// immutable branding and OAuth settings revisions kept in memory.
const (
	brandingRevisionCacheSize      = 2048
	oauthSettingsRevisionCacheSize = 2048
)

// userSchemaDesignationsCacheSize and userSchemaDesignationsCacheTTL bound the
// per-project user-schema designation snapshots kept for UserRef resolution.
const (
	userSchemaDesignationsCacheSize = 1024
	userSchemaDesignationsCacheTTL  = 5 * time.Minute
)

// consoleRuntimeCacheTTL bounds how long a resolved /console/runtime.json
// document (once a default project exists) is served from memory.
const consoleRuntimeCacheTTL = 30 * time.Second

func NewCommand() *cobra.Command {
	var configPath string
	var userFiles []string
	var applyMigrations, requireSchema bool
	seedAtStart := true

	runServer := func(cmd *cobra.Command, _ []string) error {
		if !seedAtStart && len(userFiles) > 0 {
			return fmt.Errorf("--user-file is imported by seeding: drop --%s=false, or pass the file to the seed command", flagSeed)
		}
		overrides, err := flagOverrides(cmd.Flags())
		if err != nil {
			return err
		}
		cfg, err := loadConfig(configPath, overrides...)
		if err != nil {
			return err
		}
		return run(cmd.Context(), cfg, userFiles, phases{migrate: applyMigrations, requireSchema: requireSchema, seed: seedAtStart, serve: true})
	}

	root := &cobra.Command{
		Use:           "nextgen",
		Short:         "Run the server",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          runServer,
	}
	root.PersistentFlags().StringVarP(&configPath, "config", "c", "", "Path to YAML configuration file")
	addServerFlags(root, &applyMigrations, &requireSchema, &seedAtStart, &userFiles)

	serverCmd := &cobra.Command{
		Use:           "server",
		Short:         "Run the server",
		Args:          noArguments,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          runServer,
	}
	addServerFlags(serverCmd, &applyMigrations, &requireSchema, &seedAtStart, &userFiles)

	root.AddCommand(serverCmd)
	root.AddCommand(newMigrateCommand(&configPath))
	root.AddCommand(newSeedCommand(&configPath))
	return root
}

// flagOverrides turns the flags that shadow a configuration key into config
// overrides. Only a flag the operator actually passed becomes one, so an
// untouched flag leaves the config file and the environment in charge of the
// key it shadows.
func flagOverrides(flags *pflag.FlagSet) ([]configOverride, error) {
	var overrides []configOverride

	if flags.Changed(flagDisableMasterKeyGeneration) {
		disabled, err := flags.GetBool(flagDisableMasterKeyGeneration)
		if err != nil {
			return nil, fmt.Errorf("read --%s: %w", flagDisableMasterKeyGeneration, err)
		}
		overrides = append(overrides, func(v *viper.Viper) {
			v.Set("server.generate_master_key", !disabled)
		})
	}

	return overrides, nil
}

// noArguments refuses positional arguments. A subcommand otherwise takes any
// and ignores them, and a boolean flag reads no value from the next argument:
// `--seed false` would leave seeding on and drop the "false".
func noArguments(_ *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	return fmt.Errorf("unexpected argument %q: this command takes no arguments, and a boolean flag takes its value after \"=\" (--flag=false)", args[0])
}

func addServerFlags(cmd *cobra.Command, applyMigrations, requireSchema, seedAtStart *bool, userFiles *[]string) {
	cmd.Flags().BoolVar(applyMigrations, "migrate", false, "Apply database migrations before serving")
	cmd.Flags().BoolVar(requireSchema, flagRequireSchema, false,
		"Fail the start when the database lacks a migration this build ships; for a deployment whose release job migrates before the server rolls (with --migrate, the server migrates instead)")
	cmd.Flags().BoolVar(seedAtStart, flagSeed, true, "Seed the database before serving; false for a server whose deployment ran the seed command")
	cmd.Flags().StringArrayVar(userFiles, "user-file", nil, "Bootstrap user JSON file (repeatable)")
	cmd.Flags().Bool(flagDisableMasterKeyGeneration, false,
		"Fail the start instead of generating a master key when none is configured (server.generate_master_key: false)")
}

// phases are the parts of a start. The server command runs them in one
// process, migrating only on request. A deployment that migrates and seeds as
// it deploys runs the migrate and seed commands there and serves alone, so
// that starting an instance writes nothing.
type phases struct {
	// migrate applies the database migrations.
	migrate bool
	// requireSchema refuses to start on a database that lacks a migration
	// this build ships. A deployment that migrates in a release job before
	// it rolls the server sets it: a server that started anyway would run
	// queries against tables and columns that are not there yet, while the
	// previous revision, which the failed start leaves serving, is fine.
	requireSchema bool
	// seed writes what the configuration asks the database to hold: the
	// platform project and the release the server ships for it, the bootstrap
	// users, and the platform admins.
	seed bool
	// serve listens for requests; without it the run ends once it has seeded.
	serve bool
}

// run is the server's lifetime. Its result is named so that the deferred report
// sees what the caller gets. The early returns that declare err in an if or
// case scope (`if err := f(); err != nil { return ... }`) never reached the
// function-scoped err the defer used to check, so those failures went
// unreported (#1409); the `x, err :=` returns reused that err, but it held the
// unwrapped cause rather than the value returned.
func run(ctx context.Context, cfg Config, userFiles []string, do phases) (err error) {
	sfs := &ShutdownFuncs{}
	defer func() {
		// Logged before the shutdown funcs run: one of them shuts down the
		// OTel logger provider, after which a record reaches stderr only.
		if err != nil {
			slog.Error("run error", slogctx.Err(err))
		}
		// Kept apart from err: assigning the shutdown outcome to it would hand
		// the caller nil after a clean shutdown of a failed start, and the
		// process would exit 0.
		if shutdownErr := sfs.Exec(context.WithoutCancel(ctx)); shutdownErr != nil {
			slog.Error("shutdown error", slogctx.Err(shutdownErr))
			// What a seeding wrote is committed by now. A telemetry flush or
			// a pool close that fails afterwards must not report it as failed:
			// a deployment would fail its build over a database it seeded.
			if do.serve {
				err = errors.Join(err, shutdownErr)
			}
			return
		}
		slog.Info("shut down application")
	}()

	// Loaded first, so a wrong certificate path stops the start before the
	// database and the rest are set up.
	var tlsConfig *tls.Config
	if cfg.Server.TLS.Enabled() {
		tlsConfig, err = cfg.Server.TLS.Server()
		if err != nil {
			return fmt.Errorf("failed to set up TLS: %w", err)
		}
	}

	slog.Info("building server")

	telemetry, err := zotel.NewOtelMetrics(ctx, zotel.MetricsConfig{
		ServiceName:     cfg.Instrumentation.ServiceName,
		ServiceVersion:  cfg.Instrumentation.ServiceVersion,
		TraceIdFraction: cfg.Instrumentation.Trace.Fraction,
		TraceExporter:   cfg.Instrumentation.Trace.Exporter,
		MetricExporter:  cfg.Instrumentation.Metric.Exporter,
		DropMetrics:     cfg.Instrumentation.Metric.Drop,
		LogExporter:     cfg.Instrumentation.Log.Exporter,
	})
	if err != nil {
		return fmt.Errorf("failed to create otel metrics: %w", err)
	}
	sfs.Add(telemetry.Shutdown)
	setUpLogging(cfg.Instrumentation, telemetry.LoggerProvider())
	setMemoryLimit()
	// A server that serves stops at SIGINT or SIGTERM.
	if do.serve {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
		defer stop()
	}
	a, err := startApp(ctx, cfg, userFiles, do, telemetry, sfs)
	if err != nil {
		return err
	}
	if a == nil {
		slog.Info("database seeded")
		return nil
	}
	defer a.close()

	slog.Info("server built", slog.String("role", string(cfg.Role)))
	servers := listeners(cfg.Server, tlsConfig, func(address string) *http.Server {
		return &http.Server{
			Addr:              address,
			Handler:           a.handler,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       idleTimeout(cfg.Server.IdleTimeout),
		}
	})

	// Re-wraps what a master key that is being rotated out still wraps. With
	// one master key configured it has nothing to look for and returns at once.
	//
	// TODO: on a multi-replica deployment, the migration can happen multiple
	//       times. This is not a problem since the migration will not remove
	//       any keys. So nothing breaks. But there is no need to recompute the
	//       same thing multiple times.
	go func() {
		if err := a.keys.MigrateToLatestMasterKey(ctx); err != nil {
			slog.Error("error during master key migration", slog.Any(slogctx.ErrKey, err))
		}
	}()

	return server.Run(ctx, servers...)
}

// startApp builds what the server serves with: it opens and binds the
// database, seeds it when do says so, builds the services and the handler of
// cfg.Role, and starts the background work. It returns nil for a run that
// only seeds. What it started stops with the app's close; the pool and the
// telemetry with sfs.
func startApp(ctx context.Context, cfg Config, userFiles []string, do phases, telemetry *zotel.OtelMetrics, sfs *ShutdownFuncs) (_ *app, err error) {

	pool, err := startDatabase(ctx, cfg, do.migrate)
	if err != nil {
		return nil, err
	}
	if do.requireSchema && !do.migrate {
		if err := pool.CheckSchema(ctx); err != nil {
			_ = pool.Close(ctx)
			return nil, fmt.Errorf("check the database schema: %w", err)
		}
	}
	// The database remembers the cell it was first started as, and every
	// project id it mints names it (ADR 104 §11): a start as another cell is
	// refused before anything is served or written.
	if err := pool.BindCell(ctx, cfg.Cell.ID); err != nil {
		_ = pool.Close(ctx)
		return nil, fmt.Errorf("bind the server's cell: %w", err)
	}
	sfs.Add(func(ctx context.Context) error {
		if err := pool.Close(ctx); err != nil {
			return fmt.Errorf("failed to close database pool: %w", err)
		}
		return nil
	})

	masterKey, err := buildMasterKey(cfg.Server.MasterKeys)
	if err != nil {
		return nil, fmt.Errorf("failed to create Crypter: %w", err)
	}

	hasherFactory, err := cfg.PasswordHasher.NewHasherFactory(metrics.WithMeterProvider(telemetry.MeterProvider()))
	if err != nil {
		return nil, fmt.Errorf("failed to build password hasher: %w", err)
	}
	passwordHasher := hasherFactory.Default()

	// ── Repositories ─────────────────
	serviceDBPool := service.NewPool(pool.(service.Pool))
	sessionResolver := service.SessionStatementsResolver{Pool: serviceDBPool}

	// ── Schema Stuff ─────────────────
	schemaCache, err := lru.New2Q[string, *jsonschema.Schema](cfg.Schema.LRUCacheSize)
	if err != nil {
		return nil, fmt.Errorf("failed to build schema cache: %w", err)
	}

	var builtinPublicBase *url.URL
	if cfg.Schema.BuiltinPublicBase != "" {
		builtinPublicBase, err = url.Parse(cfg.Schema.BuiltinPublicBase)
		if err != nil {
			return nil, fmt.Errorf("failed to parse builtin public base: %w", err)
		}
	}

	// The hardened egress client guards the one fetch path a platform user
	// controls: schema ingest by URL. Response size is capped by the client's
	// MaxBodySize; the resolve timeout bounds one whole $ref chain.
	egressClient, err := cfg.HTTPClient.NewClient()
	if err != nil {
		return nil, fmt.Errorf("failed to build egress http client: %w", err)
	}
	// A client span for every fetch, so a trace shows the time another host
	// took (an identity provider, a schema's host).
	egressClient.Transport = zotel.ClientSpans(egressClient.Transport)
	// It has no cache: what it resolves is stored only after it was fetched, and
	// may not be stored at all.
	schemaResolverWithHTTP := domain.NewJSONSchemaResolver(nil, 10, cfg.Schema.ResolveTimeout, egressClient, builtinPublicBase)
	// storageSchemaResolver without an HTTP client to fetch tenant schemas from the cache/storage
	storageSchemaResolver := domain.NewJSONSchemaResolver(schemaCache, 10, 0, nil, builtinPublicBase)
	// The config string rather than the parsed URL: an empty base is the
	// validator's error to report, not a nil dereference here.
	schemaValidator, err := domain.NewSchemaValidator(cfg.Schema.BuiltinPublicBase)
	if err != nil {
		return nil, fmt.Errorf("failed to build schema validator: %w", err)
	}
	// The built-in schema namespace, built once and handed to everything that
	// reads a schema by URL: users, flows, releases and bootstrap documents
	// name the default schema under whichever base was current when they were
	// written, and must find the row the project stores it at under any other.
	builtinBases := domain.BuiltinSchemaBasesFor(cfg.Schema.BuiltinPublicBase)
	schemaStore := domain.WithBuiltinSchemaAliases(serviceDBPool.Statements(), builtinBases)

	// ── Services ─────────────────────
	// Whether anything is exported stays the existing instrumentation.metric
	// config's decision: with no exporter the provider is a no-op and the
	// instruments cost nothing.
	cacheMeter := metrics.WithMeterProvider(telemetry.MeterProvider())
	userSchemaDesignationsCache, err := cache.NewMeteredExpirableLRU[string, service.ProjectUserSchemas](
		cache.NameUserSchemaDesignations, userSchemaDesignationsCacheSize, userSchemaDesignationsCacheTTL, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build user schema designations cache: %w", err)
	}
	userLookup := service.UserStatementsLookup{Pool: serviceDBPool}
	userRefs := service.StatementsUserRefResolver{Pool: serviceDBPool, Cache: userSchemaDesignationsCache}

	crypterCache, err := cache.NewMeteredLRU[service.CrypterCacheKey, op.Crypto](cache.NameCrypter, cfg.Keys.CrypterLRUCacheSize, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build crypter cache: %w", err)
	}
	encryptionKeyCache, err := cache.NewMeteredLRU[service.CrypterCacheKey, domain.EncryptionKey](
		cache.NameEncryptionKey, cfg.Keys.CrypterLRUCacheSize, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build encryption key cache: %w", err)
	}
	projectEncryptionKeyCache, err := cache.NewMeteredLRU[service.ProjectEncryptionKeyCacheKey, domain.EncryptionKey](
		cache.NameProjectEncryptionKey, cfg.Keys.CrypterLRUCacheSize, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build project encryption key cache: %w", err)
	}
	signingKeyCache, err := cache.NewMeteredLRU[service.SigningKeyCacheKey, domain.SigningKey](cache.NameSigningKey, cfg.Keys.SigningKeyLRUCacheSize, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build signing key cache: %w", err)
	}
	var publicSigningKeyCache cache.Cache[service.SigningKeyCacheKey, []jose.JSONWebKey] = cache.Disabled[service.SigningKeyCacheKey, []jose.JSONWebKey]{}
	if cfg.OAuth.JWKSMaxAge > 0 {
		publicSigningKeyCache, err = cache.NewMeteredExpirableLRU[service.SigningKeyCacheKey, []jose.JSONWebKey](
			cache.NamePublicSigningKey, cfg.Keys.PublicSigningKeyLRUCacheSize, cfg.OAuth.JWKSMaxAge, cacheMeter)
		if err != nil {
			return nil, fmt.Errorf("failed to build public signing key cache: %w", err)
		}
	}
	keyService := service.NewKeyService(
		serviceDBPool,
		*masterKey,
		crypterCache,
		signingKeyCache,
		publicSigningKeyCache,
		service.WithEncryptionKeyCache(encryptionKeyCache),
		service.WithProjectEncryptionKeyCache(projectEncryptionKeyCache),
	)

	projectHashers := service.NewProjectHasherResolver(serviceDBPool, hasherFactory)
	sessionService := service.NewSessionService(serviceDBPool, userRefs, cfg.Session)
	// The platform project the server's people are homed in (ADR 075): the
	// configured one, or, on a cell, which holds none, the reserved one the
	// platform's people sign in to (ADR 104 §5).
	platformProjectID := cfg.Platform.ResolvedProjectID()
	// What a cell tells the platform of its projects goes through its outbox
	// (ADR 104 §4): a remote cell's, and the built-in cell's, which shares
	// the platform's database but asks it as a remote cell does.
	var projectOpts []service.ProjectServiceOption
	if cfg.Role == RoleCell {
		platformProjectID = domain.PlatformProjectID
	}
	if cfg.Role != RoleAll {
		projectOpts = append(projectOpts, service.WithPlatformSync(service.CellOutbox{PlatformProjectID: domain.PlatformProjectID}))
	}
	projectService := service.NewProjectService(
		serviceDBPool,
		cfg.Schema.BuiltinPublicBase,
		schemaValidator,
		keyService,
		hasherFactory,
		cfg.Origins.SharedHosts,
		projectOpts...,
	)

	schemaService := service.NewSchemaService(serviceDBPool, schemaResolverWithHTTP, schemaValidator, builtinBases)
	flowDefinitionSvc := service.NewFlowDefinitionService(
		serviceDBPool,
		schemaValidator,
		nil,
		builtinBases,
	)
	teamService := service.NewTeamService(serviceDBPool)
	// The claim and dashboard URLs hang off the console, reached at the
	// deployment's public base (not at schema.builtin_public_base, which is an
	// identifier namespace and must not follow the deployment address).
	consoleBase, err := consoleBaseURL(cfg.Server.PublicBase, cfg.Server.ConsolePath)
	if err != nil {
		return nil, err
	}
	// The console previews a project's login from these origins, so opening a
	// flow admits them for every project; no later step does.
	consoleHosts, err := consoleOrigins(cfg.Server.PublicBase, cfg.Server.ConsoleOrigins)
	if err != nil {
		return nil, err
	}
	// The same origins are the ones whose X-Forwarded-Host the server believes
	// without a project's say: past a load balancer any caller sends one.
	httputil.SetKnownOrigins(consoleHosts)
	// A cell completes claims on the platform, through the client it asks
	// the platform with, built once the cell has joined (ADR 104 §11).
	platformClaims := &platformClaimer{}
	var claimOpts []service.ClaimServiceOption
	if cfg.Role != RoleAll {
		claimOpts = append(claimOpts, service.WithPlatformClaims(platformClaims))
	}
	claimService := service.NewClaimService(serviceDBPool, consoleBase, cfg.Platform.ResolvedProjectID(), claimOpts...)
	roleAssignmentService := service.NewRoleAssignmentService(serviceDBPool, userRefs, cfg.Platform.ResolvedProjectID())
	invitationService := service.NewInvitationService(serviceDBPool, keyService, roleAssignmentService, userRefs, api.ProjectRoleCheck(cfg.Platform.ResolvedProjectID()), consoleBase, cfg.Platform.ResolvedProjectID())
	brandingRevisionCache, err := cache.NewMeteredLRU[service.BrandingRevisionKey, *domain.Branding](cache.NameBrandingRevision, brandingRevisionCacheSize, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build branding revision cache: %w", err)
	}
	brandingService := service.NewBrandingService(serviceDBPool, service.WithBrandingRevisionCache(brandingRevisionCache))
	oauthSettingsRevisionCache, err := cache.NewMeteredLRU[service.OAuthSettingsRevisionKey, *domain.OAuthSettings](cache.NameOAuthSettingsRevision, oauthSettingsRevisionCacheSize, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build oauth settings revision cache: %w", err)
	}
	oauthSettingsService := service.NewOAuthSettingsService(serviceDBPool, service.WithOAuthSettingsRevisionCache(oauthSettingsRevisionCache))
	variableService := service.NewVariableService(serviceDBPool, keyService)
	idpConnectionService := service.NewIDPConnectionService(serviceDBPool, schemaValidator)
	applicationService := service.NewApplicationService(serviceDBPool, schemaValidator, secrets.NewRandomSecretGenerator(), variableService, keyService)
	deploymentService := service.NewDeploymentService(serviceDBPool, variableService)
	eventService := service.NewEventService(serviceDBPool, cfg.Platform.ResolvedProjectID())
	authRequestService := service.NewAuthRequestService(serviceDBPool, keyService)
	// Operation policies (ADR 066). Every template is compiled and checked
	// here, so a template the server cannot evaluate stops it before it
	// serves traffic. A project's published instance is resolved per password
	// set through the policy service; without one, the gate holds passwords to
	// the server's length cap only.
	policyEngine, err := policy.New()
	if err != nil {
		return nil, fmt.Errorf("failed to compile the policy catalog: %w", err)
	}
	// Pinned policy revisions never change, so the cache needs no
	// invalidation; its size only bounds memory.
	policyRevisionCache, err := cache.NewMeteredLRU[service.PolicyRevisionKey, *domain.Policy](cache.NamePolicyRevision, policyRevisionCacheSize, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build policy revision cache: %w", err)
	}
	policyService := service.NewPolicyService(serviceDBPool, policyEngine, service.WithPolicyRevisionCache(policyRevisionCache))
	// A release build publishes the policies its bundle carries.
	releaseService := service.NewReleaseService(
		serviceDBPool,
		schemaService,
		flowDefinitionSvc,
		brandingService,
		idpConnectionService,
		applicationService,
		policyService,
		oauthSettingsService,
		builtinBases,
	)
	// Everything above only wires services, and nothing below writes what a
	// seeding does: the seeding is this one call, for the seed command and for
	// a server that seeds as it starts.
	if do.seed {
		seeding := seeder{
			pool:          serviceDBPool,
			projects:      projectService,
			releases:      releaseService,
			deployments:   deploymentService,
			hashes:        passwordHasher,
			builtinBases:  builtinBases,
			consoleOrigin: consoleHosts[0],
		}
		if err := seeding.seed(ctx, cfg, userFiles); err != nil {
			return nil, err
		}
	}
	// After the seeding, which imports the root account and makes it a
	// platform admin, and as well on a start that does not seed: no server
	// serves with a root id that names nobody (ADR 098 §2).
	if err := platform.CheckRoot(ctx, serviceDBPool, cfg.Platform.RootAccount()); err != nil {
		return nil, err
	}
	if !do.serve {
		return nil, nil
	}
	if cfg.Platform.BootstrapProject {
		for _, origin := range consoleHosts[1:] {
			slog.Debug("console origin can preview a project's login but not sign in to the platform project", slog.String("origin", origin))
		}
	}
	policyDecisions := service.NewPolicyDecisionRecorder(cfg.Events.Policy, serviceDBPool)
	policyGates := service.NewPolicyGates(policyEngine, policyService, policyDecisions)
	passwordPolicy, err := service.NewPasswordPolicy(policyGates, passwordHasher, serviceDBPool)
	if err != nil {
		return nil, err
	}
	authenticationPolicy, err := service.NewAuthenticationPolicy(policyGates, domain.OperationAuthAttemptHandOff)
	if err != nil {
		return nil, err
	}
	authAttemptSvc := service.NewAuthAttemptService(
		serviceDBPool,
		sessionResolver,
		userLookup,
		userRefs,
		projectHashers,
		passwordHasher,
		authenticationPolicy,
	)
	// Personal access tokens belong to the people of the reserved platform
	// project (ADR 095 §1), so a password set there ends them, whether or
	// not the server still serves any: a token made while they were on must
	// not outlive a new password either. A deployment without that project
	// names none.
	var tokenProjectID string
	if cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID {
		tokenProjectID = domain.PlatformProjectID
	}
	userService := service.NewUserService(
		serviceDBPool,
		schemaStore,
		projectHashers,
		passwordPolicy,
		userRefs,
		builtinBases,
		service.WithPersonalAccessTokenProject(tokenProjectID),
	)

	// The platform project's registration side effect (#527): every flow-created
	// user on the platform project gets their personal team — the team
	// claim/complete attaches projects to — ensured idempotently. Gated on the
	// explicit bootstrap opt-in, never the standalone pin: a pinned deployment's
	// end-user registrations must not silently mint teams (#605, #736). Note the
	// deliberate asymmetry with claimService above, which resolves the pin —
	// a pinned deployment can attempt claims but is never auto-provisioned.
	personalTeams := service.NewPersonalTeamService(
		serviceDBPool,
		cfg.Platform.ProvisioningProjectID(),
	)

	// ── Flow engine ──────────────────
	// The sign-up guard asks the project's sign_up policy which challenge
	// to issue; without one, it issues its built-in proof of work.
	userCreatePolicy, err := service.NewUserCreatePolicy(policyGates)
	if err != nil {
		return nil, err
	}
	signupProtection := service.NewSignupProtection(serviceDBPool, keyService, userCreatePolicy)
	signInService := service.NewSignInService(service.SignInDeps{
		DB:          serviceDBPool,
		Attempts:    authAttemptSvc,
		Sessions:    sessionService,
		Users:       userService,
		Schemas:     schemaStore,
		Hashers:     projectHashers,
		Passwords:   passwordPolicy,
		SignUps:     userCreatePolicy,
		ProofOfWork: signupProtection,
		Variables:   variableService,
		Keys:        keyService,
		Turnstile:   service.NewTurnstileVerifier(egressClient, cfg.Captcha.TurnstileVerifyURL),
		Root:        cfg.Platform.RootAccount(),
	})
	// A client of an OAuth request is an application's, or one that presents
	// the URL of its metadata document (ADR 082 §9). That URL is an unknown
	// caller's choice, so it is fetched with the egress policy, without a
	// redirect, and within the bounds of a document.
	clientDocumentConfig := cfg.HTTPClient
	clientDocumentConfig.MaxRedirects = 0
	clientDocumentConfig.Timeout = service.ClientDocumentTimeout
	if clientDocumentConfig.MaxBodySize == 0 || clientDocumentConfig.MaxBodySize > domain.MaxClientDocumentBytes+1 {
		// One byte more than a document may have, so the reader tells a
		// document that is too large from one that just fits.
		clientDocumentConfig.MaxBodySize = domain.MaxClientDocumentBytes + 1
	}
	clientDocumentClient, err := clientDocumentConfig.NewClient()
	if err != nil {
		return nil, fmt.Errorf("failed to build the client document http client: %w", err)
	}
	clientDocumentClient.Transport = zotel.ClientSpans(clientDocumentClient.Transport)
	// A trusted issuer's discovery document and keys are fetched the same
	// way, for an issuer a Cross App Access connection trusts only, within the bounds
	// of those documents.
	issuerKeysConfig := clientDocumentConfig
	issuerKeysConfig.MaxBodySize = oauth.MaxIssuerDocumentBytes + 1
	issuerKeysClient, err := issuerKeysConfig.NewClient()
	if err != nil {
		return nil, fmt.Errorf("failed to build the trusted issuer http client: %w", err)
	}
	issuerKeysClient.Transport = zotel.ClientSpans(issuerKeysClient.Transport)
	clientDocumentCache, err := cache.NewMeteredExpirableLRU[string, service.CachedClientDocument](
		cache.NameClientDocument, clientDocumentCacheSize, service.MaxClientDocumentTTL, cacheMeter)
	if err != nil {
		return nil, fmt.Errorf("failed to build client document cache: %w", err)
	}
	// Without a public base no issuer answers, so no document is asked for.
	ownOrigin, _ := publicOrigin(cfg.Server.PublicBase)
	// Which of those clients a project admits is its client_admission
	// policy. The platform project's comes from oauth.client_document_hosts,
	// which the configuration's own validation holds to the policy's
	// template.
	runtimeResolver := service.NewRuntimeResolver(serviceDBPool, consoleHosts...)
	clientAdmission, err := service.NewClientAdmissionPolicy(policyEngine, policyService, runtimeResolver)
	if err != nil {
		return nil, fmt.Errorf("failed to build the client admission policy: %w", err)
	}
	clientDirectory := service.NewClientDirectory(applicationService,
		service.NewClientDocuments(clientDocumentClient, clientDocumentCache),
		service.PlatformClientDocuments{Admitted: cfg.OAuth.ClientDocuments}, clientAdmission, ownOrigin).
		WithPlatformFirstPartyClients(cfg.OAuth.FirstPartyClients)
	secretScopes, err := platformSecretScopes(cfg.Server.PublicBase)
	if err != nil {
		return nil, err
	}
	stateMachine := service.NewFlowEngine(service.FlowEngineDeps{
		SecretScopes:   secretScopes,
		NoConsentSkip:  !cfg.OAuth.ConsentSkip,
		DB:             serviceDBPool,
		Schemas:        storageSchemaResolver,
		SchemaStore:    schemaStore,
		AuthAttempts:   authAttemptSvc,
		AuthRequests:   authRequestService,
		Clients:        clientDirectory,
		Users:          userService,
		IDPConnections: idpConnectionService,
		Keys:           keyService,
		Variables:      variableService,
		Hashers:        projectHashers,
		Passwords:      passwordPolicy,
		Protection:     signupProtection,
		SignUps:        userCreatePolicy,
		HTTPClient:     egressClient,
		Root:           cfg.Platform.RootAccount(),
	})
	ssoCallback := service.NewFlowSSOCallback(idpConnectionService, authAttemptSvc, keyService, variableService, egressClient)

	flowService := service.NewFlowService(serviceDBPool, stateMachine, builtinBases, signupProtection, clientDirectory, authenticationPolicy)
	tokenService := service.NewTokenService(keyService, serviceDBPool)

	// ── Default project resolution ──
	// Console ADR 0004 §2's cutover rule: until a human-usable seed transport
	// ships, the console's sign-in project is the explicitly pinned one, or
	// else the project the customer's integration (`zitadel project create`) created
	// first. This is the transitional fallback, not a one-project ceiling —
	// §1 is explicit that the data model does not enforce one. The server
	// never creates it; it validates an explicitly pinned id up front and
	// otherwise reports the current state for operators.
	defaultProject, err := projectService.DefaultProject(ctx, cfg.Platform.ResolvedProjectID())
	if err != nil {
		// A start that does not seed finds no platform project where none was
		// seeded: say where it comes from, since nothing here creates it. Any
		// other failure, an unreachable database among them, is not about
		// seeding.
		if !do.seed && cfg.Platform.BootstrapProject && errors.Is(err, domain.ErrProjectNotFound()) {
			return nil, fmt.Errorf("the platform project does not exist: the seed command creates it, and a server started with --%s=false does not: %w", flagSeed, err)
		}
		return nil, fmt.Errorf("failed to resolve the default project: %w", err)
	}
	// A start that does not seed cannot repair what differs from its
	// seeding, and nothing else would say so before the next deployment.
	if !do.seed && cfg.Platform.BootstrapProject {
		reportPlatformDrift(ctx, consoleHosts[0], defaultProject, deploymentService)
	}
	if defaultProject != nil {
		slog.Info("default project resolved", slog.String("project_id", defaultProject.ID))
	} else {
		slog.Info("no project exists yet; the first project created (e.g. by `zitadel project create`) becomes the default")
	}

	// ── HTTP Server ─────────────────

	a := &app{db: serviceDBPool, keys: keyService}
	defer func() {
		if err != nil {
			a.close()
		}
	}()

	exportAdapter := service.EventExportAdapter{Pool: serviceDBPool}
	requestEventCfg := audit.DefaultRequestBufferConfig()
	requestEventCfg.FlushWait = cfg.Events.Request.FlushWait
	requestEventBuf := audit.NewRequestBuffer(exportAdapter, requestEventCfg)
	a.onClose(requestEventBuf.Close)
	// A cell's request events of the platform's people belong to the
	// platform: they go to the outbox, the rest are its own (ADR 104 §4).
	cellEventBuf := requestEventBuf
	if cfg.Role != RoleAll {
		cellEventBuf = audit.NewRequestBuffer(service.PlatformEventRouter{
			DB:   serviceDBPool,
			Sync: service.CellOutbox{PlatformProjectID: domain.PlatformProjectID},
			Next: exportAdapter,
		}, requestEventCfg)
		a.onClose(cellEventBuf.Close)
	}

	retentionJob := audit.NewRetentionJob(exportAdapter, cfg.Events.Retention)
	retentionJob.Start()
	a.onClose(retentionJob.Close)

	jobsEngine, err := newJobsEngine(ctx, serviceDBPool, cfg.Jobs, cfg.Session.GC)
	if err != nil {
		return nil, fmt.Errorf("start jobs engine: %w", err)
	}
	a.jobs = jobsEngine
	a.onClose(func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = jobsEngine.Close(closeCtx)
	})

	shipper := audit.NewShipper(exportAdapter, cfg.Events.Export)
	if err := shipper.Start(ctx); err != nil {
		return nil, fmt.Errorf("start event shipper: %w", err)
	}
	a.onClose(shipper.Close)

	facts := serviceping.Facts{
		Version:    build.Version(),
		Commit:     build.Commit(),
		Dialect:    databaseDialectName(cfg),
		OnVercel:   os.Getenv("VERCEL") == "1",
		PublicBase: cfg.Server.PublicBase,
	}
	pinger := serviceping.New(cfg.ServicePing, facts)
	pinger.Start()
	a.onClose(pinger.Close)

	// The same platform project the handler resolves: sessions homed there
	// can reach the platform admin path (ADR 075). A cell holds none, but
	// the platform's people come from it: their credentials name it, and the
	// cell asks the platform about them (ADR 104 §5).
	securityHandler := api.NewSecurityHandler(tokenService).WithPlatformProject(platformProjectID).WithLocalSignIn(cfg.Server.PublicBase)
	// The cell's own security handler, which asks the platform about every
	// platform credential over the signed contract (ADR 104 §3); its
	// authority is set once the platform it asks is built.
	cellSecurity := securityHandler
	// A server that holds the platform's rows answers ADR 104 §3's question
	// about every platform credential itself: the person, and what they hold
	// on the path's project, which the resolver's checks read.
	var platformAuthority *api.LocalPlatformAuthority
	if cfg.Role == RoleAll {
		securityHandler.WithLocalPlatformAuthority(serviceDBPool)
	}
	if cfg.Role == RolePlatform {
		// The platform also says what a person's create may name, to its
		// cells and to this side's own createProject, the MCP endpoint's.
		platformAuthority = api.NewLocalPlatformAuthority(securityHandler, serviceDBPool).WithPlacement()
		securityHandler.WithPlatformAuthority(platformAuthority)
		cellSecurity = api.NewSecurityHandler(tokenService).WithPlatformProject(platformProjectID).WithLocalSignIn(cfg.Server.PublicBase)
	}
	// Personal access tokens belong to the people of the reserved platform
	// project, and live there (ADR 095 §1). A deployment without it serves
	// none, as it signs no access token for a person either, and neither
	// does one that has not switched them on. A cell asks the platform.
	var personalAccessTokens service.PersonalAccessTokenService
	if cfg.PersonalAccessTokens.Enabled && cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID {
		personalAccessTokens = service.NewPersonalAccessTokenService(serviceDBPool, domain.PlatformProjectID, api.PersonScopes)
		securityHandler.WithPersonalAccessTokens(personalAccessTokens)
	}
	apiHandler := api.NewHandler(
		flowService,
		authAttemptSvc,
		sessionService,
		projectService,
		userService,
		schemaService,
		flowDefinitionSvc,
		teamService,
		brandingService,
		releaseService,
		deploymentService,
		idpConnectionService,
		applicationService,
		eventService,
		tokenService,
		keyService,
		claimService,
		roleAssignmentService,
		variableService,
		serviceDBPool,
		// Resolved, not the raw pin: in bootstrap mode project_id is empty
		// and an empty handler pin rejects every claim/complete session.
		platformProjectID,
	).
		WithPersonalTeamEnsurer(personalTeams).
		WithBuiltinSchemaBases(builtinBases).
		WithRuntimeResolver(runtimeResolver).
		WithSignInService(signInService).
		WithPolicyService(policyService).
		WithOAuthSettingsService(oauthSettingsService).
		WithInvitationService(invitationService).
		WithRootAccount(cfg.Platform.RootAccount()).
		WithPersonalAccessTokenService(personalAccessTokens).
		WithCellPlacement(cellPlacement(cfg, platformClaims)).
		WithReadinessCheck(pool)
	proofs, err := readsProofs(cfg)
	if err != nil {
		return nil, err
	}
	newServers := func(security *api.SecurityHandler, placement api.ProjectPlacement) (api.Servers, error) {
		servers, err := api.NewServers(apiHandler, security,
			apiServerOptions(telemetry.TracerProvider(), telemetry.MeterProvider(), consoleLink(cfg.Server.ConsolePath),
				// A refused hash waited max_wait for a slot; the next try waits as long.
				cmp.Or(cfg.PasswordHasher.Concurrency.MaxWait, crypto.DefaultHashMaxWait))...)
		if err != nil {
			return api.Servers{}, fmt.Errorf("failed to build api servers: %w", err)
		}
		// The platform answers at /platform, never at its project path.
		servers.PlatformProjectID = platformProjectID
		servers.Placement = placement
		servers.Proofs = proofs
		return servers, nil
	}
	// A project path names a project of this server's cell. In a deployment
	// with cells another cell's project is misdirected, and the platform
	// serves the access of every cell's projects (ADR 104 §8).
	placement := api.ProjectPlacement{
		Cell:      cfg.Cell.ID,
		Misdirect: cfg.Role != RoleAll,
		Platform:  cfg.Role == RolePlatform,
	}
	if cfg.Role == RoleCell {
		// A secret of the cell's project reaches its access, which the
		// platform keeps, through the cell (ADR 104 §5).
		placement.Access = api.SecretAccessForwarder(securityHandler, platformClaims)
	}
	apiServers, err := newServers(securityHandler, placement)
	if err != nil {
		return nil, err
	}
	// The platform project has no admins of its own (ADR 099 §3): without
	// platform admins nobody deletes its users or sets their credentials.
	if cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID && len(cfg.Platform.Admins()) == 0 {
		slog.Warn("no platform admins configured: nobody can manage the platform project's users; name them in platform.root_user_id and platform.operators")
	}

	// The OAuth authorization server (ADR 081), behind oauth.enabled. A
	// project's primary origins are its issuers, and the release deployed to
	// an origin decides whether that issuer answers.
	var oauthHandlers *oauth.Handlers
	// mcpDiscovery is set when something signs tokens for the MCP endpoint,
	// projectMCPDiscovery when the platform's issuer is there to sign them
	// for a project's own endpoint.
	var mcpDiscovery, projectMCPDiscovery *mcp.Discovery
	if cfg.OAuth.Enabled {
		publicBase, err := spelledPublicBase(cfg.Server.PublicBase)
		if err != nil {
			return nil, err
		}
		// The CLI signs in to the platform issuer as the client whose
		// document that issuer serves, and which it answers from memory
		// (ADR 095 §5).
		if cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID {
			if err := clientDirectory.ServeCLIClient(oauth.CLIClientID(publicBase)); err != nil {
				return nil, err
			}
		}
		oauthHandlers = oauth.New(oauth.Config{
			PublicBase:      publicBase,
			PlatformEnabled: cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID,
			CellID:          cfg.Cell.ID,
			Admission:       oauth.NewProjectAdmission(projectService, consoleHosts),
			Settings:        oauth.NewReleaseSettings(runtimeResolver, oauthSettingsService),
			Clients:         clientDirectory,
			ClientDocuments: clientDirectory,
			AuthRequests:    authRequestService,
			RefreshTokens:   service.NewRefreshService(serviceDBPool, keyService),
			SigningKeys:     keyService,
			JWKSMaxAge:      cfg.OAuth.JWKSMaxAge,
			// The platform project's login is the Console's sign-in page.
			PlatformLoginPath: platformLoginPath(publicBase, cfg.Server.ConsolePath),
			// The platform project's issuer signs tokens for the server's
			// own API, by the API's identifier or the MCP endpoint's, with
			// the scopes the API's document declares.
			PlatformAPI: &oauth.ProtectedAPI{
				Identifiers: []string{apiAudience(publicBase), endpointAudience(publicBase)},
				// A URL below the MCP endpoint chooses its tool sets, and
				// a client connected to one names it as the resource.
				Narrowed: []string{endpointAudience(publicBase)},
				Scopes:   api.DeclaredScopes,
				// An identity assertion (ID-JAG) of a Cross App Access connection's
				// issuer gets a token for the MCP endpoint alone, with read
				// scopes.
				Asserted:       endpointAudience(publicBase),
				AssertedScopes: api.AssertionScopes,
				// Each project's own MCP endpoint, which its cell serves
				// (ADR 104 §12): a token for it is taken there alone.
				Projects: []string{projectEndpointAudience(publicBase)},
			},
			Assertions: service.NewAssertionGrantService(serviceDBPool, keyService),
			IssuerKeys: oauth.NewIssuerKeys(issuerKeysClient),
			// A client that signs DPoP proofs gets tokens bound to its key.
			Proofs:      service.NewDPoPProofService(serviceDBPool),
			ProofWindow: cfg.OAuth.DPoPProofWindow,
		})
		// The API takes the access tokens the platform project's issuer
		// signs for a person (ADR 036, amendment of 2026-11-25): one issued
		// for the API, or for the MCP endpoint on the calls it makes. Without
		// that issuer nothing signs such a token, and the API takes none.
		if cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID {
			verifier := service.NewAccessTokenVerifier(keyService, serviceDBPool, domain.PlatformProjectID, oauth.PlatformIssuer(publicBase))
			securityHandler.WithAccessTokens(verifier, apiAudience(publicBase), endpointAudience(publicBase))
			// The built-in cell knows the platform's issuer, which sorts a
			// token as the platform's, and asks the platform about it.
			if cellSecurity != securityHandler {
				cellSecurity.WithAccessTokens(verifier, apiAudience(publicBase), endpointAudience(publicBase))
			}
			// A client that holds no credential learns from the endpoint
			// where to sign a person in (RFC 9728): the metadata names the
			// platform project's issuer and the scopes a person's token can
			// be used for.
			mcpDiscovery = &mcp.Discovery{
				Resource:             endpointAudience(publicBase),
				MetadataURL:          strings.TrimRight(publicBase.String(), "/") + mcp.MetadataPath,
				AuthorizationServers: []string{oauth.PlatformIssuer(publicBase)},
				Scopes:               api.PersonScopes,
				Sets:                 mcpToolSets,
			}
		}
		// A project's own MCP endpoint names the platform's issuer too, on
		// every server that serves one: a cell has no issuer for platform
		// people, and the edge sends the issuer's paths to the platform. An
		// `all` server without the platform project has no such issuer, and
		// its projects' endpoints take the project secret alone.
		if cfg.Role == RoleCell || cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID {
			projectMCPDiscovery = &mcp.Discovery{
				Resource:             projectEndpointAudience(publicBase),
				MetadataURL:          strings.TrimRight(publicBase.String(), "/") + projectMCPMetadataPath,
				Path:                 projectMCPMetadataPath,
				ProjectOf:            func(r *http.Request) string { return r.PathValue("project_id") },
				AuthorizationServers: []string{oauth.PlatformIssuer(publicBase)},
				Scopes:               api.PersonScopes,
				Sets:                 projectMCPToolSets,
				// The issuer reads the project of a resource from an id that
				// names a cell (oauth.ProtectedAPI). A project from before
				// cells has none: its endpoint takes its secret, and a person
				// signs in to the shared endpoint of the same server.
				Issued: func(project string) bool {
					_, named := domain.ProjectCell(project)
					return named
				},
			}
		}
	}

	// The Prometheus scrape endpoint, only for the Prometheus exporter: every
	// server's own, a cell's too.
	var metricsMounts []muxMount
	if scrape := telemetry.ScrapeHandler(); scrape != nil {
		metricsMounts = append(metricsMounts, mountMetrics(scrape))
	}
	mounts := slices.Clone(metricsMounts)
	// The MCP endpoint (ADR 092), unless mcp.enabled turns it off: the
	// platform's, never a cell's. A cell serves each of its projects' own
	// (mountProjectMCP), and so does an `all` server, which is its own cell.
	if cfg.MCP.Enabled && cfg.Role != RoleCell {
		mounts = append(mounts, mountMCP(securityHandler, mcpDiscovery))
	}
	if cfg.MCP.Enabled && cfg.Role == RoleAll {
		mounts = append(mounts, mountProjectMCP(securityHandler, projectMCPDiscovery))
	}
	// The cells' calls (ADR 104 §3, §4, §7), on the platform.
	cells := service.NewCellService(serviceDBPool, platformProjectID)
	cellCalls := service.NewCellCallService(serviceDBPool, platformProjectID, cfg.Cell.ID)
	if cfg.Role == RolePlatform {
		mounts = append(mounts, mountCellCalls(cphttp.PlatformConfig{
			Authority: platformAuthority,
			Enroller:  cells,
			Verifier:  &assertion.Verifier{Store: cells},
			Cells:     cellCalls,
		}))
	}

	// Read by every client address the server records: sessions, events,
	// rate limits.
	httputil.SetTrustedProxyHops(cfg.Server.TrustedProxyHops)
	requestIDs := idgen.NewULID()
	idpCallback := api.NewIDPCallbackHandler(ssoCallback).WithCell(cfg.Cell.ID)
	consoleRuntime := withConsoleAnalytics(
		withCachedConsoleRuntime(
			standaloneRuntimeResolver(projectService, tokenService, keyService, cfg.Platform.ResolvedProjectID(), cfg.OAuth.Enabled),
			defaultProjectID(projectService, cfg.Platform.ResolvedProjectID()),
			consoleRuntimeCacheTTL,
		),
		consoleAnalyticsFor(cfg.Console.Analytics, facts, os.Getenv("VERCEL_ENV")),
	)
	buildSide := func(serves api.Side, servers api.Servers, events *audit.RequestBuffer, mounts ...muxMount) (http.Handler, error) {
		mux, err := buildHTTPMux(cfg.Server, requestIDs, servers, idpCallback, consoleRuntime, events,
			retentionJob.Trigger(), jobsEngine.Trigger(), oauthHandlers, mounts...)
		if err != nil {
			return nil, fmt.Errorf("failed to build http mux: %w", err)
		}
		var next http.Handler = mux
		if serves == api.SidePlatform {
			// A cell forwards the access requests of its projects' secrets,
			// which only it can open, with its word for them (ADR 104 §5).
			next = api.WithCellVouches(api.CellVouches{Verifier: &assertion.Verifier{Store: cells}, Cells: cellCalls}, mux)
		}
		return api.ServeSide(serves, sideOf(cfg.Server), observeWith(cfg.Server, requestIDs), next), nil
	}

	var served http.Handler
	switch cfg.Role {
	case RoleAll:
		if served, err = buildSide(api.SideAny, apiServers, requestEventBuf, mounts...); err != nil {
			return nil, err
		}
	case RolePlatform:
		platformSide, err := buildSide(api.SidePlatform, apiServers, requestEventBuf, mounts...)
		if err != nil {
			return nil, err
		}
		// The built-in cell asks the platform beside it, in memory, through
		// the same signed contract a remote cell asks it over (ADR 104 §10).
		platform := &http.Client{Transport: cphttp.InMemoryTransport(platformSide)} //egress:allow in-memory, never leaves the process (ADR 104 §10)
		cellKeys := service.NewCellKeyService(serviceDBPool, keyService, cfg.Cell.ID)
		if err := enrollBuiltinCell(ctx, cfg, cells, cellKeys, platform); err != nil {
			return nil, err
		}
		client, err := startCell(ctx, cfg.Cell, inMemoryPlatformURL, cellKeys, cphttp.InMemoryTransport(platformSide), serviceDBPool, jobsEngine)
		if err != nil {
			return nil, err
		}
		cellSecurity.WithPlatformAuthority(client)
		platformClaims.set(client)
		cellServers, err := newServers(cellSecurity, api.ProjectPlacement{
			Cell: cfg.Cell.ID, Misdirect: true,
			Access: api.SecretAccessForwarder(cellSecurity, client),
		})
		if err != nil {
			return nil, err
		}
		var cellMounts []muxMount
		if cfg.MCP.Enabled {
			cellMounts = append(cellMounts, mountProjectMCP(cellSecurity, projectMCPDiscovery))
		}
		cellSide, err := buildSide(api.SideCell, cellServers, cellEventBuf, cellMounts...)
		if err != nil {
			return nil, err
		}
		served = bySide(sideOf(cfg.Server), platformSide, cellSide)
	case RoleCell:
		cellKeys := service.NewCellKeyService(serviceDBPool, keyService, cfg.Cell.ID)
		// What carries the cell's calls to the platform: the network, with a
		// Google ID token on Cloud Run (cell.platform_auth).
		toPlatform, err := cphttp.PlatformTransport(cfg.Cell.PlatformAuth, cfg.Cell.PlatformURL, nil)
		if err != nil {
			return nil, err
		}
		//egress:allow operator-configured platform URL a cell joins, not user-injectable (ADR 061, ADR 104)
		var joinClient *http.Client
		if toPlatform != nil {
			//egress:allow operator-configured platform URL a cell joins, not user-injectable (ADR 061, ADR 104)
			joinClient = &http.Client{Transport: toPlatform, Timeout: 10 * time.Second}
		}
		// A cell joins the platform with its one-time token at its first
		// start; its key, kept in its database, signs every call after.
		if err := cphttp.Join(ctx, joinClient, cfg.Cell.PlatformURL, cfg.Cell.ID, cfg.Cell.JoinToken, cellKeys); err != nil {
			return nil, fmt.Errorf("join the platform at %s as cell %s: %w", cfg.Cell.PlatformURL, cfg.Cell.ID, err)
		}
		client, err := startCell(ctx, cfg.Cell, cfg.Cell.PlatformURL, cellKeys, toPlatform, serviceDBPool, jobsEngine)
		if err != nil {
			return nil, err
		}
		// The platform's access tokens are signed by its issuer on the one
		// public origin the cell shares with it; the cell only sorts them by
		// that issuer and asks the platform, which verifies them (ADR 104 §5).
		issuer, err := platformIssuerAt(cfg.Server.PublicBase)
		if err != nil {
			return nil, err
		}
		securityHandler.WithPlatformAuthority(client).WithPlatformIssuer(issuer)
		platformClaims.set(client)
		cellMounts := slices.Clone(metricsMounts)
		if cfg.MCP.Enabled {
			cellMounts = append(cellMounts, mountProjectMCP(securityHandler, projectMCPDiscovery))
		}
		if served, err = buildSide(api.SideCell, apiServers, cellEventBuf, cellMounts...); err != nil {
			return nil, err
		}
	}
	if cfg.Jobs.TriggerSecret == "" {
		if err := jobsEngine.Start(ctx); err != nil {
			return nil, fmt.Errorf("start jobs engine: %w", err)
		}
	}

	// The idle flush wraps the server span, so the span it flushes has ended.
	a.handler = middleware.WithIdleFlush(cfg.Instrumentation.IdleFlush, telemetry.ForceFlush)(
		withTracing(cfg.Instrumentation.Trace, telemetry.TextMapPropagator(), telemetry.TracerProvider(), served))
	return a, nil
}

// newJobsEngine builds the shared jobs.Engine and optionally registers
// sessions.gc and SetPeriodic from config. The caller registers its own
// workers, then Start()s the poll loop when jobs.trigger_secret is unset
// (self-hosted). RetentionJob is separate.
func newJobsEngine(ctx context.Context, pool *service.DB, jobsCfg jobs.Config, gcCfg service.SessionsGCConfig) (*jobs.Engine, error) {
	gcCfg = service.ApplySessionsGCDefaults(gcCfg)
	engine := jobs.New(jobs.PoolTransactor(pool), jobsCfg)
	if gcCfg.Enabled {
		reaper := service.NewSessionsGC(pool, gcCfg)
		if err := engine.RegisterWorker("sessions-gc", service.JobNameSessionsGC, func(ctx context.Context, _ jobs.Work) error {
			return reaper.Perform(ctx)
		}, jobs.WorkerOpts{}); err != nil {
			return nil, err
		}
		if err := pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			_, err := tx.Statements().SetPeriodic(ctx, service.JobNameSessionsGC, gcCfg.Period, domain.PeriodicOpts{})
			return err
		}); err != nil {
			// Soft-fail: a background sweeper must not stop sign-in. Retry the
			// idempotent upsert until it lands or the server ctx ends.
			slog.Warn("jobs: could not SetPeriodic sessions.gc; retrying in background", slogctx.Err(err))
			go retrySetPeriodicSessionsGC(ctx, pool, gcCfg)
		}
	}
	return engine, nil
}

// retrySetPeriodicSessionsGC retries the idempotent sessions.gc schedule upsert
// with bounded exponential backoff until success or ctx ends (server shutdown).
func retrySetPeriodicSessionsGC(ctx context.Context, pool *service.DB, gcCfg service.SessionsGCConfig) {
	retrySetPeriodic(ctx, time.Second, 30*time.Second, func(ctx context.Context) error {
		return pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			_, err := tx.Statements().SetPeriodic(ctx, service.JobNameSessionsGC, gcCfg.Period, domain.PeriodicOpts{})
			return err
		})
	})
}

// retrySetPeriodic retries set with exponential backoff in [initial, maxBackoff]
// until set returns nil or ctx ends.
func retrySetPeriodic(ctx context.Context, initial, maxBackoff time.Duration, set func(context.Context) error) {
	backoff := initial
	for {
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		err := set(ctx)
		if err == nil {
			slog.Info("jobs: SetPeriodic sessions.gc succeeded after retry")
			return
		}
		if ctx.Err() != nil {
			return
		}
		slog.Warn("jobs: SetPeriodic sessions.gc retry failed", slogctx.Err(err))
		if backoff < maxBackoff {
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}
}

// reportPlatformDrift logs how the platform project differs from what a
// seeding with this server's configuration leaves. It reads once and never
// fails a start: what it finds is for the next seeding to repair.
func reportPlatformDrift(ctx context.Context, consoleOrigin string, project *domain.Project, deployments *service.DeploymentService) {
	problem, err := platform.CheckSeeded(ctx, consoleOrigin, project, deployments)
	if err != nil {
		slog.Warn("platform project: could not check what its seeding left", slogctx.Err(err))
		return
	}
	if problem != "" {
		slog.Error("platform project: " + problem + "; the seed command repairs it, which a deployment runs as it deploys")
	}
}

// consoleBaseURL joins the deployment's public base with the console mount
// path. The public base may carry a path prefix (a proxy mounting the server
// under a subpath) but nothing else: query, fragment, or userinfo would leak
// into every minted claim and dashboard URL, so misconfiguration fails at
// startup instead. The result never ends in a slash — callers append paths.
func consoleBaseURL(publicBase, consolePath string) (string, error) {
	base, err := url.Parse(publicBase)
	if err != nil {
		return "", fmt.Errorf("failed to parse server public base: %w", err)
	}
	if (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return "", fmt.Errorf("server public base %q must be an absolute http(s) URL", publicBase)
	}
	if base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return "", fmt.Errorf("server public base %q must carry only an origin and an optional path prefix", publicBase)
	}
	if consolePath != "" && !strings.HasPrefix(consolePath, "/") {
		return "", fmt.Errorf("server console path %q must start with a slash", consolePath)
	}
	base.Path = strings.TrimRight(base.Path, "/") + strings.TrimRight(consolePath, "/")
	return base.String(), nil
}

// publicOrigin is the browser origin of the deployment's public base: where
// its console runs. A browser never spells out the scheme's default port, so
// neither does this.
func publicOrigin(publicBase string) (string, error) {
	origin, err := browserOrigin(publicBase)
	if err != nil {
		return "", fmt.Errorf("server public base %q has no valid origin: %w", publicBase, err)
	}
	return origin, nil
}

// platformIssuerAt is the platform issuer's URL for the public base
// publicBase, its origin spelled as a browser does, as the platform builds it.
func platformIssuerAt(publicBase string) (string, error) {
	base, err := spelledPublicBase(publicBase)
	if err != nil {
		return "", err
	}
	return oauth.PlatformIssuer(base), nil
}

// spelledPublicBase is the public base as endpoint URLs and the platform
// issuer have it: its own path, and its origin spelled as a browser does,
// without a default port.
func spelledPublicBase(publicBase string) (*url.URL, error) {
	base, err := url.Parse(publicBase)
	if err != nil {
		return nil, fmt.Errorf("failed to parse server public base: %w", err)
	}
	origin, err := publicOrigin(publicBase)
	if err != nil {
		return nil, err
	}
	base.Scheme, base.Host, _ = strings.Cut(origin, "://")
	return base, nil
}

// readsProofs is what reads the DPoP proof beside an access token, nil on a
// server that takes no such token. A remote cell signs none, but takes the
// platform's: it reads the proof of a request itself, at the public address
// it shares with the platform, and the platform says which key the token is
// bound to (cell.Principal.KeyThumbprint).
func readsProofs(cfg Config) (func(http.Handler) http.Handler, error) {
	issues := cfg.OAuth.Enabled && cfg.Platform.ResolvedProjectID() == domain.PlatformProjectID
	if !issues && cfg.Role != RoleCell {
		return nil, nil
	}
	base, err := spelledPublicBase(cfg.Server.PublicBase)
	if err != nil {
		return nil, err
	}
	return dpop.Middleware(base, cfg.OAuth.DPoPProofWindow), nil
}

// consoleOrigins are the origins a browser can open the console on: the
// public base's, plus each of server.console_origins.
func consoleOrigins(publicBase string, extra []string) ([]string, error) {
	own, err := publicOrigin(publicBase)
	if err != nil {
		return nil, err
	}
	configured, err := configuredConsoleOrigins(extra)
	if err != nil {
		return nil, err
	}
	return append([]string{own}, configured...), nil
}

// configuredConsoleOrigins are the entries of server.console_origins as a
// browser sends them; a blank entry names none.
func configuredConsoleOrigins(entries []string) ([]string, error) {
	var origins []string
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		origin, err := consoleOrigin(entry)
		if err != nil {
			return nil, fmt.Errorf("server.console_origins: %q is not an origin: %w", entry, err)
		}
		origins = append(origins, origin)
	}
	return origins, nil
}

// consoleOrigin is entry as a browser sends it in an Origin header. What a
// browser never sends there would never match, so it is refused rather than
// dropped: a path, query or credentials, a wildcard, an empty port, or a host
// not in its ASCII (punycode) form.
func consoleOrigin(entry string) (string, error) {
	u, err := url.Parse(entry)
	if err != nil {
		return "", err
	}
	switch {
	case u.User != nil || (u.Path != "" && u.Path != "/") || strings.ContainsAny(entry, "?#"):
		return "", errors.New("an origin is scheme://host[:port] and nothing more")
	case strings.Contains(u.Host, "*"):
		return "", errors.New("an origin names one host, not a pattern")
	case strings.HasSuffix(u.Host, ":"):
		return "", errors.New("an origin's port is never empty")
	case strings.IndexFunc(u.Host, func(r rune) bool { return r > unicode.MaxASCII }) >= 0:
		return "", errors.New("a browser sends the host in its ASCII (punycode) form")
	}
	return browserOrigin(entry)
}

// browserOrigin is the origin of raw as a browser sends it: lowercase, with no
// path and no default port.
func browserOrigin(raw string) (string, error) {
	base, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	host := base.Host
	if port := base.Port(); (base.Scheme == "https" && port == "443") || (base.Scheme == "http" && port == "80") {
		host = strings.TrimSuffix(host, ":"+port)
	}
	return domain.NormalizeOrigin(base.Scheme + "://" + host)
}

// ----------------------------- CONFIG --------------------------------------

// configOverride sets a value that outranks the config file and the
// environment, which is what a command-line flag has to do.
type configOverride func(*viper.Viper)

// loadConfig reads the configuration the server serves with: readConfig's,
// plus the master keys, one generated when none is configured and
// generation is on.
func loadConfig(configPath string, overrides ...configOverride) (Config, error) {
	cfg, err := readConfig(configPath, overrides...)
	if err != nil {
		return Config{}, err
	}
	if err := ensureServerMasterKey(&cfg.Server); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// readConfig reads and validates the configuration without touching the
// master keys, which only serving needs: `migrate` reads its configuration
// here, so it neither requires a master key nor generates one.
func readConfig(configPath string, overrides ...configOverride) (Config, error) {
	v := viper.NewWithOptions(viper.ExperimentalBindStruct())
	v.SetEnvPrefix("NEXTGEN")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	dataDir, err := defaultServerDataDir()
	if err != nil {
		return Config{}, err
	}
	// What the server is (ADR 104 §1): everything, by default.
	v.SetDefault("role", string(RoleAll))
	v.SetDefault("server.address", ":8080")
	v.SetDefault("server.data_dir", dataDir)
	v.SetDefault("server.console_enabled", true)
	v.SetDefault("server.console_path", "/ui/console")
	v.SetDefault("server.public_base", "https://nextgen.zitadel.cloud")
	v.SetDefault("server.console_origins", []string{})
	v.SetDefault("server.idle_timeout", 60*time.Second)
	// TLS stays off until a certificate is configured; the plain listener
	// stays on beside it unless turned off.
	v.SetDefault("server.tls.address", ":8443")
	v.SetDefault("server.tls.min_version", "1.2")
	v.SetDefault("server.tls.plain_disabled", false)
	// Generation on by default: a first local start has to work with no
	// configuration at all. Production turns it off, per ADR 029.
	v.SetDefault("server.generate_master_key", true)
	// Default to argon2id (per ADR 029). Params follow the RFC 9106 second
	// recommended option (t=3, m=64 MiB, p=4), a good balance for servers.
	v.SetDefault("password_hasher.hasher.algorithm", crypto.HashNameArgon2id)
	v.SetDefault("password_hasher.hasher.time", 3)
	v.SetDefault("password_hasher.hasher.memory", 64*1024)
	v.SetDefault("password_hasher.hasher.threads", 4)
	// Keep bcrypt and legacy verifiers registered so pre-existing hashes still
	// validate. A successful sign-in stores a new hash written by the project's
	// hasher, argon2id unless the project chose another method.
	v.SetDefault("password_hasher.verifiers", []crypto.HashName{
		crypto.HashNameArgon2,
		crypto.HashNameBcrypt,
		crypto.HashNameScrypt,
		crypto.HashNamePBKDF2,
		crypto.HashNameSha2,
		crypto.HashNameMd5,
		crypto.HashNameMd5Salted,
		crypto.HashNamePHPass,
		crypto.HashNameDrupal7,
	})
	// The limits bound what a stored hash may cost: too cheap and it is not
	// protecting anything, too dear and it holds up everything else that hashes
	// in this process. They apply to hashes arriving from an import and to a
	// hashing method a project picks for itself (ADR 029 §Hashing) -- the
	// deployment says what is acceptable, a project chooses inside it. A maximum
	// of zero leaves a project no choice, and an imported or stored hash the
	// library's own maximum. Each range spans passwap's recommended parameters
	// (bcrypt 12, argon2id t=3/m=64MiB/p=4, scrypt ln=15, pbkdf2 290k rounds,
	// sha2 5k rounds) and what is commonly imported (bcrypt 14 from classic
	// Zitadel, 1.5M rounds of pbkdf2 from Django, 656k of sha2 from passlib). It
	// ends where one hash takes about a second of one CPU and 128 MiB. Each limit
	// has a default of its own, so a configuration that sets one keeps the others.
	for limit, value := range map[string]int{
		"bcrypt.min_cost": 10, "bcrypt.max_cost": 14,
		"argon2.min_time": 1, "argon2.max_time": 4,
		"argon2.min_memory": 8 * 1024, "argon2.max_memory": 128 * 1024, // KiB
		"argon2.min_threads": 1, "argon2.max_threads": 16,
		"scrypt.min_ln": 12, "scrypt.max_ln": 17,
		"scrypt.min_r": 8, "scrypt.max_r": 8,
		"scrypt.min_p": 1, "scrypt.max_p": 4,
		"pbkdf2.min_rounds": 100_000, "pbkdf2.max_rounds": 1_500_000,
		"sha2.min_sha256_rounds": 5_000, "sha2.max_sha256_rounds": 656_000,
		"sha2.min_sha512_rounds": 5_000, "sha2.max_sha512_rounds": 656_000,
		"phpass.min_rounds": 7, "phpass.max_rounds": 20, // powers of two
		"drupal7.min_iterations": 1_000, "drupal7.max_iterations": 500_000,
	} {
		v.SetDefault("password_hasher.limits."+limit, value)
	}
	// How much hashing runs at once in this process: one hash per CPU it
	// may use, inside a memory budget sized from the container's memory
	// limit. A hash that finds no slot within max_wait is refused with a 429
	// rather than queued without end, so a burst degrades into retries
	// instead of into an OOM kill or a stalled server.
	v.SetDefault("password_hasher.concurrency.max_operations", 0) // 0: one per CPU the process may use, following runtime.GOMAXPROCS
	v.SetDefault("password_hasher.concurrency.memory_budget", 0)  // bytes shared by every running hash; 0: half the Go memory limit (set from the container's limit) when there is one, else 512 MiB
	v.SetDefault("password_hasher.concurrency.max_wait", 0)       // how long a hash waits for a slot before the 429; 0: 1s
	v.SetDefault("schema.lru_cache_size", 1000)                   // todo: temp, review
	v.SetDefault("keys.crypter_lru_cache_size", 1000)
	v.SetDefault("keys.signing_key_lru_cache_size", 1000)
	v.SetDefault("keys.public_signing_key_lru_cache_size", 1000)
	// An identifier namespace, not an address: it is stamped into documents
	// and stored rows, so moving it means adding the new base to
	// domain.KnownBuiltinSchemaBases, which keeps every earlier one resolving.
	v.SetDefault("schema.builtin_public_base", configdefaults.DefaultBuiltinSchemaBase)
	v.SetDefault("schema.resolve_timeout", domain.DefaultJSONSchemaResolveTimeout)
	// Egress policy for user-injectable URLs (ADR 061). The deny list
	// blocks by default; allow_list carves exceptions out of it, e.g.
	// NEXTGEN_HTTPCLIENT_ALLOW_LIST="localhost,127.0.0.0/8,::1/128" for
	// local development against loopback schema hosts.
	v.SetDefault("httpclient.max_body_size", 1<<20) // 1 MiB; the only consumer is JSON schema ingest
	v.SetDefault("httpclient.timeout", 10*time.Second)
	v.SetDefault("httpclient.max_redirects", 5)
	v.SetDefault("httpclient.allow_https_downgrade", false)
	v.SetDefault("httpclient.deny_list", httputil.DefaultDenyList)
	v.SetDefault("httpclient.allow_list", []string{})
	// origins.shared_hosts is not SetDefault'd: viper merges map defaults with
	// overrides, which would break replace-defaults. Nil after unmarshal means
	// "use DefaultSharedHosts"; an explicit empty map disables the checks.
	// default_ttl is the lifetime of a signed-in session, not of the
	// anonymous shell POST /sessions mints (domain.SessionAnonymousTTL).
	v.SetDefault("session.default_ttl", domain.SessionDefaultTTL)
	v.SetDefault("session.max_ttl", 720*time.Hour)
	jobsDef := jobs.DefaultConfig()
	v.SetDefault("jobs.concurrency", jobsDef.Concurrency)
	v.SetDefault("jobs.poll_interval", jobsDef.PollInterval)
	v.SetDefault("jobs.take_batch_size", jobsDef.TakeBatchSize)
	v.SetDefault("jobs.lease_duration", jobsDef.LeaseDuration)
	v.SetDefault("jobs.heartbeat_interval", jobsDef.HeartbeatInterval)
	v.SetDefault("jobs.max_attempts", jobsDef.MaxAttempts)
	v.SetDefault("jobs.backoff_cap", jobsDef.BackoffCap)
	v.SetDefault("jobs.retain", jobsDef.Retain)
	v.SetDefault("jobs.trigger_secret", "")
	v.SetDefault("jobs.lease_by", jobsDef.LeaseBy)
	sessionsGCDef := service.DefaultSessionsGCConfig()
	v.SetDefault("session.gc.enabled", sessionsGCDef.Enabled)
	v.SetDefault("session.gc.period", sessionsGCDef.Period)
	v.SetDefault("session.gc.batch_size", sessionsGCDef.BatchSize)
	// The cell.unclaimed_deletion job of a cell (ADR 046, amendment of
	// 2026-12-16): unclaimed projects go 14 days after their creation.
	unclaimedDef := service.DefaultUnclaimedDeletionConfig()
	v.SetDefault("cell.unclaimed_deletion.window", unclaimedDef.Window)
	v.SetDefault("cell.unclaimed_deletion.period", unclaimedDef.Period)
	v.SetDefault("cell.unclaimed_deletion.batch_size", unclaimedDef.BatchSize)
	v.SetDefault("cell.unclaimed_deletion.dry_run", unclaimedDef.DryRun)
	// Empty means "no platform project unless bootstrap_project opts in"; the
	// Console then signs in to the deployment's first-created non-platform
	// project (Console ADR 0004 §2). The only other value is the built-in
	// platform project's id (PlatformConfig.Validate). The server never
	// creates a project itself, unless platform.bootstrap_project explicitly
	// opts in (#605).
	v.SetDefault("platform.project_id", "")
	v.SetDefault("platform.bootstrap_project", false)
	// Empty: nobody is a platform admin (ADR 075).
	v.SetDefault("platform.operators", []string{})
	// Empty: the deployment has no root account (ADR 098).
	v.SetDefault("platform.root_user_id", "")
	// Zero: a request does not wait for its event to be written.
	v.SetDefault("events.request.flush_wait", time.Duration(0))
	// Off: the OAuth authorization server is not mounted (ADR 081).
	v.SetDefault("oauth.enabled", false)
	// Off, as oauth.enabled is: no personal access token is created or
	// taken (ADR 095).
	v.SetDefault("personal_access_tokens.enabled", false)
	// ADR 039's default propagation window.
	v.SetDefault("oauth.jwks_max_age", 5*time.Minute)
	v.SetDefault("oauth.dpop_proof_window", time.Minute)
	// On (ADR 082 §9): with oauth.enabled, the platform project's issuer
	// admits any client that presents its metadata document.
	v.SetDefault("oauth.client_documents", true)
	// Empty: a document from any host is admitted. Naming hosts makes the
	// platform project's client admission policy of them.
	v.SetDefault("oauth.client_document_hosts", []string{})
	// Empty (ADR 094 §8): the platform project's issuer asks every client for
	// consent until the configuration names the deployment's own.
	v.SetDefault("oauth.first_party_clients", []string{})
	// On (ADR 082, amendment of 2026-12-02): a remembered consent skips the
	// step for a client whose identity is assured.
	v.SetDefault("oauth.consent_skip", true)
	// On (ADR 092): the endpoint takes the credential the API takes and
	// gives a caller what that credential's scopes give it on the API, so it
	// opens nothing new.
	v.SetDefault("mcp.enabled", true)
	v.SetDefault("events.retention.window", 30*24*time.Hour)
	v.SetDefault("events.retention.interval", time.Hour)
	v.SetDefault("events.retention.enabled", true)
	// Empty: the server purges on its own timer, not when a scheduler calls.
	v.SetDefault("events.retention.trigger_secret", "")
	v.SetDefault("events.export.enabled", false)
	v.SetDefault("events.export.interval", 5*time.Second)
	v.SetDefault("events.policy.decisions", service.PolicyDecisionsDeny)
	// On: the console sends its page views unless an operator turns it off
	// (Console ADR 0008).
	v.SetDefault("console.analytics.enabled", true)
	v.SetDefault("service_ping.enabled", false)
	v.SetDefault("service_ping.vercel_endpoint", serviceping.DefaultVercelEndpoint)
	v.SetDefault("service_ping.mixpanel_endpoint", serviceping.DefaultMixpanelEndpoint)
	// Empty: Mixpanel is paused, so the ping sends it nothing by default.
	v.SetDefault("service_ping.mixpanel_token", "")
	v.SetDefault("service_ping.interval", 24*time.Hour)
	v.SetDefault("instrumentation.service_name", "Zitadel")
	v.SetDefault("instrumentation.log.level", zlog.LevelInfo)
	v.SetDefault("instrumentation.log.streams", []zlog.Stream{
		zlog.StreamRuntime,
		zlog.StreamReady,
		zlog.StreamRequest,
		zlog.StreamService,
		zlog.StreamStorage,
	})
	v.SetDefault("instrumentation.log.format", instrumentation.LogFormatText)
	v.SetDefault("instrumentation.log.add_source", true)
	// The location is cheap and stays on. A stack is one debug.Stack() per
	// error, so it is opt-in. See ADR 030.
	v.SetDefault("instrumentation.log.errors.report_location", true)
	v.SetDefault("instrumentation.log.errors.stack_trace", false)
	v.SetDefault("instrumentation.trace.fraction", 1.0)
	// Off: an incoming traceparent is not used. See ADR 080.
	v.SetDefault("instrumentation.trace.trust_remote_spans", false)
	// Zero: no request waits for an export. The cloud launcher sets it on
	// Vercel, which pauses an idle instance.
	v.SetDefault("instrumentation.idle_flush", time.Duration(0))

	// The names many tools use for a certificate and its key also work. The
	// prefixed name is listed first, so it wins when both are set.
	mustBindEnv(v, "server.tls.cert_file", "NEXTGEN_SERVER_TLS_CERT_FILE", "TLS_CERT_FILE")
	mustBindEnv(v, "server.tls.key_file", "NEXTGEN_SERVER_TLS_KEY_FILE", "TLS_KEY_FILE")

	// AutomaticEnv only resolves nested keys viper already knows about
	// (via default, config file, fields of config struct or explicit BindEnv).
	// We need to bind all possible env keys of fields which use `mapstructure:",remain"` to ensure they are resolved from env vars.
	for _, key := range database.DialectKeysForEnv() {
		mustBindEnv(v, "database."+key)
	}

	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("nextgen")
		v.AddConfigPath(".")
		v.AddConfigPath("./config")
		v.AddConfigPath("/etc/nextgen")
	}

	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if configPath != "" || !errors.As(err, &notFound) {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}

	// Last, so a flag outranks both the file and the environment.
	for _, override := range overrides {
		override(v)
	}

	warnIgnoredMasterKeyEnv(os.Environ())

	var cfg Config
	if err := v.Unmarshal(&cfg, viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
		// viper's own defaults (see viper.DecodeHook's doc comment) — lost if
		// not restated here, since DecodeHook overrides rather than extends them.
		// stringToWeakSliceHookFunc mirrors viper's own unexported hook of the
		// same name: mapstructure.StringToSliceHookFunc only fires for a
		// []string target, which would silently stop comma-separated env vars
		// (e.g. NEXTGEN_INSTRUMENTATION_LOG_STREAMS=request,service) from
		// reaching non-string slice fields such as []zlog.Stream.
		mapstructure.StringToTimeDurationHookFunc(),
		stringToWeakSliceHookFunc(","),
		stringToRegexpHookFunc(),
		// Lets enum types generated by enumer (zlog.Level, zlog.Stream,
		// instrumentation.LogFormat, ...) decode from their documented string
		// names via the encoding.TextUnmarshaler they already implement.
		mapstructure.TextUnmarshallerHookFunc(),
	))); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if cfg.Origins.SharedHosts == nil {
		cfg.Origins.SharedHosts = domain.DefaultSharedHosts
	}
	// The cell of a server that names none (ADR 104 §10, §11): a platform's
	// built-in cell, or the one cell an `all` server is.
	if cfg.Cell.ID == "" {
		cfg.Cell.ID = domain.DefaultCellID
		if cfg.Role == RolePlatform {
			cfg.Cell.ID = DefaultBuiltinCellID
		}
	}
	// Create the data dir configuration actually selected, not the default
	// computed above — an explicit empty data_dir still means the default.
	if cfg.Server.DataDir == "" {
		cfg.Server.DataDir = dataDir
	}
	if err := ensureServerDataDir(cfg.Server.DataDir); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// stringToWeakSliceHookFunc splits a string into a slice on sep, without
// requiring the target slice's element type to be string — matching
// viper's own unexported hook of the same name (spf13/viper's
// stringToWeakSliceHookFunc in viper.go), which viper.DecodeHook drops
// unless it's restated alongside any custom hooks.
func stringToWeakSliceHookFunc(sep string) mapstructure.DecodeHookFunc {
	return func(f reflect.Type, t reflect.Type, data any) (any, error) {
		if f.Kind() != reflect.String || t.Kind() != reflect.Slice {
			return data, nil
		}
		raw := data.(string)
		if raw == "" {
			return []string{}, nil
		}
		return strings.Split(raw, sep), nil
	}
}

// stringToRegexpHookFunc compiles string config values into *regexp.Regexp
// (including map values of that type). Bad patterns fail config load.
func stringToRegexpHookFunc() mapstructure.DecodeHookFunc {
	regexpPtr := reflect.TypeFor[*regexp.Regexp]()
	return func(f reflect.Type, t reflect.Type, data any) (any, error) {
		if f.Kind() != reflect.String || t != regexpPtr {
			return data, nil
		}
		return regexp.Compile(data.(string))
	}
}

// mustBindEnv panics on viper's documented "this can't fail in
// normal use" BindEnv error path. Keeps the env wiring readable
// without sprinkling error handling at every binding. With names, the
// key reads those variables in order, as written and without the prefix.
func mustBindEnv(v *viper.Viper, key string, names ...string) {
	if err := v.BindEnv(append([]string{key}, names...)...); err != nil {
		panic(fmt.Errorf("bind env %q: %w", key, err))
	}
}

// ----------------------------- HTTP --------------------------------------

// apiServerOptions are the options of the ogen API servers that buildHTTPMux
// mounts, to which api.NewServers adds each mount's own; shared with the
// test of that chain. home is the way on that the error page of a path
// nothing answers offers a person (ADR 076); retryAfter is the Retry-After
// of a user.password_hashing_busy 429.
func apiServerOptions(tracerProvider trace.TracerProvider, meterProvider metric.MeterProvider, home *errorpage.Link, retryAfter time.Duration) []oasapi.ServerOption {
	return []oasapi.ServerOption{
		oasapi.WithMiddleware(
			middleware.AddOperationIdToContext(),
			// logging is done at net/http level
		),
		oasapi.WithMeterProvider(meterProvider),
		oasapi.WithTracerProvider(api.NewOgenTracerProvider(tracerProvider)),
		oasapi.WithErrorHandler(api.OgenErrorHandler(retryAfter)),
		oasapi.WithNotFound(api.OgenNotFound(home)),
		oasapi.WithMethodNotAllowed(api.OgenMethodNotAllowed),
	}
}

// consoleLink is the console's start page as an error page's way on. The
// path is where the console lives even when this server does not serve it:
// the hosted cloud runs it as a service of its own, and the claim and
// dashboard links the server hands out assume the same.
func consoleLink(consolePath string) *errorpage.Link {
	consolePath = strings.TrimSuffix(consolePath, "/")
	if consolePath == "" {
		return nil
	}
	return &errorpage.Link{Label: "Open the console", Href: consolePath + "/"}
}

// idleTimeout is server.idle_timeout as net/http reads it. There zero means
// "as long as ReadTimeout" and only a negative value never closes an idle
// connection, which is what the config's zero asks for.
func idleTimeout(configured time.Duration) time.Duration {
	if configured <= 0 {
		return -1
	}
	return configured
}

// embeddedConsole serves the console this binary embeds at prefix. The mux's
// tests serve the console's source page in its place, so the server's tests
// compile without its build (-tags noconsole).
var embeddedConsole = func(prefix string) (http.Handler, error) {
	if err := console.ValidateDist(); err != nil {
		return nil, err
	}
	handler, err := console.Handler(prefix)
	if err != nil {
		return nil, fmt.Errorf("build console UI handler: %w", err)
	}
	return handler, nil
}

func buildHTTPMux(
	cfg ServerConfig,
	reqIdGen middleware.RequestIDGenerator,
	apiServers api.Servers,
	idpCallbackHandler http.Handler,
	runtime runtimeResolver,
	requestEvents *audit.RequestBuffer,
	retentionTrigger http.Handler,
	jobsTrigger http.Handler,
	oauthHandlers *oauth.Handlers,
	mounts ...muxMount,
) (http.Handler, error) {
	handler, _, err := buildHTTPRoutes(cfg, reqIdGen, apiServers, idpCallbackHandler, runtime, requestEvents,
		retentionTrigger, jobsTrigger, oauthHandlers, mounts...)
	return handler, err
}

// buildHTTPRoutes is buildHTTPMux, with every pattern it mounted: routes_test.go
// holds each to the side that serves it (ADR 104 §8).
func buildHTTPRoutes(
	cfg ServerConfig,
	reqIdGen middleware.RequestIDGenerator,
	apiServers api.Servers,
	idpCallbackHandler http.Handler,
	runtime runtimeResolver,
	requestEvents *audit.RequestBuffer,
	retentionTrigger http.Handler,
	jobsTrigger http.Handler,
	oauthHandlers *oauth.Handlers,
	mounts ...muxMount,
) (http.Handler, []string, error) {
	served := http.NewServeMux()
	mux := &httputil.RecordingMux{ServeMux: served}

	if cfg.ConsoleEnabled {
		consoleHandler, err := embeddedConsole(cfg.ConsolePath)
		if err != nil {
			return nil, nil, err
		}
		mux.Handle(cfg.ConsolePath, consoleHandler)
		mux.Handle(cfg.ConsolePath+"/", consoleHandler)
	}

	// Pre-session runtime metadata for the console (Console ADR 0004 §3): the
	// default project and its publishable key. Mounted whether or not this
	// binary serves the console, because a console served elsewhere reads it
	// from here: the hosted cloud's console service, and the console's dev
	// server through its proxy. Registered as an exact path, so it wins over
	// the catch-all API mount below. It takes the request ID and the request
	// line, which its error lines join, but none of the middleware a
	// client's API request passes.
	mux.Handle(consoleRuntimePath, middleware.Chain(newConsoleRuntimeHandler(runtime),
		func(next http.Handler) http.Handler {
			return middleware.WithRequestContextMiddleware(reqIdGen, cfg.RequestIDHeader, next)
		},
		middleware.WithLogging,
		api.WithRecover,
	))

	chain := func(h http.Handler) http.Handler {
		return middleware.Chain(h,
			func(next http.Handler) http.Handler {
				return middleware.WithRequestContextMiddleware(reqIdGen, cfg.RequestIDHeader, next)
			},
			middleware.WithLogging,
			api.WithRecover,
			api.WithRequestHostMiddleware,
			api.WithLoopbackSessionCookie,
			middleware.WithUserAgentMiddleware,
			api.WithSessionStateNoStore,
			api.WithCSRFRequest,
			api.WithAuthRequestBinding,
			api.WithFlowCookies,
			api.WithBrowserSessionCookie,
			api.WithAuthzResolver,
			func(next http.Handler) http.Handler { return audit.WithRequestEventMiddleware(requestEvents, next) },
		)
	}
	// The same chain: the callback reads its cookie by the request scheme
	// (WithRequestHostMiddleware). Both spellings serve one handler: the
	// prefixed path arrives when the instance is the browser origin, the
	// stripped one through a scaffolded app's SDK proxy.
	callback := chain(idpCallbackHandler)
	mux.Handle(api.IDPCallbackPattern, callback)
	mux.Handle(api.IDPCallbackUpstreamPattern, callback)
	mux.Handle(api.IDPProjectCallbackPattern, callback)
	mux.Handle(api.IDPProjectCallbackUpstreamPattern, callback)
	// Request ID, access log and panic recovery — shared by mounts that sit
	// outside the API's auth/CSRF chain (retention trigger, CSP reports, the
	// embedded OpenAPI document).
	observe := observeWith(cfg, reqIdGen)
	// The event retention trigger, when a scheduler outside the process runs
	// the purge (events.retention.trigger_secret, ADR 049): the operator's,
	// not the API's, so it takes the request ID and the request line but none
	// of the middleware a client's request passes.
	if retentionTrigger != nil {
		mux.Handle(audit.RetentionTriggerPath, observe(retentionTrigger))
	}
	// Jobs Cron drain (jobs.trigger_secret, ADR 065): same operator mount
	// shape as retention — RunDueOnce until empty or request budget.
	if jobsTrigger != nil {
		mux.Handle(jobs.TriggerPath, observe(jobsTrigger))
	}
	// Where browsers post the violations of the console's and the error
	// page's policies, and on the hosted cloud those of every service's
	// pages. Outside the API's chain: a browser posts it without the CSRF
	// token or a session, and nobody's audit trail needs it.
	mux.Handle(securityheaders.ReportPath, observe(securityheaders.Report()))
	// The OAuth authorization server, with oauth.enabled: the well-known
	// metadata paths and the endpoints under oauth.Prefix, each mounted
	// explicitly so the API's root catch-all does not swallow them. Outside
	// the API's chain: an OAuth client's requests carry neither the CSRF
	// token nor a session cookie, and the handlers start their own spans.
	// A request a project admitted writes its request.api like the API's.
	// WithUserAgentMiddleware is what fills metadata.client.ip on that event.
	if oauthHandlers != nil {
		oauthHandlers.Mount(mux, func(h http.Handler) http.Handler {
			return observe(middleware.WithUserAgentMiddleware(
				audit.WithRequestEventMiddleware(requestEvents, h),
			))
		})
	}
	// What the configuration switched on beside the API, each at a path of
	// its own, so the root catch-all does not swallow it.
	for _, mount := range mounts {
		if err := mount(mux, chain, observe, apiServers); err != nil {
			return nil, nil, err
		}
	}
	// The API under /api/v1 (including the embedded OpenAPI document), the
	// probes at the root, and the root alias for every other path until
	// 1.0.0 (ADR 077).
	api.MountAPI(mux, chain, observe, apiServers)
	// Each request's server span is named after the pattern that takes it,
	// but for the API's catch-alls, where an operation names it or nothing.
	return http.MaxBytesHandler(
		securityheaders.Middleware(middleware.WithMuxRoute(served, "/", client.PathPrefix, client.PathPrefix+"/")),
		maxRequestBody,
	), mux.Patterns, nil
}

// maxRequestBody is how many bytes of a request's body the server reads. The
// largest requests are release bundles, whose login template has 128 KiB, and
// patches of a project's variables, which a client can split.
const maxRequestBody = 4 << 20

// platformLoginPath is the path of the Console's sign-in page on the public
// base's origin, which is where the platform project's issuer sends a browser
// to sign in: the public base's own path, the Console's and its login route.
func platformLoginPath(publicBase *url.URL, consolePath string) string {
	return strings.TrimRight(publicBase.Path, "/") + strings.TrimRight(consolePath, "/") + "/login"
}

// apiAudience is the identifier of the server's API as a token's audience
// (RFC 8707): the URL its operations are served under.
func apiAudience(publicBase *url.URL) string {
	return strings.TrimRight(publicBase.String(), "/") + client.PathPrefix
}

// platformSecretScopes names, for the platform's API by either of its
// identifiers, the scopes a consent never remembers: those of the operations
// that answer with a credential (ADR 082, amendment of 2026-12-02). No other
// API declares any yet.
func platformSecretScopes(base string) (service.SecretScopesOf, error) {
	publicBase, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("failed to parse server public base: %w", err)
	}
	origin, err := publicOrigin(base)
	if err != nil {
		return nil, err
	}
	publicBase.Scheme, publicBase.Host, _ = strings.Cut(origin, "://")
	identifiers := []string{apiAudience(publicBase), endpointAudience(publicBase)}
	return func(resource string) ([]string, error) {
		if !slices.Contains(identifiers, resource) {
			return nil, nil
		}
		return api.SecretScopes()
	}, nil
}

// endpointAudience is the identifier of the MCP endpoint: its URL, which is
// what an MCP client names as the resource it wants a token for.
func endpointAudience(publicBase *url.URL) string {
	return strings.TrimRight(publicBase.String(), "/") + mcp.Path
}

// mcpToolSets are the tool sets a URL below the MCP endpoint may name, read
// from the embedded document on the first request for an endpoint's
// metadata.
var mcpToolSets = sync.OnceValues(func() ([]string, error) {
	return mcp.ToolSets(openapibundled.Reader(), nil)
})

// projectMCPToolSets are the tool sets a URL below a project's own MCP
// endpoint may name: those of the operations the endpoint serves.
var projectMCPToolSets = sync.OnceValues(func() ([]string, error) {
	return mcp.ToolSets(openapibundled.Reader(), cellServes)
})

// muxMount puts one more handler on the server's mux. chain is the API's
// whole middleware, for a handler that answers as the API does; observe is the
// request ID, the access log and panic recovery, for one that does not.
type muxMount func(mux httputil.Mux, chain, observe func(http.Handler) http.Handler, servers api.Servers) error

// mountMetrics serves the Prometheus metrics at /metrics, as the original
// Zitadel did, on the main address. It is mounted only when the metric
// exporter is Prometheus, so a server with any other exporter answers 404
// there. It sits outside the API's chain: a scraper carries no session, and
// the access log would hold a line per scrape. It writes no request event:
// nobody's audit trail needs a scrape. The request still gets the server span
// every request gets.
func mountMetrics(scrape http.Handler) muxMount {
	return func(mux httputil.Mux, chain, observe func(http.Handler) http.Handler, servers api.Servers) error {
		mux.Handle("GET /metrics", scrape)
		return nil
	}
}

// mountMCP mounts the MCP endpoint at mcp.Path (ADR 092), under the API's
// prefix and ahead of its catch-all there. The endpoint sits
// outside the API's chain: an MCP client's request carries neither the CSRF
// token nor a session cookie. Each tool call is the operation's own request
// to the API behind the whole chain, with the caller's credential, so it is
// authorized, limited and recorded as that request is over HTTP.
func mountMCP(security *api.SecurityHandler, discovery *mcp.Discovery) muxMount {
	return func(mux httputil.Mux, chain, observe func(http.Handler) http.Handler, servers api.Servers) error {
		handler, err := mcp.New(mcp.Config{
			Version:    build.Version(),
			Document:   openapibundled.Reader(),
			PathPrefix: client.PathPrefix,
			MountPath:  mcp.Path,
			// A project another cell holds has its tools at its own
			// endpoint there; a call this server refuses for it says so.
			ProjectEndpoint: projectMCPPath,
			// Marked as the endpoint's own, so a token issued for the
			// endpoint is taken on these calls and on no other.
			// The path's project goes into the context as the API's mount
			// puts it there (api.PathProject).
			API: api.ThroughEndpoint(chain(api.WithToolPathProjects(servers.API, servers.PlatformProjectID, servers.Placement))),
			// The API says what the bearer is and which scopes it carries,
			// by the rule it checks a scope with, so the endpoint holds no
			// rule of its own.
			Authenticate: func(ctx context.Context, bearer string) (mcp.Credential, bool, error) {
				credential, ok, err := security.CredentialOfBearer(api.ThroughEndpointContext(ctx), bearer)
				return mcp.Credential{ProjectID: credential.ProjectID, Person: credential.Person(), Covers: credential.Covers, Enrich: credential.AttachContext}, ok, err
			},
			// What the client says it is, on the call's request.api event.
			Annotate:  annotateMCPCall,
			Logger:    slog.Default(),
			Discovery: discovery,
		})
		if err != nil {
			return fmt.Errorf("build the MCP endpoint: %w", err)
		}
		// The endpoint, and the URLs below it that choose its tool sets.
		endpoint := servers.WithProofs(observe(handler))
		mux.Handle(mcp.Path, endpoint)
		mux.Handle(mcp.Path+"/", endpoint)
		// The endpoint's metadata, and that of each URL below it, at paths
		// of their own ahead of the OAuth server's well-known subtree.
		// Public: it is what a client reads before it has a credential.
		if discovery != nil {
			metadata := observe(mcp.MetadataHandler(*discovery))
			mux.Handle(mcp.MetadataPath, metadata)
			mux.Handle(mcp.MetadataPath+"/", metadata)
		}
		return nil
	}
}

// projectMCPPath is a project's own MCP endpoint (ADR 104 §8), served by the
// cell holding the project.
const projectMCPPath = client.PathPrefix + "/projects/{project_id}/mcp"

// projectMCPMetadataPath is where a project's own MCP endpoint's
// protected-resource metadata is served (RFC 9728 §3.1).
const projectMCPMetadataPath = "/.well-known/oauth-protected-resource" + projectMCPPath

// projectEndpointAudience is the identifier of a project's own MCP endpoint,
// with {project_id} in it: its URL.
func projectEndpointAudience(publicBase *url.URL) string {
	return api.ProjectEndpointAudience(endpointAudience(publicBase), "{project_id}")
}

// mountProjectMCP mounts a project's own MCP endpoint at projectMCPPath, on
// every server that holds projects: each tool acts on the project the URL
// names, and only the operations the project's cell serves are tools there.
// A project's access and the platform's own operations stay on the
// platform's endpoint (mountMCP). It takes a project secret, a personal
// access token, and a token the platform's issuer signed for this endpoint or
// for the platform's, which a cell asks the platform about as it asks about
// every platform credential. With discovery, a client that holds no
// credential learns from its metadata to sign in at the platform's issuer
// (RFC 9728) and asks for a token naming this endpoint (RFC 8707).
func mountProjectMCP(security *api.SecurityHandler, discovery *mcp.Discovery) muxMount {
	return func(mux httputil.Mux, chain, observe func(http.Handler) http.Handler, servers api.Servers) error {
		handler, err := mcp.New(mcp.Config{
			Version:    build.Version(),
			Document:   openapibundled.Reader(),
			PathPrefix: client.PathPrefix,
			MountPath:  projectMCPPath,
			ProjectOf:  func(r *http.Request) string { return r.PathValue("project_id") },
			Serves:     cellServes,
			API:        api.ThroughEndpoint(chain(api.WithToolPathProjects(servers.API, servers.PlatformProjectID, servers.Placement))),
			Authenticate: func(ctx context.Context, bearer string) (mcp.Credential, bool, error) {
				credential, ok, err := security.CredentialOfBearer(api.ThroughEndpointContext(ctx), bearer)
				return mcp.Credential{ProjectID: credential.ProjectID, Person: credential.Person(), Covers: credential.Covers, Enrich: credential.AttachContext}, ok, err
			},
			Annotate:  annotateMCPCall,
			Logger:    slog.Default(),
			Discovery: discovery,
		})
		if err != nil {
			return fmt.Errorf("build a project's MCP endpoint: %w", err)
		}
		// The URL's project is the path's for every check before a tool
		// runs, the credential's first.
		// held refuses a project this server does not hold by its id,
		// before the credential is read, as on its API's paths: the
		// endpoint and its metadata are its cell's alone.
		held := func(w http.ResponseWriter, r *http.Request) (string, bool) {
			project := r.PathValue("project_id")
			if project == servers.PlatformProjectID {
				http.NotFound(w, r)
				return "", false
			}
			return project, !api.RefuseProjectCell(w, r, project, servers.Placement)
		}
		scoped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			project, ok := held(w, r)
			if !ok {
				return
			}
			// A token issued for this endpoint is taken on its calls, for
			// its project alone.
			ctx := api.ThroughProjectEndpointContext(api.WithPathProjectContext(r.Context(), project), project)
			handler.ServeHTTP(w, r.WithContext(ctx))
		})
		endpoint := servers.WithProofs(observe(scoped))
		mux.Handle(projectMCPPath, endpoint)
		mux.Handle(projectMCPPath+"/", endpoint)
		if discovery != nil {
			described := mcp.MetadataHandler(*discovery)
			metadata := observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, ok := held(w, r); ok {
					described.ServeHTTP(w, r)
				}
			}))
			mux.Handle(projectMCPMetadataPath, metadata)
			mux.Handle(projectMCPMetadataPath+"/", metadata)
		}
		return nil
	}
}

// cellServes reports whether the operation at path, a template of the OpenAPI
// document, is one a project's cell serves: a project's own, and not its
// access, which the platform keeps (api.SideOfPath).
func cellServes(path string) bool {
	if !strings.HasPrefix(path, "/projects/{project_id}") {
		return false
	}
	sample := strings.ReplaceAll(path, "{project_id}", "proj_cell_01J")
	return api.SideOfPath(client.PathPrefix+mcpParam.ReplaceAllString(sample, "x_1")) == api.SideCell
}

// mcpParam is a path parameter of a template.
var mcpParam = regexp.MustCompile(`\{[a-z_]+\}`)

// withTracing is the edge of the server's handler chain: what an incoming
// trace context means (withIncomingTraceContext), then the server span of the
// request (middleware.WithServerSpan), in front of every mount of next and
// all their middleware.
func withTracing(cfg instrumentation.TraceConfig, propagator propagation.TextMapPropagator, provider trace.TracerProvider, next http.Handler) http.Handler {
	return withIncomingTraceContext(cfg, propagator, middleware.WithServerSpan(provider)(next))
}

// withIncomingTraceContext decides what an incoming trace context means for
// the server span. Unless cfg.TrustRemoteSpans is set it returns next
// unchanged, so traceparent, tracestate and baggage are ignored and every
// request starts a new trace. When set, the caller's context is extracted
// ahead of everything else, so the request logs and the server span both see
// it. ADR 080 records the decision.
func withIncomingTraceContext(cfg instrumentation.TraceConfig, propagator propagation.TextMapPropagator, next http.Handler) http.Handler {
	if !cfg.TrustRemoteSpans {
		return next
	}
	return middleware.WithRemoteTraceContext(propagator)(next)
}

// ----------------------------- STORAGE --------------------------------------

func connectDatabase(ctx context.Context, cfg Config) (database.Pool, error) {
	dialect, err := buildDatabaseDialect(cfg)
	if err != nil {
		return nil, err
	}
	return database.Connect(ctx, dialect)
}

func startDatabase(ctx context.Context, cfg Config, applyMigrations bool) (database.Pool, error) {
	pool, err := connectDatabase(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if !applyMigrations {
		return pool, nil
	}
	if err := pool.Migrate(ctx); err != nil {
		_ = pool.Close(ctx)
		return nil, err
	}
	return pool, nil
}

func buildDatabaseDialect(cfg Config) (database.Dialect, error) {
	if len(cfg.Database.Raw) == 0 {
		path := defaultSQLitePath(cfg.Server.DataDir)
		slog.Info("no database dialect configured, using sqlite", slog.String("path", path))
		return sqlite.Config{Path: path}, nil
	}

	dialect, err := cfg.Database.Build()
	if err != nil {
		return nil, fmt.Errorf("build database dialect: %w", err)
	}
	return dialect, nil
}

// databaseDialectName names the configured dialect without connecting, for
// the service ping; an unconfigured database is the sqlite default.
func databaseDialectName(cfg Config) string {
	if len(cfg.Database.Raw) == 0 {
		return "sqlite"
	}
	dialect, err := cfg.Database.Build()
	if err != nil {
		return "unknown"
	}
	return dialect.Name()
}

func defaultSQLitePath(dataDir string) string {
	return filepath.Join(dataDir, "zitadel.db")
}

// ----------------------------- CRYPTO --------------------------------------

func buildMasterKey(keyConfigs map[string]*MasterKeyConfig) (*domain.MasterKeys, error) {
	ks := make([]domain.MasterKey, 0, len(keyConfigs))
	for id, cfg := range keyConfigs {
		if cfg == nil || (cfg.PrivateKey == "" && cfg.File == "") {
			return nil, fmt.Errorf("server: either a private key or file must be provided (%s)", id)
		}

		raw := cfg.PrivateKey
		if raw == "" && cfg.File != "" {
			bs, err := os.ReadFile(cfg.File)
			if err != nil {
				return nil, fmt.Errorf("server: failed to read encryption key file %q: %w", cfg.File, err)
			}
			raw = string(bs)
		}

		material, err := crypto.ParseMasterKey(raw)
		if err != nil {
			return nil, fmt.Errorf("server: master key %q: %w", id, err)
		}
		if material.RSA != nil {
			ks = append(ks, domain.NewMasterKey(id, *material.RSA, cfg.UseForEncryption))
			continue
		}
		key, err := domain.NewAESMasterKey(id, material.AES, cfg.UseForEncryption)
		if err != nil {
			return nil, fmt.Errorf("server: master key %q: %w", id, err)
		}
		ks = append(ks, key)
	}

	masterKeys, err := domain.NewMasterKeys(ks)
	if err != nil {
		return nil, fmt.Errorf("server: %w", err)
	}

	// An RSA key that only decrypts is a rotation away from it in progress;
	// one that still wraps new keys is what the warning is for.
	if masterKeys.EncryptionKey.QuantumVulnerable() {
		slog.Warn("the master key that wraps project keys is an RSA key, which a quantum computer could break; rotate to an AES-256 master key (docs/operations/encryption-keys.md, \"Rotating from an RSA master key\")",
			slog.String("master_key_id", masterKeys.EncryptionKey.ID))
	}

	return masterKeys, nil
}

// setMemoryLimit sets the Go memory limit from the cgroup memory limit the
// process runs under, when there is one: the garbage collector then keeps the
// heap inside the container, and the password hashing budget is derived from
// it (crypto.HashConcurrencyConfig). An operator's GOMEMLIMIT is kept, and
// AUTOMEMLIMIT tunes the ratio or turns this off, as the library documents.
// It runs after the logger is set up and before anything that reads the
// limit, so the outcome is one line of the server's own: the library would
// otherwise report every start without cgroups as an error.
func setMemoryLimit() {
	limit, err := memlimit.Set()
	switch {
	case errors.Is(err, memlimit.ErrCgroupsNotSupported), errors.Is(err, memlimit.ErrNoCgroup):
		slog.Debug("no cgroup memory limit to derive the Go memory limit from", slogctx.Err(err))
	case err != nil:
		slog.Warn("the Go memory limit could not be set from the cgroup memory limit", slogctx.Err(err))
	case limit < math.MaxInt64:
		slog.Info("Go memory limit set", slog.Int64("limit_bytes", limit))
	default:
		slog.Debug("the process runs without a memory limit")
	}
}

// ----------------------------- INSTRUMENTATION --------------------------------------

func setUpLogging(instr instrumentation.Config, otelProvider log.LoggerProvider) {
	cfg := instr.Log
	errreport.EnableLocation(cfg.Errors.ReportLocation)
	errreport.EnableStack(cfg.Errors.StackTrace)
	errreport.GCPReporting(cfg.Format == instrumentation.LogFormatGCPErrorReporting)

	otelHandler := otelslog.NewHandler(
		Name,
		otelslog.WithLoggerProvider(otelProvider),
	)

	stdErrHandler := cfg.Format.ErrorHandler(cfg.SlogHandlerOptions())
	handler := zlog.NewHandler(
		cfg.Level,
		cfg.Streams,
		slog.NewMultiHandler(otelHandler, stdErrHandler),
	)
	logger := zlog.NewLogger(handler, instr.ServiceName, instr.ServiceVersion)
	logger.Info("structured logger configured", "config_level", cfg.Level, "format", cfg.Format)
	slog.SetDefault(logger)
	// The OpenTelemetry SDK reports what fails in it, an export that timed
	// out above all, through its global error handler, which by default
	// writes through the standard library's logger and so lands at Info.
	// Telemetry that is lost is worth a warning. It goes to stderr alone: a
	// failing log export would otherwise get a record of its own failure to
	// export, and fail again.
	telemetryLogger := zlog.NewLogger(zlog.NewHandler(cfg.Level, cfg.Streams, stdErrHandler), instr.ServiceName, instr.ServiceVersion)
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		telemetryLogger.Warn("telemetry error", slogctx.Err(err))
	}))
}

// annotateMCPCall carries what an MCP client says it is to the request event
// middleware, which records it on the call's request.api event.
func annotateMCPCall(ctx context.Context, call mcp.Call) context.Context {
	return middleware.WithMCPCall(ctx, domain.EventMCPMetadata{
		ClientName:      call.ClientName,
		ClientVersion:   call.ClientVersion,
		ProtocolVersion: call.ProtocolVersion,
		Confirmed:       call.Confirmed,
	})
}
