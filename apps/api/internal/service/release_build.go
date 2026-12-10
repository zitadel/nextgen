package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// maxReleasePointers is the most a release may pin, matching the OpenAPI cap.
const maxReleasePointers = 50

// BuildSchema is one schemas[] entry: either an inline user-schema document or a schema-url.
type BuildSchema struct {
	Index    int
	Document []byte
	URL      string
}

// BuildIDP is one idps[] entry.
type BuildIDP struct {
	Index    int
	Document []byte
}

// BuildApplication is one applications[] entry.
type BuildApplication struct {
	Index    int
	Document []byte
}

// BuildPolicy is one policies[] entry: the policy name and the config its
// template validates.
type BuildPolicy struct {
	Index  int
	Name   string
	Config map[string]any
}

// BuildFlowDefinition is one flow_definitions[] entry with its bundle index.
type BuildFlowDefinition struct {
	Index   int
	Request FlowDefinitionRequest
}

// BuildReleaseInput is the decoded bundle plus metadata for Build.
type BuildReleaseInput struct {
	ProjectID       string
	Schemas         []BuildSchema
	FlowDefinitions []BuildFlowDefinition
	IDPs            []BuildIDP
	Applications    []BuildApplication
	Policies        []BuildPolicy
	Branding        *CreateBrandingInput
	OAuth           *CreateOAuthSettingsInput
	Email           *domain.EmailSettings
	Authorization   *CreateAuthorizationModelInput
	Message         *string
	GitSHA          *string
	GitDirty        bool
	// Base is the config the bundle changes: the login config live now,
	// minus what the change removes. Each of its resources the bundle does
	// not carry is pinned as it is, a flow names its schema there before it
	// looks for the project's newest, and the whole config is checked as one
	// before anything is stored. Empty for a plain build.
	Base []domain.ReleasePointer
}

type preparedIDP struct {
	index    int
	slug     string
	document []byte
}

type preparedApplication struct {
	index    int
	doc      domain.ApplicationDocument
	document []byte
}

type preparedPolicy struct {
	name   string
	config []byte
}

type preparedSchema struct {
	model *domain.JSONSchema // set for inline after prepare; for URL after in-tx resolve
	url   string
	index int
}

