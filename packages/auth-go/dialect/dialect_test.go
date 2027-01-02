package dialect_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/jose"
)

func claims(t *testing.T, in string) jose.ZitadelClaims {
	t.Helper()
	var c jose.ZitadelClaims
	if err := json.Unmarshal([]byte(in), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestV4Principal(t *testing.T) {
	t.Parallel()
	token, _ := credential.NewAccessToken("secret-token")
	p, err := dialect.NewV4().Principal(claims(t, `{"sub":"u","client_id":"app","auth_time":1,"scope":"a b",
		"act":{"sub":"support"},"urn:zitadel:iam:user:resourceowner:id":"t1",
		"urn:zitadel:iam:org:project:roles":{"admin":{"t1":"x.com"}},
		"urn:zitadel:iam:org:project:999:roles":{"owner":{"t1":"x.com"}}}`), token)
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind() != dialect.UserKind() || p.Team() != "t1" || !p.HasScope("b") || p.Actor() != "support" {
		t.Fatal(p)
	}
	if !p.HasRole("admin", "t1") || !p.HasRole("admin", "") || p.HasRole("admin", "t2") || p.HasRole("owner", "") {
		t.Fatal(p.Roles(""))
	}
	raw, _ := json.Marshal(p)
	for _, out := range []string{string(raw), fmt.Sprintf("%v %+v %#v", p, p, p)} {
		if strings.Contains(out, "secret-token") {
			t.Error(out)
		}
	}
}

func TestKnowsAServiceTokenAndRefusesATokenWithoutASubject(t *testing.T) {
	t.Parallel()
	p, err := dialect.NewV4().Principal(claims(t, `{"sub":"s","client_id":"s"}`), credential.ZitadelAccessToken{})
	if err != nil || p.Kind() != dialect.ServiceKind() {
		t.Fatal(p, err)
	}
	if _, err := dialect.NewV4().Principal(claims(t, `{}`), credential.ZitadelAccessToken{}); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Error(err)
	}
}

func TestTakesForAService(t *testing.T) {
	t.Parallel()
	for _, in := range []string{`{"sub":"job","client_id":"job","auth_time":1}`, `{"sub":"123","client_id":"job"}`} {
		p, err := dialect.NewV4().Principal(claims(t, in), credential.ZitadelAccessToken{})
		if err != nil || p.Kind() != dialect.ServiceKind() {
			t.Error(in, p.Kind(), err)
		}
	}
}

func TestReadsRolesWithTheirOrganizations(t *testing.T) {
	t.Parallel()
	p, err := dialect.NewV4().Principal(claims(t, `{"sub":"u","auth_time":10,"scope":"a b","act":{"sub":"boss"},
		"urn:zitadel:iam:user:resourceowner:id":"t1","urn:zitadel:iam:org:project:roles":{"admin":{"t2":"x"}}}`), credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind() != dialect.UserKind() || p.Team() != "t1" || p.Actor() != "boss" || !p.HasRole("admin", "t2") || p.HasRole("admin", "t1") || !p.HasScope("b") {
		t.Fatal(p)
	}
}

func TestReadsNoRoleOfAnotherProjectAndKeepsTheTokenOutOfTheJSON(t *testing.T) {
	t.Parallel()
	token, _ := credential.NewAccessToken("secret-token")
	p, err := dialect.NewV4().Principal(claims(t, `{"sub":"u","urn:zitadel:iam:org:project:999:roles":{"owner":{"t1":"x"}}}`), token)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	if p.HasRole("owner", "") || strings.Contains(string(raw), "secret-token") {
		t.Fatal(p)
	}
}

func TestBuildsTheScopesOfATeamAProviderAndAProject(t *testing.T) {
	t.Parallel()
	got := ids.Strings(dialect.NewV4().Scopes("acme", "entra", []identifier.ZitadelProjectID{"7"}))
	for _, want := range []string{"urn:zitadel:iam:org:id:acme", "urn:zitadel:iam:org:idp:id:entra", "urn:zitadel:iam:org:project:id:7:aud"} {
		if !slices.Contains(got, want) {
			t.Error(want, got)
		}
	}
}

func TestAddsNoScopeOnV5WithoutATeam(t *testing.T) {
	t.Parallel()
	if len(dialect.NewV5().Scopes("", "", nil)) != 0 {
		t.Error("v5 adds nothing")
	}
}

func TestUsesTeamClaimsAndScopes(t *testing.T) {
	t.Parallel()
	if got := ids.Strings(dialect.NewV5().Scopes("t", "", nil)); !slices.Equal(got, []string{"team:t"}) {
		t.Fatal(got)
	}
	p, err := dialect.NewV5().Principal(claims(t, `{"sub":"u","sid":"s","team_id":"t","roles":["r"]}`), credential.ZitadelAccessToken{})
	if err != nil || !p.HasRole("r", "t") {
		t.Fatal(p, err)
	}
}

func TestV5Principal(t *testing.T) {
	t.Parallel()
	p, err := dialect.NewV5().Principal(claims(t, `{"sub":"u","sid":"s","team_id":"t","roles":["admin"]}`), credential.ZitadelAccessToken{})
	if err != nil || !p.HasRole("admin", "t") || p.Kind() != dialect.UserKind() {
		t.Fatal(p, err)
	}
}

func TestNeedsAnIssuerAndAnAudience(t *testing.T) {
	t.Parallel()
	if err := (dialect.ZitadelExpectation{Issuer: "i"}).Validate(); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error(err)
	}
}

func TestMatches(t *testing.T) {
	t.Parallel()
	want := dialect.ZitadelExpectation{Issuer: "i", Audiences: []identifier.ZitadelAudience{"a"}}
	for in, ok := range map[string]bool{
		`{"iss":"i","aud":"a"}`:       true,
		`{"iss":"i","aud":["x","a"]}`: true,
		`{"iss":"i","aud":"a/"}`:      false,
		`{"iss":"i/","aud":"a"}`:      false,
		`{"iss":"i"}`:                 false,
	} {
		if err := want.Match(claims(t, in)); (err == nil) != ok {
			t.Error(in, err)
		}
	}
}

// The claims of signed access tokens of ZITADEL v4.2.0: no claim of the login.
// Only the audience tells a person from a machine.
func TestReads(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		claims jose.ZitadelClaims
		want   dialect.ZitadelPrincipalKind
	}{
		"person":                 {jose.ZitadelClaims{"sub": "1", "client_id": "2", "aud": []any{"9", "2", "7"}}, dialect.UserKind()},
		"machine":                {jose.ZitadelClaims{"sub": "3", "client_id": "job", "aud": []any{"7"}}, dialect.ServiceKind()},
		"no audience":            {jose.ZitadelClaims{"sub": "1", "client_id": "2"}, dialect.ServiceKind()},
		"own name is the sub":    {jose.ZitadelClaims{"sub": "job", "client_id": "job", "aud": []any{"job"}}, dialect.ServiceKind()},
		"no client_id, no login": {jose.ZitadelClaims{"sub": "1", "aud": []any{"7"}}, dialect.ServiceKind()},
	} {
		p, err := dialect.NewV4().Principal(c.claims, credential.ZitadelAccessToken{})
		if err != nil || p.Kind() != c.want {
			t.Error(name, p.Kind(), err)
		}
	}
}

