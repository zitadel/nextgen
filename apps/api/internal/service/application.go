package service

import (
	"cmp"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/secrets"
	"github.com/zitadel/nextgen/internal/storage/database"
)

type CreateApplicationOutput struct {
	Application *domain.Application
	// Secrets holds the plaintext secret of each client this write created,
	// in document order. Storage keeps only the hash.
	Secrets []ApplicationClientSecret
	Created bool
}

type ApplicationClientSecret struct {
	Slug     string
	ClientID string
	Secret   string
}

// RotateClientSecretInput names the client whose secret to replace, and what
// becomes of the secrets it holds.
type RotateClientSecretInput struct {
	ProjectID     string
	ApplicationID string
	// Client is the client's slug in the application's document.
	Client string
	// KeepPrevious keeps the secrets the client holds working for
	// [domain.ApplicationClientSecretOverlap]; false revokes them at once.
	KeepPrevious bool
}

// RotateClientSecretOutput is the client's new secret, shown once, and when
// the secrets it held before stop working.
type RotateClientSecretOutput struct {
	Application          *domain.Application
	Secret               ApplicationClientSecret
	PreviousSecretsEndAt time.Time
}

// ServedApplicationClient is a client as it serves a request: its
// application at the revision serving the request, the client's document in
// that revision, and its stored row.
type ServedApplicationClient struct {
	Application *domain.Application
	Document    domain.ApplicationClientDocument
	Stored      *domain.ApplicationClient
}

type ListApplicationsInput struct {
	ProjectID string
	// ID narrows the list to the application with this id.
	ID        string
	Sorting   *Sorting // optional; defaults to created_at asc
	Filters   []Filter
	Limit     int
	PageToken string
}

type ListApplicationsOutput struct {
	Items         []*domain.Application
	NextPageToken string
}

type ApplicationService interface {
	CreateOrReviseRegistered(ctx context.Context, projectID string, document []byte, idempotencyKey string) (*CreateApplicationOutput, error)
	Get(ctx context.Context, projectID, id string) (*domain.Application, error)
	// List returns each application of the project once, declared or
	// registered, at its newest revision.
	List(ctx context.Context, input ListApplicationsInput) (*ListApplicationsOutput, error)
	// GetRevision reads one revision by its id, the one a release pins.
	GetRevision(ctx context.Context, projectID, revisionID string) (*domain.Application, error)
	// Client resolves the client's document for the deployment's release.
	Client(ctx context.Context, projectID, deploymentID, clientID string) (domain.ApplicationClientDocument, error)
	// ServedClientOf is [ApplicationService.Client] with the client's
	// application and stored row.
	ServedClientOf(ctx context.Context, projectID, deploymentID, clientID string) (*ServedApplicationClient, error)
	// ServedClient finds the client clientID names, as it serves the request in
	// ctx: a registered application at its newest revision, a declared one at
	// the revision the request's release pins (ADR 082 §3).
	ServedClient(ctx context.Context, projectID, clientID string) (*ServedApplicationClient, error)
	// AuthenticateClient is [ApplicationService.Client] for a client that
	// presents secret: a registered client's must match one of its stored
	// hashes, a declared one's the variable its `secret` names, as the
	// deployment froze it. A declared client is served by the deployment on
	// ctx, or else by deploymentID, which a registered client ignores. Errors:
	// those of Client, app.client_secret_invalid when the client is not
	// confidential or the secret does not match, and dep.not_found when
	// deploymentID names no deployment of the project.
	AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (*ServedApplicationClient, error)
	// ServedAPI finds the API a resource names in the login config the
	// deployment serves, or the live one when deploymentID is empty.
	ServedAPI(ctx context.Context, projectID, deploymentID, identifier string) (*ServedAPI, error)
	// ServedAPIs lists every API the release of deploymentID serves, the
	// live login config's when deploymentID is empty.
	ServedAPIs(ctx context.Context, projectID, deploymentID string) ([]*ServedAPI, error)
	// HasThirdPartyAPI reports whether the live login config serves an API
	// with third_party: true.
	HasThirdPartyAPI(ctx context.Context, projectID string) (bool, error)
	// RotateClientSecret gives a registered confidential client a new
	// secret, returned once, and revokes the secrets it held or keeps them
	// working for [domain.ApplicationClientSecretOverlap]. It records
	// application.client_secret.rotated. Errors: app.not_found for an unknown
	// application, app.declared for one a release declares, whose secret is
	// a variable, app.client_not_found for a slug no client of it has, and
	// app.invalid for a client that holds no secret.
	RotateClientSecret(ctx context.Context, input RotateClientSecretInput) (*RotateClientSecretOutput, error)
}

type applicationService struct {
	v2Pool    *DB
	schemas   BuiltinSchemaProvider
	secrets   secrets.Generator
	variables VariableService
	keys      KeyService
}

// NewApplicationService wires the API's and the release build's application
// writes, and the client lookup. variables and keys read a declared client's
// secret.
func NewApplicationService(v2Pool *DB, schemas BuiltinSchemaProvider, generator secrets.Generator, variables VariableService, keys KeyService) *applicationService {
	return &applicationService{v2Pool: v2Pool, schemas: schemas, secrets: generator, variables: variables, keys: keys}
}

