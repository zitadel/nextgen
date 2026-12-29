package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/ianlancetaylor/jsonschema"

	"github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"
	"github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const projectFieldCreatedAt = "created_at"

// ProjectService is the project use-case surface.
type ProjectService interface {
	// Create generates a new project with server-minted secrets and persists it.
	// If seedDefaults is true, server fallback schema and flow resources are
	// created with the project for non-CLI creation paths.
	// linkTarget, when not nil, is the link target the project starts with. It
	// must start with a primary origin in origins.
	// Returns the stored project including timestamps.
	Create(ctx context.Context, name string, origins []domain.Origin, seedDefaults bool, linkTarget *string) (*domain.Project, error)

	// AddOrigin stores one origin pattern on the project (idempotent for the
	// same pattern+kind; rejects kind conflicts).
	AddOrigin(ctx context.Context, projectID string, origin domain.Origin) (*domain.Origin, error)
	// RemoveOrigin deletes one origin pattern (idempotent when missing).
	RemoveOrigin(ctx context.Context, projectID, pattern string) error

	// CreateWithID is Create under a caller-supplied id, for the one project
	// whose id the server owns rather than mints: the platform project
	// (domain.PlatformProjectID). Reports the same already-exists error as
	// Create when the id is taken.
	CreateWithID(ctx context.Context, id, name string, origins []domain.Origin, seedDefaults bool) (*domain.Project, error)

	// CreateOwned is Create for a person (ADR 094 §5, ADR 054 §7): the
	// project is owned from the start by teamID, a team of platformProjectID
	// userID admins, or, when teamID is empty, by the personal team userID
	// has there, attached as a claim attaches it (the single active
	// owning-team grant) and in the same transaction, so no project of theirs
	// is ever unowned. The returned project's OwningTeamID names that team.
	// Returns domain.ErrClaimNoPersonalTeam or domain.ErrPersonalTeamNotActive
	// when, without teamID, the person has no active personal team there;
	// with it, domain.ErrTeamNotFound (TeamNotHoldableMessage) or domain.ErrTeamAdminRequired
	// (PlatformAccess.TeamToHold). Either way it creates nothing.
	CreateOwned(ctx context.Context, name string, origins []domain.Origin, seedDefaults bool, platformProjectID, userID, teamID string, linkTarget *string) (*domain.Project, error)

	// Get retrieves a project by ID, with what opts asks for besides.
	// Returns [database.NoRowFoundError] when no project with the given ID exists.
	Get(ctx context.Context, id string, opts ProjectQueryOptions) (*domain.Project, error)

	// DefaultProject resolves the transitional standalone default retained by
	// Console ADR 0004 §2's bootstrap cutover rule: the configured project when
	// cfgProjectID is set — which must exist; a missing configured project is a
	// configuration error — otherwise the deployment's first-created
	// project. Returns (nil, nil) while no project exists yet: the server
	// never creates the default project, the customer's integration
	// (`zitadel project create` → POST /projects) does.
	DefaultProject(ctx context.Context, cfgProjectID string) (*domain.Project, error)

	// Update applies the fields req names and leaves the rest of the project
	// alone, which is what makes it the body of a PATCH.
	// Returns domain.ErrProjectMissingID, domain.ErrProjectNameInvalid or
	// domain.ErrProjectPasswordHashInvalid for validation failures.
	// Returns domain.ErrProjectNotFound when no project with the given ID exists; other failures return domain.ErrInternal.
	Update(ctx context.Context, req UpdateProjectRequest) (*domain.Project, error)

	// List returns projects matching the request, ordered and paginated with an
	// opaque cursor token. The returned NextPageToken is empty when the last page
	// has been reached.
	// Returns domain.ErrProjectMissingID when the request carries no project.
	List(ctx context.Context, req ListProjectsRequest) (*ListProjectsResponse, error)

	// ListAuthorized returns the projects the session user holds an active
	// grant on, directly or through a team (ADR 053 §6), ordered by project id,
	// or by creation time when the request names an order, and paginated with
	// an opaque cursor. Unlike List it spans projects: the grants are the
	// scope, not the caller's own project.
	//
	// The session user must be active in its home project; deactivated users are
	// refused even if their session outlives the deactivation (#553).
	// Returns domain.ErrSessionTokenInvalid when either id is missing.
	//
	// It answers from the platform's side (ADR 104 §4): the registry of
	// projects and the person's roles, never the projects table, so a
	// project's cell-only fields (its password hashing method) are not in it.
	ListAuthorized(ctx context.Context, req ListAuthorizedProjectsRequest) (*ListMyProjectsResponse, error)

	// ListEveryProject lists every project of the deployment for a session
	// user the caller has established is a platform admin (ADR 075 §6),
	// who can act on all of them. The session-user refusal, order and paging
	// are ListAuthorized's, so a page token from one continues the other.
	ListEveryProject(ctx context.Context, req ListAuthorizedProjectsRequest) (*ListMyProjectsResponse, error)

	// Delete hard-deletes a project, cascading to its child resources through the
	// storage delete. Deleting a project that does not exist is a no-op.
	Delete(ctx context.Context, id string) error
}

