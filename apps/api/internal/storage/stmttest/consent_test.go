//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	consentUser  = "user_consent"
	consentOther = "user_consent_other"
	consentAPI   = "https://zitadel.example.com/api/v1"
)

// ensureConsentUsers stores two people in a new project.
func ensureConsentUsers(t *testing.T, d dialect) (projectID string) {
	t.Helper()
	projectID, schemaURL := ensureUserTestProject(t, d.stmts)
	require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, consentUser, "consent@example.com", "Consent User")))
	require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, consentOther, "consent-other@example.com", "Other User")))
	return projectID
}

func putConsent(t *testing.T, d dialect, projectID, userID, clientID, resource string, at time.Time, scopes ...string) domain.Consent {
	t.Helper()
	consent := domain.Consent{
		ProjectID:    projectID,
		UserID:       userID,
		ClientID:     clientID,
		Resource:     resource,
		Scopes:       scopes,
		Declined:     []string{"user.delete"},
		ClientDigest: "digest_1",
		SessionID:    "sess_1",
		UpdatedAt:    at,
		ExpiresAt:    at.Add(domain.ConsentTTL),
	}
	require.NoError(t, d.stmts.PutConsent(t.Context(), &consent))
	return consent
}

func TestConsentStatements_PutAndGet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		at := authRequestNow()
		consent := putConsent(t, d, projectID, consentUser, "client_1", consentAPI, at, "offline_access", "user.read")

		assert.True(t, domain.PrefixConsent.Matches(consent.ID), "id %q is not consent_-prefixed", consent.ID)
		assert.Equal(t, at, consent.CreatedAt, "a new consent was created when the person answered")
		assert.Equal(t, at, consent.UpdatedAt)

		got, err := d.stmts.GetConsent(t.Context(), projectID, consentUser, "client_1", consentAPI)
		require.NoError(t, err)
		assert.Equal(t, &consent, got)
	})
}

// A second answer replaces what the consent holds and keeps which consent it
// is: one row per person, client and API.
func TestConsentStatements_PutReplaces(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		first := authRequestNow()
		consent := putConsent(t, d, projectID, consentUser, "client_1", consentAPI, first, "user.read")

		later := first.Add(time.Hour)
		next := domain.Consent{
			ProjectID:    projectID,
			UserID:       consentUser,
			ClientID:     "client_1",
			Resource:     consentAPI,
			Scopes:       []string{"team.read", "user.read"},
			Declined:     []string{},
			ClientDigest: "digest_2",
			SessionID:    "sess_2",
			UpdatedAt:    later,
			ExpiresAt:    later.Add(domain.ConsentTTL),
		}
		require.NoError(t, d.stmts.PutConsent(t.Context(), &next))
		assert.Equal(t, consent.ID, next.ID)
		assert.Equal(t, first, next.CreatedAt)

		got, err := d.stmts.GetConsent(t.Context(), projectID, consentUser, "client_1", consentAPI)
		require.NoError(t, err)
		assert.Equal(t, &next, got)

		consents, err := d.stmts.ListUserConsents(t.Context(), projectID, consentUser)
		require.NoError(t, err)
		assert.Len(t, consents, 1)
	})
}

// A consent is the one of its person, client and API, in its project; a
// request that names no API has its own.
func TestConsentStatements_GetUnknownIsNoRowFound(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		putConsent(t, d, projectID, consentUser, "client_1", consentAPI, authRequestNow(), "user.read")

		for name, key := range map[string][4]string{
			"another person":  {projectID, consentOther, "client_1", consentAPI},
			"another client":  {projectID, consentUser, "client_2", consentAPI},
			"no API":          {projectID, consentUser, "client_1", ""},
			"another API":     {projectID, consentUser, "client_1", "https://zitadel.example.com/mcp"},
			"another project": {ensureProject(t, d.stmts), consentUser, "client_1", consentAPI},
		} {
			_, err := d.stmts.GetConsent(t.Context(), key[0], key[1], key[2], key[3])
			assert.ErrorIs(t, err, new(database.NoRowFoundError), name)
		}
	})
}

// A consent is given by a person of its project, with empty scopes read back
// empty.
func TestConsentStatements_PutNeedsThePerson(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		at := authRequestNow()
		unknown := domain.Consent{
			ProjectID: projectID, UserID: "user_unknown", ClientID: "client_1",
			UpdatedAt: at, ExpiresAt: at.Add(time.Hour),
		}
		assert.Error(t, d.stmts.PutConsent(t.Context(), &unknown))

		// Unset scopes are stored and read back empty on every dialect.
		none := domain.Consent{
			ProjectID: projectID, UserID: consentUser, ClientID: "client_1",
			UpdatedAt: at, ExpiresAt: at.Add(time.Hour),
		}
		require.NoError(t, d.stmts.PutConsent(t.Context(), &none))
		got, err := d.stmts.GetConsent(t.Context(), projectID, consentUser, "client_1", "")
		require.NoError(t, err)
		assert.Equal(t, []string{}, got.Scopes)
		assert.Equal(t, []string{}, got.Declined)
		assert.Equal(t, none.ID, got.ID)
	})
}