// CreateOrReviseRegistered stores document as a new registered application when its
// slug is new in the project, and as a new revision of the existing
// registered application otherwise. Each client the write adds gets a secret,
// returned once in the output. An application a release declares has the
// release as its one writer, so its slug is refused.
//
// A non-empty idempotencyKey is kept for [domain.ApplicationIdempotencyKeyTTL].
// A retry with the same key and document writes no revision: it replaces the
// secrets of the clients the first request created and returns the new ones.
// The same key with another document is app.idempotency_key_reused.
func (s *applicationService) CreateOrReviseRegistered(ctx context.Context, projectID string, document []byte, idempotencyKey string) (_ *CreateApplicationOutput, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.CreateOrReviseRegistered")
	defer end(&err)

	if idempotencyKey == "" {
		return s.createOrReviseRegistered(ctx, projectID, document, nil)
	}
	now := time.Now().UTC()
	key := &domain.ApplicationIdempotencyKey{
		ProjectID:   projectID,
		KeyHash:     domain.HashSecret(idempotencyKey),
		RequestHash: domain.HashSecret(string(document)),
		CreatedAt:   now,
		ExpiresAt:   now.Add(domain.ApplicationIdempotencyKeyTTL),
	}
	stored, err := s.liveIdempotencyKey(ctx, key)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		out, err := s.createOrReviseRegistered(ctx, projectID, document, key)
		if err == nil {
			return out, nil
		}
		// A request with the same key that stored its record first makes this
		// one its retry.
		if stored, _ = s.liveIdempotencyKey(ctx, key); stored == nil {
			return nil, err
		}
	}
	if stored.RequestHash != key.RequestHash {
		return nil, domain.ErrApplicationIdempotencyKeyReused()
	}
	return s.replayIdempotencyKey(ctx, stored)
}

// createOrReviseRegistered is CreateOrReviseRegistered without the key
// lookup. A non-nil key is stored in the write's transaction.
func (s *applicationService) createOrReviseRegistered(ctx context.Context, projectID string, document []byte, key *domain.ApplicationIdempotencyKey) (*CreateApplicationOutput, error) {
	next, document, err := s.validate(document, false)
	if err != nil {
		return nil, err
	}

	existing, err := s.get(ctx, projectID, domain.ApplicationFieldSlug, next.Slug)
	if err == nil {
		return s.reviseRegistered(ctx, existing.ProjectID, existing.ID, next, document, key)
	}
	if !errors.Is(err, domain.ErrApplicationNotFound()) {
		return nil, err
	}
	return s.createRegistered(ctx, projectID, next, document, key)
}

// liveIdempotencyKey returns the stored record of key that has not expired,
// or nil when there is none.
func (s *applicationService) liveIdempotencyKey(ctx context.Context, key *domain.ApplicationIdempotencyKey) (*domain.ApplicationIdempotencyKey, error) {
	stored, err := s.v2Pool.Statements().GetApplicationIdempotencyKey(ctx, key.ProjectID, key.KeyHash, key.CreatedAt)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, nil
	}
	if err != nil {
		return nil, applicationReadError(err)
	}
	return stored, nil
}

// replayIdempotencyKey answers a retry of the request that stored the record:
// it replaces the secrets of the clients that request created and returns the
// application at its newest revision.
func (s *applicationService) replayIdempotencyKey(ctx context.Context, stored *domain.ApplicationIdempotencyKey) (*CreateApplicationOutput, error) {
	var (
		current      *domain.Application
		rotated      []*domain.ApplicationClient
		plainSecrets []string
	)
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		rotated, plainSecrets = nil, nil
		// The lock orders this replay after a concurrent replay or revision.
		if err := stmts.LockApplication(ctx, stored.ProjectID, stored.ApplicationID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrApplicationNotFound().WithParent(err)
			}
			return err
		}
		var err error
		if current, err = stmts.GetApplication(ctx, applicationBy(stored.ProjectID, domain.ApplicationFieldID, stored.ApplicationID)); err != nil {
			return err
		}
		clients, err := stmts.ListApplicationClients(ctx, stored.ProjectID, stored.ApplicationID)
		if err != nil {
			return err
		}
		for _, id := range stored.ClientIDs {
			i := slices.IndexFunc(clients, func(client *domain.ApplicationClient) bool { return client.ID == id })
			if i < 0 {
				return domain.ErrInternal(nil).WithMessage("a client of the idempotency key is missing")
			}
			secret, err := domain.NewApplicationClientSecret(s.secrets)
			if err != nil {
				return err
			}
			// shortcut: removes every secret of the client, track the rows of the keyed request once a credentials resource can add secrets.
			if err := stmts.DeleteApplicationClientSecrets(ctx, stored.ProjectID, id); err != nil {
				return err
			}
			rotated, plainSecrets = append(rotated, clients[i]), append(plainSecrets, secret)
		}
		if len(rotated) == 0 {
			return nil
		}
		if _, err := storeClientSecrets(ctx, stmts, rotated, plainSecrets); err != nil {
			return err
		}
		// The retry deleted every secret these clients held, so they ended now.
		endedAt := time.Now().UTC()
		payload := domain.ApplicationPayload{RevisionID: current.RevisionID, PreviousSecretsEndAt: &endedAt}
		for _, client := range rotated {
			payload.ClientIDs = append(payload.ClientIDs, client.ClientID)
		}
		return emitApplicationEvent(ctx, stmts, domain.EventTypeApplicationClientSecretRotated, current, payload)
	})
	if err != nil {
		return nil, applicationReadError(err)
	}
	return &CreateApplicationOutput{Application: current, Secrets: clientSecrets(rotated, plainSecrets), Created: stored.Created}, nil
}