// NewProjectService returns a [ProjectService] backed by the given repository.
// sharedHosts is the effective origins.shared_hosts host→allow-regexp map after
// config replace-defaults (nil/empty disables shared-host unbounded checks).
func NewProjectService(
	v2Pool *DB,
	serverURL string,
	schemaValidator *domain.SchemaValidator,
	keyService KeyService,
	hashers *crypto.HasherFactory,
	sharedHosts map[string]*regexp.Regexp,
	opts ...ProjectServiceOption,
) ProjectService {
	s := &projectService{
		v2Pool:          v2Pool,
		serverURL:       serverURL,
		schemaValidator: schemaValidator,
		keyService:      keyService,
		hashers:         hashers,
		originValidator: domain.OriginValidator{SharedHosts: sharedHosts},
		platformSync:    NoPlatformSync{},
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// ProjectServiceOption configures the project service.
type ProjectServiceOption func(*projectService)

// WithPlatformSync tells sync what the platform keeps of a project when it
// changes: its summary after a rename or an origin change, and its deletion
// (ADR 104 §4). Without it, a server is its own platform ([NoPlatformSync]).
func WithPlatformSync(sync PlatformSync) ProjectServiceOption {
	return func(s *projectService) {
		if sync != nil {
			s.platformSync = sync
		}
	}
}

type projectService struct {
	v2Pool          *DB
	serverURL       string
	schemaValidator *domain.SchemaValidator
	keyService      KeyService
	// hashers is the deployment's hashing configuration, which is what decides
	// whether a project may write with the method it asked for.
	hashers         *crypto.HasherFactory
	originValidator domain.OriginValidator
	// platformSync is told what the platform keeps of a changed project.
	platformSync PlatformSync
}

var _ ProjectService = (*projectService)(nil)

func (s *projectService) Create(ctx context.Context, name string, origins []domain.Origin, seedDefaults bool, linkTarget *string) (_ *domain.Project, err error) {
	ctx, end := startSpan(ctx, "ProjectService.Create")
	defer end(&err)

	project, err := domain.NewProject(name, origins)
	if err != nil {
		return nil, err
	}
	if err := s.originValidator.ValidateAll(project.Origins); err != nil {
		return nil, err
	}
	if linkTarget != nil {
		if project.LinkTarget, err = domain.NewLinkTarget(*linkTarget, project.Origins); err != nil {
			return nil, err
		}
	}
	return s.create(ctx, project, seedDefaults, nil)
}

func (s *projectService) CreateOwned(ctx context.Context, name string, origins []domain.Origin, seedDefaults bool, platformProjectID, userID, teamID string, linkTarget *string) (_ *domain.Project, err error) {
	ctx, end := startSpan(ctx, "ProjectService.CreateOwned")
	defer end(&err)

	project, err := domain.NewProject(name, origins)
	if err != nil {
		return nil, err
	}
	if err := s.originValidator.ValidateAll(project.Origins); err != nil {
		return nil, err
	}
	if linkTarget != nil {
		if project.LinkTarget, err = domain.NewLinkTarget(*linkTarget, project.Origins); err != nil {
			return nil, err
		}
	}
	// Without a platform project nobody has a team to own it.
	if platformProjectID == "" || userID == "" {
		if teamID != "" {
			return nil, domain.ErrTeamNotFound().WithMessage(domain.TeamNotHoldableMessage)
		}
		return nil, domain.ErrClaimNoPersonalTeam()
	}
	access := NewPlatformAccess(platformProjectID)
	return s.create(ctx, project, seedDefaults, func(ctx context.Context, stmts AllStatements, project *domain.Project) error {
		team, err := access.TeamToHold(ctx, stmts, userID, teamID)
		if err != nil {
			return err
		}
		if _, err := access.Hold(ctx, stmts, project.ID, team.ID, nil); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to attach the project to its owning team")
		}
		project.OwningTeamID = team.ID
		return nil
	})
}

// CreateWithID creates a project under a caller-supplied id rather than a
// minted one, seeding exactly what Create seeds. Only the platform project
// needs this: its id is well-known (domain.PlatformProjectID) so that every
// deployment can address the same project, which is the whole point of a
// bootstrap. Everything else must keep taking a minted id.
func (s *projectService) CreateWithID(ctx context.Context, id, name string, origins []domain.Origin, seedDefaults bool) (_ *domain.Project, err error) {
	ctx, end := startSpan(ctx, "ProjectService.CreateWithID")
	defer end(&err)

	project, err := domain.NewProject(name, origins)
	if err != nil {
		return nil, err
	}
	if err := s.originValidator.ValidateAll(project.Origins); err != nil {
		return nil, err
	}
	project.ID = id
	return s.create(ctx, project, seedDefaults, nil)
}

// create stores a new project with its keys, the project secret's assignment
// and, unless seedDefaults is false, the default schema and flows, in one
// transaction. own, when set, runs in that transaction once the project
// exists and is in the registry of projects, and attaches it to its owner on
// the platform; its error rolls the project back.
func (s *projectService) create(ctx context.Context, project *domain.Project, seedDefaults bool, own func(context.Context, AllStatements, *domain.Project) error) (_ *domain.Project, err error) {
	masterKey, err := s.keyService.GetMasterKeyCrypter(ctx)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to get master key")
	}

	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if err := tx.Statements().CreateProject(ctx, project); err != nil {
			if mapped := mapStorageError(err); mapped != err {
				return mapped
			}
			return domain.ErrInternal(err).WithMessage("failed to create project in the database")
		}

		keyset, err := project.GenerateNewKeySet(masterKey, func(prefix domain.ResourcePrefix) (string, error) {
			return tx.Statements().NewManagedID(string(prefix))
		})
		if err != nil {
			return err
		}
		keyset.Activate(nil)

		for _, encryptionKey := range []*domain.EncryptionKey{
			keyset.KeyEncryptionKey,
			keyset.TokenEncryptionKey,
			keyset.SecretEncryptionKey,
			keyset.CookieEncryptionKey,
		} {
			if err := s.keyService.SaveEncryptionKey(ctx, tx.Statements(), encryptionKey); err != nil {
				return err
			}
		}
		if err := s.keyService.SaveSigningKey(ctx, tx.Statements(), keyset.TokenSigningKey); err != nil {
			return err
		}

		// The platform project has no roles of its own (ADR 099 §3) and
		// mints no secret (ADR 053 §9), so its secret holds no admin row.
		if project.ID != domain.PlatformProjectID {
			asgn := domain.NewSKProjProjectSetupAssignment(project.ID)
			if err := tx.Statements().CreateAuthzAssignment(ctx, asgn); err != nil {
				return domain.ErrInternal(err).WithMessage("failed to seed project secret authz assignment")
			}
			if err := emitRoleAssignmentCreated(ctx, tx.Statements(), asgn, nil, nil); err != nil {
				return err
			}
		}
		if err := registerProject(ctx, tx.Statements(), project); err != nil {
			return err
		}
		if own != nil {
			if err := own(ctx, tx.Statements(), project); err != nil {
				return err
			}
		}

		if !seedDefaults {
			return emitProjectCreated(ctx, tx.Statements(), project)
		}

		userschema, err := s.createDefaultUserSchemas(ctx, tx.Statements(), project.ID)
		if err != nil {
			return err
		}
		userSchema, err := userschema.Document()
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to parse default user schema")
		}
		if err := s.createDefaultLoginFlowDefinitions(ctx, tx.Statements(), project.ID, userSchema); err != nil {
			return err
		}
		return emitProjectCreated(ctx, tx.Statements(), project)
	})

	if err != nil {
		err = mapStorageError(err)
		// Callback failures are already domain errors (create/schema/flow). Only
		// wrap unexpected commit/infrastructure failures as commit errors.
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to commit transaction")
	}
	return project, nil
}

