//go:build postgres_integration || spanner_integration || sqlite_integration

package stmttest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestTokenStatements_CreateKeepsPresetTokenID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		userID := "usr-tok-preset-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Preset Token User")))

		// Spanner ReadWriteTransaction may retry after abort with the same
		// *Token after CreateToken already minted TokenID on the first attempt.
		wantID := "tkn_preset-" + uniqueSuffix(t)
		oidcSess := "oidc-preset-" + uniqueSuffix(t)
		tok := &domain.Token{
			ProjectID:     projectID,
			TokenID:       wantID,
			UserID:        userID,
			Type:          domain.TokenTypeOIDCAccessToken,
			OIDCSessionID: &oidcSess,
			Scope:         []string{"openid"},
		}
		require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
		t.Cleanup(func() {
			_ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID)
		})
		assert.Equal(t, wantID, tok.TokenID)
		got, err := d.stmts.GetTokenByID(t.Context(), projectID, wantID)
		require.NoError(t, err)
		assert.Equal(t, wantID, got.TokenID)
	})
}

func TestTokenStatements_GetByID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("returns_created_token", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-tok-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Token User")))

			exp := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
			oidcSess := "2001"
			tok := &domain.Token{
				ProjectID:     projectID,
				UserID:        userID,
				Type:          domain.TokenTypeOIDCAccessToken,
				OIDCSessionID: &oidcSess,
				Scope:         []string{"openid", "profile"},
				ExpiresAt:     &exp,
			}
			require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
			require.NotEmpty(t, tok.TokenID)
			t.Cleanup(func() {
				_ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID)
			})

			got, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
			require.NoError(t, err)
			assert.Equal(t, projectID, got.ProjectID)
			assert.Equal(t, tok.TokenID, got.TokenID)
			assert.Equal(t, userID, got.UserID)
			assert.Equal(t, domain.TokenTypeOIDCAccessToken, got.Type)
			require.NotNil(t, got.OIDCSessionID)
			assert.Equal(t, oidcSess, *got.OIDCSessionID)
			assert.Equal(t, []string{"openid", "profile"}, got.Scope)
			require.NotNil(t, got.ExpiresAt)
			assert.True(t, exp.Equal(*got.ExpiresAt))
			assert.False(t, got.CreatedAt.IsZero())
		})

		t.Run("missing_returns_NoRowFoundError", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			_, err := d.stmts.GetTokenByID(t.Context(), projectID, "999999")
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}

func TestTokenStatements_List_CursorNilExpiresAt(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		userID := "usr-tok-cur-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Cursor User")))

		ids := make([]string, 0, 3)
		for range 3 {
			tok := &domain.Token{
				ProjectID:  projectID,
				UserID:     userID,
				Type:       domain.TokenTypePersonalAccessToken,
				ExpiresAt:  nil,
				SecretHash: domain.HashSecret(uniqueSuffix(t)),
			}
			require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
			require.NotEmpty(t, tok.TokenID)
			ids = append(ids, tok.TokenID)
			tokenID := tok.TokenID
			t.Cleanup(func() {
				_ = d.stmts.DeleteTokenByID(context.Background(), projectID, tokenID)
			})
		}

		page := database.Page[domain.TokenField]{
			Limit: 1,
			OrderBy: database.OrderBy[domain.TokenField]{
				Columns: []database.Column[domain.TokenField]{
					database.Col(domain.TokenFieldExpiresAt),
					database.Col(domain.TokenFieldTokenID),
				},
				Direction: database.OrderAsc,
			},
		}
		filter := database.And(
			database.Equal(database.Col(domain.TokenFieldProjectID), projectID),
			database.Equal(database.Col(domain.TokenFieldUserID), userID),
		)

		first, err := d.stmts.ListTokens(t.Context(), &database.ListOptions[domain.TokenField]{
			Filter:     filter,
			Pagination: page,
		})
		require.NoError(t, err)
		require.Len(t, first.Items, 1)
		require.NotEmpty(t, first.NextCursor)
		assert.Contains(t, ids, first.Items[0].TokenID)

		page.Cursor = first.NextCursor
		second, err := d.stmts.ListTokens(t.Context(), &database.ListOptions[domain.TokenField]{
			Filter:     filter,
			Pagination: page,
		})
		require.NoError(t, err)
		require.Len(t, second.Items, 1)
		assert.NotEqual(t, first.Items[0].TokenID, second.Items[0].TokenID)
		assert.Contains(t, ids, second.Items[0].TokenID)
	})
}