// storeIdempotencyKey stores key, when the request has one, for the clients
// the write added to app.
func storeIdempotencyKey(ctx context.Context, stmts AllStatements, key *domain.ApplicationIdempotencyKey, app *domain.Application, clients []*domain.ApplicationClient, created bool) error {
	if key == nil {
		return nil
	}
	record := *key
	record.ApplicationID, record.Created, record.ClientIDs = app.ID, created, nil
	for _, client := range clients {
		record.ClientIDs = append(record.ClientIDs, client.ID)
	}
	return stmts.CreateApplicationIdempotencyKey(ctx, &record)
}

func (s *applicationService) Get(ctx context.Context, projectID, id string) (_ *domain.Application, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.Get")
	defer end(&err)

	return s.get(ctx, projectID, domain.ApplicationFieldID, id)
}

func (s *applicationService) List(ctx context.Context, input ListApplicationsInput) (_ *ListApplicationsOutput, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.List")
	defer end(&err)

	filters := make([]database.Filter[domain.ApplicationField], 0, len(input.Filters)+1)
	filters = append(filters, database.Equal(database.Col(domain.ApplicationFieldProjectID), input.ProjectID))
	if input.ID != "" {
		filters = append(filters, database.Equal(database.Col(domain.ApplicationFieldID), input.ID))
	}
	for _, f := range input.Filters {
		filter, err := applicationFilter(f)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	orderBy, err := listOrderBy(input.Sorting, domain.ApplicationFieldCreatedAt, database.OrderAsc, applicationField, domain.ApplicationFieldID)
	if err != nil {
		return nil, err
	}

	result, err := s.v2Pool.Statements().ListApplications(ctx, &database.ListOptions[domain.ApplicationField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.ApplicationField]{
			Limit:   uint32(normalizeLimit(input.Limit)),
			OrderBy: orderBy,
			Cursor:  []byte(input.PageToken),
		},
	})
	if err != nil {
		return nil, mapListError(err, "failed to list applications")
	}
	return &ListApplicationsOutput{Items: result.Items, NextPageToken: string(result.NextCursor)}, nil
}

func (s *applicationService) GetRevision(ctx context.Context, projectID, revisionID string) (_ *domain.Application, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.GetRevision")
	defer end(&err)

	entity, err := s.v2Pool.Statements().GetApplicationRevision(ctx, projectID, revisionID)
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrApplicationNotFound()
	}
	if err != nil {
		return nil, applicationReadError(err)
	}
	return entity, nil
}

// validate checks document against the application.json schema, then against
// the rules of the authorization server the schema cannot express, for the
// writer: declared for a release, registered for the API. It returns the
// document with every client's first_party set, the one the writer stores.
func (s *applicationService) validate(document []byte, declared bool) (domain.ApplicationDocument, []byte, error) {
	if _, err := validateBuiltinSchema(s.schemas, domain.SchemaKindApplication, document); err != nil {
		return domain.ApplicationDocument{}, nil, err
	}
	document, err := domain.FillFirstPartyDefaults(document, declared)
	if err != nil {
		return domain.ApplicationDocument{}, nil, domain.ErrRequestInvalid().WithParent(err)
	}
	doc, err := domain.ParseApplicationDocument(document)
	if err != nil {
		return domain.ApplicationDocument{}, nil, domain.ErrRequestInvalid().WithParent(err)
	}
	if declared {
		if err := domain.ValidateDeclaredApplication(doc); err != nil {
			return doc, document, err
		}
		return doc, document, compileDecisionRules(doc)
	}
	return doc, document, domain.ValidateRegisteredApplication(doc)
}

// compileDecisionRules compiles every API's actions, so a rule the server
// cannot decide is refused when the login config is applied, not at the
// first decision call (docs/design/api/agent-authority.md §3).
func compileDecisionRules(doc domain.ApplicationDocument) error {
	failures := map[string]string{}
	for i, api := range doc.APIs {
		if err := policy.CompileDecisionActions(api.Identifier, api.Actions); err != nil {
			failures[fmt.Sprintf("/apis/%d/actions", i)] = err.Error()
		}
	}
	if len(failures) > 0 {
		return domain.ErrApplicationInvalid(failures, nil)
	}
	return nil
}