// registerProject records a new project in the registry of projects (ADR 104
// §1), in the transaction that writes it: its cell, read from its id. The
// team that holds it is recorded by the platform's access store when it
// comes to hold it. The platform project belongs to no cell and has no entry.
func registerProject(ctx context.Context, stmts ProjectRegistryStatements, project *domain.Project) error {
	if project.ID == domain.PlatformProjectID {
		return nil
	}
	entry, err := domain.NewProjectRegistryEntry(project)
	if err != nil {
		return err
	}
	if err := stmts.PutProjectRegistryEntry(ctx, entry); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to record the project in the registry of projects")
	}
	return nil
}

// projectChanged records a stored project's new name or origins where the
// platform keeps them: the registry of projects, and, on a cell, the summary
// the platform is sent.
func (s *projectService) projectChanged(ctx context.Context, stmts AllStatements, project *domain.Project) error {
	if err := updateRegisteredProject(ctx, stmts, project); err != nil {
		return err
	}
	return s.platformSync.ProjectChanged(ctx, stmts, project)
}

// updateRegisteredProject carries a stored project's name and origins into its
// entry in the registry of projects.
func updateRegisteredProject(ctx context.Context, stmts ProjectRegistryStatements, project *domain.Project) error {
	if project.ID == domain.PlatformProjectID {
		return nil
	}
	// The registry keeps an origin's pattern and kind, not its row.
	origins := domain.RegistryOrigins(domain.OriginPatterns(project.Origins), domain.OriginKinds(project.Origins))
	if err := stmts.UpdateProjectRegistrySummary(ctx, project.ID, project.Name, origins, project.UpdatedAt); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to update the project in the registry of projects")
	}
	return nil
}

