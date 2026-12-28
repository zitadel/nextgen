package server

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation"
	"github.com/zitadel/nextgen/internal/jobs"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/serviceping"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const Name = "zitadel/backend/v3/instrumentation/tracing"

type Config struct {
	Server          ServerConfig           `mapstructure:"server"`
	Database        database.Config        `mapstructure:"database"`
	PasswordHasher  crypto.HashConfig      `mapstructure:"password_hasher"`
	Schema          SchemaConfig           `mapstructure:"schema"`
	Keys            KeysConfig             `mapstructure:"keys"`
	Session         service.SessionConfig  `mapstructure:"session"`
	Jobs            jobs.Config            `mapstructure:"jobs"`
	Instrumentation instrumentation.Config `mapstructure:"instrumentation"`
	Platform        PlatformConfig         `mapstructure:"platform"`
	Events          EventsConfig           `mapstructure:"events"`
	// OAuth switches the OAuth 2.0 authorization server on (ADR 081).
	OAuth OAuthConfig `mapstructure:"oauth"`
	// MCP configures the MCP endpoint (ADR 092).
	MCP MCPConfig `mapstructure:"mcp"`
	// PersonalAccessTokens switches personal access tokens on (ADR 095).
	PersonalAccessTokens PersonalAccessTokensConfig `mapstructure:"personal_access_tokens"`
	// HTTPClient configures the hardened egress client used for every fetch
	// of a URL a platform user can inject (see the egress-policy ADR).
	HTTPClient httputil.ClientConfig `mapstructure:"httpclient"`
	// Captcha configures how a sign-up's captcha token is checked.
	Captcha CaptchaConfig `mapstructure:"captcha"`
	// Origins configures write validation for project origin patterns.
	Origins OriginsConfig `mapstructure:"origins"`
	// ServicePing reports the deployment's version and dialect to Vercel
	// Web Analytics, and to Mixpanel given a token (off by default).
	ServicePing serviceping.Config `mapstructure:"service_ping"`
	// Console configures the console the server embeds.
	Console ConsoleConfig `mapstructure:"console"`
	// Role is what the server is in a deployment (ADR 104 §1): NEXTGEN_ROLE.
	Role Role `mapstructure:"role"`
	// Cell names the server's cell (ADR 104 §11): NEXTGEN_CELL_ID.
	Cell CellConfig `mapstructure:"cell"`
}

// Role is what a server serves (ADR 104 §1).
type Role string

const (
	// RoleAll serves everything from one database, the platform and every
	// project: a self-hosted server. The default.
	RoleAll Role = "all"
	// RolePlatform serves the platform's paths (its people, the list of
	// their projects, a project's access, the MCP endpoint, the console's
	// sign-in and the cells' calls under /_cp/v1), and runs a built-in cell,
	// cell.id, beside it in the same process and database, which asks the
	// platform over the same signed contract as a remote cell, in memory.
	RolePlatform Role = "platform"
	// RoleCell serves the projects of its cell, cell.id, from a database of
	// its own, and asks the platform at cell.platform_url about the
	// platform's people.
	RoleCell Role = "cell"
)

// DefaultBuiltinCellID is the built-in cell of a platform whose cell.id names
// none (ADR 104 §10).
const DefaultBuiltinCellID = "eu1"

// defaultBuiltinCellJurisdiction is the jurisdiction the platform records
// its built-in cell under when cell.jurisdiction names none.
const defaultBuiltinCellJurisdiction = "eu"