func (s *applicationService) createRegistered(ctx context.Context, projectID string, next domain.ApplicationDocument, document []byte, key *domain.ApplicationIdempotencyKey) (*CreateApplicationOutput, error) {
	app, clients, plainSecrets, err := domain.NewRegisteredApplication(projectID, next, document, s.secrets)
	if err != nil {
		return nil, err
	}

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.CreateApplication(ctx, app, clients); err != nil {
			return err
		}
		if _, err := storeClientSecrets(ctx, stmts, clients, plainSecrets); err != nil {
			return err
		}
		if err := storeIdempotencyKey(ctx, stmts, key, app, clients, true); err != nil {
			return err
		}
		return emitApplicationEvent(ctx, stmts, domain.EventTypeApplicationCreated, app, domain.ApplicationPayloadSnapshot(app, next, clients))
	})
	if err == nil {
		return &CreateApplicationOutput{Application: app, Secrets: clientSecrets(clients, plainSecrets), Created: true}, nil
	}

	// project_id is the only foreign key on a new application, so a violation
	// means the project was deleted underneath the call.
	if _, ok := errors.AsType[*database.ForeignKeyError](err); ok {
		return nil, domain.ErrApplicationNotFound().WithParent(err)
	}
	if _, ok := errors.AsType[*database.UnavailableError](err); ok {
		return nil, domain.ErrUnavailable().WithParent(err)
	}
	if _, ok := errors.AsType[*database.UniqueError](err); !ok {
		return nil, domain.ErrInternal(err).WithMessage("failed to create application")
	}

	// sqlite and spanner leave the constraint name empty, so read the state.
	// The slug comes first: when another caller created the same application,
	// its client holds the same client_id and the right answer is a revision.
	existing, getErr := s.get(ctx, projectID, domain.ApplicationFieldSlug, next.Slug)
	if getErr != nil {
		if !errors.Is(getErr, domain.ErrApplicationNotFound()) {
			return nil, getErr
		}
		if takenErr := s.clientIDTaken(ctx, clients); takenErr != nil {
			return nil, takenErr
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to create application")
	}

	return s.reviseRegistered(ctx, existing.ProjectID, existing.ID, next, document, key)
}

// reviseRegistered appends document as a new revision of existing. The row is locked
// before the newest revision is read, so two concurrent revisions cannot both
// treat the same client as new.
func (s *applicationService) reviseRegistered(ctx context.Context, projectID string, applicationID string, newDoc domain.ApplicationDocument, newDocBs []byte, key *domain.ApplicationIdempotencyKey) (*CreateApplicationOutput, error) {
	var revisedApp *domain.Application
	var addedClients []*domain.ApplicationClient
	var plainSecrets []string

	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.LockApplication(ctx, projectID, applicationID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrApplicationNotFound().WithParent(err)
			}
			return err
		}

		oldApp, err := stmts.GetApplication(ctx, applicationBy(projectID, domain.ApplicationFieldID, applicationID))
		if err != nil {
			return err
		}

		revisedApp, addedClients, plainSecrets, err = domain.ReviseRegisteredApplication(oldApp, newDoc, newDocBs, s.secrets)
		if err != nil {
			return err
		}
		oldDoc, err := domain.ParseApplicationDocument(oldApp.Document)
		if err != nil {
			return err
		}
		if err := stmts.ReviseApplication(ctx, revisedApp, addedClients); err != nil {
			return err
		}
		if _, err := storeClientSecrets(ctx, stmts, addedClients, plainSecrets); err != nil {
			return err
		}
		if err := storeIdempotencyKey(ctx, stmts, key, revisedApp, addedClients, false); err != nil {
			return err
		}
		return emitApplicationEvent(ctx, stmts, domain.EventTypeApplicationUpdated, revisedApp, domain.ApplicationPayloadDelta(oldDoc, newDoc, revisedApp, addedClients))
	})

	if err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			if takenErr := s.clientIDTaken(ctx, addedClients); takenErr != nil {
				return nil, takenErr
			}
			return nil, domain.ErrApplicationRevisionConflict().WithParent(err)
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return nil, domain.ErrUnavailable().WithParent(err)
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to revise application")
	}

	return &CreateApplicationOutput{Application: revisedApp, Secrets: clientSecrets(addedClients, plainSecrets)}, nil
}

// storeClientSecrets stores the hash of plain[i] as the secret of clients[i]
// and returns the rows it stored, with the created_at storage set. It runs
// after the write that gave the clients their ids, in the same transaction.
//
// It is the one writer of client secrets (TestClientSecretWriters), so a
// client holds one secret plus those rotations kept, the rows
// [domain.LiveApplicationClientSecrets] reads.
func storeClientSecrets(ctx context.Context, stmts AllStatements, clients []*domain.ApplicationClient, plain []string) ([]*domain.ApplicationClientSecret, error) {
	stored := make([]*domain.ApplicationClientSecret, len(clients))
	for i, client := range clients {
		secret := &domain.ApplicationClientSecret{ProjectID: client.ProjectID, ApplicationClientID: client.ID, SecretHash: domain.HashSecret(plain[i])}
		if err := stmts.CreateApplicationClientSecret(ctx, secret); err != nil {
			return nil, err
		}
		stored[i] = secret
	}
	return stored, nil
}

// clientIDTaken runs after a unique error, to tell whether the client_id index
// was the one hit: it returns client_id_taken when another client of the
// project holds the client_id of one of clients, and nil when none does.
func (s *applicationService) clientIDTaken(ctx context.Context, clients []*domain.ApplicationClient) error {
	for _, client := range clients {
		_, err := s.v2Pool.Statements().GetApplicationClientByClientID(ctx, client.ProjectID, client.ClientID)
		if err == nil {
			return domain.ErrApplicationClientIDTaken().WithDetails(map[string]string{"client_id": client.ClientID})
		}
		if _, ok := errors.AsType[*database.UnavailableError](err); ok {
			return domain.ErrUnavailable().WithParent(err)
		}
		if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
			return domain.ErrInternal(err).WithMessage("failed to look up application client")
		}
	}
	return nil
}

