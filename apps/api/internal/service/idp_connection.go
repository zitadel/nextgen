package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/idpconnection"
)

type CreateIDPConnectionOutput struct {
	Connection *domain.IDPConnection
	// Created distinguishes a new connection from a new revision of an
	// existing one, which the caller answers 200 to rather than 201.
	Created bool
}

type ListIDPConnectionsInput struct {
	ProjectID string
	// ID narrows the list to the connection with this id.
	ID        string
	Sorting   *Sorting // optional; defaults to created_at asc
	Filters   []Filter
	Limit     int
	PageToken string
}

type ListIDPConnectionRevisionsInput struct {
	ProjectID string
	ID        string
	Limit     int
	PageToken string
}

type ListIDPConnectionsOutput struct {
	Items         []*domain.IDPConnection
	NextPageToken string
}

// ConnectionTrustCheck is asked before a write that changes whose word the
// connection slug takes for who a person is
// ([domain.IDPConnectionTrustChanged]); its error refuses the write (ADR 094
// §4). It runs in the write's transaction and reads through its statements, so
// it decides on the revision the write follows. nil asks nothing: the server
// writes for itself.
type ConnectionTrustCheck func(ctx context.Context, stmts AuthzResolverStatements, slug string) error

// ask runs the check when next, written over stored, needs it. stored is nil
// for a new connection.
func (check ConnectionTrustCheck) ask(ctx context.Context, stmts AuthzResolverStatements, slug string, stored, next []byte) error {
	if check == nil {
		return nil
	}
	changed, err := domain.IDPConnectionTrustChanged(stored, next)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to compare identity provider documents")
	}
	if !changed {
		return nil
	}
	return check(ctx, stmts, slug)
}

type IDPConnectionService interface {
	CreateOrRevise(ctx context.Context, projectID string, document []byte, check ConnectionTrustCheck) (*CreateIDPConnectionOutput, error)
	Get(ctx context.Context, projectID, id string) (*domain.IDPConnection, error)
	GetRevision(ctx context.Context, projectID, revisionID string) (*domain.IDPConnection, error)
	List(ctx context.Context, input ListIDPConnectionsInput) (*ListIDPConnectionsOutput, error)
	ListRevisions(ctx context.Context, input ListIDPConnectionRevisionsInput) (*ListIDPConnectionsOutput, error)
}

type idpConnectionService struct {
	v2Pool  *DB
	schemas BuiltinSchemaProvider
}

func NewIDPConnectionService(v2Pool *DB, schemas BuiltinSchemaProvider) *idpConnectionService {
	return &idpConnectionService{v2Pool: v2Pool, schemas: schemas}
}

// CreateOrRevise stores document as a new connection when its slug is new in
// the project, and as a new revision of the existing connection otherwise.
// check is asked where the write needs it.
func (s *idpConnectionService) CreateOrRevise(ctx context.Context, projectID string, document []byte, check ConnectionTrustCheck) (_ *CreateIDPConnectionOutput, err error) {
	ctx, end := startSpan(ctx, "IDPConnectionService.CreateOrRevise")
	defer end(&err)

	slug, err := s.validate(document)
	if err != nil {
		return nil, err
	}

	existing, err := s.get(ctx, projectID, domain.IDPConnectionFieldSlug, slug)
	if err == nil {
		return s.reviseByID(ctx, projectID, existing.ID, document, check)
	}
	if !errors.Is(err, domain.ErrIDPConnectionNotFound()) {
		return nil, err
	}

	entity := &domain.IDPConnection{ProjectID: projectID, Slug: slug, Document: document}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		return s.create(ctx, tx.Statements(), entity, check)
	})
	if err == nil {
		return &CreateIDPConnectionOutput{Connection: entity, Created: true}, nil
	}
	if !errors.Is(err, errIDPSlugTaken) {
		return nil, mapIDPCreateError(err)
	}
	// Another caller created the slug between the read and the insert. Its
	// connection is the one this document now revises.
	existing, err = s.get(ctx, projectID, domain.IDPConnectionFieldSlug, slug)
	if err != nil {
		return nil, err
	}
	return s.reviseByID(ctx, projectID, existing.ID, document, check)
}