func TestV5TellsAPersonWithoutASession(t *testing.T) {
	t.Parallel()
	api := []any{"https://api.example.com"}
	own := []any{"app"}
	for name, c := range map[string]struct {
		claims jose.ZitadelClaims
		want   dialect.ZitadelPrincipalKind
	}{
		"a delegation":                  {jose.ZitadelClaims{"sub": "1", "client_id": "app", "aud": api, "delegation_id": "d"}, dialect.UserKind()},
		"a token for the client":        {jose.ZitadelClaims{"sub": "1", "client_id": "app", "aud": own}, dialect.UserKind()},
		"a machine in its own audience": {jose.ZitadelClaims{"sub": "app", "client_id": "app", "aud": own}, dialect.ServiceKind()},
		"a machine with a delegation":   {jose.ZitadelClaims{"sub": "app", "client_id": "app", "aud": api, "delegation_id": "d"}, dialect.ServiceKind()},
		"another audience":              {jose.ZitadelClaims{"sub": "1", "client_id": "app", "aud": api}, dialect.ServiceKind()},
		"an empty delegation":           {jose.ZitadelClaims{"sub": "1", "client_id": "app", "aud": api, "delegation_id": ""}, dialect.ServiceKind()},
		"no client":                     {jose.ZitadelClaims{"sub": "1", "aud": []any{""}}, dialect.ServiceKind()},
	} {
		p, err := dialect.NewV5().Principal(c.claims, credential.ZitadelAccessToken{})
		if err != nil || p.Kind() != c.want {
			t.Error(name, p.Kind(), err)
		}
	}
}

func TestV4IgnoresADelegation(t *testing.T) {
	t.Parallel()
	claims := jose.ZitadelClaims{"sub": "1", "client_id": "app", "delegation_id": "d"}
	p, err := dialect.NewV4().Principal(claims, credential.ZitadelAccessToken{})
	if err != nil || p.Kind() != dialect.ServiceKind() {
		t.Error(p.Kind(), err)
	}
}