func emitApplicationEvent(ctx context.Context, stmts AllStatements, eventType domain.EventType, entity *domain.Application, payload domain.ApplicationPayload) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       eventType,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  entity.ProjectID,
		EntityType: "application",
		EntityID:   entity.ID,
		Payload:    payload,
	})
}

func (s *applicationService) get(ctx context.Context, projectID string, field domain.ApplicationField, value string) (*domain.Application, error) {
	entity, err := s.v2Pool.Statements().GetApplication(ctx, applicationBy(projectID, field, value))
	if err == nil {
		return entity, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrApplicationNotFound()
	}
	if _, ok := errors.AsType[*database.UnavailableError](err); ok {
		return nil, domain.ErrUnavailable().WithParent(err)
	}
	return nil, domain.ErrInternal(err).WithMessage("failed to get application")
}

func applicationBy(projectID string, field domain.ApplicationField, value string) database.Filter[domain.ApplicationField] {
	return database.And(
		database.Equal(database.Col(domain.ApplicationFieldProjectID), projectID),
		database.Equal(database.Col(field), value),
	)
}

// applicationFilter maps an API filter predicate to a storage filter.
func applicationFilter(f Filter) (database.Filter[domain.ApplicationField], error) {
	switch f.Field {
	case "created_at":
		return createdAtFilter(f.Operation, database.Col(domain.ApplicationFieldCreatedAt), f.Value)
	case "slug":
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return stringFilter(f.Operation, database.Col(domain.ApplicationFieldSlug), value)
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", f.Field))
	}
}

// applicationField maps an API sort field to its storage field.
func applicationField(field string) (domain.ApplicationField, error) {
	switch field {
	case "created_at":
		return domain.ApplicationFieldCreatedAt, nil
	case "slug":
		return domain.ApplicationFieldSlug, nil
	default:
		return domain.ApplicationFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}

func clientSecrets(clients []*domain.ApplicationClient, plain []string) []ApplicationClientSecret {
	out := make([]ApplicationClientSecret, len(clients))
	for i, client := range clients {
		out[i] = ApplicationClientSecret{Slug: client.Slug, ClientID: client.ClientID, Secret: plain[i]}
	}
	return out
}

// declaredWriteRefusals is everything that refuses a release declaring next,
// read on stmts inside the build's transaction and before any write, so every
// refusal lands in the build's failures: a slug the API registered, a changed
// client_id, a client_id another client of the project holds or once held,
// and a secret variable another client of the project names or once named.
// The error is a failed read.
func (s *applicationService) declaredWriteRefusals(ctx context.Context, stmts AllStatements, projectID string, next domain.ApplicationDocument) ([]error, error) {
	var (
		applicationID string
		stored        []*domain.ApplicationClient
		refusals      []error
	)
	existing, err := stmts.GetApplication(ctx, applicationBy(projectID, domain.ApplicationFieldSlug, next.Slug))
	if err == nil {
		if !existing.IsDeclared {
			return []error{domain.ErrApplicationRegistered()}, nil
		}
		applicationID = existing.ID
		if stored, err = stmts.ListApplicationClients(ctx, projectID, existing.ID); err != nil {
			return nil, applicationReadError(err)
		}
		if _, _, err := existing.ReviseDeclaredApplication(stored, next, nil); err != nil {
			refusals = append(refusals, err)
		}
	} else if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return nil, applicationReadError(err)
	}
	storedIDs := make(map[string]string, len(stored))
	for _, client := range stored {
		storedIDs[client.Slug] = client.ID
	}
	variables := make(map[string]string)
	for i, client := range next.Clients {
		holder, err := stmts.GetApplicationClientByClientID(ctx, projectID, *client.ClientID)
		if err == nil && (holder.ApplicationID != applicationID || holder.Slug != client.Slug) {
			refusals = append(refusals, domain.ErrApplicationClientIDTaken().WithDetails(map[string]string{"client_id": *client.ClientID}))
		} else if _, ok := errors.AsType[*database.NoRowFoundError](err); err != nil && !ok {
			return nil, applicationReadError(err)
		}
		name, ok := client.SecretVariable()
		if !ok {
			continue
		}
		claim, err := stmts.GetApplicationSecretVariable(ctx, projectID, name)
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			continue
		}
		if err != nil {
			return nil, applicationReadError(err)
		}
		if id, ok := storedIDs[client.Slug]; !ok || claim.ApplicationClientID != id {
			variables[fmt.Sprintf("/clients/%d/secret", i)] = "another client in the project names this variable"
		}
	}
	if len(variables) > 0 {
		refusals = append(refusals, domain.ErrApplicationInvalid(variables, nil))
	}
	return refusals, nil
}