// resolveOrCreate writes a validated document on stmts. When a connection with
// slug already exists and its document matches, that revision is returned
// without writing. Callers must have validated document already.
func (s *idpConnectionService) resolveOrCreate(ctx context.Context, stmts AllStatements, projectID, slug string, document []byte, check ConnectionTrustCheck) (*CreateIDPConnectionOutput, error) {
	existing, err := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldSlug, slug))
	if err == nil {
		return s.resolveExistingIDP(ctx, stmts, existing, document, check)
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return nil, domain.ErrInternal(err).WithMessage("failed to look up identity provider connection")
	}
	entity := &domain.IDPConnection{ProjectID: projectID, Slug: slug, Document: document}
	if err := s.create(ctx, stmts, entity, check); err != nil {
		if errors.Is(err, errIDPSlugTaken) {
			// Another caller won the slug; reuse or revise through the same
			// locked path so content reuse and event deltas stay correct.
			existing, getErr := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldSlug, slug))
			if getErr != nil {
				return nil, getErr
			}
			return s.resolveExistingIDP(ctx, stmts, existing, document, check)
		}
		return nil, err
	}
	return &CreateIDPConnectionOutput{Connection: entity, Created: true}, nil
}

// resolveExistingIDP reuses a matching revision of existing when document
// matches any historical revision (preferring the newest match), otherwise
// locks and revises. Equality is checked again after the lock so a concurrent
// winner that already wrote the same document is not revised again.
func (s *idpConnectionService) resolveExistingIDP(
	ctx context.Context,
	stmts AllStatements,
	existing *domain.IDPConnection,
	document []byte,
	check ConnectionTrustCheck,
) (*CreateIDPConnectionOutput, error) {
	match, err := matchingIDPRevision(ctx, stmts, existing, document)
	if err != nil {
		return nil, err
	}
	if match != nil {
		return &CreateIDPConnectionOutput{Connection: match}, nil
	}
	if err := stmts.LockIDPConnection(ctx, existing.ProjectID, existing.ID); err != nil {
		return nil, err
	}
	current, err := stmts.GetIDPConnection(ctx, idpConnectionBy(existing.ProjectID, domain.IDPConnectionFieldID, existing.ID))
	if err != nil {
		return nil, err
	}
	same, err := domain.JSONEqual(current.Document, document)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to compare identity provider documents")
	}
	if same {
		return &CreateIDPConnectionOutput{Connection: current}, nil
	}
	entity, err := s.revise(ctx, stmts, current, document, check)
	if err != nil {
		return nil, err
	}
	return &CreateIDPConnectionOutput{Connection: entity}, nil
}

// matchingIDPRevision returns the newest revision of connection whose document
// equals want, or nil when none match. Where the newest revision or want has
// an `id_jag` block, only the newest revision counts: the grant reads the
// newest, so reusing an older one would leave Cross App Access as the newest
// says, turned on where want turns it off, open to domains want drops, or
// missing where want adds it.
func matchingIDPRevision(
	ctx context.Context,
	stmts AllStatements,
	connection *domain.IDPConnection,
	want []byte,
) (*domain.IDPConnection, error) {
	same, err := domain.JSONEqual(connection.Document, want)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to compare identity provider documents")
	}
	if same {
		return connection, nil
	}
	for _, document := range [][]byte{connection.Document, want} {
		idjag, err := domain.ParseIDJAGConnection(connection.ID, document)
		if err != nil {
			return nil, err
		}
		if idjag != nil {
			return nil, nil
		}
	}
	result, err := stmts.ListIDPConnectionRevisions(WithAuthzListUnrestricted(ctx), connection.ProjectID, connection.ID, database.Page[domain.IDPConnectionField]{
		Limit:   maxHistoricalRevisions,
		OrderBy: idpconnection.RevisionsNewestFirst(),
	})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list identity provider connection revisions")
	}
	for _, item := range result.Items {
		same, eqErr := domain.JSONEqual(item.Document, want)
		if eqErr != nil {
			return nil, domain.ErrInternal(eqErr).WithMessage("failed to compare identity provider documents")
		}
		if same {
			return item, nil
		}
	}
	return nil, nil
}

// errIDPSlugTaken reports that create lost the race for a slug to another
// caller, which CreateOrRevise answers by revising the winner's connection.
var errIDPSlugTaken = errors.New("identity provider connection slug taken")