// Build turns a configuration bundle into a release in one transaction:
// unchanged resources reuse a matching revision (any age; for policies only
// the newest, see resolveOrPublish), changed ones allocate, and the release is
// created or the existing content-hash match is returned.
func (s *releaseService) Build(ctx context.Context, input BuildReleaseInput) (_ *CreateReleaseOutput, err error) {
	ctx, end := startSpan(ctx, "ReleaseService.Build")
	defer end(&err)

	shapeInput := bundleShapeInput(input)
	if domain.BundleEmpty(shapeInput) {
		return nil, domain.ErrReleaseInvalid("the bundle is empty", nil)
	}

	failures := &BundleValidationError{}
	for _, failure := range domain.ValidateBundleShape(shapeInput) {
		failures.add(failure.Kind, failure.Index, failure.Handle, failure.Err)
	}

	preparedSchemas, schemaByHandle := s.prepareBundleSchemas(input, failures)
	preparedIDPs := s.prepareBundleIDPs(input, failures)
	preparedApplications, err := s.prepareBundleApplications(input, failures)
	if err != nil {
		return nil, err
	}
	preparedPolicies, err := s.prepareBundlePolicies(ctx, input, failures)
	if err != nil {
		return nil, err
	}
	var preparedBranding *domain.Branding
	if input.Branding != nil {
		var err error
		preparedBranding, err = prepareBranding(*input.Branding)
		if err != nil {
			failures.add(domain.ReleasePointerKindBranding, 0, domain.ReleaseBrandingHandle, err)
		}
	}
	var preparedOAuth *domain.OAuthSettings
	if input.OAuth != nil {
		var err error
		preparedOAuth, err = domain.NewOAuthSettings(input.OAuth.ProjectID, input.OAuth.Enabled)
		if err != nil {
			failures.add(domain.ReleasePointerKindOauth, 0, domain.ReleaseOAuthHandle, err)
		}
	}
	var preparedEmail *domain.EmailSettings
	if input.Email != nil {
		preparedEmail = input.Email
		preparedEmail.ProjectID = input.ProjectID
		if err := domain.ValidateEmailSettings(preparedEmail); err != nil {
			failures.add(domain.ReleasePointerKindEmail, 0, domain.ReleaseEmailHandle, err)
		}
	}
	if input.Authorization != nil {
		if err := prepareAuthorizationModel(*input.Authorization); err != nil {
			if domain.IsServerFault(err) {
				return nil, err
			}
			failures.add(domain.ReleasePointerKindAuthorization, 0, domain.ReleaseAuthorizationHandle, err)
		}
	}
	// In-tx checks (flows, schema-URL resolve, IDP immutables, application
	// writers) can still add to the bag. When nothing in-tx can run, surface
	// pure-prepare failures without opening a transaction.
	needsInTxChecks := len(input.FlowDefinitions) > 0 || hasSchemaURL(input.Schemas) || len(preparedIDPs) > 0 || len(preparedApplications) > 0
	if !needsInTxChecks && len(failures.Resources) > 0 {
		return nil, failures
	}

	var (
		out         *CreateReleaseOutput
		contentHash string
	)
	// The in-tx checks append to failures, and Spanner replays an aborted
	// transaction's callback, so each attempt starts from the failures found
	// before it.
	preparedFailures := len(failures.Resources)
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		failures.Resources = failures.Resources[:preparedFailures]
		stmts := tx.Statements()

		// Resolve schema-URL entries before flows so their objectTypes enter
		// schemaByHandle and Pointers() cannot panic on a nil ObjectType.
		if err := s.resolveBundleSchemaURLs(ctx, stmts, input.ProjectID, preparedSchemas, schemaByHandle, failures); err != nil {
			return err
		}

		flowSchemas, err := s.withBaseSchemas(ctx, stmts, input, schemaByHandle)
		if err != nil {
			return err
		}
		preparedFlows, err := s.prepareBundleFlows(ctx, stmts, input, flowSchemas, failures)
		if err != nil {
			return err
		}
		if err := s.checkBundleIDPImmutables(ctx, stmts, input.ProjectID, preparedIDPs, failures); err != nil {
			return err
		}
		if err := s.checkBundleApplications(ctx, stmts, input.ProjectID, preparedApplications, failures); err != nil {
			return err
		}
		if len(failures.Resources) > 0 {
			return failures
		}

		content := domain.ReleaseContent{}
		for i, prepared := range preparedSchemas {
			var schema *domain.JSONSchema
			var err error
			if prepared.url != "" {
				// Already resolved into prepared.model above.
				schema = prepared.model
			} else {
				schema, err = s.schemas.resolveOrCreateSchema(
					ctx, stmts, input.ProjectID,
					input.Schemas[i].Document, prepared.model, "",
				)
			}
			if err != nil {
				return err
			}
			content.Schemas = append(content.Schemas, schema)
		}
		for _, flow := range preparedFlows {
			definition, err := s.flows.resolveOrCreateFlow(ctx, stmts, input.ProjectID, flow)
			if err != nil {
				return err
			}
			content.FlowDefinitions = append(content.FlowDefinitions, definition)
		}
		for _, idp := range preparedIDPs {
			connection, err := s.idps.resolveOrCreate(ctx, stmts, input.ProjectID, idp.slug, idp.document)
			if err != nil {
				return err
			}
			content.IDPConnections = append(content.IDPConnections, connection.Connection)
		}
		for _, prepared := range preparedApplications {
			application, err := s.applications.resolveOrCreateDeclared(ctx, stmts, input.ProjectID, prepared.doc, prepared.document)
			if err != nil {
				// A refusal here is a concurrent writer's: report it like one
				// the checks above found.
				if errors.Is(err, domain.ErrApplicationRevisionConflict()) || !isBundleResourceFailure(err) {
					return err
				}
				failures.add(domain.ReleasePointerKindApplication, prepared.index, prepared.doc.Slug, err)
				return failures
			}
			content.Applications = append(content.Applications, application)
		}
		for _, prepared := range preparedPolicies {
			revision, err := s.policies.resolveOrPublish(ctx, stmts, input.ProjectID, prepared.name, prepared.config)
			if err != nil {
				return err
			}
			content.Policies = append(content.Policies, revision)
		}
		if preparedBranding != nil {
			brandingEntity, err := s.branding.resolveOrCreateBranding(ctx, stmts, input.ProjectID, preparedBranding)
			if err != nil {
				return err
			}
			content.Branding = brandingEntity
		}
		if preparedOAuth != nil {
			settings, err := s.oauth.resolveOrCreateOAuthSettings(ctx, stmts, input.ProjectID, preparedOAuth)
			if err != nil {
				return err
			}
			content.OAuth = settings
		}
		if preparedEmail != nil {
			settings, err := resolveOrCreateEmailSettings(ctx, stmts, input.ProjectID, preparedEmail)
			if err != nil {
				return err
			}
			content.Email = settings
		}
		if input.Authorization != nil {
			model, err := resolveOrCreateAuthorizationModel(ctx, stmts, input.ProjectID, input.Authorization.Model)
			if err != nil {
				return err
			}
			content.Authorization = model
		}

		if err := s.mergeBase(ctx, stmts, input, &content); err != nil {
			return err
		}
		if err := s.autoPinReferences(ctx, stmts, input.ProjectID, &content); err != nil {
			return err
		}
		pointers, err := content.Pointers()
		if err != nil {
			return err
		}
		if len(pointers) > maxReleasePointers {
			capErr := &BundleValidationError{}
			capErr.add(domain.ReleasePointerKindSchema, 0, "",
				domain.ErrReleaseInvalid(fmt.Sprintf("a release may pin at most %d resources", maxReleasePointers), nil))
			return capErr
		}
		if err := domain.ValidateRelease(content); err != nil {
			return err
		}

		entity, err := s.newReleaseEntity(ctx, input.ProjectID, content, domain.ReleaseMetadata{
			Message:  input.Message,
			GitSHA:   input.GitSHA,
			GitDirty: input.GitDirty,
		})
		if err != nil {
			return err
		}
		contentHash = entity.ContentHash
		out, err = finalizeReleaseOn(ctx, stmts, entity)
		return err
	})
	if err != nil {
		if bundleErr, ok := errors.AsType[*BundleValidationError](err); ok {
			return nil, bundleErr
		}
		if recovered, mapped, mapErr := s.mapReleasePersistError(ctx, input.ProjectID, contentHash, err); mapErr != nil {
			return nil, mapErr
		} else if mapped {
			return recovered, nil
		}
		if de, ok := errors.AsType[domain.Error](err); ok {
			return nil, de
		}
		return nil, domain.ErrInternal(err).WithMessage("failed to build release")
	}
	return out, nil
}