func (s *projectService) createDefaultUserSchemas(ctx context.Context, stmts AllStatements, projectID string) (*domain.JSONSchema, error) {
	schemabs := schemas.DefaultHumanUserSchema(s.serverURL)
	schema, err := domain.NewJSONSchema(projectID, schemabs)
	if err != nil {
		return nil, err
	}
	if err = s.schemaValidator.ValidateAgainstMetaSchema(schemabs); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("default human user schema invalid")
	}
	if err := stmts.CreateJSONSchema(ctx, schema); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to save default human schema to project")
	}
	if err := emitSchemaCreated(ctx, stmts, schema); err != nil {
		return nil, err
	}
	return schema, nil
}

func (s *projectService) createDefaultLoginFlowDefinitions(ctx context.Context, stmts AllStatements, projectID string, userSchema *jsonschema.Schema) error {
	flowDefs, err := flow_definitions.DefaultLoginFlowDefinitions(s.serverURL, projectID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to retrieve default flow definition")
	}
	for _, flowDef := range flowDefs {
		_, err = domain.ValidateFlowDefinition(userSchema, *flowDef)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("default login flow definition is invalid")
		}

		err = stmts.CreateFlowDefinition(ctx, flowDef)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to save default login flow definition to project")
		}
		if err := emitFlowdefCreated(ctx, stmts, flowDef); err != nil {
			return err
		}
	}
	return nil
}

func emitProjectCreated(ctx context.Context, stmts EventStatements, project *domain.Project) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeProjectCreated,
		Category:   domain.EventCategoryEntity,
		ProjectID:  project.ID,
		EntityType: "project",
		EntityID:   project.ID,
		Payload: domain.ProjectPayload{
			Name:       project.Name,
			Origins:    project.Origins,
			LinkTarget: (*string)(project.LinkTarget),
		},
	})
}

// emitRoleAssignmentCreated records role_assignment.created. actorID and actorType are optional;
// when set they name the actor in place of the request context.
func emitRoleAssignmentCreated(ctx context.Context, stmts EventStatements, a *domain.AuthzAssignment, actorID *string, actorType *domain.EventActorType) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeRoleAssignmentCreated,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  a.ProjectID,
		EntityType: "authz_assignment",
		EntityID:   a.ID,
		UserID:     a.PrincipalUserID(),
		ActorID:    actorID,
		ActorType:  actorType,
		Payload:    domain.NewRoleAssignmentCreatedPayload(a),
	})
}

func emitSchemaCreated(ctx context.Context, stmts EventStatements, schema *domain.JSONSchema) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeSchemaCreated,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  schema.ProjectID,
		EntityType: "json_schema",
		EntityID:   schema.URL,
		Payload:    domain.SchemaCreatedPayloadSnapshot(schema),
	})
}

func emitFlowdefCreated(ctx context.Context, stmts EventStatements, flowDef *domain.FlowDefinition) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeFlowdefCreated,
		Category:   domain.EventCategoryAdmin,
		ProjectID:  flowDef.ProjectID,
		EntityType: "flow_definition",
		EntityID:   flowDef.ID,
		Payload:    domain.FlowdefPayloadSnapshot(flowDef),
	})
}