// validate checks document against the connection.json schema and returns
// its slug. The request decoder cannot do this alone: its model drops the
// schema's root allOf, which ties `protocol` to the `oidc` block and gives a
// connection without them an `id_jag` block and no sign-in fields.
//
// Each block's parse then runs on the document, so a connection the server
// would refuse at sign-in or at the token endpoint is refused here, while the
// author can still fix it: an oidc block that sets an endpoint without the
// others. The parses' other rules repeat the schema's, which already passed,
// so any other refusal of the oidc parse is reported as req.invalid.
func (s *idpConnectionService) validate(document []byte) (string, error) {
	doc, err := validateBuiltinSchema(s.schemas, domain.SchemaKindIDPConnection, document)
	if err != nil {
		return "", err
	}
	slug, _ := doc["slug"].(string)
	if _, ok := doc["id_jag"]; ok {
		if _, err := domain.ParseIDJAGConnection("", document); err != nil {
			return "", err
		}
	}
	if _, ok := doc["oidc"]; !ok {
		return slug, nil
	}
	if _, err := idp.ParseConnection("", document); err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok && de.Code == domain.ErrIDPEndpointsPartial(nil).Code {
			return "", err
		}
		return "", domain.ErrRequestInvalid().WithParent(err)
	}
	return slug, nil
}

// create inserts entity and emits its created event on stmts. The issuer of
// an `id_jag` block must be one no other connection of the project trusts.
func (s *idpConnectionService) create(ctx context.Context, stmts AllStatements, entity *domain.IDPConnection, check ConnectionTrustCheck) error {
	if err := check.ask(ctx, stmts, entity.Slug, nil, entity.Document); err != nil {
		return err
	}
	if err := idjagIssuerFree(ctx, stmts, entity); err != nil {
		return err
	}
	if err := stmts.CreateIDPConnection(ctx, entity); err != nil {
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return fmt.Errorf("%w: %w", errIDPSlugTaken, err)
		}
		if _, ok := errors.AsType[*database.ForeignKeyError](err); ok {
			return domain.ErrIDPConnectionNotFound().WithParent(err)
		}
		return domain.ErrInternal(err).WithMessage("failed to create identity provider connection")
	}
	payload, err := domain.IDPConnectionPayloadSnapshot(entity)
	if err != nil {
		return err
	}
	return emitIDPConnectionEvent(ctx, stmts, domain.EventTypeIDPCreated, entity, payload)
}

func mapIDPCreateError(err error) error {
	// project_id is the only foreign key on a new connection, so a violation
	// means the project was deleted underneath the call.
	if _, ok := errors.AsType[*database.ForeignKeyError](err); ok {
		return domain.ErrIDPConnectionNotFound().WithParent(err)
	}
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	return domain.ErrInternal(err).WithMessage("failed to create identity provider connection")
}

// reviseByID appends document as a new revision of connection id. The newest
// revision is read inside the transaction, so the immutability check and the
// event delta compare against the revision this one follows, not a copy read
// before a concurrent revise landed.
//
// The connection row is locked before that read. Without the lock two
// concurrent revisions could both read the same newest revision (a plain
// read does not wait at READ COMMITTED), and the later one would compute its
// delta against a revision that is no longer the one it follows.
func (s *idpConnectionService) reviseByID(ctx context.Context, projectID, id string, document []byte, check ConnectionTrustCheck) (*CreateIDPConnectionOutput, error) {
	var entity *domain.IDPConnection
	err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.LockIDPConnection(ctx, projectID, id); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return domain.ErrIDPConnectionNotFound().WithParent(err)
			}
			return err
		}
		current, err := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldID, id))
		if err != nil {
			return err
		}
		entity, err = s.revise(ctx, stmts, current, document, check)
		return err
	})
	if err != nil {
		// Two revisions of one connection on the same instant have no newest,
		// so the storage unique index rejects the second one.
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil, domain.ErrIDPConnectionRevisionConflict().WithParent(err)
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to revise identity provider connection")
	}
	return &CreateIDPConnectionOutput{Connection: entity}, nil
}

