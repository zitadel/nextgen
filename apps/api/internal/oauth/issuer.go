package oauth

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/service"
)

// Issuer is one authorization server this handler serves: a project, at the
// URL a client fetched its metadata from.
type Issuer struct {
	ProjectID string
	// URL is the issuer identifier. For a customer project: the origin the
	// request arrived at, the proxy prefix it came through, Prefix and the
	// project ID. For the platform project: the public base and Prefix.
	URL *url.URL
	// Platform is set for the platform project, whose issuer is Prefix
	// itself on the server's public base.
	Platform bool
}

// Origin is the issuer's "scheme://host".
func (i Issuer) Origin() string {
	return i.URL.Scheme + "://" + i.URL.Host
}

// Admission decides whether origin may be an issuer of the project: a
// primary origin of the project, or a loopback one. It returns an error
// that means "no", or a server fault when it could not decide.
type Admission interface {
	Admit(ctx context.Context, projectID, origin string) error
}

// contextAdmission is an optional extension of Admission that also returns a
// context carrying the admitted project for reuse by downstream resolution.
type contextAdmission interface {
	AdmitContext(ctx context.Context, projectID, origin string) (context.Context, error)
}

// Settings are the OAuth settings of an issuer's project, with the
// deployment and release they were read from, so a flow the issuer opens
// keeps reading that release.
type Settings struct {
	Enabled      bool
	DeploymentID string
	ReleaseID    string
	Resolution   *service.RuntimeResolution
}

// SettingsSource reads the OAuth settings that apply to an issuer.
type SettingsSource interface {
	Get(ctx context.Context, issuer Issuer) (Settings, error)
}

// ClientSettings is what a SettingsSource may also answer: the settings that
// apply to a client's request at an issuer, where the project serves a
// client by what its application chose and not by the issuer's origin.
// It returns settings unchanged where the issuer's origin decides.
type ClientSettings interface {
	ForClient(ctx context.Context, issuer Issuer, settings Settings, clientID string) (Settings, error)
}

// PrimarySettings is what a SettingsSource may also answer: the OAuth
// settings of a project's newest primary deployment. The back channel is
// under the server's own base, which is no customer project's issuer, so a
// revocation whose token names no deployment authenticates a declared client
// through this one.
type PrimarySettings interface {
	Primary(ctx context.Context, projectID string) (Settings, error)
}

// issuerKey is the context key of the issuerState withIssuer records.
type issuerKey struct{}

// issuerState is what withIssuer found: the issuer, or the error that
// means there is none for this request.
type issuerState struct {
	issuer Issuer
	err    error
}

// IssuerFromContext returns the issuer withIssuer derived and admitted for
// the request, or false when the request has none.
func IssuerFromContext(ctx context.Context) (Issuer, bool) {
	state, ok := ctx.Value(issuerKey{}).(issuerState)
	if !ok || state.err != nil {
		return Issuer{}, false
	}
	return state.issuer, true
}

// issuerError returns why the request has no issuer, or nil when it has one.
// A request withIssuer never saw has none either.
func issuerError(ctx context.Context) error {
	state, ok := ctx.Value(issuerKey{}).(issuerState)
	if !ok {
		return domain.ErrOriginNotFound()
	}
	return state.err
}

// withIssuer derives the issuer of the request from the tenant the library
// set and the forwarded headers, asks the Admission for it, and puts it on
// the context: under its own key and as the library's issuer. When there
// is none it records why and lets the request continue, because a
// back-channel request carries no forwarded headers and never derives an
// issuer from them. Each method decides for itself what no issuer means.
func (s *server) withIssuer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var state issuerState
		state.issuer, state.err = s.deriveIssuer(r, op.TenantFromContext(ctx))
		if state.err == nil {
			if ca, ok := s.admission.(contextAdmission); ok {
				ctx, state.err = ca.AdmitContext(ctx, state.issuer.ProjectID, state.issuer.Origin())
			} else {
				state.err = s.admission.Admit(ctx, state.issuer.ProjectID, state.issuer.Origin())
			}
		}
		if state.err == nil {
			ctx = op.ContextWithIssuer(ctx, state.issuer.URL.String())
			// The project admitted the request, so its request.api names it
			// (ADR 048 §5). An issuer the project does not admit records none:
			// anyone can make up a project ID.
			audit.BindPublicRequest(ctx, state.issuer.ProjectID, "", "")
		} else {
			state.issuer = Issuer{}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, issuerKey{}, state)))
	})
}