func (s *projectService) Get(ctx context.Context, id string, opts ProjectQueryOptions) (_ *domain.Project, err error) {
	ctx, end := startSpan(ctx, "ProjectService.Get")
	defer end(&err)
	logger := getLoggingContext(ctx, "project")
	logger.Debug("getting project", slog.String("project_id", id))
	project, err := s.v2Pool.Statements().GetProject(ctx, id, opts)
	return project, mapStorageError(err)
}

func (s *projectService) DefaultProject(ctx context.Context, cfgProjectID string) (_ *domain.Project, err error) {
	ctx, end := startSpan(ctx, "ProjectService.DefaultProject")
	defer end(&err)

	if cfgProjectID != "" {
		project, err := s.Get(ctx, cfgProjectID, ProjectQueryOptions{})
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return nil, domain.ErrProjectNotFound().
					WithMessage("the platform project platform.project_id names does not exist").
					WithDetails(cfgProjectID)
			}
			return nil, err
		}
		return project, nil
	}

	// The deployment's first-created project is the default. Deterministic
	// (created_at ascending) so every replica answers the same, and cheap
	// enough to resolve per runtime.json request — no cached state to
	// invalidate when `zitadel project create` creates the first project.
	//
	// The platform project is skipped: it is infrastructure (the claiming
	// humans and their personal teams, ADR 046 §2), never the deployment's
	// own product project — and CLI-managed local servers seed it at startup,
	// which would otherwise make it the "first-created" project of every
	// local deployment. There is exactly one platform row, so two candidates
	// suffice to find the earliest real project.
	result, err := s.v2Pool.Statements().ListProjects(ctx, &database.ListOptions[domain.ProjectField]{
		Pagination: database.Page[domain.ProjectField]{
			Limit: 2,
			OrderBy: database.OrderBy[domain.ProjectField]{
				Columns:   []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldCreatedAt)},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return nil, mapStorageError(err)
	}
	if result != nil {
		for _, project := range result.Items {
			if project.ID != domain.PlatformProjectID {
				return project, nil
			}
		}
	}
	return nil, nil
}

// UpdateProjectRequest is a PATCH: a nil field is one the caller did not
// mention and the update leaves as it stands.
type UpdateProjectRequest struct {
	ID string
	// Name renames the project. The empty string is not a rename but a bad one,
	// and is rejected.
	Name *string
	// PasswordHashPolicy sets the hashing method the project's passwords are
	// written with. It carries three states rather than two: absent leaves the
	// project's method alone, present sets it, and present-but-nil returns the
	// project to the deployment default -- which is why it is a pointer to a
	// pointer. Wire null is how an admin says "stop choosing", and that is a
	// different instruction from saying nothing.
	PasswordHashPolicy **domain.PasswordHashPolicy
	// LinkTarget has the same three states as PasswordHashPolicy: absent,
	// present, and present-but-nil, which removes the link target. A present
	// value is the URL the caller sent: Update checks it against the project's
	// origins before it is stored.
	LinkTarget **string
}

func (req *UpdateProjectRequest) Validate(hashers *crypto.HasherFactory) error {
	if req.ID == "" {
		return domain.ErrProjectMissingID()
	}

	if req.Name == nil && req.PasswordHashPolicy == nil && req.LinkTarget == nil {
		// Unchanged from when the name was the only field there was to patch: a
		// body that names nothing to write is a bad request rather than a no-op,
		// and it is the name it is missing.
		return domain.ErrProjectNameInvalid()
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return domain.ErrProjectNameInvalid()
		}
		req.Name = new(name)
	}

	// The server replaces the platform project's primary origin when its public
	// base changes. A link target there would block that at start-up.
	if req.ID == domain.PlatformProjectID && req.LinkTarget != nil && *req.LinkTarget != nil {
		return domain.ErrProjectLinkTargetInvalid().
			WithMessage("the platform project cannot have a link target").
			WithDetails(domain.RequestInvalidFieldDetails{Field: "link_target"})
	}

	if req.PasswordHashPolicy != nil && *req.PasswordHashPolicy != nil {
		if err := hashers.Check((*req.PasswordHashPolicy).HasherConfig()); err != nil {
			return domain.ErrProjectPasswordHashInvalid().WithParent(err).
				WithDetails(map[string]any{
					"algorithm": string((*req.PasswordHashPolicy).Algorithm),
					"reason":    err.Error(),
				})
		}
	}

	return nil
}