// CellConfig names the cell a server is. Every server has one, an `all`
// server included: every project id it mints names it (proj_<cell>_<ulid>),
// and its database remembers it from the first start on.
type CellConfig struct {
	// ID is the cell's id: a lowercase letter, then one to fifteen lowercase
	// letters or digits. domain.DefaultCellID when unset, or, for a platform,
	// DefaultBuiltinCellID: the id of its built-in cell. A server refuses to
	// start on a database another cell's server started first.
	ID string `mapstructure:"id"`
	// Jurisdiction is the jurisdiction a platform records its built-in cell
	// under; "eu" when unset. Only a platform reads it.
	Jurisdiction string `mapstructure:"jurisdiction"`
	// PlatformURL is where a cell reaches the platform: scheme and host,
	// such as https://platform.internal. A cell needs it; nothing else reads
	// it.
	PlatformURL string `mapstructure:"platform_url"`
	// PlatformAuth is how a cell proves to the network in front of the
	// platform that it may call it, besides the assertion every call
	// carries: empty for nothing more, or "google" for a Google ID token of
	// the cell's service account (cphttp.PlatformAuthGoogle), which a
	// platform on Cloud Run that admits only its cells requires.
	PlatformAuth string `mapstructure:"platform_auth"`
	// JoinToken is the one-time token a platform admin got when adding the
	// cell (POST /api/v1/platform/cells). A cell joins with it at its first
	// start and keeps its key in its database, so a later start needs none.
	JoinToken string `mapstructure:"join_token"`
	// UnclaimedDeletion configures the cell.unclaimed_deletion job, which a
	// cell, the platform's built-in one included, runs to delete the
	// projects nobody claimed within the claim window (ADR 046, amendment
	// of 2026-12-16): NEXTGEN_CELL_UNCLAIMED_DELETION_WINDOW, _PERIOD,
	// _BATCH_SIZE and _DRY_RUN. An `all` server runs no such job.
	UnclaimedDeletion service.UnclaimedDeletionConfig `mapstructure:"unclaimed_deletion"`
}

// Validate refuses an id that is not a cell id: `_` separates the parts of a
// project id, so a cell id never holds one.
func (c CellConfig) Validate() error {
	if !domain.ValidCellID(c.ID) {
		return fmt.Errorf("cell.id (NEXTGEN_CELL_ID) %q is not a cell id: a lowercase letter, then 1 to 15 lowercase letters or digits", c.ID)
	}
	return c.UnclaimedDeletion.Validate()
}

// validateRole holds the configuration to what its role can serve with.
func (c Config) validateRole() error {
	switch c.Role {
	case RoleAll:
		return nil
	case RolePlatform:
		if c.Platform.ResolvedProjectID() != domain.PlatformProjectID {
			return errors.New("role platform (NEXTGEN_ROLE) needs the platform project: set platform.bootstrap_project")
		}
		if c.Cell.Jurisdiction != "" {
			if _, err := domain.NewCell(c.Cell.ID, c.Cell.Jurisdiction, "https://cell.invalid", time.Now()); err != nil {
				return fmt.Errorf("cell.jurisdiction (NEXTGEN_CELL_JURISDICTION) %q: a jurisdiction is 2 to 8 lowercase letters, such as eu", c.Cell.Jurisdiction)
			}
		}
		return nil
	case RoleCell:
		if _, err := domain.NormalizeCellURL(c.Cell.PlatformURL); err != nil {
			return fmt.Errorf("role cell (NEXTGEN_ROLE) needs cell.platform_url (NEXTGEN_CELL_PLATFORM_URL), the platform's URL with scheme and host and no path, got %q", c.Cell.PlatformURL)
		}
		if _, err := cphttp.PlatformTransport(c.Cell.PlatformAuth, c.Cell.PlatformURL, nil); err != nil {
			return err
		}
		if c.Platform.ResolvedProjectID() != "" || len(c.Platform.Admins()) > 0 {
			return errors.New("role cell (NEXTGEN_ROLE) holds no platform project: leave platform.bootstrap_project, platform.project_id, platform.operators and platform.root_user_id unset; the platform has them")
		}
		// A cell reads the proof beside the platform's access tokens, with
		// oauth.enabled or without.
		return c.OAuth.validateProofWindow()
	}
	return fmt.Errorf("role (NEXTGEN_ROLE) %q is none of %q, %q and %q", c.Role, RoleAll, RolePlatform, RoleCell)
}

// CaptchaConfig configures how a sign-up's captcha token is checked.
type CaptchaConfig struct {
	// TurnstileVerifyURL replaces Cloudflare's siteverify address, for a test
	// without the network. Empty asks Cloudflare.
	TurnstileVerifyURL string `mapstructure:"turnstile_verify_url"`
}

// ConsoleConfig configures the embedded console.
type ConsoleConfig struct {
	Analytics ConsoleAnalyticsConfig `mapstructure:"analytics"`
}

