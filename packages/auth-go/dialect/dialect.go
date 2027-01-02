// Package dialect holds the differences between ZITADEL versions: claims,
// scopes, the principal, the expectation of a token and its verifier.
package dialect

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/jose"
)

// ZitadelPrincipalKind says whether a caller is a user or a service.
type ZitadelPrincipalKind string

// UserKind is the kind of a person.
func UserKind() ZitadelPrincipalKind { return "user" }

// ServiceKind is the kind of a program without a person.
func ServiceKind() ZitadelPrincipalKind { return "service" }

// ZitadelPrincipal is the checked caller. It cannot be changed.
type ZitadelPrincipal struct {
	kind     ZitadelPrincipalKind
	id       identifier.ZitadelUserID
	team     identifier.ZitadelTeamID
	roles    map[identifier.ZitadelRole][]identifier.ZitadelTeamID
	scopes   []identifier.ZitadelScope
	clientID identifier.ZitadelClientID
	acr      string
	amr      []string
	authTime time.Time
	actor    identifier.ZitadelUserID
	claims   jose.ZitadelClaims
	token    credential.ZitadelAccessToken
}

// Kind is user or service.
func (p ZitadelPrincipal) Kind() ZitadelPrincipalKind { return p.kind }

// ID is the user ID.
func (p ZitadelPrincipal) ID() identifier.ZitadelUserID { return p.id }

// Team is the active team, or empty.
func (p ZitadelPrincipal) Team() identifier.ZitadelTeamID { return p.team }

// Roles lists the roles that the principal has in the team. An empty team lists
// the roles of every team.
func (p ZitadelPrincipal) Roles(team identifier.ZitadelTeamID) []identifier.ZitadelRole {
	var out []identifier.ZitadelRole
	for role, teams := range p.roles {
		if team == "" || slices.Contains(teams, team) {
			out = append(out, role)
		}
	}
	slices.Sort(out)
	return out
}

// HasRole reports whether the principal has the role. An empty team means any
// team the role belongs to. A role without a name, or a role that belongs to no
// team, never passes an empty team.
func (p ZitadelPrincipal) HasRole(role identifier.ZitadelRole, team identifier.ZitadelTeamID) bool {
	if role == "" {
		return false
	}
	teams, ok := p.roles[role]
	if !ok {
		return false
	}
	if team == "" {
		return slices.ContainsFunc(teams, func(t identifier.ZitadelTeamID) bool { return t != "" })
	}
	return slices.Contains(teams, team)
}

// Scopes returns the scopes of the token.
func (p ZitadelPrincipal) Scopes() []identifier.ZitadelScope { return slices.Clone(p.scopes) }

// HasScope reports whether the token has the scope. An empty scope is never in
// the token.
func (p ZitadelPrincipal) HasScope(s identifier.ZitadelScope) bool {
	return s != "" && slices.Contains(p.scopes, s)
}

// ClientID is the application that got the token.
func (p ZitadelPrincipal) ClientID() identifier.ZitadelClientID { return p.clientID }

// ACR is the class of the login.
func (p ZitadelPrincipal) ACR() string { return p.acr }

// AMR lists the login methods.
func (p ZitadelPrincipal) AMR() []string { return slices.Clone(p.amr) }

// AuthTime is the time of the login, or zero.
func (p ZitadelPrincipal) AuthTime() time.Time { return p.authTime }

// Actor is the person who acts for the principal, or empty.
func (p ZitadelPrincipal) Actor() identifier.ZitadelUserID { return p.actor }

// Claims returns a copy of the claims of the token.
func (p ZitadelPrincipal) Claims() jose.ZitadelClaims { return maps.Clone(p.claims) }

// Token is the token that the principal came from.
func (p ZitadelPrincipal) Token() credential.ZitadelAccessToken { return p.token }

// IsZero reports whether there is no caller.
func (p ZitadelPrincipal) IsZero() bool { return p.id == "" }

// MarshalJSON writes the principal without the token and the claims.
func (p ZitadelPrincipal) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{
		"kind": p.kind, "id": p.id, "team": p.team, "roles": p.Roles(""),
		"scopes": p.scopes, "clientId": p.clientID, "actor": p.actor,
	})
}

// String prints the kind and the ID only.
func (p ZitadelPrincipal) String() string { return string(p.kind) + ":" + string(p.id) }

// GoString prints like String, so that no format shows the token or claims.
func (p ZitadelPrincipal) GoString() string { return p.String() }

// ZitadelExpectation is what a token must have.
type ZitadelExpectation struct {
	Issuer    identifier.ZitadelIssuer
	Audiences []identifier.ZitadelAudience
	// TokenType is at+jwt when empty.
	TokenType string
}