func TestConsentStatements_ListUserConsents(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		at := authRequestNow()
		older := putConsent(t, d, projectID, consentUser, "client_1", consentAPI, at, "user.read")
		newer := putConsent(t, d, projectID, consentUser, "client_2", consentAPI, at.Add(time.Minute), "team.read")
		putConsent(t, d, projectID, consentOther, "client_1", consentAPI, at, "user.read")

		consents, err := d.stmts.ListUserConsents(t.Context(), projectID, consentUser)
		require.NoError(t, err)
		assert.Equal(t, []*domain.Consent{&newer, &older}, consents, "the last answered first, and only the person's")

		consents, err = d.stmts.ListUserConsents(t.Context(), projectID, "user_unknown")
		require.NoError(t, err)
		assert.Empty(t, consents)
	})
}

// Revoking a consent ends the refresh grants its client holds for the
// person, and no one else's.
func TestConsentStatements_RevokeEndsTheClientsGrants(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		consent := putConsent(t, d, projectID, consentUser, "client_1", consentAPI, authRequestNow(), "user.read")
		grant := func(userID, clientID string) domain.RefreshGrant {
			g := domain.RefreshGrant{
				ProjectID: projectID, TokenID: "tkn_1", ClientID: clientID, UserID: userID,
				SessionID: "sess_1", ExpiresAt: authRequestNow().Add(time.Hour),
			}
			require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), &g))
			return g
		}
		ended := grant(consentUser, "client_1")
		otherClient := grant(consentUser, "client_2")
		otherPerson := grant(consentOther, "client_1")

		// Another person cannot revoke it.
		_, err := d.stmts.RevokeConsent(t.Context(), projectID, consentOther, consent.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		_, err = d.stmts.GetRefreshGrant(t.Context(), projectID, ended.ID)
		require.NoError(t, err, "a refused revoke ends nothing")

		revoked, err := d.stmts.RevokeConsent(t.Context(), projectID, consentUser, consent.ID)
		require.NoError(t, err)
		assert.Equal(t, &consent, revoked)

		_, err = d.stmts.GetConsent(t.Context(), projectID, consentUser, "client_1", consentAPI)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		_, err = d.stmts.GetRefreshGrant(t.Context(), projectID, ended.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "the client's grant for the person ended")
		for name, kept := range map[string]domain.RefreshGrant{"another client": otherClient, "another person": otherPerson} {
			_, err = d.stmts.GetRefreshGrant(t.Context(), projectID, kept.ID)
			assert.NoError(t, err, name)
		}

		_, err = d.stmts.RevokeConsent(t.Context(), projectID, consentUser, consent.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "a consent is revoked once")
	})
}

// Revoking a consent ends a code its client was issued for the person and
// has not redeemed: it would otherwise buy a token after the revoke. Another
// client's code, another person's, and a request without a code stay.
func TestConsentStatements_RevokeEndsTheClientsUnredeemedCodes(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		consent := putConsent(t, d, projectID, consentUser, "client_1", consentAPI, authRequestNow(), "user.read")
		request := func(clientID, userID, code string) domain.AuthRequest {
			r := createAuthRequestIn(t, d, projectID)
			if code == "" {
				return r
			}
			// createAuthRequestIn stores client_1; another client's request
			// is stored as such.
			if clientID != r.ClientID {
				r = domain.AuthRequest{
					ProjectID: projectID, ClientID: clientID, RedirectURI: r.RedirectURI, State: r.State,
					Scopes: r.Scopes, Issuer: r.Issuer, DeploymentID: r.DeploymentID, ReleaseID: r.ReleaseID,
					BindingHash: r.BindingHash, ExpiresAt: r.ExpiresAt,
				}
				require.NoError(t, d.stmts.CreateAuthRequest(t.Context(), &r))
			}
			setCode(&r, code)
			r.UserID = userID
			require.NoError(t, d.stmts.SetAuthRequestCode(t.Context(), &r, authRequestNow()))
			return r
		}
		ended := request("client_1", consentUser, "code-ended")
		otherClient := request("client_2", consentUser, "code-other-client")
		otherPerson := request("client_1", consentOther, "code-other-person")
		noCode := request("client_1", "", "")

		_, err := d.stmts.RevokeConsent(t.Context(), projectID, consentUser, consent.ID)
		require.NoError(t, err)

		_, err = d.stmts.RedeemAuthRequestCode(t.Context(), projectID, ended.CodeHash)
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "the client's code for the person buys nothing after the revoke")
		for name, kept := range map[string]domain.AuthRequest{"another client": otherClient, "another person": otherPerson} {
			_, err = d.stmts.RedeemAuthRequestCode(t.Context(), projectID, kept.CodeHash)
			assert.NoError(t, err, name)
		}
		_, err = d.stmts.GetAuthRequest(t.Context(), projectID, noCode.ID)
		assert.NoError(t, err, "a request no code was issued for is not the client's grant yet")
	})
}