// ConsoleAnalyticsConfig is the operator's switch for the console's product
// analytics (Console ADR 0008).
type ConsoleAnalyticsConfig struct {
	// Enabled lets the console send its page views to Zitadel's product
	// analytics. On by default; off, the console stores no identifier and
	// sends nothing.
	Enabled bool `mapstructure:"enabled"`
}

// OriginsConfig is the instance-level origins policy. SharedHosts maps a shared
// host suffix to a full-hostname allow regexp. YAML values are strings; the
// config decode hook compiles them into *regexp.Regexp.
type OriginsConfig struct {
	SharedHosts map[string]*regexp.Regexp `mapstructure:"shared_hosts"`
}

// PersonalAccessTokensConfig configures the credential a person of the
// platform project creates for a CI job or an agent (ADR 095).
type PersonalAccessTokensConfig struct {
	// Enabled lets a person create, list and revoke their personal access
	// tokens, and the API and the MCP endpoint take one as a bearer. Off by
	// default, as oauth.enabled is: off, no person's bearer reaches the API
	// through it, and its operations answer not_implemented.
	Enabled bool `mapstructure:"enabled"`
}

// OAuthConfig configures the OAuth 2.0 authorization server each project
// can enable (ADR 081, ADR 082).
type OAuthConfig struct {
	// Enabled mounts the authorization server: every project's RFC 8414
	// metadata at its well-known path and its endpoints under
	// oauth.Prefix. Off by default while the server is being built.
	Enabled bool `mapstructure:"enabled"`
	// JWKSMaxAge is how long a verifier may cache a project's JWKS, sent as
	// its Cache-Control max-age in whole seconds. It is the propagation
	// window of ADR 039 §1. The server also caches each set for this long,
	// so the rotation code must publish a new signing key at least twice
	// this long before it signs, reading this same value, or a verifier's
	// cached set misses its kid.
	JWKSMaxAge time.Duration `mapstructure:"jwks_max_age"`
	// DPoPProofWindow is how far the time of a DPoP proof may be from the
	// server's, either way (ADR 082, amendment of 2026-12-22). A captured
	// request can be sent again for as long, so it is a minute by default. A
	// deployment whose clients' clocks are off may allow up to five.
	DPoPProofWindow time.Duration `mapstructure:"dpop_proof_window"`
	// ClientDocuments lets the platform project's issuer serve a client
	// nobody registered, which presents the URL of its client ID metadata
	// document as its client ID (ADR 082 §9). On by default; off, only the
	// clients of the project's applications sign people in.
	ClientDocuments bool `mapstructure:"client_documents"`
	// ClientDocumentHosts narrows which of those clients the platform
	// project's issuer admits: only one whose document is served by a host
	// listed here, spelled as its client IDs spell it (`claude.ai`, with
	// `:port` when they name one). Empty, the default, admits a document
	// from any host. The list becomes the platform project's
	// `client_admission` policy, deployed with its release at start.
	ClientDocumentHosts []string `mapstructure:"client_document_hosts"`
	// ConsentSkip lets a remembered consent skip the consent step for a
	// client whose identity is assured (ADR 082, amendment of 2026-12-02).
	// Off, every client is asked, with the person's last answer ticked: a
	// deployment turns it off while its people cannot reach revoking a
	// consent.
	ConsentSkip bool `mapstructure:"consent_skip"`
	// FirstPartyClients are the clients the platform project's issuer asks
	// no consent: the deployment's own, such as the Console and the CLI, by
	// client ID (ADR 094 §8). On that issuer, an application's first_party
	// flag decides nothing, since an admin of the platform project may
	// publish one; on every other issuer the flag decides, as its project's
	// admins are the right people to decide it. Empty, the default, asks
	// every client of the platform issuer for consent. A client with a
	// metadata document is asked always, so none may be listed.
	FirstPartyClients []string `mapstructure:"first_party_clients"`
}