// resolveOrCreateDeclared writes the application a release declares, on stmts
// inside the build's transaction: a new slug creates it, a document equal to
// one of its revisions reuses that revision, and any other appends one. Each
// client's secret variable is claimed for that client. The caller validated
// document and found no declaredWriteRefusals.
func (s *applicationService) resolveOrCreateDeclared(ctx context.Context, stmts AllStatements, projectID string, next domain.ApplicationDocument, document []byte) (*domain.Application, error) {
	existing, err := stmts.GetApplication(ctx, applicationBy(projectID, domain.ApplicationFieldSlug, next.Slug))
	if err == nil {
		return s.resolveExistingDeclared(ctx, stmts, existing, next, document)
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return nil, applicationReadError(err)
	}
	return s.createDeclared(ctx, stmts, projectID, next, document)
}

func (s *applicationService) createDeclared(ctx context.Context, stmts AllStatements, projectID string, next domain.ApplicationDocument, document []byte) (*domain.Application, error) {
	app, clients, err := domain.NewDeclaredApplication(projectID, next, document)
	if err != nil {
		return nil, err
	}

	err = stmts.CreateApplication(ctx, app, clients)
	if err == nil {
		if err := claimSecretVariables(ctx, stmts, next, clients); err != nil {
			return nil, err
		}
		return app, emitApplicationEvent(ctx, stmts, domain.EventTypeApplicationCreated, app, domain.ApplicationPayloadSnapshot(app, next, clients))
	}
	if _, ok := errors.AsType[*database.UniqueError](err); !ok {
		return nil, declaredWriteError(err)
	}

	refusals, err := s.declaredWriteRefusals(ctx, stmts, projectID, next)
	if err != nil {
		return nil, err
	}
	if len(refusals) > 0 {
		return nil, refusals[0]
	}
	existing, err := stmts.GetApplication(ctx, applicationBy(projectID, domain.ApplicationFieldSlug, next.Slug))
	if err != nil {
		return nil, declaredWriteError(err)
	}
	return s.resolveExistingDeclared(ctx, stmts, existing, next, document)
}

// resolveExistingDeclared reuses the newest revision of existing whose
// document equals document, so a release rebuilt from an older bundle keeps
// its id. Otherwise it locks and revises. A registered application is never
// reused: reviseDeclared refuses it.
func (s *applicationService) resolveExistingDeclared(ctx context.Context, stmts AllStatements, existing *domain.Application, next domain.ApplicationDocument, document []byte) (*domain.Application, error) {
	if existing.IsDeclared {
		match, err := matchingApplicationRevision(ctx, stmts, existing, document)
		if err != nil {
			return nil, err
		}
		if match != nil {
			return match, nil
		}
	}
	return s.reviseDeclared(ctx, stmts, existing.ProjectID, existing.ID, next, document)
}

// matchingApplicationRevision returns the newest revision of app whose
// document equals want, or nil when none of the newest maxHistoricalRevisions
// match.
func matchingApplicationRevision(ctx context.Context, stmts AllStatements, app *domain.Application, want []byte) (*domain.Application, error) {
	same, err := domain.JSONEqual(app.Document, want)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to compare application documents")
	}
	if same {
		return app, nil
	}
	revisions, err := stmts.ListApplicationRevisions(ctx, app.ProjectID, app.ID, maxHistoricalRevisions)
	if err != nil {
		return nil, applicationReadError(err)
	}
	for _, revision := range revisions {
		same, err := domain.JSONEqual(revision.Document, want)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to compare application documents")
		}
		if same {
			return revision, nil
		}
	}
	return nil, nil
}

func (s *applicationService) reviseDeclared(ctx context.Context, stmts AllStatements, projectID string, applicationID string, newDoc domain.ApplicationDocument, newDocBs []byte) (*domain.Application, error) {
	if err := stmts.LockApplication(ctx, projectID, applicationID); err != nil {
		return nil, declaredWriteError(err)
	}
	oldApp, err := stmts.GetApplication(ctx, applicationBy(projectID, domain.ApplicationFieldID, applicationID))
	if err != nil {
		return nil, applicationReadError(err)
	}
	stored, err := stmts.ListApplicationClients(ctx, projectID, applicationID)
	if err != nil {
		return nil, applicationReadError(err)
	}

	revisedApp, addedClients, err := oldApp.ReviseDeclaredApplication(stored, newDoc, newDocBs)
	if err != nil {
		return nil, err
	}
	same, err := domain.JSONEqual(oldApp.Document, newDocBs)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to compare application documents")
	}
	if same {
		return oldApp, nil
	}
	oldDoc, err := domain.ParseApplicationDocument(oldApp.Document)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to parse stored application")
	}

	if err := stmts.ReviseApplication(ctx, revisedApp, addedClients); err != nil {
		return nil, declaredWriteError(err)
	}
	if err := claimSecretVariables(ctx, stmts, newDoc, append(stored, addedClients...)); err != nil {
		return nil, err
	}
	return revisedApp, emitApplicationEvent(ctx, stmts, domain.EventTypeApplicationUpdated, revisedApp, domain.ApplicationPayloadDelta(oldDoc, newDoc, revisedApp, addedClients))
}

