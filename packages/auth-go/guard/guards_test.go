package guard_test

import (
	"context"
	"errors"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/telemetry"
	"net/http"
	"testing"
	"time"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/testkit"
)

func parts() guard.ZitadelGuardParts {
	return guard.ZitadelGuardParts{Dialect: dialect.NewV4(), Clock: time.Now, MFAValues: []string{"mfa"}}
}

func TestBuiltInGuards(t *testing.T) {
	t.Parallel()
	guards := guard.NewGuards(parts())
	ada := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithRole("admin"))
	as := func() *http.Request { return ada.Request(http.MethodGet, "/admin") }
	admin, err := guards.Role("admin", guard.InTeam("acme"))
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, _ := guards.Role("admin", guard.InTeam("other"))
	strong, _ := guards.StepUp(authorize.ZitadelAssurance{MFA: true})
	reject, _ := guards.Reject()
	both, _ := guard.All(guards.Login(), admin)
	neither, _ := guard.All(guards.Login(), elsewhere)
	for name, c := range map[string]struct {
		g      guard.ZitadelGuard
		r      *http.Request
		status int
	}{
		"login":             {guards.Login(), as(), 299},
		"no session":        {guards.Login(), get(), 401},
		"role":              {admin, as(), 299},
		"role elsewhere":    {elsewhere, as(), 403},
		"reject":            {reject, as(), 299},
		"reject no session": {reject, get(), 401},
		"step up":           {strong, as(), 401},
		"all":               {both, as(), 299},
		"all refuses":       {neither, as(), 403},
	} {
		w := serve(c.g, c.r)
		if w.Code != c.status {
			t.Error(name, w.Code)
		}
		if name == "step up" && w.Header().Get("WWW-Authenticate") != `Bearer error="insufficient_user_authentication", acr_values="mfa"` {
			t.Error(w.Header().Get("WWW-Authenticate"))
		}
	}
	if _, err := guard.All(); err == nil {
		t.Error("empty")
	}
	if _, err := guards.Role(""); err == nil {
		t.Error("role")
	}
	if _, err := guards.StepUp(authorize.ZitadelAssurance{}); err == nil {
		t.Error("assurance")
	}
}

func TestActorGuard(t *testing.T) {
	t.Parallel()
	guards := guard.NewGuards(parts())
	as := func(actor identifier.ZitadelUserID) *http.Request {
		s := testkit.NewFakeUser("ada").Session()
		s.Actor = actor
		if actor != "" {
			s.Claims["act"] = map[string]any{"sub": string(actor)}
		}
		r := get()
		return r.WithContext(session.WithSession(r.Context(), s))
	}
	support := func(actor identifier.ZitadelUserID) bool { return actor == "support" }
	for name, c := range map[string]struct {
		g      guard.ZitadelGuard
		actor  identifier.ZitadelUserID
		status int
	}{
		"nobody acts":   {guards.Actor(nil), "", 299},
		"acting":        {guards.Actor(nil), "support", 403},
		"allowed actor": {guards.Actor(support), "support", 299},
		"other actor":   {guards.Actor(support), "eve", 403},
	} {
		if w := serve(c.g, as(c.actor)); w.Code != c.status {
			t.Error(name, w.Code)
		}
	}
}

func TestARefusalWithoutACauseIsRecorded(t *testing.T) {
	t.Parallel()
	var got []error
	p := parts()
	p.Observer = func(ctx context.Context, _ string) (context.Context, port.ZitadelOperationEnd) {
		return ctx, func(err error, _ ...telemetry.ZitadelAttribute) { got = append(got, err) }
	}
	owner, err := guard.NewGuards(p).Role("owner")
	if err != nil {
		t.Fatal(err)
	}
	serve(owner, testkit.NewFakeUser("ada").Request(http.MethodGet, "/"))
	if len(got) != 1 || failure.CodeOf(got[0]) != failure.CodePermissionMissing {
		t.Fatal(got)
	}
}

type broken struct{ err error }

func (b broken) Decide(context.Context, []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	return nil, b.err
}

type decides bool

func (d decides) Decide(_ context.Context, q []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	out := make([]permission.ZitadelAnswer, len(q))
	for i := range out {
		out[i].Allowed = bool(d)
	}
	return out, nil
}

func TestPermissionGuard(t *testing.T) {
	t.Parallel()
	ada := testkit.NewFakeUser("ada", testkit.WithRole("admin"), testkit.WithScope("orders:read"), testkit.WithTeam("acme"))
	object := permission.WithObject(permission.ZitadelObjectRef{Type: "order", ID: "1"})
	for name, c := range map[string]struct {
		decider permission.ZitadelDecider
		subject permission.ZitadelSubject
		options []permission.ZitadelQuestionOption
		status  int
	}{
		"scope":          {nil, permission.Scope("orders:read"), nil, 299},
		"missing scope":  {nil, permission.Scope("admin"), nil, 403},
		"action allowed": {decides(true), permission.Action("edit"), nil, 299},
		"action refused": {decides(false), permission.Action("edit"), nil, 403},
		"decider down":   {broken{failure.New(failure.CodeServerUnavailable)}, permission.Action("edit"), nil, 503},
		"decider broken": {broken{errors.New("boom")}, permission.Action("edit"), nil, 403},
		"object allowed": {decides(true), permission.Action("edit"), []permission.ZitadelQuestionOption{object}, 299},
	} {
		p := parts()
		p.Decider = c.decider
		g, err := guard.NewGuards(p).Permission(c.subject, c.options...)
		if err != nil {
			t.Fatal(name, err)
		}
		if w := serve(g, ada.Request(http.MethodGet, "/")); w.Code != c.status {
			t.Error(name, w.Code)
		}
	}
	guards := guard.NewGuards(parts())
	if _, err := guards.Permission(permission.Action("edit")); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("an action without a decider", err)
	}
	if _, err := guards.Permission(permission.Scope("a"), object); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("an object without a decider", err)
	}
}