func (c OAuthConfig) Validate() error {
	if c.JWKSMaxAge < 0 {
		return fmt.Errorf("oauth.jwks_max_age %s must not be negative", c.JWKSMaxAge)
	}
	// A unitless number in the YAML file loads as nanoseconds: 300 is 300ns.
	if c.JWKSMaxAge > 0 && c.JWKSMaxAge < time.Second {
		return fmt.Errorf("oauth.jwks_max_age %s must be 0 or at least 1s; a number needs a unit, such as 300s", c.JWKSMaxAge)
	}
	if c.Enabled {
		if err := c.validateProofWindow(); err != nil {
			return err
		}
	}
	if err := c.validateFirstPartyClients(); err != nil {
		return err
	}
	return c.validateClientDocumentHosts()
}

// validateProofWindow bounds how long a captured request can be sent again.
func (c OAuthConfig) validateProofWindow() error {
	if c.DPoPProofWindow < time.Second || c.DPoPProofWindow > dpop.MaxWindow {
		return fmt.Errorf("oauth.dpop_proof_window %s must be between 1s and %s; a number needs a unit, such as 60s", c.DPoPProofWindow, dpop.MaxWindow)
	}
	return nil
}

// validateFirstPartyClients holds each entry to a client ID an application
// of the platform project can hold.
func (c OAuthConfig) validateFirstPartyClients() error {
	seen := map[string]bool{}
	for _, id := range c.FirstPartyClients {
		switch {
		case strings.TrimSpace(id) != id || id == "":
			return fmt.Errorf("oauth.first_party_clients: %q is not a client ID", id)
		case domain.IsClientDocumentID(id):
			return fmt.Errorf("oauth.first_party_clients: %q presents a client metadata document, and such a client is always asked for consent", id)
		case seen[id]:
			return fmt.Errorf("oauth.first_party_clients: %q is listed twice", id)
		}
		seen[id] = true
	}
	return nil
}

// validateClientDocumentHosts holds the hosts to what the client_admission
// policy takes, with the policy's own template, since the start makes that
// policy of them. Checked here, a list the policy refuses stops the server
// before it touches the database, and the error names the setting.
func (c OAuthConfig) validateClientDocumentHosts() error {
	if len(c.ClientDocumentHosts) == 0 {
		return nil
	}
	engine, err := policy.New()
	if err != nil {
		return fmt.Errorf("oauth.client_document_hosts: %w", err)
	}
	if err := engine.ValidateInstance(context.Background(), &policy.Instance{
		Kind:   policy.KindPolicy,
		Name:   domain.PolicyClientAdmission,
		Config: service.ClientAdmissionConfig(c.ClientDocumentHosts),
	}); err != nil {
		return fmt.Errorf("oauth.client_document_hosts %q: each entry must be a host in lower case, such as claude.ai, "+
			"with :port only when its client IDs name one; at most 64 hosts of at most 64 characters, none twice: %w",
			c.ClientDocumentHosts, err)
	}
	return nil
}

// MCPConfig configures the MCP endpoint, which serves the API's operations to
// an AI agent as tools (ADR 092).
type MCPConfig struct {
	// Enabled mounts the endpoint at mcp.Path. On by default: a caller needs
	// the credential the API takes, and gets no more than the API gives it.
	//
	// Which tools a caller is shown is not a setting of the server: it
	// follows the scopes its credential carries.
	Enabled bool `mapstructure:"enabled"`
}

// EventsConfig configures audit event retention and deployment export sinks.
type EventsConfig struct {
	Request   audit.RequestConfig        `mapstructure:"request"`
	Retention audit.RetentionConfig      `mapstructure:"retention"`
	Export    audit.ExportConfig         `mapstructure:"export"`
	Policy    service.PolicyEventsConfig `mapstructure:"policy"`
}