// claimSecretVariables stores, for each client of next that names a secret
// variable, the claim that the name is that client's. stored holds the
// application's client rows, the ones the write just added among them. A name
// the client claimed before is left as it is.
func claimSecretVariables(ctx context.Context, stmts AllStatements, next domain.ApplicationDocument, stored []*domain.ApplicationClient) error {
	for _, client := range next.Clients {
		name, ok := client.SecretVariable()
		if !ok {
			continue
		}
		i := slices.IndexFunc(stored, func(row *domain.ApplicationClient) bool { return row.Slug == client.Slug })
		row := stored[i]
		claim, err := stmts.GetApplicationSecretVariable(ctx, row.ProjectID, name)
		if err == nil && claim.ApplicationClientID == row.ID {
			continue
		}
		if _, ok := errors.AsType[*database.NoRowFoundError](err); err != nil && !ok {
			return applicationReadError(err)
		}
		if err := stmts.CreateApplicationSecretVariable(ctx, &domain.ApplicationSecretVariable{
			ProjectID:           row.ProjectID,
			Name:                name,
			ApplicationClientID: row.ID,
		}); err != nil {
			return declaredWriteError(err)
		}
	}
	return nil
}

// declaredWriteError maps a failed write of a declared application. A unique
// index tripped after declaredWriteRefusals passed means a concurrent build or
// API call wrote the same revision instant or claimed the same variable
// first; building again sees its result.
func declaredWriteError(err error) error {
	if _, ok := errors.AsType[*database.UniqueError](err); ok {
		return domain.ErrApplicationRevisionConflict().WithParent(err)
	}
	return applicationReadError(err)
}

func (s *applicationService) Client(ctx context.Context, projectID, deploymentID, clientID string) (_ domain.ApplicationClientDocument, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.Client")
	defer end(&err)

	served, err := s.servedClient(ctx, projectID, deploymentID, clientID)
	if err != nil {
		return domain.ApplicationClientDocument{}, err
	}
	return served.Document, nil
}

func (s *applicationService) ServedClientOf(ctx context.Context, projectID, deploymentID, clientID string) (_ *ServedApplicationClient, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.ServedClientOf")
	defer end(&err)

	return s.servedClient(ctx, projectID, deploymentID, clientID)
}

func (s *applicationService) ServedClient(ctx context.Context, projectID, clientID string) (_ *ServedApplicationClient, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.ServedClient")
	defer end(&err)

	return s.servedClient(ctx, projectID, "", clientID)
}

func (s *applicationService) servedClient(ctx context.Context, projectID, deploymentID, clientID string) (*ServedApplicationClient, error) {
	stmts := s.v2Pool.Statements()
	stored, err := stmts.GetApplicationClientByClientID(ctx, projectID, clientID)
	if err != nil {
		return nil, clientLookupError(err)
	}
	entity, err := stmts.GetApplication(ctx, applicationBy(projectID, domain.ApplicationFieldID, stored.ApplicationID))
	if err != nil {
		return nil, clientLookupError(err)
	}
	declared := entity.IsDeclared
	if entity.IsDeclared {
		if deploymentID != "" {
			if resolution := RuntimeResolutionFromContext(ctx); resolution != nil && resolution.Deployment != nil && resolution.Deployment.ID != deploymentID {
				return nil, domain.ErrInternal(nil).WithMessage("OAuth client lookup resolved a different deployment")
			}
			// The token endpoint takes deploymentID from the caller's code, so a
			// deployment the project does not have is an answer, not a fault.
			if ctx, err = withDeploymentRelease(ctx, stmts, projectID, deploymentID); err != nil {
				return nil, applicationReadError(err)
			}
		}
		// Whether the request resolved the release or it was loaded above, a
		// revoked release serves no client.
		if served := RuntimeResolutionFromContext(ctx); served != nil && served.Release != nil && served.Release.Revoked() {
			return nil, domain.ErrReleaseRevoked()
		}
		pins, err := runtimePins(ctx, domain.ReleasePointerKindApplication)
		if err != nil {
			return nil, err
		}
		pin, ok := pins[entity.Slug]
		if !ok {
			return nil, domain.ErrApplicationClientNotFound()
		}
		if entity, err = stmts.GetApplicationRevision(ctx, projectID, pin.RevisionID); err != nil {
			return nil, clientLookupError(err)
		}
	}
	doc, err := domain.ParseApplicationDocument(entity.Document)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to parse stored application")
	}
	i := slices.IndexFunc(doc.Clients, func(client domain.ApplicationClientDocument) bool { return client.Slug == stored.Slug })
	if i < 0 {
		if declared {
			// The pinned revision predates the client: the release does not serve it.
			return nil, domain.ErrApplicationClientNotFound()
		}
		return nil, domain.ErrInternal(nil).WithMessage("stored client is missing from its application document")
	}
	return &ServedApplicationClient{Application: entity, Document: doc.Clients[i], Stored: stored}, nil
}