func bundleShapeInput(input BuildReleaseInput) domain.BundleShapeInput {
	schemas := make([]domain.BundleShapeSchema, len(input.Schemas))
	for i, schema := range input.Schemas {
		schemas[i] = domain.BundleShapeSchema{Index: schema.Index, Document: schema.Document, URL: schema.URL}
	}
	flows := make([]domain.BundleShapeFlow, len(input.FlowDefinitions))
	for i, flow := range input.FlowDefinitions {
		flows[i] = domain.BundleShapeFlow{Index: flow.Index, Name: flow.Request.Name}
	}
	idps := make([]domain.BundleShapeIDP, len(input.IDPs))
	for i, idp := range input.IDPs {
		idps[i] = domain.BundleShapeIDP{Index: idp.Index, Document: idp.Document}
	}
	applications := make([]domain.BundleShapeApplication, len(input.Applications))
	for i, application := range input.Applications {
		applications[i] = domain.BundleShapeApplication{Index: application.Index, Document: application.Document}
	}
	policies := make([]domain.BundleShapePolicy, len(input.Policies))
	for i, policy := range input.Policies {
		policies[i] = domain.BundleShapePolicy{Index: policy.Index, Name: policy.Name}
	}
	return domain.BundleShapeInput{
		Schemas:          schemas,
		Flows:            flows,
		IDPs:             idps,
		Applications:     applications,
		Policies:         policies,
		HasBranding:      input.Branding != nil,
		HasOAuth:         input.OAuth != nil,
		HasAuthorization: input.Authorization != nil,
		HasEmail:         input.Email != nil,
	}
}