func (s *projectService) Update(ctx context.Context, req UpdateProjectRequest) (_ *domain.Project, err error) {
	ctx, end := startSpan(ctx, "ProjectService.Update")
	defer end(&err)

	if err := req.Validate(s.hashers); err != nil {
		return nil, err
	}

	project := &domain.Project{ID: req.ID}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		if req.LinkTarget != nil {
			var target *domain.LinkTarget
			if url := *req.LinkTarget; url != nil {
				// RemoveOrigin takes the same lock, so the origin cannot be
				// removed between this check and the write.
				locked, err := tx.Statements().LockAndGetProject(ctx, req.ID)
				if err != nil {
					return err
				}
				if target, err = domain.NewLinkTarget(*url, locked.Origins); err != nil {
					return err
				}
			}
			if err := tx.Statements().SetProjectLinkTarget(ctx, req.ID, target); err != nil {
				return err
			}
		}
		if req.PasswordHashPolicy != nil {
			if err := tx.Statements().SetProjectPasswordHashPolicy(ctx, req.ID, *req.PasswordHashPolicy); err != nil {
				return err
			}
		}
		if req.Name != nil {
			project.Name = *req.Name
			if err := tx.Statements().UpdateProject(ctx, project); err != nil {
				return err
			}
		}

		updated, err := tx.Statements().GetProject(ctx, req.ID, ProjectQueryOptions{})
		if err != nil {
			return err
		}
		*project = *updated
		if err := s.projectChanged(ctx, tx.Statements(), project); err != nil {
			return err
		}
		return emitProjectUpdated(ctx, tx.Statements(), project.ID, updateProjectPayload(req, project.LinkTarget))
	})
	if err != nil {
		return nil, s.mapUpdateError(err)
	}
	return project, nil
}

func (s *projectService) mapUpdateError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return domain.ErrProjectNotFound()
	}
	if de, ok := errors.AsType[domain.Error](err); ok {
		return de
	}
	return domain.ErrInternal(err).WithMessage("failed to update project")
}

func emitProjectUpdated(ctx context.Context, stmts EventStatements, projectID string, payload domain.ProjectUpdatedPayload) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeProjectUpdated,
		Category:   domain.EventCategoryEntity,
		ProjectID:  projectID,
		EntityType: "project",
		EntityID:   projectID,
		Payload:    payload,
	})
}

// stored is the link target the project holds after the update: the payload
// records the checked value, not the caller's input.
func updateProjectPayload(req UpdateProjectRequest, stored *domain.LinkTarget) domain.ProjectUpdatedPayload {
	payload := domain.ProjectUpdatedPayload{}
	if req.Name != nil {
		payload.Name = *req.Name
	}
	if req.PasswordHashPolicy != nil {
		// The empty string is the project handing hashing back to the
		// deployment default, which is what "no algorithm of its own" means.
		algorithm := ""
		if *req.PasswordHashPolicy != nil {
			algorithm = string((*req.PasswordHashPolicy).Algorithm)
		}
		payload.PasswordHashAlgorithm = &algorithm
	}
	if req.LinkTarget != nil {
		url := ""
		if stored != nil {
			url = string(*stored)
		}
		payload.LinkTarget = &url
	}
	return payload
}

// ListProjectsRequest is the input for listing projects.
type ListProjectsRequest struct {
	// ProjectID restricts results to that single project. Handlers set it from
	// the caller's scope, and every credential today is bound to one project.
	// Required.
	ProjectID string
	Limit     int
	PageToken string
	Sorting   *Sorting // optional; defaults to createdAt asc
	Filters   []Filter
}

// ListProjectsResponse is the output for listing projects.
type ListProjectsResponse struct {
	Projects      []*domain.Project
	NextPageToken string
}

func (s *projectService) List(ctx context.Context, req ListProjectsRequest) (_ *ListProjectsResponse, err error) {
	ctx, end := startSpan(ctx, "ProjectService.List")
	defer end(&err)

	// TODO (grvijayan): update once a credential can hold a scope wider than one project (ADR 036).
	if req.ProjectID == "" {
		return nil, domain.ErrProjectMissingID()
	}

	filters := make([]database.Filter[domain.ProjectField], 0, len(req.Filters)+1)
	filters = append(filters, database.Equal(database.Col(domain.ProjectFieldID), req.ProjectID))
	for _, f := range req.Filters {
		filter, err := projectFilter(f)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}

	orderBy, err := listOrderBy(req.Sorting, domain.ProjectFieldCreatedAt, database.OrderAsc, projectField, domain.ProjectFieldID)
	if err != nil {
		return nil, err
	}

	var cursor []byte
	if req.PageToken != "" {
		cursor = []byte(req.PageToken)
	}

	opts := &database.ListOptions[domain.ProjectField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.ProjectField]{
			Limit:   uint32(normalizeLimit(req.Limit)),
			OrderBy: orderBy,
			Cursor:  cursor,
		},
	}

	result, err := s.v2Pool.Statements().ListProjects(ctx, opts)
	if err != nil {
		return nil, mapListError(err, "failed to list projects")
	}

	return &ListProjectsResponse{
		Projects:      result.Items,
		NextPageToken: string(result.NextCursor),
	}, nil
}