// TestTokenStatements_Revocation pins the revocation contract every dialect
// owes the token verifier (ADR 037): revoking deletes the record, so the
// verifier can no longer resolve the token and the table keeps no rows that
// grant nothing.
func TestTokenStatements_Revocation(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("revoked_record_is_gone", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-rev-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Revoke User")))

			sessionID := "sess-rev-" + uniqueSuffix(t)
			tok := &domain.Token{
				ProjectID: projectID,
				UserID:    userID,
				Type:      domain.TokenTypeSessionToken,
				SessionID: &sessionID,
				Scope:     []string{},
			}
			require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
			t.Cleanup(func() {
				_ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID)
			})

			// A fresh record is active.
			got, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
			require.NoError(t, err)
			assert.True(t, got.Active(time.Now()), "a fresh record grants its token")

			require.NoError(t, d.stmts.DeleteTokenByID(t.Context(), projectID, tok.TokenID))

			// The record is gone, so the verifier resolves nothing.
			_, err = d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))

			// Revoking again is a no-op rather than an error.
			require.NoError(t, d.stmts.DeleteTokenByID(t.Context(), projectID, tok.TokenID))
		})

		t.Run("revoking_a_session_deletes_the_tokens_it_issued", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-rev-sess-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Session Revoke User")))

			sessionID := "sess-multi-" + uniqueSuffix(t)
			otherSessionID := "sess-other-" + uniqueSuffix(t)
			newSessionToken := func(session string) *domain.Token {
				tok := &domain.Token{
					ProjectID: projectID,
					UserID:    userID,
					Type:      domain.TokenTypeSessionToken,
					SessionID: &session,
					Scope:     []string{},
				}
				require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
				t.Cleanup(func() {
					_ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID)
				})
				return tok
			}
			// Two tokens on the session (a rotation would leave exactly this).
			first, second := newSessionToken(sessionID), newSessionToken(sessionID)
			untouched := newSessionToken(otherSessionID)

			require.NoError(t, d.stmts.DeleteTokensBySessionID(t.Context(), projectID, sessionID))

			for _, tok := range []*domain.Token{first, second} {
				_, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
				assert.ErrorIs(t, err, new(database.NoRowFoundError))
			}

			// Another session's token is untouched.
			_, err := d.stmts.GetTokenByID(t.Context(), projectID, untouched.TokenID)
			assert.NoError(t, err)
		})

		t.Run("expired_record_is_inactive_without_revocation", func(t *testing.T) {
			projectID, schemaURL := ensureUserTestProject(t, d.stmts)
			userID := "usr-exp-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Expired User")))

			past := time.Now().Add(-time.Hour)
			sessionID := "sess-exp-" + uniqueSuffix(t)
			tok := &domain.Token{
				ProjectID: projectID,
				UserID:    userID,
				Type:      domain.TokenTypeSessionToken,
				SessionID: &sessionID,
				Scope:     []string{},
				ExpiresAt: &past,
			}
			require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
			t.Cleanup(func() {
				_ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID)
			})

			got, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
			require.NoError(t, err)
			assert.False(t, got.Active(time.Now()), "an expired record grants nothing even unrevoked")
		})

		t.Run("revoking_an_unknown_token_is_a_no_op", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			assert.NoError(t, d.stmts.DeleteTokenByID(t.Context(), projectID, "tkn-does-not-exist"))
		})

		t.Run("project_credentials_are_storable_and_revocable", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)

			for _, tokenType := range []domain.TokenType{
				domain.TokenTypeProjectToken,
				domain.TokenTypeProjectPreview,
			} {
				t.Run(tokenType.String(), func(t *testing.T) {
					// A project credential authenticates software: no user, no session.
					tok := &domain.Token{
						ProjectID: projectID,
						Type:      tokenType,
						Scope:     []string{"project.read"},
					}
					require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
					require.NotEmpty(t, tok.TokenID, "persisting mints the jti that makes the secret revocable")
					t.Cleanup(func() {
						_ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID)
					})

					got, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
					require.NoError(t, err)
					assert.Equal(t, tokenType, got.Type)
					assert.Empty(t, got.UserID)
					assert.Nil(t, got.SessionID)
					assert.True(t, got.Active(time.Now()))

					require.NoError(t, d.stmts.DeleteTokenByID(t.Context(), projectID, tok.TokenID))
					_, err = d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
					assert.ErrorIs(t, err, new(database.NoRowFoundError))
				})
			}
		})
	})
}