func hasSchemaURL(schemas []BuildSchema) bool {
	for _, schema := range schemas {
		if schema.URL != "" {
			return true
		}
	}
	return false
}

func shapeFailed(failures *BundleValidationError, kind domain.ReleasePointerKind, index int) bool {
	for _, r := range failures.Resources {
		if r.Kind == kind && r.Index == index {
			return true
		}
	}
	return false
}

func (s *releaseService) prepareBundleSchemas(
	input BuildReleaseInput,
	failures *BundleValidationError,
) ([]preparedSchema, map[string]*domain.JSONSchema) {
	prepared := make([]preparedSchema, len(input.Schemas))
	byHandle := make(map[string]*domain.JSONSchema, len(input.Schemas))
	for i, schema := range input.Schemas {
		prepared[i].index = schema.Index
		if schema.URL != "" {
			prepared[i].url = schema.URL
			continue
		}
		if shapeFailed(failures, domain.ReleasePointerKindSchema, schema.Index) {
			continue
		}
		model, err := s.schemas.prepareSchema(CreateSchemaInput{
			ProjectID: input.ProjectID,
			Schema:    schema.Document,
		})
		if err != nil {
			handle, _ := domain.SchemaDocumentObjectType(schema.Document)
			failures.add(domain.ReleasePointerKindSchema, schema.Index, handle, err)
			continue
		}
		prepared[i].model = model
		if model.ObjectType != nil {
			byHandle[*model.ObjectType] = model
		}
	}
	return prepared, byHandle
}

// resolveBundleSchemaURLs fetches or reuses each schema-URL entry on stmts and
// registers its objectType in schemaByHandle for flow prepare.
func (s *releaseService) resolveBundleSchemaURLs(
	ctx context.Context,
	stmts AllStatements,
	projectID string,
	prepared []preparedSchema,
	schemaByHandle map[string]*domain.JSONSchema,
	failures *BundleValidationError,
) error {
	for i := range prepared {
		if prepared[i].url == "" {
			continue
		}
		if shapeFailed(failures, domain.ReleasePointerKindSchema, prepared[i].index) {
			continue
		}
		schema, err := s.schemas.resolveOrCreateSchemaURL(ctx, stmts, projectID, prepared[i].url)
		if err != nil {
			if isBundleResourceFailure(err) {
				failures.add(domain.ReleasePointerKindSchema, prepared[i].index, "", err)
				continue
			}
			return err
		}
		if schema.ObjectType == nil || *schema.ObjectType == "" {
			failures.add(domain.ReleasePointerKindSchema, prepared[i].index, "",
				domain.ErrReleaseRevisionUnpinnable(fmt.Sprintf("schema url %q declares no objectType", prepared[i].url)))
			continue
		}
		prepared[i].model = schema
		schemaByHandle[*schema.ObjectType] = schema
	}
	return nil
}