// Validate needs an issuer and at least one audience.
func (e ZitadelExpectation) Validate() error {
	if e.Issuer == "" {
		return fail.ConfigInvalid("expectation.issuer")
	}
	if len(e.Audiences) == 0 || slices.Contains(e.Audiences, "") {
		return fail.ConfigInvalid("expectation.audiences")
	}
	return nil
}

// Match checks iss and aud.
func (e ZitadelExpectation) Match(claims jose.ZitadelClaims) error {
	if err := e.Validate(); err != nil {
		return err
	}
	if claims.String("iss") != string(e.Issuer) {
		return failure.New(failure.CodeTokenInvalid)
	}
	for _, aud := range claims.Strings("aud") {
		if slices.Contains(e.Audiences, identifier.ZitadelAudience(aud)) {
			return nil
		}
	}
	return failure.New(failure.CodeTokenInvalid)
}

// ZitadelTokenVerifier turns a token into a principal.
type ZitadelTokenVerifier interface {
	Verify(ctx context.Context, token credential.ZitadelAccessToken, want ZitadelExpectation) (ZitadelPrincipal, error)
}

// ZitadelDialect reads claims and builds scopes for one ZITADEL version.
type ZitadelDialect interface {
	Scopes(team identifier.ZitadelTeamID, idpHint identifier.ZitadelIdpID, projects []identifier.ZitadelProjectID) []identifier.ZitadelScope
	Principal(claims jose.ZitadelClaims, token credential.ZitadelAccessToken) (ZitadelPrincipal, error)
}

// The ZITADEL v4 claim and scope names.
const (
	v4Roles    = "urn:zitadel:iam:org:project:roles"
	v4Owner    = "urn:zitadel:iam:user:resourceowner:id"
	v4OwnerAsk = "urn:zitadel:iam:user:resourceowner"
	v4RolesAsk = "urn:zitadel:iam:org:projects:roles"
)

// ZitadelV4Dialect reads the current ZITADEL.
type ZitadelV4Dialect struct{}

// NewV4 builds the dialect of ZITADEL v4.
func NewV4() ZitadelV4Dialect { return ZitadelV4Dialect{} }

// Scopes adds the team, the identity provider, the projects, and the scopes
// that make ZITADEL send roles and the team.
func (ZitadelV4Dialect) Scopes(team identifier.ZitadelTeamID, idpHint identifier.ZitadelIdpID, projects []identifier.ZitadelProjectID) []identifier.ZitadelScope {
	out := []identifier.ZitadelScope{v4OwnerAsk, v4RolesAsk}
	if team != "" {
		out = append(out, identifier.ZitadelScope("urn:zitadel:iam:org:id:"+string(team)))
	}
	if idpHint != "" {
		out = append(out, identifier.ZitadelScope("urn:zitadel:iam:org:idp:id:"+string(idpHint)))
	}
	for _, p := range projects {
		out = append(out, identifier.ZitadelScope("urn:zitadel:iam:org:project:id:"+string(p)+":aud"))
	}
	return out
}

// Principal reads the claims of a token or of an introspection answer. Only the
// role claim of the own project counts.
func (ZitadelV4Dialect) Principal(claims jose.ZitadelClaims, token credential.ZitadelAccessToken) (ZitadelPrincipal, error) {
	p, err := common(claims, token)
	if err != nil {
		return p, err
	}
	// A signed access token of a person has no claim of the login, but its
	// audience holds the ID of the application in client_id. A machine is never
	// in its own audience.
	if client := claims.String("client_id"); client != "" && !machine(claims, client) &&
		slices.Contains(claims.Strings("aud"), client) {
		p.kind = UserKind()
	}
	p.team = identifier.ZitadelTeamID(claims.String(v4Owner))
	if roles, ok := claims[v4Roles].(map[string]any); ok {
		for role, teams := range roles {
			orgs, _ := teams.(map[string]any)
			list := []identifier.ZitadelTeamID{}
			for org := range orgs {
				if org != "" {
					list = append(list, identifier.ZitadelTeamID(org))
				}
			}
			if role != "" {
				p.roles[identifier.ZitadelRole(role)] = list
			}
		}
	}
	return p, nil
}

// ZitadelV5Dialect reads the next generation of ZITADEL.
type ZitadelV5Dialect struct{}

// NewV5 builds the dialect of the next generation.
func NewV5() ZitadelV5Dialect { return ZitadelV5Dialect{} }

// Scopes adds the team and the identity provider as scopes.
func (ZitadelV5Dialect) Scopes(team identifier.ZitadelTeamID, idpHint identifier.ZitadelIdpID, _ []identifier.ZitadelProjectID) []identifier.ZitadelScope {
	var out []identifier.ZitadelScope
	if team != "" {
		out = append(out, identifier.ZitadelScope("team:"+string(team)))
	}
	if idpHint != "" {
		out = append(out, identifier.ZitadelScope("idp:"+string(idpHint)))
	}
	return out
}