func (s *applicationService) AuthenticateClient(ctx context.Context, projectID, deploymentID, clientID, secret string) (_ *ServedApplicationClient, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.AuthenticateClient")
	defer end(&err)

	served, err := s.servedClient(ctx, projectID, deploymentID, clientID)
	if err != nil {
		return nil, err
	}
	if !served.Document.IsConfidential() || secret == "" {
		return nil, domain.ErrApplicationClientSecretInvalid()
	}
	if served.Application.IsDeclared {
		name, ok := served.Document.SecretVariable()
		if !ok {
			return nil, domain.ErrApplicationClientSecretInvalid()
		}
		want, err := secretVariable(ctx, s.variables, projectID, cmp.Or(sealedDeploymentID(ctx), deploymentID), name)
		if err != nil {
			return nil, err
		}
		if want == "" {
			// The deploy refuses a release whose secret variable is not a
			// secret, so this is the server's fault, not the caller's.
			return nil, domain.ErrInternal(nil).WithMessage("declared client secret variable is missing, not a secret, or not a string").
				WithDetails(map[string]string{"variable": name})
		}
		// Hashes of equal length, so the comparison's time does not reveal
		// the secret's length.
		if subtle.ConstantTimeCompare([]byte(domain.HashSecret(want)), []byte(domain.HashSecret(secret))) != 1 {
			return nil, domain.ErrApplicationClientSecretInvalid()
		}
		return served, nil
	}
	hashes, err := s.v2Pool.Statements().ListApplicationClientSecrets(ctx, projectID, served.Stored.ID)
	if err != nil {
		return nil, applicationReadError(err)
	}
	presented := domain.HashSecret(secret)
	for _, hash := range domain.LiveApplicationClientSecrets(hashes, time.Now()) {
		if subtle.ConstantTimeCompare([]byte(hash.SecretHash), []byte(presented)) == 1 {
			return served, nil
		}
	}
	return nil, domain.ErrApplicationClientSecretInvalid()
}

func (s *applicationService) RotateClientSecret(ctx context.Context, input RotateClientSecretInput) (_ *RotateClientSecretOutput, err error) {
	ctx, end := startSpan(ctx, "ApplicationService.RotateClientSecret")
	defer end(&err)

	var out *RotateClientSecretOutput
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		out = nil
		// The lock orders this rotation after a concurrent one, a retry that
		// replaces the secrets, or a revision.
		if err := stmts.LockApplication(ctx, input.ProjectID, input.ApplicationID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrApplicationNotFound().WithParent(err)
			}
			return err
		}
		current, err := stmts.GetApplication(ctx, applicationBy(input.ProjectID, domain.ApplicationFieldID, input.ApplicationID))
		if err != nil {
			return err
		}
		// A declared client's secret is a variable the release names: the
		// variable is replaced and deployed instead.
		if current.IsDeclared {
			return domain.ErrApplicationDeclared()
		}
		doc, err := domain.ParseApplicationDocument(current.Document)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to parse stored application")
		}
		i := slices.IndexFunc(doc.Clients, func(client domain.ApplicationClientDocument) bool { return client.Slug == input.Client })
		if i < 0 {
			return domain.ErrApplicationClientNotFound().WithMessage("application: no client of the application has this slug").
				WithDetails(map[string]string{"client": input.Client})
		}
		if !doc.Clients[i].IsConfidential() {
			return domain.ErrApplicationInvalid(map[string]string{"/client": "this client holds no secret: only a confidential client has one"}, nil)
		}
		clients, err := stmts.ListApplicationClients(ctx, input.ProjectID, input.ApplicationID)
		if err != nil {
			return err
		}
		j := slices.IndexFunc(clients, func(client *domain.ApplicationClient) bool { return client.Slug == input.Client })
		if j < 0 {
			return domain.ErrInternal(nil).WithMessage("a client of the application's document has no stored row")
		}
		client := clients[j]
		secret, err := domain.NewApplicationClientSecret(s.secrets)
		if err != nil {
			return err
		}
		previousEndAt := time.Now().UTC()
		if !input.KeepPrevious {
			if err := stmts.DeleteApplicationClientSecrets(ctx, input.ProjectID, client.ID); err != nil {
				return err
			}
		}
		stored, err := storeClientSecrets(ctx, stmts, []*domain.ApplicationClient{client}, []string{secret})
		if err != nil {
			return err
		}
		if input.KeepPrevious {
			// The end is read from the row the rule reads, so the answer is
			// the end the servers enforce, whichever clock set created_at.
			previousEndAt = stored[0].CreatedAt.UTC().Add(domain.ApplicationClientSecretOverlap)
		}
		payload := domain.ApplicationPayload{RevisionID: current.RevisionID, ClientIDs: []string{client.ClientID}, PreviousSecretsEndAt: &previousEndAt}
		if err := emitApplicationEvent(ctx, stmts, domain.EventTypeApplicationClientSecretRotated, current, payload); err != nil {
			return err
		}
		out = &RotateClientSecretOutput{
			Application:          current,
			Secret:               ApplicationClientSecret{Slug: client.Slug, ClientID: client.ClientID, Secret: secret},
			PreviousSecretsEndAt: previousEndAt,
		}
		return nil
	})
	if err != nil {
		return nil, applicationReadError(err)
	}
	return out, nil
}

// clientLookupError answers a missing row as a client the request does not
// serve, and anything else as a read error, so an outage never reads as an
// unknown client.
func clientLookupError(err error) error {
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return domain.ErrApplicationClientNotFound()
	}
	return applicationReadError(err)
}

// applicationReadError maps a failed statement that is not a refusal.
func applicationReadError(err error) error {
	if _, ok := errors.AsType[*database.UnavailableError](err); ok {
		return domain.ErrUnavailable().WithParent(err)
	}
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	return domain.ErrInternal(err).WithMessage("failed to read or write application")
}