func (s *releaseService) prepareBundleFlows(
	ctx context.Context,
	stmts AllStatements,
	input BuildReleaseInput,
	bundleSchemas map[string]*domain.JSONSchema,
	failures *BundleValidationError,
) ([]*domain.FlowDefinition, error) {
	bundleFlows := bundleFlowNames(input.FlowDefinitions)
	// A flow of the config the bundle changes is a target too.
	for _, pointer := range input.Base {
		if pointer.Kind == domain.ReleasePointerKindFlowDefinition {
			bundleFlows[pointer.Handle] = true
		}
	}
	prepared := make([]*domain.FlowDefinition, 0, len(input.FlowDefinitions))
	for _, flow := range input.FlowDefinitions {
		if shapeFailed(failures, domain.ReleasePointerKindFlowDefinition, flow.Index) {
			continue
		}
		req := flow.Request
		req.ProjectID = input.ProjectID
		userSchema, err := resolveBundleOrProjectSchema(ctx, stmts, s.builtinBases, input.ProjectID, req.UserSchema, bundleSchemas)
		if err != nil {
			if errors.Is(err, domain.ErrJSONSchemaNotFound()) {
				failures.add(domain.ReleasePointerKindFlowDefinition, flow.Index, req.Name,
					domain.ErrReleaseUnresolvedReference().WithMessage(
						fmt.Sprintf("%s %s: user_schema %s not found",
							domain.ReleasePointerKindFlowDefinition, req.Name, req.UserSchema)))
				continue
			}
			if isBundleResourceFailure(err) {
				failures.add(domain.ReleasePointerKindFlowDefinition, flow.Index, req.Name, err)
				continue
			}
			return nil, err
		}
		definition, err := s.flows.prepareFlowDefinition(ctx, stmts, req, userSchema, bundleFlows)
		if err != nil {
			if isBundleResourceFailure(err) {
				failures.add(domain.ReleasePointerKindFlowDefinition, flow.Index, req.Name, err)
				continue
			}
			return nil, err
		}
		prepared = append(prepared, definition)
	}
	return prepared, nil
}

// bundleFlowNames maps the flow names in the bundle, the flows a switch or
// pivot may target.
func bundleFlowNames(flows []BuildFlowDefinition) map[string]bool {
	out := make(map[string]bool, len(flows))
	for _, flow := range flows {
		if name := strings.TrimSpace(flow.Request.Name); name != "" {
			out[name] = true
		}
	}
	return out
}

func resolveBundleOrProjectSchema(
	ctx context.Context,
	stmts AllStatements,
	bases domain.BuiltinSchemaBases,
	projectID, handle string,
	bundleSchemas map[string]*domain.JSONSchema,
) (*domain.JSONSchema, error) {
	if schema, ok := bundleSchemas[handle]; ok {
		return schema, nil
	}
	return newestUserSchema(ctx, stmts, bases, projectID, handle)
}

func (s *releaseService) prepareBundleIDPs(input BuildReleaseInput, failures *BundleValidationError) []preparedIDP {
	docs := make([]preparedIDP, 0, len(input.IDPs))
	for _, idp := range input.IDPs {
		if shapeFailed(failures, domain.ReleasePointerKindIDP, idp.Index) {
			continue
		}
		slug, err := s.idps.validate(idp.Document)
		if err != nil {
			failures.add(domain.ReleasePointerKindIDP, idp.Index, slug, err)
			continue
		}
		docs = append(docs, preparedIDP{index: idp.Index, slug: slug, document: idp.Document})
	}
	return docs
}

