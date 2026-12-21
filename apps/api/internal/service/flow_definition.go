package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

type FlowDefinitionService interface {
	Create(ctx context.Context, req FlowDefinitionRequest) (*domain.FlowDefinition, error)
	Get(ctx context.Context, projectID, id string) (*domain.FlowDefinition, error)
	GetRevision(ctx context.Context, projectID, revisionID string) (*domain.FlowDefinition, error)
	List(ctx context.Context, req ListFlowDefinitionsRequest) (*ListFlowDefinitionsResponse, error)
	ListRevisions(ctx context.Context, req ListFlowDefinitionRevisionsRequest) (*ListFlowDefinitionsResponse, error)
}

type BuiltinSchemaProvider interface {
	GetBuiltinSchema(uri string) (*jsonschema.Schema, error)
	LatestSchemaURI(kind domain.KnownSchemaKind) (string, error)
}

type flowDefinitionValidatorFunc func(userSchema *jsonschema.Schema, flowDefinition domain.FlowDefinition) ([]domain.PivotingTarget, error)

type FlowDefinitionRequest struct {
	ProjectID     string
	Name          string
	SchemaVersion string // todo (grvijayan): currently empty as the request does not contain schema version
	FlowSchemaURI string // todo (grvijayan): schema_version (semver) stored in the db vs schema_uri needed for validation
	UserSchema    string
	Purposes      map[string]string
	Audience      domain.FlowDefinitionAudience
	Steps         []domain.FlowDefinitionStep
}

type flowDefinitionService struct {
	v2Pool                 *DB
	builtinSchemaProvider  BuiltinSchemaProvider
	validateFlowDefinition flowDefinitionValidatorFunc
	// builtinBases resolves a `user_schema` given as a built-in schema's `$id`
	// under whichever base the project stores it.
	builtinBases domain.BuiltinSchemaBases
}

func NewFlowDefinitionService(
	v2Pool *DB,
	schemaProvider BuiltinSchemaProvider,
	flowDefinitionValidatorFn flowDefinitionValidatorFunc,
	builtinBases domain.BuiltinSchemaBases,
) *flowDefinitionService {
	if flowDefinitionValidatorFn == nil {
		flowDefinitionValidatorFn = domain.ValidateFlowDefinition
	}
	return &flowDefinitionService{
		v2Pool:                 v2Pool,
		builtinSchemaProvider:  schemaProvider,
		validateFlowDefinition: flowDefinitionValidatorFn,
		builtinBases:           builtinBases,
	}
}

func (fd *flowDefinitionService) Create(ctx context.Context, req FlowDefinitionRequest) (_ *domain.FlowDefinition, err error) {
	ctx, end := startSpan(ctx, "FlowDefinitionService.Create")
	defer end(&err)

	stmts := fd.v2Pool.Statements()
	userSchema, err := newestUserSchema(ctx, stmts, fd.builtinBases, req.ProjectID, req.UserSchema)
	if err != nil {
		if errors.Is(err, domain.ErrJSONSchemaNotFound()) {
			return nil, domain.ErrFlowDefinitionInvalid(fmt.Sprintf("user schema %q not found", req.UserSchema), err)
		}
		return nil, domain.ErrSchemaFetchFailed("failed to fetch user schema", err)
	}
	flowDefinition, err := fd.prepareFlowDefinition(ctx, stmts, req, userSchema, nil)
	if err != nil {
		return nil, err
	}
	err = fd.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		return fd.createFlowDefinition(ctx, tx.Statements(), flowDefinition)
	})
	if err != nil {
		// The id is server-minted, so the only unique constraint a create can
		// lose is (project_id, name, created_at): another revision of the same
		// flow landed on the same instant. Other integrity violations (foreign
		// key, check) are not that race and keep their own semantics.
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil, domain.ErrFlowDefinitionRevisionConflict().WithParent(err)
		}
		return nil, err
	}
	return flowDefinition, nil
}

// prepareFlowDefinition validates and builds a flow definition without writing.
// userSchema is the schema the flow operates on — callers resolve the handle.
// bundleFlows names the flows of a Build bundle, the only flows its release
// pins; nil outside a Build.
func (fd *flowDefinitionService) prepareFlowDefinition(
	ctx context.Context,
	stmts AllStatements,
	req FlowDefinitionRequest,
	userSchema *domain.JSONSchema,
	bundleFlows map[string]bool,
) (*domain.FlowDefinition, error) {
	purposes, err := domain.FlowDefinitionPurposesFromStrings(req.Purposes)
	if err != nil {
		return nil, err
	}
	if userSchema.ObjectType == nil || *userSchema.ObjectType == "" {
		return nil, domain.ErrFlowDefinitionInvalid(fmt.Sprintf("user schema %q declares no objectType", req.UserSchema), nil)
	}
	flowDefinition, err := domain.NewFlowDefinition(
		"",
		req.ProjectID,
		req.Name,
		req.SchemaVersion,
		*userSchema.ObjectType,
		purposes,
		req.Audience,
		req.Steps,
	)
	if err != nil {
		return nil, err
	}
	if err := fd.validate(ctx, stmts, flowDefinition, userSchema, bundleFlows); err != nil {
		return nil, err
	}
	return flowDefinition, nil
}