// revise appends document as a new revision of current on stmts.
func (s *idpConnectionService) revise(ctx context.Context, stmts AllStatements, current *domain.IDPConnection, document []byte, check ConnectionTrustCheck) (*domain.IDPConnection, error) {
	changed, err := domain.IDPConnectionImmutableFieldsChanged(current.Document, document)
	if err != nil {
		return nil, err
	}
	if len(changed) > 0 {
		return nil, domain.ErrIDPConnectionFieldImmutable(map[string][]string{"fields": changed})
	}
	if err := check.ask(ctx, stmts, current.Slug, current.Document, document); err != nil {
		return nil, err
	}
	previous, err := domain.ParseIDJAGConnection(current.ID, current.Document)
	if err != nil {
		return nil, err
	}
	entity := &domain.IDPConnection{
		ProjectID: current.ProjectID,
		ID:        current.ID,
		Slug:      current.Slug,
		Document:  document,
		CreatedAt: current.CreatedAt,
	}
	// A revision that adds an `id_jag` block takes its issuer as a create
	// would. One that keeps the block keeps its issuer, which is fixed.
	if previous == nil {
		if err := idjagIssuerFree(ctx, stmts, entity); err != nil {
			return nil, err
		}
	}
	next, err := domain.ParseIDJAGConnection(current.ID, document)
	if err != nil {
		return nil, err
	}
	if err := stmts.ReviseIDPConnection(ctx, entity); err != nil {
		return nil, err
	}
	payload, err := domain.IDPConnectionPayloadDelta(current, entity)
	if err != nil {
		return nil, err
	}
	if err := emitIDPConnectionEvent(ctx, stmts, domain.EventTypeIDPUpdated, entity, payload); err != nil {
		return nil, err
	}
	// The delegations granted on a connection's assertions end with the
	// Cross App Access settings they were granted under: a narrower domain
	// list, a connection turned off or a dropped block takes effect at once,
	// and the client asks for a new assertion. A revision that changes only
	// the sign-in settings, such as a rotated client secret, leaves them.
	// The lock taken before current was read makes a grant under way finish
	// first, so its delegation is revoked here too.
	if previous != nil && !previous.Same(next) {
		if err := revokeIDPDelegations(ctx, stmts, current.ProjectID, current.ID, time.Now().UTC(), domain.DelegationRevokedReasonIDPRevised); err != nil {
			return nil, err
		}
	}
	return entity, nil
}

// idjagIssuerFree refuses an `id_jag` block on entity whose issuer another
// connection of the project trusts, turned off or not, with
// [domain.ErrIDPIssuerTaken]: an assertion's issuer leads to one connection.
// Two creates that race past it both land; the grant then trusts neither
// until one is turned off.
func idjagIssuerFree(ctx context.Context, stmts AllStatements, entity *domain.IDPConnection) error {
	created, err := domain.ParseIDJAGConnection(entity.ID, entity.Document)
	if err != nil || created == nil {
		return err
	}
	existing, err := idjagConnections(ctx, stmts, entity.ProjectID)
	if err != nil {
		return err
	}
	for _, connection := range existing {
		if connection.ID != entity.ID && connection.Issuer == created.Issuer {
			return domain.ErrIDPIssuerTaken()
		}
	}
	return nil
}

// idjagConnections are the `id_jag` blocks of the project's connections at
// their newest revisions, read whatever the caller may see: the server decides on them.
func idjagConnections(ctx context.Context, stmts AllStatements, projectID string) ([]*domain.IDJAGConnection, error) {
	ctx = WithAuthzListUnrestricted(ctx)
	var (
		found  []*domain.IDJAGConnection
		cursor []byte
	)
	for {
		page, err := stmts.ListIDPConnections(ctx, &database.ListOptions[domain.IDPConnectionField]{
			Filter: database.Equal(database.Col(domain.IDPConnectionFieldProjectID), projectID),
			Pagination: database.Page[domain.IDPConnectionField]{
				Limit: 100,
				OrderBy: database.OrderBy[domain.IDPConnectionField]{
					Columns:   []database.Column[domain.IDPConnectionField]{database.Col(domain.IDPConnectionFieldID)},
					Direction: database.OrderAsc,
				},
				Cursor: cursor,
			},
		})
		if err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			connection, err := domain.ParseIDJAGConnection(item.ID, item.Document)
			if err != nil {
				return nil, err
			}
			if connection != nil {
				found = append(found, connection)
			}
		}
		if len(page.NextCursor) == 0 {
			return found, nil
		}
		cursor = page.NextCursor
	}
}

func emitIDPConnectionEvent(ctx context.Context, stmts AllStatements, eventType domain.EventType, entity *domain.IDPConnection, payload domain.IDPConnectionPayload) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       eventType,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  entity.ProjectID,
		EntityType: "connection",
		EntityID:   entity.ID,
		Payload:    payload,
	})
}

func (s *idpConnectionService) Get(ctx context.Context, projectID, id string) (_ *domain.IDPConnection, err error) {
	ctx, end := startSpan(ctx, "IDPConnectionService.Get")
	defer end(&err)

	return s.get(ctx, projectID, domain.IDPConnectionFieldID, id)
}

func (s *idpConnectionService) get(ctx context.Context, projectID string, field domain.IDPConnectionField, value string) (*domain.IDPConnection, error) {
	entity, err := s.v2Pool.Statements().GetIDPConnection(ctx, idpConnectionBy(projectID, field, value))
	return entity, mapIDPConnectionReadError(err)
}