// Principal reads the claims team_id and roles. A token with a delegation_id, or
// with its client in the audience, is one of a person unless it is a machine's.
func (ZitadelV5Dialect) Principal(claims jose.ZitadelClaims, token credential.ZitadelAccessToken) (ZitadelPrincipal, error) {
	p, err := common(claims, token)
	if err != nil {
		return p, err
	}
	client := claims.String("client_id")
	own := client != "" && slices.Contains(claims.Strings("aud"), client)
	if (own || claims.String("delegation_id") != "") && !machine(claims, client) {
		p.kind = UserKind()
	}
	p.team = identifier.ZitadelTeamID(claims.String("team_id"))
	for _, role := range claims.Strings("roles") {
		if role == "" {
			continue
		}
		var teams []identifier.ZitadelTeamID
		if p.team != "" {
			teams = []identifier.ZitadelTeamID{p.team}
		}
		p.roles[identifier.ZitadelRole(role)] = teams
	}
	return p, nil
}

// loggedIn reports whether the claims show the login of a person.
func (p ZitadelPrincipal) loggedIn(sid string) bool {
	return !p.authTime.IsZero() || p.acr != "" || len(p.amr) > 0 || sid != ""
}

// machine reports whether the client of the token is the caller itself. A
// machine of ZITADEL v4 has its account name as client_id, and its
// introspection has amr and auth_time too.
func machine(claims jose.ZitadelClaims, client string) bool {
	return client != "" && (client == claims.String("sub") ||
		(client == claims.String("username") && claims.String("sid") == ""))
}

// common reads the standard claims. A caller counts as a user only when the
// claims show a login of a person, so that a service is never taken for one.
func common(claims jose.ZitadelClaims, token credential.ZitadelAccessToken) (ZitadelPrincipal, error) {
	p := ZitadelPrincipal{
		id:       identifier.ZitadelUserID(claims.String("sub")),
		clientID: identifier.ZitadelClientID(claims.String("client_id")),
		acr:      claims.String("acr"),
		amr:      claims.Strings("amr"),
		roles:    map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		claims:   maps.Clone(claims),
		token:    token,
		kind:     ServiceKind(),
	}
	if p.id == "" {
		return ZitadelPrincipal{}, failure.New(failure.CodeTokenInvalid)
	}
	scopes := claims.Strings("scope")
	if len(scopes) == 1 {
		scopes = strings.Fields(scopes[0])
	}
	scopes = slices.DeleteFunc(slices.Clone(scopes), func(s string) bool { return s == "" })
	p.scopes = ids.From[identifier.ZitadelScope](scopes)
	if at, ok := claims.Time("auth_time"); ok {
		p.authTime = at
	}
	if act, ok := claims["act"].(map[string]any); ok {
		sub, _ := act["sub"].(string)
		p.actor = identifier.ZitadelUserID(sub)
	}
	client := claims.String("client_id")
	if p.loggedIn(claims.String("sid")) && !machine(claims, client) {
		p.kind = UserKind()
	}
	return p, nil
}

var (
	_ ZitadelDialect = ZitadelV4Dialect{}
	_ ZitadelDialect = ZitadelV5Dialect{}
)

func init() {
	requestctx.SameCaller = func(one, other any) bool {
		first, ok := one.(ZitadelPrincipal)
		second, also := other.(ZitadelPrincipal)
		return ok && also && sameCaller(first, second)
	}
	requestctx.WithTeam = func(principal any, team string) any {
		p, _ := principal.(ZitadelPrincipal)
		p.team = identifier.ZitadelTeamID(team)
		return p
	}
}

// sameCaller reports whether every check of one caller gives the same answer for
// the other.
func sameCaller(one, other ZitadelPrincipal) bool {
	return one.Kind() == other.Kind() && one.ID() == other.ID() && one.Team() == other.Team() &&
		one.ClientID() == other.ClientID() && one.ACR() == other.ACR() && one.Actor() == other.Actor() &&
		one.AuthTime().Equal(other.AuthTime()) && slices.Equal(one.AMR(), other.AMR()) &&
		slices.Equal(one.Scopes(), other.Scopes()) && sameRoles(one, other) &&
		reflect.DeepEqual(one.Claims(), other.Claims())
}

// sameRoles reports whether both callers hold the same roles, each in the same teams.
func sameRoles(one, other ZitadelPrincipal) bool {
	if len(one.roles) != len(other.roles) {
		return false
	}
	for role, teams := range one.roles {
		others, ok := other.roles[role]
		if !ok || !slices.Equal(sortedTeams(teams), sortedTeams(others)) {
			return false
		}
	}
	return true
}

func sortedTeams(teams []identifier.ZitadelTeamID) []identifier.ZitadelTeamID {
	out := slices.Clone(teams)
	slices.Sort(out)
	return out
}