// createFlowDefinition inserts a prepared flow definition and emits its event on stmts.
func (fd *flowDefinitionService) createFlowDefinition(ctx context.Context, stmts AllStatements, flowDefinition *domain.FlowDefinition) error {
	if err := stmts.CreateFlowDefinition(ctx, flowDefinition); err != nil {
		return err
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeFlowdefCreated,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  flowDefinition.ProjectID,
		EntityType: "flow_definition",
		EntityID:   flowDefinition.ID,
		Payload:    domain.FlowdefPayloadSnapshot(flowDefinition),
	})
}

// resolveOrCreateFlow reuses any existing revision of the flow name whose
// content matches (preferring the newest match), otherwise inserts.
func (fd *flowDefinitionService) resolveOrCreateFlow(
	ctx context.Context,
	stmts AllStatements,
	projectID string,
	definition *domain.FlowDefinition,
) (*domain.FlowDefinition, error) {
	match, err := matchingFlowByName(ctx, stmts, projectID, definition)
	if err != nil {
		return nil, err
	}
	if match != nil {
		return match, nil
	}
	if err := fd.createFlowDefinition(ctx, stmts, definition); err != nil {
		return nil, err
	}
	return definition, nil
}

// matchingFlowByName returns the newest revision of name whose content equals
// want, or nil when none match. Scanning every revision lets Build reuse an
// older revision when the newest has diverged (A→B→A content-hash reuse).
func matchingFlowByName(ctx context.Context, stmts AllStatements, projectID string, want *domain.FlowDefinition) (*domain.FlowDefinition, error) {
	result, err := stmts.ListFlowDefinitions(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.FlowDefinitionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
			database.Equal(database.Col(domain.FlowDefinitionFieldName), want.Name),
		),
		Pagination: database.Page[domain.FlowDefinitionField]{
			Limit: maxHistoricalRevisions,
			OrderBy: database.OrderBy[domain.FlowDefinitionField]{
				Columns: []database.Column[domain.FlowDefinitionField]{
					database.Col(domain.FlowDefinitionFieldCreatedAt),
					database.Col(domain.FlowDefinitionFieldRevisionID),
				},
				Direction: database.OrderDesc,
			},
		},
	}, FlowDefinitionQueryOptions{})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list flow definitions")
	}
	for _, item := range result.Items {
		if want.Equal(item) {
			return item, nil
		}
	}
	return nil, nil
}

func (fd *flowDefinitionService) validate(
	ctx context.Context,
	stmts AllStatements,
	flowDefinition *domain.FlowDefinition,
	sch *domain.JSONSchema,
	bundleFlows map[string]bool,
) error {
	userSchema, err := sch.Document()
	if err != nil {
		return domain.ErrSchemaFetchFailed("failed to unmarshal user schema", err)
	}

	pivotingTargets, err := fd.validateFlowDefinition(userSchema, *flowDefinition)
	if err != nil {
		return err
	}

	return fd.validatePivotingTargets(ctx, stmts, pivotingTargets, flowDefinition.ProjectID, bundleFlows)
}

func (fd *flowDefinitionService) validatePivotingTargets(
	ctx context.Context,
	stmts AllStatements,
	pivotingTargets []domain.PivotingTarget,
	projectID string,
	bundleFlows map[string]bool,
) error {
	if len(pivotingTargets) == 0 {
		return nil
	}
	for _, target := range pivotingTargets {
		if bundleFlows[target.Name] {
			continue
		}
		defs, err := stmts.ListFlowDefinitions(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.FlowDefinitionField]{
			Filter: database.And(
				database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
				database.Equal(database.Col(domain.FlowDefinitionFieldName), target.Name),
			),
		}, FlowDefinitionQueryOptions{})
		if err != nil {
			return err
		}
		if len(defs.Items) == 0 {
			return domain.ErrFlowDefinitionInvalid(fmt.Sprintf(
				"step %q: transition %q targets unknown flow %q", target.Step, target.Transition, target.Name), nil)
		}
	}
	return nil
}

// maxHistoricalRevisions caps how far Build looks for a content match when
// reusing an older revision. Revisions accumulate forever; the cap covers
// normal authoring without unbounded scans.
const maxHistoricalRevisions = 100

