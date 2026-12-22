package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/branding"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ---- Input types -------------------------------------------------------------

type CreateBrandingInput struct {
	ProjectID      string
	Layout         string
	LiquidTemplate string
	LogoURL        string
	HeroURL        string
	Theme          domain.BrandingTheme
	Typography     domain.BrandingTypography
	Shape          domain.BrandingShape
}

// BrandingService publishes and resolves immutable branding revisions
// (ADR 040). Revisions are create-only. Flow responses resolve through
// [ResolveFlowBranding].
type BrandingService struct {
	v2Pool    *DB
	revisions cache.Cache[BrandingRevisionKey, *domain.Branding]
}

// BrandingRevisionKey names one stored branding revision.
type BrandingRevisionKey struct {
	ProjectID  string
	RevisionID string
}

// BrandingServiceOption configures a BrandingService.
type BrandingServiceOption func(*BrandingService)

// WithBrandingRevisionCache keeps immutable branding revisions in revisions.
// Revisions are create-only and never edited or deleted individually, so an
// entry needs no invalidation.
func WithBrandingRevisionCache(revisions cache.Cache[BrandingRevisionKey, *domain.Branding]) BrandingServiceOption {
	return func(s *BrandingService) { s.revisions = revisions }
}

func NewBrandingService(v2Pool *DB, opts ...BrandingServiceOption) *BrandingService {
	s := &BrandingService{
		v2Pool:    v2Pool,
		revisions: cache.Disabled[BrandingRevisionKey, *domain.Branding]{},
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Create validates and publishes a new branding revision.
func (s *BrandingService) Create(ctx context.Context, input CreateBrandingInput) (_ *domain.Branding, err error) {
	ctx, end := startSpan(ctx, "BrandingService.Create")
	defer end(&err)

	entity, err := prepareBranding(input)
	if err != nil {
		return nil, err
	}
	if err := s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		return s.createBranding(ctx, tx.Statements(), entity)
	}); err != nil {
		// The ids are minted, so the only unique constraint a create can lose
		// is (project_id, branding_id, created_at): another revision landed on
		// the same instant. The other integrity constraint reachable from
		// user input is the FK to projects.
		if _, ok := errors.AsType[*database.UniqueError](err); ok {
			return nil, domain.ErrBrandingRevisionConflict().WithParent(err)
		}
		if _, ok := errors.AsType[*database.IntegrityViolationError](err); ok {
			return nil, domain.ErrBrandingInvalid("project does not exist", err)
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to create branding revision in database")
	}
	return entity, nil
}

func prepareBranding(input CreateBrandingInput) (*domain.Branding, error) {
	return domain.NewBranding(
		input.ProjectID,
		input.Layout,
		input.LiquidTemplate,
		input.LogoURL,
		input.HeroURL,
		input.Theme,
		input.Typography,
		input.Shape,
	)
}

// createBranding inserts a prepared branding revision and emits its event on stmts.
func (s *BrandingService) createBranding(ctx context.Context, stmts AllStatements, entity *domain.Branding) error {
	if err := stmts.CreateBranding(ctx, entity); err != nil {
		return err
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeBrandingCreated,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  entity.ProjectID,
		EntityType: "branding",
		EntityID:   entity.ID,
		Payload: domain.BrandingPayload{
			Layout:     entity.Layout,
			LogoURL:    entity.LogoURL,
			FontURL:    entity.Typography.FontURL,
			HeroURL:    entity.HeroURL,
			RevisionID: entity.RevisionID,
		},
	})
}

// resolveOrCreateBranding reuses any existing branding revision whose content
// matches (preferring the newest match), otherwise inserts the prepared revision.
func (s *BrandingService) resolveOrCreateBranding(
	ctx context.Context,
	stmts AllStatements,
	projectID string,
	prepared *domain.Branding,
) (*domain.Branding, error) {
	match, err := matchingBranding(ctx, stmts, projectID, prepared)
	if err != nil {
		return nil, err
	}
	if match != nil {
		return match, nil
	}
	if err := s.createBranding(ctx, stmts, prepared); err != nil {
		return nil, err
	}
	return prepared, nil
}

// matchingBranding returns the newest revision whose content equals want, or
// nil when none match. Scanning history lets Build reuse an older revision
// when the newest has diverged (A→B→A content-hash reuse).
func matchingBranding(ctx context.Context, stmts AllStatements, projectID string, want *domain.Branding) (*domain.Branding, error) {
	result, err := stmts.ListBrandings(WithAuthzListUnrestricted(ctx), branding.ListOptions(projectID, maxHistoricalRevisions))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list branding")
	}
	for _, item := range result.Items {
		if want.Equal(item) {
			return item, nil
		}
	}
	return nil, nil
}

