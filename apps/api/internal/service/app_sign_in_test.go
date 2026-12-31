package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/domain/domaintest"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// signInStore is a project with at most one account, and its password hasher. It
// notes what a sign-in costs: each statement and each password check.
type signInStore struct {
	service.AllStatements
	user     *domain.User
	password *domain.UserPassword
	// busy refuses every password check, noHasher the project's own way to hash
	// one, and broken every read of a password.
	busy, noHasher, broken bool
	// bcrypt hashes no password above 72 bytes, and checks a longer one by its
	// first 72.
	bcrypt bool

	attempt *domain.AuthAttempt
	costs   []string
	failed  *domain.Event
}

func (s *signInStore) Statements() service.AllStatements { return s }

func (s *signInStore) Transaction(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
	return fn(ctx, s)
}

func (s *signInStore) cost(what string) { s.costs = append(s.costs, what) }

func (s *signInStore) CreateAuthAttempt(_ context.Context, attempt *domain.AuthAttempt) error {
	s.attempt = attempt
	return nil
}

func (s *signInStore) GetAuthAttemptByID(context.Context, string, string) (*domain.AuthAttempt, error) {
	s.cost("GetAuthAttemptByID")
	return s.attempt, nil
}

func (s *signInStore) SetAuthAttemptChallenge(context.Context, string, string, domain.AuthChallenge) error {
	s.cost("SetAuthAttemptChallenge")
	return nil
}

func (s *signInStore) AuthAttemptChallengeFailed(context.Context, string, string, domain.AuthChallenge) error {
	s.cost("AuthAttemptChallengeFailed")
	return nil
}

func (s *signInStore) InsertEvent(_ context.Context, event *domain.Event) error {
	s.cost("InsertEvent")
	if event.EventType == domain.EventTypeAuthCheckFailed {
		s.failed = event
	}
	return nil
}

func (s *signInStore) GetJSONSchemaByID(_ context.Context, _, id string) (*domain.JSONSchema, error) {
	s.cost("GetJSONSchemaByID")
	methods := map[string]any{"passkey": map[string]any{"enabled": true}}
	if id == "sch_people" {
		methods["password"] = map[string]any{"enabled": true}
	}
	document, err := json.Marshal(map[string]any{"type": "object", "x-identifier": "email", "x-auth-methods": methods})
	return &domain.JSONSchema{URL: id, ObjectType: &id, Schema: document}, err
}

func (s *signInStore) ListUserSchemaRevisionURLs(_ context.Context, _, id string) ([]string, error) {
	s.cost("ListUserSchemaRevisionURLs")
	return []string{id}, nil
}

func (s *signInStore) ListJSONSchemas(ctx context.Context, _ *database.ListOptions[domain.JSONSchemaField], _ service.JSONSchemaQueryOptions) (*database.ListResult[*domain.JSONSchema], error) {
	people, err := s.GetJSONSchemaByID(ctx, "", "sch_people")
	return &database.ListResult[*domain.JSONSchema]{Items: []*domain.JSONSchema{people}}, err
}

func (s *signInStore) GetUser(context.Context, database.Filter[domain.UserField], service.UserQueryOptions) (*domain.User, error) {
	s.cost("GetUser")
	if s.user == nil {
		return nil, database.NewNoRowFoundError(nil)
	}
	return s.user, nil
}

func (s *signInStore) GetUserPassword(context.Context, database.Filter[domain.UserPasswordField]) (*domain.UserPassword, error) {
	s.cost("GetUserPassword")
	if s.broken {
		return nil, errors.New("the connection broke")
	}
	if s.password == nil {
		return nil, database.NewNoRowFoundError(nil)
	}
	return s.password, nil
}

func (s *signInStore) HasherForProject(_ context.Context, projectID string) (crypto.PasswordHasher, error) {
	if s.noHasher && projectID != "" {
		return nil, errors.New("the deployment does not allow it")
	}
	return s, nil
}

// checkPassword is one hash, which checking a password and hashing one both
// take. With SHA-2 it takes longer for a longer password.
func (s *signInStore) checkPassword(password string) error {
	s.cost(fmt.Sprintf("a check of %d bytes", len(password)))
	if s.busy {
		return crypto.ErrHashingBusy
	}
	return nil
}

func (s *signInStore) Hash(_ context.Context, password string) (string, error) {
	if s.bcrypt && len(password) > 72 {
		return "", crypto.ErrPasswordTooLong
	}
	return "", s.checkPassword(password)
}

func (s *signInStore) PasswordByteLimit() int { return crypto.MaxPasswordBytes }

func (s *signInStore) VerifyAndRehash(ctx context.Context, encoded, password string) (string, error) {
	return "", s.VerifyHash(ctx, encoded, password)
}

func (s *signInStore) VerifyHash(_ context.Context, encoded, password string) error {
	if len(password) > crypto.MaxPasswordBytes {
		return crypto.ErrHashMismatch
	}
	if encoded == "above the limits" {
		return crypto.ErrBoundsError
	}
	if s.bcrypt {
		password = password[:min(len(password), 72)]
	}
	if err := s.checkPassword(password); err != nil || encoded == "right" {
		return err
	}
	return crypto.ErrHashMismatch
}