func (fd *flowDefinitionService) Get(ctx context.Context, projectID, id string) (_ *domain.FlowDefinition, err error) {
	ctx, end := startSpan(ctx, "FlowDefinitionService.Get")
	defer end(&err)

	// todo (grvijayan): get the project ID from the context when the functionality is implemented
	if projectID == "" {
		return nil, domain.ErrMissingProjectID()
	}
	if id == "" {
		return nil, domain.ErrMissingFlowDefinitionID()
	}
	return flowDefinitionRead(fd.v2Pool.Statements().GetFlowDefinition(ctx, projectID, id))
}

func (fd *flowDefinitionService) GetRevision(ctx context.Context, projectID, revisionID string) (_ *domain.FlowDefinition, err error) {
	ctx, end := startSpan(ctx, "FlowDefinitionService.GetRevision")
	defer end(&err)

	if projectID == "" {
		return nil, domain.ErrMissingProjectID()
	}
	return flowDefinitionRead(fd.v2Pool.Statements().GetFlowDefinitionRevision(ctx, projectID, revisionID))
}

func flowDefinitionRead(definition *domain.FlowDefinition, err error) (*domain.FlowDefinition, error) {
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return nil, domain.ErrFlowDefinitionNotFound()
	}
	if err != nil {
		return nil, err
	}
	return definition, nil
}

type ListFlowDefinitionRevisionsRequest struct {
	ProjectID string
	ID        string
	Limit     int
	PageToken string
}

func (fd *flowDefinitionService) ListRevisions(ctx context.Context, req ListFlowDefinitionRevisionsRequest) (_ *ListFlowDefinitionsResponse, err error) {
	ctx, end := startSpan(ctx, "FlowDefinitionService.ListRevisions")
	defer end(&err)

	// The list answers an unknown flow definition with an empty page, so the
	// lookup is what tells a miss from a history.
	if _, err := fd.Get(ctx, req.ProjectID, req.ID); err != nil {
		return nil, err
	}
	result, err := fd.v2Pool.Statements().ListFlowDefinitions(ctx, &database.ListOptions[domain.FlowDefinitionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), req.ProjectID),
			database.Equal(database.Col(domain.FlowDefinitionFieldID), req.ID),
		),
		Pagination: database.Page[domain.FlowDefinitionField]{
			Limit:  uint32(normalizeLimit(req.Limit)),
			Cursor: []byte(req.PageToken),
		},
	}, FlowDefinitionQueryOptions{})
	if err != nil {
		return nil, mapListError(err, "failed to list flow definition revisions")
	}
	return &ListFlowDefinitionsResponse{Items: result.Items, NextPageToken: string(result.NextCursor)}, nil
}

type ListFlowDefinitionsRequest struct {
	ProjectID string
	Purpose   string
	Name      string
	// ID narrows the list to the flow definition with this id.
	ID string
	// LatestRevision keeps only the newest revision of each flow name.
	LatestRevision bool
	Limit          int
	PageToken      string
}

type ListFlowDefinitionsResponse struct {
	Items         []*domain.FlowDefinition
	NextPageToken string
}

func (fd *flowDefinitionService) List(ctx context.Context, req ListFlowDefinitionsRequest) (_ *ListFlowDefinitionsResponse, err error) {
	ctx, end := startSpan(ctx, "FlowDefinitionService.List")
	defer end(&err)

	// todo (grvijayan): get the project ID from the context when the functionality is implemented
	if req.ProjectID == "" {
		return nil, domain.ErrMissingProjectID()
	}
	filters := []database.Filter[domain.FlowDefinitionField]{
		database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), req.ProjectID),
	}
	if req.Purpose != "" {
		purpose, err := domain.FlowDefinitionPurposeString(req.Purpose)
		if err != nil {
			return nil, domain.ErrFlowDefinitionInvalid("invalid purpose", nil)
		}
		filters = append(filters, database.ArrayContains(database.Col(domain.FlowDefinitionFieldPurposes), purpose.String()))
	}
	if req.Name != "" {
		filters = append(filters, database.Equal(database.Col(domain.FlowDefinitionFieldName), req.Name))
	}
	if req.ID != "" {
		filters = append(filters, database.Equal(database.Col(domain.FlowDefinitionFieldID), req.ID))
	}
	cursor, err := revisionsCursor(req.PageToken, req.LatestRevision)
	if err != nil {
		return nil, err
	}
	opts := &database.ListOptions[domain.FlowDefinitionField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.FlowDefinitionField]{
			Limit:  uint32(normalizeLimit(req.Limit)),
			Cursor: cursor,
		},
	}
	result, err := fd.v2Pool.Statements().ListFlowDefinitions(ctx, opts,
		FlowDefinitionQueryOptions{LatestRevision: req.LatestRevision})
	if err != nil {
		return nil, mapListError(err, "failed to list flow definitions")
	}
	return &ListFlowDefinitionsResponse{
		Items:         result.Items,
		NextPageToken: stampRevisionsMode(result.NextCursor, req.LatestRevision),
	}, nil
}