// deriveIssuer builds the issuer of a request to tenant, for the project
// tenantProject finds. A project's URL is the one the client fetched: the
// forwarded origin, normalized, the forwarded prefix and Prefix, then the
// project ID.
func (s *server) deriveIssuer(r *http.Request, tenant string) (Issuer, error) {
	projectID, platform, err := tenantProject(tenant, s.platformEnabled)
	if err != nil {
		return Issuer{}, err
	}
	issuer := Issuer{ProjectID: projectID, Platform: platform}
	origin, err := domain.NormalizeOrigin(httputil.ForwardedOrigin(r))
	if err != nil {
		return Issuer{}, err
	}
	// NormalizeOrigin lets a `*` through for origin patterns; a request's
	// host is never one.
	if strings.Contains(origin, "*") {
		return Issuer{}, domain.ErrOriginInvalid()
	}
	if issuer.Platform {
		return s.platformIssuer(r, issuer, origin)
	}
	prefix, err := forwardedPrefix(r)
	if err != nil {
		return Issuer{}, err
	}
	issuer.URL, err = url.Parse(origin)
	if err != nil {
		return Issuer{}, domain.ErrOriginInvalid().WithParent(err)
	}
	issuer.URL.Path = prefix + Prefix + "/" + tenant
	return issuer, nil
}

// tenantProject is the project a request to tenant is for. The empty tenant
// is the platform project, only when a platform project is configured; any
// other tenant must be a project ID that every dialect can store, so a
// malformed one is refused before it reaches the database. The platform
// project's own ID is no tenant, because its issuer is Prefix itself.
func tenantProject(tenant string, platformEnabled bool) (projectID string, platform bool, err error) {
	switch {
	case tenant == "":
		if !platformEnabled {
			return "", false, domain.ErrProjectNotFound()
		}
		return domain.PlatformProjectID, true, nil
	case tenant == domain.PlatformProjectID, !domain.PrefixProject.Matches(tenant), !storable(tenant):
		return "", false, domain.ErrProjectNotFound()
	}
	return tenant, false, nil
}

// platformIssuer is the platform project's issuer: Prefix under the
// server's public base, path included, whatever path the request took
// after a proxy stripped that path. It is reached only directly at the
// public base's origin, never through an app, so a request at another
// origin or through the SDK proxy has none.
func (s *server) platformIssuer(r *http.Request, issuer Issuer, origin string) (Issuer, error) {
	base := strings.TrimRight(s.publicBase.Path, "/")
	switch strings.TrimSpace(r.Header.Get("X-Forwarded-Prefix")) {
	case "", base:
	default:
		return Issuer{}, domain.ErrOriginInvalid()
	}
	if origin != s.publicBase.Scheme+"://"+s.publicBase.Host {
		return Issuer{}, domain.ErrOriginInvalid()
	}
	issuer.URL = &url.URL{Scheme: s.publicBase.Scheme, Host: s.publicBase.Host, Path: base + Prefix}
	return issuer, nil
}

// PlatformIssuer is the platform project's issuer for a server whose public
// base is publicBase, with its origin spelled as a browser does: the `iss`
// of every token that issuer signs, which is what a verifier compares.
func PlatformIssuer(publicBase *url.URL) string {
	issuer := url.URL{Scheme: publicBase.Scheme, Host: publicBase.Host, Path: strings.TrimRight(publicBase.Path, "/") + Prefix}
	return issuer.String()
}

// forwardedPrefix is the path prefix the client's request carried before a
// proxy stripped it: "" when the client called the server directly, and the
// SDK proxy's prefix through a scaffolded app. The issuer must equal the
// URL the client fetched (RFC 8414 §3.3), and this server knows only those
// two prefixes, so any other value gives no issuer.
func forwardedPrefix(r *http.Request) (string, error) {
	prefix := strings.TrimSpace(r.Header.Get("X-Forwarded-Prefix"))
	switch prefix {
	case "", httputil.ProxyPrefix:
		return prefix, nil
	}
	return "", domain.ErrOriginInvalid()
}