// prepareBundleApplications validates each bundled application as a declared
// one, then the rules across the bundle: no two clients share a client_id,
// and no two name the same secret variable, since a variable holds one
// client's secret. Every client on either side of a clash is refused, and an
// application refused for one is still prepared, so checkBundleApplications
// reports its other refusals in the same answer.
func (s *releaseService) prepareBundleApplications(input BuildReleaseInput, failures *BundleValidationError) ([]preparedApplication, error) {
	docs := make([]domain.ApplicationDocument, len(input.Applications))
	documents := make([][]byte, len(input.Applications))
	valid := make([]bool, len(input.Applications))
	clientIDs := map[string]int{}
	variables := map[string]int{}
	for i, application := range input.Applications {
		if shapeFailed(failures, domain.ReleasePointerKindApplication, application.Index) {
			continue
		}
		doc, document, err := s.applications.validate(application.Document, true)
		if err != nil {
			if !isBundleResourceFailure(err) {
				return nil, err
			}
			failures.add(domain.ReleasePointerKindApplication, application.Index, doc.Slug, err)
		}
		docs[i], documents[i], valid[i] = doc, document, err == nil
		for _, client := range doc.Clients {
			if client.ClientID != nil {
				clientIDs[*client.ClientID]++
			}
			if name, ok := client.SecretVariable(); ok {
				variables[name]++
			}
		}
	}
	prepared := make([]preparedApplication, 0, len(input.Applications))
	for i, application := range input.Applications {
		if !valid[i] {
			continue
		}
		taken := map[string]string{}
		for j, client := range docs[i].Clients {
			at := fmt.Sprintf("/clients/%d", j)
			if clientIDs[*client.ClientID] > 1 {
				taken[at+"/client_id"] = "another client in the release has this client_id"
			}
			if name, ok := client.SecretVariable(); ok && variables[name] > 1 {
				taken[at+"/secret"] = "another client in the release names this variable"
			}
		}
		if len(taken) > 0 {
			failures.add(domain.ReleasePointerKindApplication, application.Index, docs[i].Slug, domain.ErrApplicationInvalid(taken, nil))
		}
		prepared = append(prepared, preparedApplication{index: application.Index, doc: docs[i], document: documents[i]})
	}
	return prepared, nil
}

// checkBundleApplications runs each bundled application's writer, client_id
// and secret variable checks before any write, so every refusal lands in the
// failures bag.
func (s *releaseService) checkBundleApplications(
	ctx context.Context,
	stmts AllStatements,
	projectID string,
	prepared []preparedApplication,
	failures *BundleValidationError,
) error {
	for _, application := range prepared {
		refusals, err := s.applications.declaredWriteRefusals(ctx, stmts, projectID, application.doc)
		if err != nil {
			return err
		}
		for _, refusal := range refusals {
			failures.add(domain.ReleasePointerKindApplication, application.index, application.doc.Slug, refusal)
		}
	}
	return nil
}

// prepareBundlePolicies validates each bundled policy against its
// policy's template before the transaction opens, the check
// `POST /policies` runs, so every refused config lands in the failures bag at
// once.
//
// Only a refused config is the bundle's fault: a template the engine cannot
// evaluate, or a config it cannot encode, is the server's, and fails the
// build as an internal error rather than a `rel.invalid` entry.
func (s *releaseService) prepareBundlePolicies(ctx context.Context, input BuildReleaseInput, failures *BundleValidationError) ([]preparedPolicy, error) {
	prepared := make([]preparedPolicy, 0, len(input.Policies))
	for _, policy := range input.Policies {
		if shapeFailed(failures, domain.ReleasePointerKindPolicy, policy.Index) {
			continue
		}
		config, err := s.policies.canonicalConfig(ctx, policy.Name, policy.Config)
		if errors.Is(err, domain.ErrPolicyInvalid(nil, nil)) {
			failures.add(domain.ReleasePointerKindPolicy, policy.Index, policy.Name, err)
			continue
		}
		if err != nil {
			return nil, err
		}
		prepared = append(prepared, preparedPolicy{name: policy.Name, config: config})
	}
	return prepared, nil
}