// A revoke that meets a redemption in flight ends the grant that redemption
// makes: the redemption holds the code, the revoke waits for it, and the
// grant it commits is ended after the wait, not left behind.
func TestConsentStatements_RevokeEndsTheGrantOfARedemptionInFlight(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		if d.name == "sqlite" {
			t.Skip("sqlite runs one transaction at a time; interleaving not constructible")
		}
		projectID := ensureConsentUsers(t, d)
		consent := putConsent(t, d, projectID, consentUser, "client_1", consentAPI, authRequestNow(), "user.read")
		request := createAuthRequestIn(t, d, projectID)
		setCode(&request, "code-in-flight")
		request.UserID = consentUser
		require.NoError(t, d.stmts.SetAuthRequestCode(t.Context(), &request, authRequestNow()))

		var once sync.Once
		redeemed, commit := make(chan struct{}), make(chan struct{})
		release := sync.OnceFunc(func() { close(commit) })
		t.Cleanup(release)
		grant := domain.RefreshGrant{
			ProjectID: projectID, TokenID: "tkn_in_flight", ClientID: "client_1", UserID: consentUser,
			SessionID: "sess_1", ExpiresAt: authRequestNow().Add(time.Hour),
		}
		redeemErr := make(chan error, 1)
		go func() {
			// No require in here: it would leave the transaction open.
			redeemErr <- d.pool.Transaction(context.Background(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
				if _, err := tx.Statements().RedeemAuthRequestCode(ctx, projectID, request.CodeHash); err != nil {
					return err
				}
				g := grant
				if err := tx.Statements().CreateRefreshGrant(ctx, &g); err != nil {
					return err
				}
				grant.ID = g.ID
				// Once per attempt: spanner replays aborted attempts.
				once.Do(func() { close(redeemed) })
				<-commit
				return nil
			})
		}()
		select {
		case <-redeemed:
		case err := <-redeemErr:
			t.Fatalf("the redemption ended before it took its code: %v", err)
		}

		revokeErr := make(chan error, 1)
		go func() {
			_, err := d.stmts.RevokeConsent(context.Background(), projectID, consentUser, consent.ID)
			revokeErr <- err
		}()
		// Long enough for the revoke to reach the code the redemption holds.
		time.Sleep(300 * time.Millisecond)
		release()
		require.NoError(t, <-redeemErr)
		require.NoError(t, <-revokeErr)

		_, err := d.stmts.GetRefreshGrant(t.Context(), projectID, grant.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "the grant the redemption made ended with the consent")
	})
}

// Ending what a client holds for a person ends its grants and its unredeemed
// codes, and says how many grants that were. The consent stays, and so does
// what another client or another person holds.
func TestConsentStatements_EndClientGrants(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		at := authRequestNow()
		consent := putConsent(t, d, projectID, consentUser, "client_1", consentAPI, at, "user.read")
		grant := func(userID, clientID string) domain.RefreshGrant {
			g := domain.RefreshGrant{
				ProjectID: projectID, TokenID: "tkn_1", ClientID: clientID, UserID: userID,
				SessionID: "sess_1", ExpiresAt: at.Add(time.Hour),
			}
			require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), &g))
			return g
		}
		ended := []domain.RefreshGrant{grant(consentUser, "client_1"), grant(consentUser, "client_1")}
		kept := []domain.RefreshGrant{grant(consentUser, "client_2"), grant(consentOther, "client_1")}
		code := func(userID, value string) domain.AuthRequest {
			r := createAuthRequestIn(t, d, projectID)
			setCode(&r, value)
			r.UserID = userID
			require.NoError(t, d.stmts.SetAuthRequestCode(t.Context(), &r, at))
			return r
		}
		endedCode, keptCode := code(consentUser, "code-ended"), code(consentOther, "code-kept")

		grants, err := d.stmts.EndClientGrants(t.Context(), projectID, consentUser, "client_1")
		require.NoError(t, err)
		assert.Equal(t, int64(2), grants)

		for _, g := range ended {
			_, err = d.stmts.GetRefreshGrant(t.Context(), projectID, g.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		}
		for _, g := range kept {
			_, err = d.stmts.GetRefreshGrant(t.Context(), projectID, g.ID)
			assert.NoError(t, err, "%s of %s", g.ClientID, g.UserID)
		}
		_, err = d.stmts.RedeemAuthRequestCode(t.Context(), projectID, endedCode.CodeHash)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		_, err = d.stmts.RedeemAuthRequestCode(t.Context(), projectID, keptCode.CodeHash)
		assert.NoError(t, err)
		got, err := d.stmts.GetConsent(t.Context(), projectID, consentUser, "client_1", consentAPI)
		require.NoError(t, err)
		assert.Equal(t, &consent, got)

		grants, err = d.stmts.EndClientGrants(t.Context(), projectID, consentUser, "client_1")
		require.NoError(t, err, "a client that holds nothing is no error")
		assert.Zero(t, grants)
	})
}