func TestReadsAnIntrospectedMachine(t *testing.T) {
	t.Parallel()
	login := []any{"pwd"}
	for _, c := range []struct {
		name   string
		claims jose.ZitadelClaims
		want   dialect.ZitadelPrincipalKind
	}{
		{"a machine", jose.ZitadelClaims{"sub": "3", "client_id": "job", "username": "job", "amr": login, "auth_time": 1700000000.0}, dialect.ServiceKind()},
		{"a person", jose.ZitadelClaims{"sub": "1", "client_id": "2@shop", "username": "ada", "amr": login, "auth_time": 1700000000.0}, dialect.UserKind()},
		{"a session", jose.ZitadelClaims{"sub": "1", "client_id": "ada", "username": "ada", "sid": "s", "amr": login, "auth_time": 1700000000.0}, dialect.UserKind()},
		{"a subject with a session", jose.ZitadelClaims{"sub": "job", "client_id": "job", "sid": "s", "amr": login, "auth_time": 1700000000.0}, dialect.ServiceKind()},
	} {
		p, err := dialect.NewV4().Principal(c.claims, credential.ZitadelAccessToken{})
		if err != nil || p.Kind() != c.want {
			t.Error(c.name, p.Kind(), err)
		}
	}
}

func TestAUsernameEqualToTheClientKeepsASessionAUser(t *testing.T) {
	t.Parallel()
	claims := jose.ZitadelClaims{"sub": "1", "client_id": "ada", "username": "ada", "sid": "s"}
	p, err := dialect.NewV4().Principal(claims, credential.ZitadelAccessToken{})
	if err != nil || p.Kind() != dialect.UserKind() {
		t.Error(p.Kind(), err)
	}
}

func TestRoleVectors(t *testing.T) {
	t.Parallel()
	type roleCase struct {
		Name, Dialect, Kind string
		Claims              jose.ZitadelClaims
		Team                identifier.ZitadelTeamID
		Roles               map[identifier.ZitadelRole][]identifier.ZitadelTeamID
	}
	token, _ := credential.NewAccessToken("t")
	for _, c := range []roleCase{
		{
			Name:    "v4 user",
			Dialect: "v4",
			Claims: jose.ZitadelClaims{
				"sub":       "1",
				"client_id": "2@shop",
				"amr": []any{
					"pwd",
				},
				"urn:zitadel:iam:user:resourceowner:id": "acme",
				"urn:zitadel:iam:org:project:roles": map[string]any{
					"admin": map[string]any{
						"acme": "acme.example.com",
					},
					"reader": map[string]any{
						"other": "other.example.com",
					},
				},
			},
			Kind: "user",
			Team: "acme",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{
				"admin": {
					"acme",
				},
				"reader": {
					"other",
				},
			},
		},
		{
			Name:    "v4 token without login claims",
			Dialect: "v4",
			Claims: jose.ZitadelClaims{
				"sub":       "1",
				"client_id": "2@shop",
			},
			Kind:  "service",
			Team:  "",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		},
		{
			Name:    "v4 introspected machine",
			Dialect: "v4",
			Claims: jose.ZitadelClaims{
				"sub":       "3",
				"client_id": "job",
				"username":  "job",
				"amr": []any{
					"pwd",
				},
				"auth_time": 1700000000,
			},
			Kind:  "service",
			Team:  "",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		},
		{
			Name:    "client credentials",
			Dialect: "v4",
			Claims: jose.ZitadelClaims{
				"sub":       "job",
				"client_id": "job",
				"amr": []any{
					"pwd",
				},
			},
			Kind:  "service",
			Team:  "",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		},
		{
			Name:    "v4 signed token of a person",
			Dialect: "v4",
			Claims: jose.ZitadelClaims{
				"sub":       "1",
				"client_id": "2",
				"aud": []any{
					"9",
					"2",
					"7",
				},
			},
			Kind:  "user",
			Team:  "",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		},
		{
			Name:    "v4 signed token of a machine",
			Dialect: "v4",
			Claims: jose.ZitadelClaims{
				"sub":       "3",
				"client_id": "job",
				"aud": []any{
					"7",
				},
			},
			Kind:  "service",
			Team:  "",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		},
		{
			Name:    "v4 personal access token",
			Dialect: "v4",
			Claims: jose.ZitadelClaims{
				"sub": "405716508086960131",
				"aud": []any{
					"405716530299404291",
					"405716530249072643",
				},
			},
			Kind:  "service",
			Team:  "",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		},
		{
			Name:    "v4 jwt-bearer machine",
			Dialect: "v4",
			Claims: jose.ZitadelClaims{
				"sub":       "405716508086960131",
				"client_id": "api-user",
				"username":  "api-user",
				"aud": []any{
					"405716530249072643",
				},
				"auth_time": 1798321896,
			},
			Kind:  "service",
			Team:  "",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		},
		{
			Name:    "v5 user with roles",
			Dialect: "v5",
			Claims: jose.ZitadelClaims{
				"sub":       "u1",
				"client_id": "app",
				"sid":       "z1",
				"team_id":   "acme",
				"roles": []any{
					"admin",
					"reader",
				},
			},
			Kind: "user",
			Team: "acme",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{
				"admin": {
					"acme",
				},
				"reader": {
					"acme",
				},
			},
		},
		{
			Name:    "v5 service",
			Dialect: "v5",
			Claims: jose.ZitadelClaims{
				"sub":       "svc",
				"client_id": "svc",
				"team_id":   "acme",
				"roles": []any{
					"writer",
				},
			},
			Kind: "service",
			Team: "acme",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{
				"writer": {
					"acme",
				},
			},
		},
		{
			Name:    "v5 person with its client in the audience",
			Dialect: "v5",
			Claims: jose.ZitadelClaims{
				"sub":       "svc-id",
				"client_id": "job",
				"aud": []any{
					"job",
				},
			},
			Kind:  "user",
			Team:  "",
			Roles: map[identifier.ZitadelRole][]identifier.ZitadelTeamID{},
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			var d dialect.ZitadelDialect = dialect.NewV4()
			if c.Dialect == "v5" {
				d = dialect.NewV5()
			}
			p, err := d.Principal(c.Claims, token)
			if err != nil {
				t.Fatal(c.Name, err)
			}
			if string(p.Kind()) != c.Kind || p.Team() != c.Team {
				t.Error(c.Name, p.Kind(), p.Team())
			}
			for role, teams := range c.Roles {
				for _, team := range teams {
					if !p.HasRole(role, team) {
						t.Error(c.Name, role, team)
					}
				}
			}
			for _, teams := range c.Roles {
				for _, team := range teams {
					for _, role := range p.Roles(team) {
						if !slices.Contains(c.Roles[role], team) {
							t.Error(c.Name, "extra", role, team)
						}
					}
				}
			}
			if len(c.Roles) == 0 && len(p.Roles(c.Team)) != 0 {
				t.Error(c.Name, p.Roles(c.Team))
			}
		})
	}
}