// ListAuthorizedProjectsRequest is the input for listing the projects a
// signed-in user can act on. Both ids come from the session token.
type ListAuthorizedProjectsRequest struct {
	// HomeProjectID is the session's project; team membership edges are read
	// there (ADR 053 §3). Required.
	HomeProjectID string
	// UserID is the human the session is bound to. Required.
	UserID string
	// NameContains narrows the listing to the projects whose name contains
	// it, ignoring case. The storage statement applies it together with the
	// authorization, so a search reaches every project the user can act on.
	// Empty lists them all.
	NameContains string
	// Order sorts the listing by creation time and then id: "desc" is newest
	// first, "asc" oldest first. Empty lists by id alone, which carries no
	// creation order on every dialect (ADR 047).
	Order     string
	Limit     int
	PageToken string
	// ExcludeProjectID leaves one project out of the listing: the reserved
	// platform project, which a person reaches at /platform, never as a
	// project.
	// Applied with the authorization and the name search, so paging stays
	// whole. Empty excludes nothing.
	ExcludeProjectID string
	// UserActiveVerified indicates the caller already verified that UserID is
	// active in HomeProjectID during this request (for example via the joined
	// session-token lookup in HandleSessionCookie). When false, the service
	// verifies liveness itself before listing projects.
	UserActiveVerified bool
}

// ListMyProjectsResponse is a page of the projects a person can act on, as
// the registry of projects records them.
type ListMyProjectsResponse struct {
	Projects      []*domain.ProjectRegistryEntry
	NextPageToken string
}

func (s *projectService) ListAuthorized(ctx context.Context, req ListAuthorizedProjectsRequest) (_ *ListMyProjectsResponse, err error) {
	ctx, end := startSpan(ctx, "ProjectService.ListAuthorized")
	defer end(&err)

	return s.listForSessionUser(ctx, req, func(opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.ProjectRegistryEntry], error) {
		return NewPlatformAccess(req.HomeProjectID).MyProjects(ctx, s.v2Pool.Statements(), req.HomeProjectID, req.UserID, opts)
	})
}

func (s *projectService) ListEveryProject(ctx context.Context, req ListAuthorizedProjectsRequest) (_ *ListMyProjectsResponse, err error) {
	ctx, end := startSpan(ctx, "ProjectService.ListEveryProject")
	defer end(&err)

	return s.listForSessionUser(ctx, req, func(opts *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.ProjectRegistryEntry], error) {
		return NewPlatformAccess(req.HomeProjectID).EveryProject(ctx, s.v2Pool.Statements(), opts)
	})
}

// listForSessionUser is what ListAuthorized and ListEveryProject share: it
// refuses a session whose user is missing or inactive, then pages list in the
// requested order, narrowed by the name search when there is one. The two
// differ only in which projects list reads.
func (s *projectService) listForSessionUser(ctx context.Context, req ListAuthorizedProjectsRequest, list func(*database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.ProjectRegistryEntry], error)) (*ListMyProjectsResponse, error) {
	// Fail closed: an empty id would bind an empty string into the grant
	// predicate instead of narrowing it, so there is no safe default here.
	if req.UserID == "" || req.HomeProjectID == "" {
		return nil, domain.ErrSessionTokenInvalid()
	}

	// Deactivating a user does not revoke the sessions already minted for it
	// (#553), so holding a valid cookie is not proof the human is still allowed
	// in. Re-read the user active, the way the grant service vets a principal,
	// unless the caller already verified it on the same request.
	if !req.UserActiveVerified {
		if err := s.requireActiveSessionUser(ctx, req.HomeProjectID, req.UserID); err != nil {
			return nil, err
		}
	}

	orderBy, err := sessionUserProjectsOrderBy(req.Order)
	if err != nil {
		return nil, err
	}
	opts := &database.ListOptions[domain.ProjectField]{
		Pagination: database.Page[domain.ProjectField]{
			Limit:   uint32(normalizeLimit(req.Limit)),
			OrderBy: orderBy,
			Cursor:  []byte(req.PageToken),
		},
	}
	var filters []database.Filter[domain.ProjectField]
	if req.NameContains != "" {
		filters = append(filters, database.StringContainsFold(database.Col(domain.ProjectFieldName), req.NameContains))
	}
	if req.ExcludeProjectID != "" {
		filters = append(filters, database.Not(database.Equal(database.Col(domain.ProjectFieldID), req.ExcludeProjectID)))
	}
	switch len(filters) {
	case 0:
	case 1:
		opts.Filter = filters[0]
	default:
		opts.Filter = database.And(filters...)
	}
	result, err := list(opts)
	if err != nil {
		return nil, mapListError(err, "failed to list authorized projects")
	}

	return &ListMyProjectsResponse{
		Projects:      result.Items,
		NextPageToken: string(result.NextCursor),
	}, nil
}