// Ending a person's grants ends every grant and unredeemed code of theirs,
// a client's that never asked for consent included, and every consent.
// Another person's stay.
func TestConsentStatements_EndUserGrants(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureConsentUsers(t, d)
		at := authRequestNow()
		putConsent(t, d, projectID, consentUser, "client_1", consentAPI, at, "user.read")
		putConsent(t, d, projectID, consentOther, "client_1", consentAPI, at, "user.read")
		grant := func(userID, clientID string) domain.RefreshGrant {
			g := domain.RefreshGrant{
				ProjectID: projectID, TokenID: "tkn_1", ClientID: clientID, UserID: userID,
				SessionID: "sess_1", ExpiresAt: at.Add(time.Hour),
			}
			require.NoError(t, d.stmts.CreateRefreshGrant(t.Context(), &g))
			return g
		}
		consented := grant(consentUser, "client_1")
		firstParty := grant(consentUser, "client_first_party")
		otherPerson := grant(consentOther, "client_1")
		code := func(userID, value string) domain.AuthRequest {
			r := createAuthRequestIn(t, d, projectID)
			setCode(&r, value)
			r.UserID = userID
			require.NoError(t, d.stmts.SetAuthRequestCode(t.Context(), &r, at))
			return r
		}
		ended := code(consentUser, "code-ended")
		kept := code(consentOther, "code-kept")

		grants, err := d.stmts.EndUserGrants(t.Context(), projectID, consentUser)
		require.NoError(t, err)
		assert.Equal(t, int64(2), grants, "the person's two grants ended")

		consents, err := d.stmts.ListUserConsents(t.Context(), projectID, consentUser)
		require.NoError(t, err)
		assert.Empty(t, consents, "every consent of the person ended")
		for name, g := range map[string]domain.RefreshGrant{"a consented client": consented, "a first-party client": firstParty} {
			_, err = d.stmts.GetRefreshGrant(t.Context(), projectID, g.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), name)
		}
		_, err = d.stmts.RedeemAuthRequestCode(t.Context(), projectID, ended.CodeHash)
		assert.ErrorIs(t, err, new(database.NoRowFoundError), "the person's code buys nothing after the end")

		_, err = d.stmts.GetRefreshGrant(t.Context(), projectID, otherPerson.ID)
		assert.NoError(t, err, "another person's grant stays")
		_, err = d.stmts.GetConsent(t.Context(), projectID, consentOther, "client_1", consentAPI)
		assert.NoError(t, err, "another person's consent stays")
		_, err = d.stmts.RedeemAuthRequestCode(t.Context(), projectID, kept.CodeHash)
		assert.NoError(t, err, "another person's code stays")

		grants, err = d.stmts.EndUserGrants(t.Context(), projectID, consentUser)
		require.NoError(t, err, "a person with nothing left is no error")
		assert.Zero(t, grants)
	})
}

// The stored clients of a list are the ones an application of the project
// holds, each with its application's newest document.
func TestConsentStatements_ListStoredClients(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		clientID := "shop-" + uniqueSuffix(t)
		application := createApplication(t, d.stmts, projectID, "shop-"+uniqueSuffix(t), &domain.ApplicationClient{Slug: "web", ClientID: clientID})

		got, err := d.stmts.ListStoredClients(t.Context(), projectID, []string{clientID, "client_not_stored"})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, clientID, got[0].ClientID)
		assert.Equal(t, "web", got[0].Slug)
		assert.JSONEq(t, string(application.Document), string(got[0].Document))
	})
}