func TestHasRoleNeverPassesAnEmptyRoleOrARoleOfNoTeam(t *testing.T) {
	t.Parallel()
	v5, err := dialect.NewV5().Principal(claims(t, `{"sub":"u","auth_time":1,"roles":["admin",""]}`), credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	if v5.HasRole("admin", "") || v5.HasRole("admin", "t1") || v5.HasRole("", "") || v5.HasRole("", "t1") {
		t.Error(v5.Roles(""))
	}
	v4, err := dialect.NewV4().Principal(claims(t, `{"sub":"u","auth_time":1,"urn:zitadel:iam:org:project:roles":{"admin":{"":"x"},"":{"t1":"x"}}}`), credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	if v4.HasRole("admin", "") || v4.HasRole("", "") || v4.HasRole("", "t1") {
		t.Error(v4.Roles(""))
	}
}

func TestHasRoleStillPassesARoleOfATeam(t *testing.T) {
	t.Parallel()
	p, err := dialect.NewV5().Principal(claims(t, `{"sub":"u","auth_time":1,"team_id":"t1","roles":["admin"]}`), credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	if !p.HasRole("admin", "") || !p.HasRole("admin", "t1") || p.HasRole("admin", "t2") {
		t.Error(p.Roles(""))
	}
}

func TestSameCallerNeedsTheSameTeamsForEachRole(t *testing.T) {
	t.Parallel()
	one, err := dialect.NewV4().Principal(claims(t, `{"sub":"u","auth_time":1,"urn:zitadel:iam:org:project:roles":{"admin":{"t1":"x"}}}`), credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := dialect.NewV4().Principal(claims(t, `{"sub":"u","auth_time":1,"urn:zitadel:iam:org:project:roles":{"admin":{"t2":"x"}}}`), credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	if !requestctx.SameCaller(one, one) || requestctx.SameCaller(one, other) {
		t.Error(one.Roles(""), other.Roles(""))
	}
}

func TestHasScopeNeverPassesAnEmptyScope(t *testing.T) {
	t.Parallel()
	p, err := dialect.NewV4().Principal(claims(t, `{"sub":"u","auth_time":1,"scope":["a",""]}`), credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	if p.HasScope("") || !p.HasScope("a") || len(p.Scopes()) != 1 {
		t.Error(p.Scopes())
	}
}