// checkBundleIDPImmutables runs the immutable-field check for each bundled
// IDP that already exists, so every violation lands in the failures bag
// before any write.
func (s *releaseService) checkBundleIDPImmutables(
	ctx context.Context,
	stmts AllStatements,
	projectID string,
	prepared []preparedIDP,
	failures *BundleValidationError,
) error {
	for _, idp := range prepared {
		existing, err := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldSlug, idp.slug))
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				continue
			}
			return domain.ErrInternal(err).WithMessage("failed to look up identity provider connection")
		}
		changed, err := domain.IDPConnectionImmutableFieldsChanged(existing.Document, idp.document)
		if err != nil {
			if isBundleResourceFailure(err) {
				failures.add(domain.ReleasePointerKindIDP, idp.index, idp.slug, err)
				continue
			}
			return err
		}
		if len(changed) > 0 {
			failures.add(domain.ReleasePointerKindIDP, idp.index, idp.slug,
				domain.ErrIDPConnectionFieldImmutable(map[string][]string{"fields": changed}))
		}
	}
	return nil
}

// isBundleResourceFailure reports whether err is a per-resource validation
// failure that belongs in the Build bag. Infrastructure errors (internal,
// unavailable, aborted transactions, raw storage) must bubble so the caller
// can retry or answer with the real status: in the bag, a Spanner abort,
// which storage reports as unavailable, would never be retried.
func isBundleResourceFailure(err error) bool {
	de, ok := errors.AsType[domain.Error](err)
	if !ok {
		return false
	}
	return de.Code != domain.ErrInternal(nil).Code && de.Code != domain.ErrUnavailable().Code
}

// withBaseSchemas is the schemas a bundled flow names its user schema
// from: the bundle's own, then the base config's, before the project's
// newest. A flow sent alone is checked against the schema that serves it.
func (s *releaseService) withBaseSchemas(
	ctx context.Context,
	stmts AllStatements,
	input BuildReleaseInput,
	bundleSchemas map[string]*domain.JSONSchema,
) (map[string]*domain.JSONSchema, error) {
	if len(input.Base) == 0 {
		return bundleSchemas, nil
	}
	out := maps.Clone(bundleSchemas)
	if out == nil {
		out = map[string]*domain.JSONSchema{}
	}
	for _, pointer := range input.Base {
		if pointer.Kind != domain.ReleasePointerKindSchema {
			continue
		}
		if _, ok := out[pointer.Handle]; ok {
			continue
		}
		schema, err := s.builtinBases.GetJSONSchema(ctx, stmts, input.ProjectID, pointer.RevisionID)
		if err != nil {
			return nil, mapRevisionLookupError(err, CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID})
		}
		out[pointer.Handle] = schema
	}
	return out, nil
}

// mergeBase adds to content every resource of the base config the bundle
// does not carry, at the revision the base pins, so the release is the whole
// changed config and not the bundle alone.
func (s *releaseService) mergeBase(ctx context.Context, stmts AllStatements, input BuildReleaseInput, content *domain.ReleaseContent) error {
	if len(input.Base) == 0 {
		return nil
	}
	carried, err := content.Pointers()
	if err != nil {
		return err
	}
	type key struct {
		kind   domain.ReleasePointerKind
		handle string
	}
	have := make(map[key]bool, len(carried))
	for _, pointer := range carried {
		have[key{pointer.Kind, pointer.Handle}] = true
	}
	var missing []CreateReleasePointer
	for _, pointer := range input.Base {
		if have[key{pointer.Kind, pointer.Handle}] {
			continue
		}
		if pointer.Kind == domain.ReleasePointerKindBranding && content.Branding != nil {
			continue
		}
		if pointer.Kind == domain.ReleasePointerKindOauth && content.OAuth != nil {
			continue
		}
		if pointer.Kind == domain.ReleasePointerKindEmail && content.Email != nil {
			continue
		}
		if pointer.Kind == domain.ReleasePointerKindAuthorization && content.Authorization != nil {
			continue
		}
		missing = append(missing, CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID})
	}
	base, err := s.loadContentOn(ctx, stmts, input.ProjectID, missing)
	if err != nil {
		return err
	}
	content.Schemas = append(content.Schemas, base.Schemas...)
	content.FlowDefinitions = append(content.FlowDefinitions, base.FlowDefinitions...)
	content.IDPConnections = append(content.IDPConnections, base.IDPConnections...)
	content.Applications = append(content.Applications, base.Applications...)
	content.Policies = append(content.Policies, base.Policies...)
	if base.Branding != nil {
		content.Branding = base.Branding
	}
	if base.OAuth != nil {
		content.OAuth = base.OAuth
	}
	if base.Email != nil {
		content.Email = base.Email
	}
	if base.Authorization != nil {
		content.Authorization = base.Authorization
	}
	return nil
}