// PlatformConfig configures the deployment's default project resolution
// (Console ADR 0004). Portal-related keys (billing, support access) are
// intentionally absent until platform mode is implemented; this deployment
// always reports mode "standalone" for now.
type PlatformConfig struct {
	// ProjectID is empty or the reserved platform project's id
	// (domain.PlatformProjectID). Set to that id without BootstrapProject, it
	// keeps a deployment whose platform project predates seeding on that
	// project without seeding it (bootstrap/platform, #527). It no longer pins
	// an ordinary project: a platform project's users can be granted any
	// project, so only the reserved one, which an editor never owns, may be
	// it. When empty and BootstrapProject is off, the deployment has no
	// platform project, and the Console signs in to its first-created
	// project (Console ADR 0004 §2).
	ProjectID string `mapstructure:"project_id"`

	// BootstrapProject, when true, ensures the well-known platform project
	// (domain.PlatformProjectID) exists when the server seeds (idempotent
	// insert), at startup or in the seed command, and resolves it as the
	// default. Off by default: no environment gets a
	// platform project created silently. Needs no ProjectID. (#605)
	BootstrapProject bool `mapstructure:"bootstrap_project"`

	// Operators lists, by id, the platform-project users who hold
	// platform.operator and so administer every project of the deployment
	// (ADR 075). The server reconciles it when it seeds, at startup or in the
	// seed command: it grants every listed user that exists and revokes what
	// an earlier list granted. Needs a
	// platform project, from BootstrapProject or ProjectID.
	Operators []string `mapstructure:"operators"`

	// RootUserID names the root account (ADR 098 §2): the last-resort
	// platform admin, a user of the platform project that the bootstrap
	// import created. Configuration makes it a platform admin at every
	// seeding, and only configuration manages it: the API deletes it,
	// changes it or sets its credentials for no one, itself included. The seed checks that the
	// platform project has it, and so does every server when it starts.
	// Empty: the deployment has none. Needs a platform project.
	RootUserID string `mapstructure:"root_user_id"`
}

// Admins are the users configuration makes platform admins: the listed
// operators and the root account.
func (c PlatformConfig) Admins() []string {
	if c.RootUserID == "" || slices.Contains(c.Operators, c.RootUserID) {
		return c.Operators
	}
	return append(slices.Clone(c.Operators), c.RootUserID)
}

// RootAccount is the root account RootUserID names, in the platform project.
func (c PlatformConfig) RootAccount() domain.RootAccount {
	if c.RootUserID == "" {
		return domain.RootAccount{}
	}
	return domain.RootAccount{ProjectID: c.ResolvedProjectID(), UserID: c.RootUserID}
}

func (c PlatformConfig) Validate() error {
	if c.ProjectID != "" && c.ProjectID != domain.PlatformProjectID {
		return fmt.Errorf("platform.project_id %q: only the built-in platform project %q can be the platform project; "+
			"set platform.bootstrap_project instead, and leave platform.project_id empty "+
			"(the Console signs in to the first-created project when there is no platform project)",
			c.ProjectID, domain.PlatformProjectID)
	}
	for _, id := range c.Operators {
		if !domain.PrefixUser.Matches(id) {
			return fmt.Errorf("platform.operators: %q must be a user id of the form %q",
				id, domain.PrefixUser.IDPrefix("<id>"))
		}
	}
	if len(c.Operators) > 0 && c.ResolvedProjectID() == "" {
		return errors.New("platform.operators needs a platform project: set platform.bootstrap_project or platform.project_id")
	}
	if c.RootUserID != "" {
		if !domain.PrefixUser.Matches(c.RootUserID) {
			return fmt.Errorf("platform.root_user_id: %q must be a user id of the form %q",
				c.RootUserID, domain.PrefixUser.IDPrefix("<id>"))
		}
		if c.ResolvedProjectID() == "" {
			return errors.New("platform.root_user_id needs a platform project: set platform.bootstrap_project or platform.project_id")
		}
	}
	return nil
}

// ResolvedProjectID is the deployment's platform project: the built-in
// platform id when bootstrapping or when platform.project_id names it, else
// empty.
func (c PlatformConfig) ResolvedProjectID() string {
	if c.BootstrapProject {
		return domain.PlatformProjectID
	}
	return c.ProjectID
}

// ProvisioningProjectID is the project that receives platform-plane
// provisioning side effects (personal teams, #527): the built-in platform id
// when bootstrap_project opted in, empty otherwise — and an empty id turns
// the provisioning into a universal no-op.
//
// Deliberately NOT ResolvedProjectID: a deployment that sets
// platform.project_id without bootstrap_project keeps a platform project that
// predates seeding as it was (#527), and does not opt into the platform
// plane's provisioning. BootstrapProject is the one explicit opt-in (#736),
// extending #605's rule that no environment gets platform provisioning
// silently.
func (c PlatformConfig) ProvisioningProjectID() string {
	if c.BootstrapProject {
		return domain.PlatformProjectID
	}
	return ""
}