// signInCalls are the calls of a project with two user schemas: one signs in
// with a password or a passkey, the other with a passkey only.
func signInCalls(t *testing.T, store *signInStore) (context.Context, service.SignInService) {
	t.Helper()
	ctx := service.WithRuntimeResolution(t.Context(), &service.RuntimeResolution{Release: &domain.Release{Pointers: []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindSchema, Handle: "people", RevisionID: "sch_people"},
		{Kind: domain.ReleasePointerKindSchema, Handle: "passkeys", RevisionID: "sch_passkeys"},
	}}})
	db := service.NewPool(store)
	return ctx, service.NewSignInService(service.SignInDeps{
		DB: db, Schemas: store, Hashers: store,
		Attempts: service.NewAuthAttemptService(db, nil, nil, nil, store, store, nil),
	})
}

// An expired sign-in offers nothing. On this page only the password is left,
// and offering that asks the attempt for nothing that would notice.
func TestSignIn_ExpiredOffersNothing(t *testing.T) {
	ctx, calls := signInCalls(t, &signInStore{attempt: &domain.AuthAttempt{
		ProjectID: "proj_1", ID: "att_1", CreatedAt: time.Now().Add(-time.Hour), TimeToLive: new(time.Minute),
	}})
	_, err := calls.Verify(ctx, "att_1", service.SignInInput{ProjectID: "proj_1", Origin: "http://127.0.0.1:3000"})
	assert.ErrorIs(t, err, domain.ErrAuthAttemptInvalidState())
}

// A sign-in that is refused costs the same whoever has the login name, so
// neither the time to answer nor a busy server tells whether somebody has it. A
// password that was never compared is no failed check.
func TestSignIn_RefusalsCostTheSame(t *testing.T) {
	person := func(schema string, status domain.UserStatus) *domain.User {
		return &domain.User{ID: "user_1", SchemaURL: schema, Metadata: domain.UserMetadata{Status: status}}
	}
	right := &domain.UserPassword{EncodedHash: domaintest.Hashed(t, "right")}
	signIn := func(store *signInStore, password string) error {
		ctx, calls := signInCalls(t, store)
		_, err := calls.Start(ctx, service.SignInInput{ProjectID: "proj_1", Origin: "https://example.com", Proof: service.SignInProof{
			Identifier: "somebody@example.com", Password: password,
		}})
		return err
	}
	refused := func(t *testing.T, store signInStore, password string) *signInStore {
		t.Helper()
		require.ErrorIs(t, signIn(&store, password), domain.ErrSignInRefused(nil))
		return &store
	}
	password := strings.Repeat("a", 100)
	nobody := refused(t, signInStore{}, password)
	require.Contains(t, nobody.costs, "a check of 100 bytes")

	for name, account := range map[string]signInStore{
		"nobody":                                   {},
		"an account with another password":         {user: person("sch_people", domain.UserStatusActive), password: &domain.UserPassword{EncodedHash: domaintest.Hashed(t, "another")}},
		"an account with a hash above the limits":  {user: person("sch_people", domain.UserStatusActive), password: &domain.UserPassword{EncodedHash: domaintest.Hashed(t, "above the limits")}},
		"an account without a password":            {user: person("sch_people", domain.UserStatusActive)},
		"a deactivated account":                    {user: person("sch_people", domain.UserStatusDeactivated), password: right},
		"an account that may not use its password": {user: person("sch_passkeys", domain.UserStatusActive), password: right},
	} {
		t.Run(name, func(t *testing.T) {
			for name, password := range map[string]string{
				"as it is":                      password,
				"too long to check":             strings.Repeat("a", crypto.MaxPasswordBytes+1),
				"short enough once normalized":  strings.Repeat("e\u0301", 100),
				"too long only once normalized": strings.Repeat("\u0958", 60),
			} {
				for _, bcrypt := range []bool{false, true} {
					nobody, account := signInStore{bcrypt: bcrypt}, account
					account.bcrypt = bcrypt
					assert.Equal(t, refused(t, nobody, password).costs, refused(t, account, password).costs, "a password %s, bcrypt %t", name, bcrypt)
				}
			}

			failed := refused(t, account, password).failed
			require.NotNil(t, failed)
			if account.user == nil {
				assert.Nil(t, failed.UserID)
			} else if assert.NotNil(t, failed.UserID) {
				assert.Equal(t, account.user.ID, *failed.UserID)
			}

			noHasher, busy, broken := account, account, account
			noHasher.noHasher, busy.busy, broken.broken = true, true, true
			assert.Equal(t, nobody.costs, refused(t, noHasher, password).costs)

			assert.ErrorIs(t, signIn(&busy, password), domain.ErrUserPasswordHashingBusy())
			assert.Nil(t, busy.failed)

			assert.ErrorIs(t, signIn(&broken, password), domain.ErrInternal(nil))
			assert.Nil(t, broken.failed)
		})
	}
}