func latestBranding(ctx context.Context, stmts AllStatements, projectID string) (*domain.Branding, error) {
	result, err := stmts.ListBrandings(WithAuthzListUnrestricted(ctx), branding.ListOptions(projectID, 1))
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to list branding")
	}
	if len(result.Items) == 0 {
		return nil, nil
	}
	return result.Items[0], nil
}

// Get returns the newest revision of a branding.
func (s *BrandingService) Get(ctx context.Context, projectID, id string) (_ *domain.Branding, err error) {
	ctx, end := startSpan(ctx, "BrandingService.Get")
	defer end(&err)

	entity, err := s.v2Pool.Statements().GetBranding(ctx, projectID, id)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrBrandingNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get branding from database")
	}
	return entity, nil
}

// GetRevision returns a single revision by id. It answers from the revision
// cache when the revision is there but never adds to it: management reads can
// name any of a project's revisions, and filling the cache from them would let
// one project crowd out the revisions other projects' flows pin.
func (s *BrandingService) GetRevision(ctx context.Context, projectID, revisionID string) (_ *domain.Branding, err error) {
	ctx, end := startSpan(ctx, "BrandingService.GetRevision")
	defer end(&err)
	return s.get(ctx, projectID, revisionID, false)
}

// GetPinned is Get for the revision a release pins, and keeps it in the
// revision cache for the flow responses that follow.
func (s *BrandingService) GetPinned(ctx context.Context, projectID, id string) (_ *domain.Branding, err error) {
	ctx, end := startSpan(ctx, "BrandingService.GetPinned")
	defer end(&err)
	return s.get(ctx, projectID, id, true)
}

func (s *BrandingService) get(ctx context.Context, projectID, id string, fill bool) (*domain.Branding, error) {
	key := BrandingRevisionKey{ProjectID: projectID, RevisionID: id}
	if entity, ok := s.revisions.Get(key); ok {
		return entity, nil
	}

	entity, err := s.v2Pool.Statements().GetBrandingRevision(ctx, projectID, id)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrBrandingNotFound()
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to get branding revision from database")
	}
	if fill {
		s.revisions.Add(key, entity)
	}
	return entity, nil
}

// flowBrandingReader is the branding lookup a flow response needs.
type flowBrandingReader interface {
	GetPinned(ctx context.Context, projectID, id string) (*domain.Branding, error)
}

// ResolveFlowBranding returns the revision the request's release pins, or nil
// when it pins none. The caller serves the built-in default for a nil revision
// or a failed read.
func ResolveFlowBranding(ctx context.Context, reader flowBrandingReader, projectID string) (*domain.Branding, error) {
	pins, err := runtimePins(ctx, domain.ReleasePointerKindBranding)
	if err != nil {
		return nil, err
	}
	pin, ok := pins[domain.ReleaseBrandingHandle]
	if !ok {
		return nil, nil
	}
	return reader.GetPinned(ctx, projectID, pin.RevisionID)
}

type ListBrandingInput struct {
	ProjectID string
	PageToken string
	Limit     int
}

type ListBrandingRevisionsInput struct {
	ProjectID string
	ID        string
	PageToken string
	Limit     int
}

type ListBrandingOutput struct {
	Items         []*domain.Branding
	NextPageToken string
}

// List returns the project's branding, at its newest revision. A project has
// at most one, so the list never has a next page.
func (s *BrandingService) List(ctx context.Context, input ListBrandingInput) (_ *ListBrandingOutput, err error) {
	ctx, end := startSpan(ctx, "BrandingService.List")
	defer end(&err)

	result, err := s.v2Pool.Statements().ListBrandings(ctx, branding.ListOptions(input.ProjectID, 1))
	if err != nil {
		return nil, mapListError(err, "failed to list branding")
	}
	return &ListBrandingOutput{Items: result.Items}, nil
}

// ListRevisions returns a page of a branding's revisions, newest first.
// Revisions accumulate forever by design, so the list is read a page at a
// time.
func (s *BrandingService) ListRevisions(ctx context.Context, input ListBrandingRevisionsInput) (_ *ListBrandingOutput, err error) {
	ctx, end := startSpan(ctx, "BrandingService.ListRevisions")
	defer end(&err)

	// The list answers an unknown branding with an empty page, so the lookup
	// is what tells a miss from a history.
	if _, err := s.Get(ctx, input.ProjectID, input.ID); err != nil {
		return nil, err
	}
	opts := branding.ListOptions(input.ProjectID, uint32(normalizeLimit(input.Limit)))
	opts.Filter = database.And(opts.Filter, database.Equal(database.Col(domain.BrandingFieldID), input.ID))
	opts.Pagination.Cursor = []byte(input.PageToken)

	result, err := s.v2Pool.Statements().ListBrandings(ctx, opts)
	if err != nil {
		return nil, mapListError(err, "failed to list branding revisions")
	}
	return &ListBrandingOutput{
		Items:         result.Items,
		NextPageToken: string(result.NextCursor),
	}, nil
}
