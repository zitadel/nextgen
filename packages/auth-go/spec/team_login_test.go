package authspec_test

import (
	"strings"
	"testing"

	"go.zitadel.com/auth/login"
)

func TestALoginForATeamAsksForTheTeam(t *testing.T) {
	t.Parallel()
	redirect, err := newApp(t, "zitadel").auth.Login().Start(t.Context(), login.ZitadelLoginStartOptions{Team: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	to := redirect.Location
	if !strings.Contains(to.Query().Get("scope"), "urn:zitadel:iam:org:id:acme") {
		t.Fatal(to)
	}
}

func TestALoginWithoutATeamAsksForNone(t *testing.T) {
	t.Parallel()
	redirect, err := newApp(t, "zitadel").auth.Login().Start(t.Context(), login.ZitadelLoginStartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if scope := redirect.Location.Query().Get("scope"); strings.Contains(scope, "urn:zitadel:iam:org:id:") {
		t.Fatal(scope)
	}
}