// autoPinReferences adds project revisions for handles named by the bundle
// but not carried in it. A handle neither holds is left for ValidateRelease.
// Schema pins run first; IDP needs are collected afterwards so providers
// named only by an auto-pinned schema are still included.
func (s *releaseService) autoPinReferences(
	ctx context.Context,
	stmts AllStatements,
	projectID string,
	content *domain.ReleaseContent,
) error {
	type key struct {
		kind   domain.ReleasePointerKind
		handle string
	}
	included := map[key]bool{}
	pointers, err := content.Pointers()
	if err != nil {
		return err
	}
	for _, pointer := range pointers {
		included[key{pointer.Kind, pointer.Handle}] = true
	}

	needSchema := map[string]struct{}{}
	for _, flow := range content.FlowDefinitions {
		if !included[key{domain.ReleasePointerKindSchema, flow.UserSchema}] {
			needSchema[flow.UserSchema] = struct{}{}
		}
	}
	// An application's vouch.schema is the schema a vouched user is created
	// with, so the release pins it as it pins a flow's.
	for _, application := range content.Applications {
		doc, err := domain.ParseApplicationDocument(application.Document)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to parse application")
		}
		if doc.Vouch != nil && doc.Vouch.Schema != "" && !included[key{domain.ReleasePointerKindSchema, doc.Vouch.Schema}] {
			needSchema[doc.Vouch.Schema] = struct{}{}
		}
	}

	// Sorted: ValidateRelease reports the first failing schema.
	for _, handle := range slices.Sorted(maps.Keys(needSchema)) {
		latest, err := LatestSchemaByObjectType(ctx, stmts, projectID, handle)
		if err != nil {
			return err
		}
		if latest != nil {
			content.Schemas = append(content.Schemas, latest)
			included[key{domain.ReleasePointerKindSchema, handle}] = true
		}
	}

	needIDP := map[string]struct{}{}
	for _, flow := range content.FlowDefinitions {
		for _, step := range flow.Steps {
			for _, slug := range step.SSOProviders {
				if !included[key{domain.ReleasePointerKindIDP, slug}] {
					needIDP[slug] = struct{}{}
				}
			}
		}
	}
	for _, schema := range content.Schemas {
		doc, err := schema.Document()
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to unmarshal user schema")
		}
		slugs, err := domain.SchemaSSOProviderSlugs(doc)
		if err != nil {
			return err
		}
		for _, slug := range slugs {
			if !included[key{domain.ReleasePointerKindIDP, slug}] {
				needIDP[slug] = struct{}{}
			}
		}
	}

	for slug := range needIDP {
		connection, err := stmts.GetIDPConnection(ctx, idpConnectionBy(projectID, domain.IDPConnectionFieldSlug, slug))
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				continue
			}
			return domain.ErrInternal(err).WithMessage("failed to look up identity provider connection")
		}
		content.IDPConnections = append(content.IDPConnections, connection)
		included[key{domain.ReleasePointerKindIDP, slug}] = true
	}
	return nil
}