// sessionUserProjectsOrderBy is the sort of a session user's project listing.
// No order is by id alone. An order is by creation time in that direction,
// with id breaking ties (listOrderBy). The page token names its sort columns
// and direction, so storage refuses one issued under another order.
func sessionUserProjectsOrderBy(order string) (database.OrderBy[domain.ProjectField], error) {
	if order == "" {
		return database.OrderBy[domain.ProjectField]{
			Columns:   []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldID)},
			Direction: database.OrderAsc,
		}, nil
	}
	return listOrderBy(&Sorting{Field: projectFieldCreatedAt, Direction: order}, domain.ProjectFieldCreatedAt, database.OrderAsc, projectField, domain.ProjectFieldID)
}

// requireActiveSessionUser refuses a session whose user is gone or no longer
// active in its home project. A missing or non-active user is refused with
// domain.ErrSessionTokenInvalid, the same error an anonymous session yields, so
// a caller cannot tell "deactivated" from "never existed" from "not signed in".
// A storage failure stays an internal error: an outage is not an answer about
// the user, and reporting it as one would hide the outage.
func (s *projectService) requireActiveSessionUser(ctx context.Context, homeProjectID, userID string) error {
	active, err := s.v2Pool.Statements().UserActive(ctx, homeProjectID, userID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read the session user")
	}
	if !active {
		return domain.ErrSessionTokenInvalid()
	}
	return nil
}

// projectFilter maps an API filter predicate to a storage filter. Operations the
// v2 filter layer cannot express return [domain.ErrNotImplemented];
// invalid field/operation/value combinations return [domain.ErrRequestInvalid].
func projectFilter(f Filter) (database.Filter[domain.ProjectField], error) {
	field, err := projectField(f.Field)
	if err != nil {
		return nil, err
	}
	return createdAtFilter(f.Operation, database.Col(field), f.Value)
}

// projectField maps an API field name to its [domain.ProjectField].
func projectField(field string) (domain.ProjectField, error) {
	switch field {
	case projectFieldCreatedAt:
		return domain.ProjectFieldCreatedAt, nil
	default:
		return domain.ProjectFieldUnspecified, domain.ErrRequestInvalid().WithDetails(fmt.Sprintf("unknown field %q", field))
	}
}

func (s *projectService) Delete(ctx context.Context, id string) (err error) {
	ctx, end := startSpan(ctx, "ProjectService.Delete")
	defer end(&err)

	if id == "" {
		return domain.ErrProjectMissingID()
	}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		changed, err := tx.Statements().DeleteProjectByID(ctx, id)
		if err != nil {
			return err
		}
		if !changed {
			return nil
		}
		if _, err := tx.Statements().DeleteProjectRegistryEntry(ctx, id); err != nil {
			return domain.ErrInternal(err).WithMessage("failed to remove the project from the registry of projects")
		}
		if err := s.platformSync.ProjectDeleted(ctx, tx.Statements(), id, time.Now()); err != nil {
			return err
		}
		// Emit after confirmed delete: events.project_id is not an FK (audit
		// must outlive the project row).
		return audit.Emit(ctx, tx.Statements(), audit.EmitSpec{
			Type:       domain.EventTypeProjectDeleted,
			Category:   domain.EventCategoryEntity,
			ProjectID:  id,
			EntityType: "project",
			EntityID:   id,
		})
	})
	if err != nil {
		if de, ok := errors.AsType[domain.Error](err); ok {
			return de
		}
		return domain.ErrInternal(err).WithMessage("failed to delete project")
	}
	return nil
}