// TestTokenStatements_ListProjectPreview pins the lookup the publishable key
// rides on: the console runtime document resolves the project's preview
// credential per request, so it has to find the existing record by type
// instead of minting a row per request.
func TestTokenStatements_ListProjectPreview(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)

		newToken := func(tokenType domain.TokenType) *domain.Token {
			tok := &domain.Token{
				ProjectID: projectID,
				Type:      tokenType,
				Scope:     []string{"project.read"},
			}
			require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
			t.Cleanup(func() {
				_ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID)
			})
			return tok
		}
		preview := newToken(domain.TokenTypeProjectPreview)
		newToken(domain.TokenTypeProjectToken)

		listPreview := func() *database.ListResult[*domain.Token] {
			result, err := d.stmts.ListTokens(t.Context(), &database.ListOptions[domain.TokenField]{
				Filter: database.And(
					database.Equal(database.Col(domain.TokenFieldProjectID), projectID),
					database.Equal(database.Col(domain.TokenFieldType), domain.TokenTypeProjectPreview.String()),
				),
				Pagination: database.Page[domain.TokenField]{
					Limit: 1,
					OrderBy: database.OrderBy[domain.TokenField]{
						Columns: []database.Column[domain.TokenField]{
							database.Col(domain.TokenFieldCreatedAt),
							database.Col(domain.TokenFieldTokenID),
						},
					},
				},
			})
			require.NoError(t, err)
			return result
		}

		found := listPreview()
		require.Len(t, found.Items, 1, "the project token must not answer a preview lookup")
		assert.Equal(t, preview.TokenID, found.Items[0].TokenID)
		assert.Equal(t, domain.TokenTypeProjectPreview, found.Items[0].Type)

		// Revoked, the lookup comes back empty and the caller mints a new one.
		require.NoError(t, d.stmts.DeleteTokenByID(t.Context(), projectID, preview.TokenID))
		assert.Empty(t, listPreview().Items)
	})
}