func idpConnectionBy(projectID string, field domain.IDPConnectionField, value string) database.Filter[domain.IDPConnectionField] {
	return database.And(
		database.Equal(database.Col(domain.IDPConnectionFieldProjectID), projectID),
		database.Equal(database.Col(field), value),
	)
}

func (s *idpConnectionService) GetRevision(ctx context.Context, projectID, revisionID string) (_ *domain.IDPConnection, err error) {
	ctx, end := startSpan(ctx, "IDPConnectionService.GetRevision")
	defer end(&err)

	entity, err := s.v2Pool.Statements().GetIDPConnectionRevision(ctx, projectID, revisionID)
	return entity, mapIDPConnectionReadError(err)
}

func mapIDPConnectionReadError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return domain.ErrIDPConnectionNotFound()
	}
	return domain.ErrInternal(err).WithMessage("failed to get identity provider connection")
}

// List returns each connection of the project once, at its newest revision.
func (s *idpConnectionService) List(ctx context.Context, input ListIDPConnectionsInput) (_ *ListIDPConnectionsOutput, err error) {
	ctx, end := startSpan(ctx, "IDPConnectionService.List")
	defer end(&err)

	filters := make([]database.Filter[domain.IDPConnectionField], 0, len(input.Filters)+1)
	filters = append(filters, database.Equal(database.Col(domain.IDPConnectionFieldProjectID), input.ProjectID))
	if input.ID != "" {
		filters = append(filters, database.Equal(database.Col(domain.IDPConnectionFieldID), input.ID))
	}
	for _, f := range input.Filters {
		filter, err := idpConnectionFilter(f)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	orderBy, err := listOrderBy(input.Sorting, domain.IDPConnectionFieldCreatedAt, database.OrderAsc, idpConnectionField, domain.IDPConnectionFieldID)
	if err != nil {
		return nil, err
	}

	result, err := s.v2Pool.Statements().ListIDPConnections(ctx, &database.ListOptions[domain.IDPConnectionField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.IDPConnectionField]{
			Limit:   uint32(normalizeLimit(input.Limit)),
			OrderBy: orderBy,
			Cursor:  []byte(input.PageToken),
		},
	})
	if err != nil {
		return nil, mapListError(err, "failed to list identity provider connections")
	}
	return &ListIDPConnectionsOutput{Items: result.Items, NextPageToken: string(result.NextCursor)}, nil
}

// ListRevisions pages one connection's revisions, newest first.
func (s *idpConnectionService) ListRevisions(ctx context.Context, input ListIDPConnectionRevisionsInput) (_ *ListIDPConnectionsOutput, err error) {
	ctx, end := startSpan(ctx, "IDPConnectionService.ListRevisions")
	defer end(&err)

	// The revisions statement answers an unknown connection with an empty
	// page, so the lookup is what tells a miss from a connection's history.
	if _, err := s.Get(ctx, input.ProjectID, input.ID); err != nil {
		return nil, err
	}
	result, err := s.v2Pool.Statements().ListIDPConnectionRevisions(ctx, input.ProjectID, input.ID, database.Page[domain.IDPConnectionField]{
		Limit:   uint32(normalizeLimit(input.Limit)),
		OrderBy: idpconnection.RevisionsNewestFirst(),
		Cursor:  []byte(input.PageToken),
	})
	if err != nil {
		return nil, mapListError(err, "failed to list identity provider connection revisions")
	}
	return &ListIDPConnectionsOutput{Items: result.Items, NextPageToken: string(result.NextCursor)}, nil
}

// idpConnectionFilter maps an API filter predicate to a storage filter.
func idpConnectionFilter(f Filter) (database.Filter[domain.IDPConnectionField], error) {
	switch f.Field {
	case "created_at":
		return createdAtFilter(f.Operation, database.Col(domain.IDPConnectionFieldCreatedAt), f.Value)
	case "slug":
		value, err := stringFilterValue(f)
		if err != nil {
			return nil, err
		}
		return stringFilter(f.Operation, database.Col(domain.IDPConnectionFieldSlug), value)
	default:
		return nil, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", f.Field))
	}
}

// idpConnectionField maps an API sort field to its [domain.IDPConnectionField].
func idpConnectionField(field string) (domain.IDPConnectionField, error) {
	switch field {
	case "created_at":
		return domain.IDPConnectionFieldCreatedAt, nil
	case "slug":
		return domain.IDPConnectionFieldSlug, nil
	default:
		return domain.IDPConnectionFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}