func (c Config) Validate() error {
	for _, validate := range []func() error{
		c.Server.Validate,
		c.Session.Validate,
		c.Platform.Validate,
		c.HTTPClient.Validate,
		c.Schema.Validate,
		c.Events.Retention.Validate,
		c.Events.Policy.Validate,
		c.Jobs.Validate,
		c.OAuth.Validate,
		c.Cell.Validate,
		c.validateRole,
	} {
		if err := validate(); err != nil {
			return err
		}
	}
	return nil
}

type ServerConfig struct {
	Address string `mapstructure:"address"`
	// DataDir is the local runtime root used by zero-config server defaults.
	// When unset, it defaults to a nextgen-data directory next to the binary.
	DataDir string `mapstructure:"data_dir"`
	// MasterKeys is a collection of master keys used by the application to wrap
	// the key encryption key (KEK) of every project. The KEKs themselves are
	// created by the application and stored encrypted in the database.
	//
	// This is a collection to enable master key rotation. Multiple keys can be
	// provided but only one should be marked to be used for encryption. Once
	// multiple keys are provided, all wrapped KEKs will be re-encrypted using
	// the master key marked to use for encryption.
	//
	// If no master keys are provided, a default master key is created in the
	// master key directory. If there are no keys specified in the config but
	// files exist in the master key directory, the newest file is used for
	// encryption.
	MasterKeys map[string]*MasterKeyConfig `mapstructure:"master_keys"`
	// GenerateMasterKey allows the server to mint a master key when it starts
	// with none configured and none in the master key directory. It defaults to
	// true, which is what makes a first local start work with no configuration
	// at all.
	//
	// Turn it off wherever a generated key would be the wrong answer rather
	// than a convenience: on ephemeral storage every instance would mint its
	// own key, and project KEKs wrapped by one of them cannot be unwrapped by
	// the next. With it off, a missing key fails the start instead, which is
	// the failure that can still be recovered from.
	GenerateMasterKey bool `mapstructure:"generate_master_key"`

	ConsoleEnabled bool   `mapstructure:"console_enabled"`
	ConsolePath    string `mapstructure:"console_path"`
	// PublicBase is the origin this deployment is reachable at from a browser.
	// It only feeds user-facing URLs (claim and dashboard); schema identity
	// stays on schema.builtin_public_base, which is an identifier namespace,
	// not an address.
	PublicBase string `mapstructure:"public_base"`
	// ConsoleOrigins are origins the console is also reached at, beside the
	// origin of PublicBase, such as another hostname in front of the same
	// deployment. Opening a flow from one is exempt from a project's origins,
	// as from PublicBase's.
	ConsoleOrigins []string `mapstructure:"console_origins"`
	// RequestIDHeader names a header that a proxy in front of the server sets
	// to its own ID for each request, such as Vercel's x-vercel-id. The server
	// then uses req_ and that ID as the request ID, so its logs, events and
	// error pages quote the ID the proxy's logs show. Empty, the server mints
	// its own. Set it only behind a proxy that overwrites the header:
	// otherwise a client chooses its own request ID.
	RequestIDHeader string `mapstructure:"request_id_header"`
	// IdleTimeout is how long the server keeps a connection open while it
	// waits for the next request on it. A proxy in front that reuses its
	// connections has to give up on an idle one before the server does: a
	// request it sends as the server closes the connection is lost, and one
	// that is not safe to send twice, a POST, ends as the proxy's 502. Zero
	// or less never closes an idle connection, for a server whose only client
	// is such a proxy.
	IdleTimeout time.Duration `mapstructure:"idle_timeout"`
	// TrustedProxyHops is how many X-Forwarded-For entries the proxies in
	// front of the server append, counted from the right. The caller's
	// address is that entry, so an entry a client sent itself is ignored.
	// 0, the default, takes the first entry, for an edge that overwrites the
	// header, such as Vercel's. Behind a Google load balancer, which appends
	// the client's address and its own, it is 2. A proxy the client runs in
	// front of that balancer, such as an SDK's, appends one more: counted or
	// not, the entry taken is then that proxy's address, not the client's.
	TrustedProxyHops int `mapstructure:"trusted_proxy_hops"`
	// TLS lets the server terminate TLS itself; see TLSConfig.
	TLS TLSConfig `mapstructure:"tls"`
}

