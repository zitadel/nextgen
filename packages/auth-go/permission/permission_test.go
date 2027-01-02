package permission_test

import (
	"context"
	"errors"
	"testing"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/permission"
)

func principal(t *testing.T) dialect.ZitadelPrincipal {
	t.Helper()
	p, err := dialect.NewV4().Principal(jose.ZitadelClaims{
		"sub": "ada", "auth_time": float64(1), "scope": "orders:read",
		"urn:zitadel:iam:user:resourceowner:id": "acme",
		"urn:zitadel:iam:org:project:roles":     map[string]any{"admin": map[string]any{"acme": "x"}},
	}, credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type allow struct{ answers int }

func (a allow) Decide(context.Context, []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	out := make([]permission.ZitadelAnswer, a.answers)
	for i := range out {
		out[i].Allowed = true
	}
	return out, nil
}

func TestDecide(t *testing.T) {
	t.Parallel()
	p := principal(t)
	object := &permission.ZitadelObjectRef{Type: "document", ID: "42"}
	questions := []permission.ZitadelQuestion{
		{Principal: p, Subject: permission.Role("admin")},
		{Principal: p, Subject: permission.Role("admin"), Team: "other"},
		{Principal: p, Subject: permission.Scope("orders:read")},
		{Principal: p, Subject: permission.Action("edit"), Object: object},
		{Principal: dialect.ZitadelPrincipal{}, Subject: permission.Role("admin")},
	}
	got, err := permission.Decide(t.Context(), allow{1}, questions)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false, true, true, false} {
		if got[i].Allowed != want {
			t.Error(i, got[i])
		}
	}
	for name, own := range map[string]permission.ZitadelDecider{"none": nil, "short answer": allow{0}} {
		got, err := permission.Decide(t.Context(), own, questions)
		if err == nil || got[0].Allowed || got[3].Allowed {
			t.Error(name, got, err)
		}
	}
	if _, err := permission.Decide(t.Context(), nil, questions[3:4]); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
	if _, err := (permission.ZitadelScopeDecider{}).Decide(t.Context(), questions[:1]); err == nil {
		t.Fatal("role for the scope decider")
	}
}

// A role belongs to a team. Without an active team, no role counts.
func TestNeverCountsARoleOfSomeTeamWhenTheCallerHasNoTeam(t *testing.T) {
	t.Parallel()
	p, err := dialect.NewV4().Principal(jose.ZitadelClaims{
		"sub": "ada", "auth_time": float64(1),
		"urn:zitadel:iam:org:project:roles": map[string]any{"admin": map[string]any{"acme": "x"}},
	}, credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := permission.ZitadelRoleDecider{}.Decide(t.Context(), []permission.ZitadelQuestion{{Principal: p, Subject: permission.Role("admin")}})
	if err != nil || got[0].Allowed {
		t.Error(got, err)
	}
}

func TestKeepsRolesAndScopesApart(t *testing.T) {
	t.Parallel()
	p := principal(t)
	got, err := permission.Decide(t.Context(), allow{1}, []permission.ZitadelQuestion{
		{Principal: p, Subject: permission.Role("admin")},
		{Principal: p, Subject: permission.Scope("admin")},
		{Principal: p, Subject: permission.Role("orders:read")},
	})
	if err != nil || !got[0].Allowed || got[1].Allowed || got[2].Allowed {
		t.Error(got, err)
	}
}

func TestLooksAtTheNamedTeam(t *testing.T) {
	t.Parallel()
	got, err := permission.Decide(t.Context(), nil, []permission.ZitadelQuestion{{Principal: principal(t), Subject: permission.Role("admin"), Team: "other"}})
	if err != nil || got[0].Allowed {
		t.Error(got, err)
	}
}

func TestGivesAnActionToTheOwnDecider(t *testing.T) {
	t.Parallel()
	got, err := permission.Decide(t.Context(), allow{1}, []permission.ZitadelQuestion{
		{Principal: principal(t), Subject: permission.Action("edit"), Object: &permission.ZitadelObjectRef{Type: "document", ID: "42"}},
	})
	if err != nil || len(got) != 1 || !got[0].Allowed {
		t.Error(got, err)
	}
}

func TestGivesConfigInvalidForAQuestionThatNothingCanAnswer(t *testing.T) {
	t.Parallel()
	p := principal(t)
	for _, q := range []permission.ZitadelQuestion{
		{Principal: p, Subject: permission.Action("read")},
		{Principal: p, Subject: permission.Role("a"), Object: &permission.ZitadelObjectRef{Type: "document", ID: "1"}},
	} {
		if _, err := permission.Decide(t.Context(), nil, []permission.ZitadelQuestion{q}); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(err)
		}
	}
}

func TestDeniesWhenADeciderAnswersNothing(t *testing.T) {
	t.Parallel()
	_, err := permission.Decide(t.Context(), allow{0}, []permission.ZitadelQuestion{{Principal: principal(t), Subject: permission.Action("read")}})
	if !errors.Is(err, failure.CodeServerRefused) {
		t.Error(err)
	}
}

func TestRefusesARoleQuestionToTheScopeDecider(t *testing.T) {
	t.Parallel()
	_, err := permission.ZitadelScopeDecider{}.Decide(t.Context(), []permission.ZitadelQuestion{{Principal: principal(t), Subject: permission.Role("admin")}})
	if !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error(err)
	}
}

func TestRefusesARoleThatBelongsToNoTeam(t *testing.T) {
	t.Parallel()
	p, err := dialect.NewV4().Principal(jose.ZitadelClaims{
		"sub": "ada", "auth_time": float64(1),
		"urn:zitadel:iam:org:project:roles": map[string]any{"admin": map[string]any{}},
	}, credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := permission.ZitadelRoleDecider{}.Decide(t.Context(), []permission.ZitadelQuestion{{Principal: p, Subject: permission.Role("admin")}})
	if err != nil || got[0].Allowed {
		t.Error(got, err)
	}
}

type claimsDecider struct{}

func (claimsDecider) Decide(_ context.Context, questions []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	out := make([]permission.ZitadelAnswer, len(questions))
	for i := range out {
		out[i].Allowed = true
	}
	return out, nil
}

func (claimsDecider) Answers() []string { return []string{"role", "scope"} }

func TestRefusesAnEmptyNameEvenWhenTheApplicationSaysYes(t *testing.T) {
	t.Parallel()
	p := principal(t)
	for _, subject := range []permission.ZitadelSubject{permission.Role(""), permission.Scope(""), permission.Action("")} {
		got, err := permission.Decide(t.Context(), claimsDecider{}, []permission.ZitadelQuestion{{Principal: p, Subject: subject}})
		if !errors.Is(err, failure.CodeConfigInvalid) || got[0].Allowed {
			t.Error(subject, got, err)
		}
	}
}