// A personal access token's record keeps its name, the hash of its secret
// and its creating client, lists by its owner, and goes with its owner
// (ADR 095 §1, §3, §4).
func TestTokenStatements_PersonalAccessToken(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		owner := "usr-pat-" + uniqueSuffix(t)
		other := "usr-pat-other-" + uniqueSuffix(t)
		for _, id := range []string{owner, other} {
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, id, id+"@example.com", "PAT User")))
			t.Cleanup(func() { _ = d.stmts.DeleteUserByID(context.Background(), projectID, id) })
		}

		exp := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
		newPAT := func(userID, name string) *domain.Token {
			tok := &domain.Token{
				ProjectID:  projectID,
				UserID:     userID,
				Type:       domain.TokenTypePersonalAccessToken,
				Name:       name,
				Scope:      []string{"project.read"},
				ExpiresAt:  &exp,
				SecretHash: domain.HashSecret(name),
				ClientID:   "client_cli",
			}
			require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
			return tok
		}
		first := newPAT(owner, "Deploy from CI")
		second := newPAT(owner, "Nightly report")
		newPAT(other, "Someone else's")

		got, err := d.stmts.GetTokenByID(t.Context(), projectID, first.TokenID)
		require.NoError(t, err)
		assert.Equal(t, "Deploy from CI", got.Name)
		assert.Equal(t, domain.HashSecret("Deploy from CI"), got.SecretHash)
		assert.Equal(t, "client_cli", got.ClientID)
		assert.Equal(t, domain.TokenTypePersonalAccessToken, got.Type)
		assert.Equal(t, owner, got.UserID)

		listOwner := func() []*domain.Token {
			result, err := d.stmts.ListTokens(t.Context(), &database.ListOptions[domain.TokenField]{
				Filter: database.And(
					database.Equal(database.Col(domain.TokenFieldProjectID), projectID),
					database.Equal(database.Col(domain.TokenFieldUserID), owner),
					database.Equal(database.Col(domain.TokenFieldType), domain.TokenTypePersonalAccessToken.String()),
				),
				Pagination: database.Page[domain.TokenField]{
					Limit: 10,
					OrderBy: database.OrderBy[domain.TokenField]{
						Columns: []database.Column[domain.TokenField]{
							database.Col(domain.TokenFieldCreatedAt),
							database.Col(domain.TokenFieldTokenID),
						},
					},
				},
			})
			require.NoError(t, err)
			return result.Items
		}
		var names []string
		for _, tok := range listOwner() {
			names = append(names, tok.Name)
		}
		assert.ElementsMatch(t, []string{first.Name, second.Name}, names, "another person's token must not list")

		// A session token stores no name.
		sess := "sess-pat-" + uniqueSuffix(t)
		session := &domain.Token{ProjectID: projectID, UserID: owner, Type: domain.TokenTypeSessionToken, SessionID: &sess, Scope: []string{}}
		require.NoError(t, d.stmts.CreateToken(t.Context(), session))
		gotSession, err := d.stmts.GetTokenByID(t.Context(), projectID, session.TokenID)
		require.NoError(t, err)
		assert.Empty(t, gotSession.Name)
		assert.Empty(t, gotSession.SecretHash)
		assert.Empty(t, gotSession.ClientID)

		// Deleting the owner deletes their tokens with them.
		require.NoError(t, d.stmts.DeleteUserByID(t.Context(), projectID, owner))
		_, err = d.stmts.GetTokenByID(t.Context(), projectID, first.TokenID)
		var missing *database.NoRowFoundError
		assert.ErrorAs(t, err, &missing)
		assert.Empty(t, listOwner())
	})
}

