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
	"go.zitadel.com/auth/internal/vectors"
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

func TestServiceIsNeverTakenForAUser(t *testing.T) {
	t.Parallel()
	for _, in := range []string{`{"sub":"job","client_id":"job","auth_time":1}`, `{"sub":"123","client_id":"job"}`} {
		p, err := dialect.NewV4().Principal(claims(t, in), credential.ZitadelAccessToken{})
		if err != nil || p.Kind() != dialect.ServiceKind() {
			t.Error(in, p.Kind(), err)
		}
	}
	if _, err := dialect.NewV4().Principal(claims(t, `{}`), credential.ZitadelAccessToken{}); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Error(err)
	}
}

func TestScopes(t *testing.T) {
	t.Parallel()
	got := ids.Strings(dialect.NewV4().Scopes("acme", "entra", []identifier.ZitadelProjectID{"7"}))
	for _, want := range []string{"urn:zitadel:iam:org:id:acme", "urn:zitadel:iam:org:idp:id:entra", "urn:zitadel:iam:org:project:id:7:aud"} {
		if !slices.Contains(got, want) {
			t.Error(want, got)
		}
	}
	if len(dialect.NewV5().Scopes("", "", nil)) != 0 {
		t.Error("v5 adds nothing")
	}
}

func TestV5Principal(t *testing.T) {
	t.Parallel()
	p, err := dialect.NewV5().Principal(claims(t, `{"sub":"u","sid":"s","team_id":"t","roles":["admin"]}`), credential.ZitadelAccessToken{})
	if err != nil || !p.HasRole("admin", "t") || p.Kind() != dialect.UserKind() {
		t.Fatal(p, err)
	}
}

func TestExpectation(t *testing.T) {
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
	if err := (dialect.ZitadelExpectation{Issuer: "i"}).Validate(); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error(err)
	}
}

// The claims of signed access tokens of ZITADEL v4.2.0: no claim of the login.
// Only the audience tells a person from a machine.
func TestASignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience(t *testing.T) {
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

func TestAnIntrospectedMachineIsNotAUser(t *testing.T) {
	t.Parallel()
	machine := jose.ZitadelClaims{"sub": "3", "client_id": "job", "username": "job", "amr": []any{"pwd"}, "auth_time": 1700000000.0}
	person := jose.ZitadelClaims{"sub": "1", "client_id": "2@shop", "username": "ada", "amr": []any{"pwd"}, "auth_time": 1700000000.0}
	for want, claims := range map[dialect.ZitadelPrincipalKind]jose.ZitadelClaims{dialect.ServiceKind(): machine, dialect.UserKind(): person} {
		p, err := dialect.NewV4().Principal(claims, credential.ZitadelAccessToken{})
		if err != nil || p.Kind() != want {
			t.Error(claims["username"], p.Kind(), err)
		}
	}
}

func TestRoleVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		Cases []struct {
			Name, Dialect, Kind string
			Claims              jose.ZitadelClaims
			Team                identifier.ZitadelTeamID
			Roles               map[identifier.ZitadelRole][]identifier.ZitadelTeamID
		}
	}
	vectors.Load(t, "roles.json", &v)
	token, _ := credential.NewAccessToken("t")
	for _, c := range v.Cases {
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
	}
}