func (c ServerConfig) Validate() error {
	if err := c.TLS.Validate(); err != nil {
		return err
	}
	if c.TrustedProxyHops < 0 {
		return fmt.Errorf("server.trusted_proxy_hops must not be negative, got %d", c.TrustedProxyHops)
	}
	// Checked here rather than at startup, so `migrate` refuses an entry the
	// server could not serve with, before anything is written. It applies with
	// the embedded console off too.
	if _, err := configuredConsoleOrigins(c.ConsoleOrigins); err != nil {
		return err
	}
	// The console path must not collide with another handler's paths: the
	// mux panics at startup on a duplicate pattern.
	if !c.ConsoleEnabled {
		return nil
	}
	reserved := map[string]string{
		oauth.Prefix:   "the OAuth server",
		"/.well-known": "the OAuth server metadata",
	}
	for _, prefix := range api.IDPCallbackPathPrefixes() {
		reserved[prefix] = "the sign-in provider callback"
	}
	for prefix, owner := range reserved {
		if c.ConsolePath == prefix || strings.HasPrefix(c.ConsolePath, prefix+"/") {
			return fmt.Errorf("server.console_path %q must not be %s or under it: the path is reserved for %s", c.ConsolePath, prefix, owner)
		}
	}
	return nil
}

// KeysConfig sizes the in-process key caches. Both are read-through and hold
// values, so the only cost of a larger cache is memory; the only cost of a
// smaller one is a database read on the miss.
type KeysConfig struct {
	// CrypterLRUCacheSize bounds the cache of resolved crypters held by key id
	// and algorithm. A key's material never changes, so an entry never needs
	// invalidating.
	CrypterLRUCacheSize int `mapstructure:"crypter_lru_cache_size"`
	// SigningKeyLRUCacheSize bounds the cache of active signing keys held by
	// project and purpose. Nothing retires a signing key today; once something
	// does, this cache needs an eviction path (see GetProjectSigningKey).
	SigningKeyLRUCacheSize int `mapstructure:"signing_key_lru_cache_size"`
	// PublicSigningKeyLRUCacheSize bounds the cache of the key sets the JWKS
	// publishes, held by project and purpose for oauth.jwks_max_age; with a
	// zero max age nothing is cached.
	PublicSigningKeyLRUCacheSize int `mapstructure:"public_signing_key_lru_cache_size"`
}

type SchemaConfig struct {
	BuiltinPublicBase string `mapstructure:"builtin_public_base"`
	LRUCacheSize      int    `mapstructure:"lru_cache_size"`
	// ResolveTimeout bounds all schema fetches of one request, every $ref
	// included, so recursion depth cannot multiply the per-request
	// httpclient.timeout into sequential waits.
	ResolveTimeout time.Duration `mapstructure:"resolve_timeout"`
}

func (c SchemaConfig) Validate() error {
	// A negative value would reach context.WithTimeout and fail every
	// uncached ingest at runtime instead of failing the boot.
	if c.ResolveTimeout < 0 {
		return fmt.Errorf("schema.resolve_timeout must not be negative, got %s", c.ResolveTimeout)
	}
	return nil
}

type MasterKeyConfig struct {
	// File is the path to a file which contains the master key: an AES-256
	// key as a JWK ({"kty":"oct",...}, the default), or a legacy RSA private
	// key as a JWK or PEM.
	//
	// Not required when PrivateKey is provided.
	// When PrivateKey is provided, File is ignored.
	File string `mapstructure:"file"`
	// UseForEncryption indicates whether this key should be used for
	// encryption. Exactly one key must be marked for encryption, otherwise the
	// application won't start.
	UseForEncryption bool `mapstructure:"use_for_encryption"`
	// PrivateKey is the master key itself. An AES-256 key as a JWK
	// ({"kty":"oct","k":...}) wraps with A256KW, which stays safe against a
	// quantum computer, and is what generated keys use. A legacy RSA private
	// key (PEM, including OpenSSH, or a private JWK) wraps with RSA-OAEP-256,
	// which does not; the server warns while one encrypts. See
	// docs/operations/encryption-keys.md.
	PrivateKey string `mapstructure:"private_key"`
}