// TestTokenStatements_DeletePersonalAccessTokensByUserID pins what a password
// set relies on (ADR 095 §3): it ends the person's personal access tokens
// that have not expired, says how many, and touches nothing else.
func TestTokenStatements_DeletePersonalAccessTokensByUserID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		newUser := func(label string) string {
			userID := "usr-pat-end-" + label + "-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "PAT "+label)))
			return userID
		}
		owner, other := newUser("owner"), newUser("other")

		now := time.Now().UTC()
		newPAT := func(userID string, expiresAt time.Time) *domain.Token {
			tok := &domain.Token{
				ProjectID:  projectID,
				UserID:     userID,
				Type:       domain.TokenTypePersonalAccessToken,
				Name:       "CI",
				Scope:      []string{"user.read"},
				ExpiresAt:  &expiresAt,
				SecretHash: domain.HashSecret(uniqueSuffix(t)),
			}
			require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
			t.Cleanup(func() { _ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID) })
			return tok
		}
		live := []*domain.Token{newPAT(owner, now.Add(time.Hour)), newPAT(owner, now.Add(48*time.Hour))}
		expired := newPAT(owner, now.Add(-time.Hour))
		othersPAT := newPAT(other, now.Add(time.Hour))

		sessionID := "sess-pat-end-" + uniqueSuffix(t)
		sessionToken := &domain.Token{ProjectID: projectID, UserID: owner, Type: domain.TokenTypeSessionToken, SessionID: &sessionID, Scope: []string{}}
		require.NoError(t, d.stmts.CreateToken(t.Context(), sessionToken))
		t.Cleanup(func() { _ = d.stmts.DeleteTokenByID(context.Background(), projectID, sessionToken.TokenID) })

		ended, err := d.stmts.DeletePersonalAccessTokensByUserID(t.Context(), projectID, owner, now)
		require.NoError(t, err)
		assert.EqualValues(t, 2, ended, "only the tokens that still worked are counted")

		for _, tok := range live {
			_, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "a live PAT of the owner is gone")
		}
		for label, tok := range map[string]*domain.Token{
			"an expired PAT stays for the purge": expired,
			"another person's PAT":               othersPAT,
			"the owner's session token":          sessionToken,
		} {
			_, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
			assert.NoError(t, err, label)
		}

		again, err := d.stmts.DeletePersonalAccessTokensByUserID(t.Context(), projectID, owner, now)
		require.NoError(t, err)
		assert.Zero(t, again, "ending them again ends none")
	})
}

// TestTokenStatements_DeletePersonalAccessTokensByClientID pins what revoking
// a consent relies on (ADR 095 §3): it ends the person's personal access
// tokens that the consent's client created and that have not expired, says
// how many, and leaves the person's other PATs, those a Console session
// created (no client) included, and everyone else's.
func TestTokenStatements_DeletePersonalAccessTokensByClientID(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		newUser := func(label string) string {
			userID := "usr-pat-client-" + label + "-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "PAT "+label)))
			return userID
		}
		owner, other := newUser("owner"), newUser("other")
		const client, otherClient = "https://agent.example/client.json", "client_cli"

		now := time.Now().UTC()
		newPAT := func(userID, clientID string, expiresAt time.Time) *domain.Token {
			tok := &domain.Token{
				ProjectID:  projectID,
				UserID:     userID,
				Type:       domain.TokenTypePersonalAccessToken,
				Name:       "CI",
				Scope:      []string{"user.read"},
				ExpiresAt:  &expiresAt,
				SecretHash: domain.HashSecret(uniqueSuffix(t)),
				ClientID:   clientID,
			}
			require.NoError(t, d.stmts.CreateToken(t.Context(), tok))
			t.Cleanup(func() { _ = d.stmts.DeleteTokenByID(context.Background(), projectID, tok.TokenID) })
			return tok
		}
		live := []*domain.Token{newPAT(owner, client, now.Add(time.Hour)), newPAT(owner, client, now.Add(48*time.Hour))}
		kept := map[string]*domain.Token{
			"an expired PAT of the client stays for the purge": newPAT(owner, client, now.Add(-time.Hour)),
			"a PAT a Console session created names no client":  newPAT(owner, "", now.Add(time.Hour)),
			"a PAT another client created":                     newPAT(owner, otherClient, now.Add(time.Hour)),
			"another person's PAT from the same client":        newPAT(other, client, now.Add(time.Hour)),
		}

		ended, err := d.stmts.DeletePersonalAccessTokensByClientID(t.Context(), projectID, owner, client, now)
		require.NoError(t, err)
		assert.EqualValues(t, 2, ended, "only the client's tokens that still worked are counted")

		for _, tok := range live {
			_, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError), "a live PAT the client created is gone")
		}
		for label, tok := range kept {
			_, err := d.stmts.GetTokenByID(t.Context(), projectID, tok.TokenID)
			assert.NoError(t, err, label)
		}

		again, err := d.stmts.DeletePersonalAccessTokensByClientID(t.Context(), projectID, owner, client, now)
		require.NoError(t, err)
		assert.Zero(t, again, "ending them again ends none")
	})
}
