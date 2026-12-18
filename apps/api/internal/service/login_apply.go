package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/ianlancetaylor/jsonschema"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/oauthsettings"
	"github.com/zitadel/nextgen/internal/storage/policystore"
)

// ApplyLogin is one Login of an applied folder: its settings and its flows,
// each named as the Login knows it.
type ApplyLogin struct {
	Slug string
	// Name is nil when the input gives none: the Login keeps its name.
	Name  *string
	Flows []FlowDefinitionRequest
}

// ApplyApplication is one application of an applied folder with the live
// settings its file carries. Login is nil when the file names none.
type ApplyApplication struct {
	Document []byte
	Login    *string
	Origins  *[]string
}

// ApplyInput is a folder, or a part of one, to save in one transaction.
// Shared holds the resources every Login can use; its flows and applications
// are not read.
type ApplyInput struct {
	ProjectID    string
	Shared       BuildReleaseInput
	Logins       []ApplyLogin
	Applications []ApplyApplication
	// Complete says the input is the whole folder, so the answer can list
	// what the project holds beyond it.
	Complete bool
	// Update updates every Login after the save. AllOrNothing updates none
	// when the update of one would fail.
	Update       bool
	AllOrNothing bool
	DryRun       bool
}

// ApplyLoginResult is where one Login stands after an apply.
type ApplyLoginResult struct {
	// View is the Login after the save and before any update of the run.
	View    *LoginView
	Created bool
	// Updated and Changed report the update of the run, when one was made.
	Updated bool
	Changed []string
}

// ApplyApplicationResult is what an apply did with an application's live settings.
type ApplyApplicationResult struct {
	Slug    string
	Login   string
	Origins []string
	// Set is false when the settings were refused, with Reasons.
	Set     bool
	Reasons []domain.IntegrityFailure
	// Secrets are the secrets of the clients the apply created, shown once.
	Secrets []ApplicationClientSecret
}

// ApplyOutput reports an apply.
type ApplyOutput struct {
	// Saved names each resource that got a new revision, as kind/handle.
	Saved        []string
	Logins       []ApplyLoginResult
	Applications []ApplyApplicationResult
	// NotInFolder names what the project holds that a complete input lacks.
	NotInFolder []string
	// UpdatesRefused is true when AllOrNothing stopped every update.
	UpdatesRefused bool
}

// Apply saves a folder in one transaction: every changed shared resource,
// each new Login, and each Login's flows. A file equal to the newest revision
// writes nothing, and nothing a Login serves changes. With Update it then
// updates the Logins, and last it applies each application's live settings.
func (s *LoginService) Apply(ctx context.Context, input ApplyInput) (_ *ApplyOutput, err error) {
	ctx, end := startSpan(ctx, "LoginService.Apply")
	defer end(&err)

	if s.releases == nil {
		return nil, domain.ErrInternal(errors.New("logins: no release service"))
	}
	for _, login := range input.Logins {
		if !loginSlug.MatchString(login.Slug) {
			return nil, domain.ErrLoginInvalid().WithMessage("a Login's folder name must start with a lowercase letter and use only lowercase letters, digits and -")
		}
	}
	output := &ApplyOutput{}
	saved := map[string]*CreateApplicationOutput{}
	err = s.v2Pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		*output = ApplyOutput{Saved: []string{}, NotInFolder: []string{}}
		clear(saved)
		stmts := tx.Statements()
		bound := NewPool(joinedPool{tx})
		releases := *s.releases
		releases.v2Pool = bound

		if err := stmts.LockProject(ctx, input.ProjectID); err != nil {
			if isNoRowFound(err) {
				return domain.ErrProjectNotFound()
			}
			return err
		}
		if err := s.requireMode(ctx, stmts, input.ProjectID); err != nil {
			return err
		}
		created, err := s.saveLogins(ctx, stmts, input, output)
		if err != nil {
			return err
		}
		if err := s.saveResources(ctx, stmts, &releases, input, output); err != nil {
			return err
		}
		if err := s.saveApplications(ctx, bound, &releases, input, output, saved); err != nil {
			return err
		}
		logins, err := stmts.ListLogins(ctx, input.ProjectID)
		if err != nil {
			return err
		}
		for _, login := range logins {
			view, err := s.view(ctx, stmts, &releases, login)
			if err != nil {
				return err
			}
			output.Logins = append(output.Logins, ApplyLoginResult{View: view, Created: slices.Contains(created, login.Slug)})
		}
		if input.Complete {
			if err := s.notInFolder(ctx, stmts, input, logins, output); err != nil {
				return err
			}
		}
		if input.DryRun {
			return errLoginDryRun
		}
		return nil
	})
	if err != nil && !errors.Is(err, errLoginDryRun) {
		return nil, loginError(err, "failed to apply the folder")
	}
	slices.Sort(output.Saved)
	slices.Sort(output.NotInFolder)
	if input.DryRun {
		s.previewApplications(input, output)
		return output, nil
	}
	if input.Update {
		if err := s.applyUpdates(ctx, input, output); err != nil {
			return nil, err
		}
	}
	if err := s.applyApplicationLogins(ctx, input, output, saved); err != nil {
		return nil, err
	}
	return output, nil
}

// saveLogins creates each Login the project lacks and keeps its name, and
// returns the slugs it created.
func (s *LoginService) saveLogins(ctx context.Context, stmts AllStatements, input ApplyInput, output *ApplyOutput) ([]string, error) {
	var created []string
	for _, login := range input.Logins {
		existing, err := stmts.GetLogin(ctx, input.ProjectID, login.Slug)
		switch {
		case isNoRowFound(err):
			entity := &domain.Login{ProjectID: input.ProjectID, Slug: login.Slug, CreatedAt: s.now().UTC()}
			if login.Name != nil {
				entity.Name = *login.Name
			}
			if err := stmts.CreateLogin(ctx, entity); err != nil {
				return nil, err
			}
			created = append(created, login.Slug)
			output.Saved = append(output.Saved, "login/"+login.Slug)
		case err != nil:
			return nil, err
		case login.Name != nil && existing.Name != *login.Name:
			if err := stmts.SetLoginName(ctx, input.ProjectID, login.Slug, *login.Name); err != nil {
				return nil, err
			}
			output.Saved = append(output.Saved, "login/"+login.Slug)
		}
	}
	return created, nil
}

// saveResources stores the shared resources and every Login's flows. A flow
// is checked against the schema of the input when it holds one, so the folder
// is judged as a whole.
func (s *LoginService) saveResources(ctx context.Context, stmts AllStatements, releases *releaseService, input ApplyInput, output *ApplyOutput) error {
	bundle := input.Shared
	bundle.ProjectID = input.ProjectID
	bundle.FlowDefinitions, bundle.Applications = nil, nil
	for _, login := range input.Logins {
		for _, flow := range login.Flows {
			flow.ProjectID = input.ProjectID
			flow.Name = domain.LoginFlowName(login.Slug, flow.Name)
			// An application chooses its Login, so a flow's audience decides nothing.
			flow.Audience = domain.FlowDefinitionAudience{}
			bundle.FlowDefinitions = append(bundle.FlowDefinitions, BuildFlowDefinition{Index: len(bundle.FlowDefinitions), Request: flow})
		}
	}
	// Whether a flow fits the schema is a Login's to say when it is updated:
	// a folder is saved even when a flow and the schema disagree.
	flowWriter := *releases.flows
	strict := flowWriter.validateFlowDefinition
	flowWriter.validateFlowDefinition = func(userSchema *jsonschema.Schema, flow domain.FlowDefinition) ([]domain.PivotingTarget, error) {
		targets, err := strict(userSchema, flow)
		if err != nil && (integrityRequiredFields.MatchString(errorText(err)) || integrityUnknownField.MatchString(errorText(err))) {
			return nil, nil
		}
		return targets, err
	}
	lenient := *releases
	lenient.flows = &flowWriter
	shape := bundleShapeInput(bundle)
	if domain.BundleEmpty(shape) {
		return nil
	}
	failures := &BundleValidationError{}
	for _, failure := range domain.ValidateBundleShape(shape) {
		failures.add(failure.Kind, failure.Index, failure.Handle, failure.Err)
	}
	schemas, schemaByHandle := releases.prepareBundleSchemas(bundle, failures)
	idps := releases.prepareBundleIDPs(bundle, failures)
	policies, err := releases.prepareBundlePolicies(ctx, bundle, failures)
	if err != nil {
		return err
	}
	var prepared *domain.Branding
	if bundle.Branding != nil {
		if prepared, err = prepareBranding(*bundle.Branding); err != nil {
			failures.add(domain.ReleasePointerKindBranding, 0, domain.ReleaseBrandingHandle, err)
		}
	}
	var oauth *domain.OAuthSettings
	if bundle.OAuth != nil {
		if oauth, err = domain.NewOAuthSettings(input.ProjectID, bundle.OAuth.Enabled); err != nil {
			failures.add(domain.ReleasePointerKindOauth, 0, domain.ReleaseOAuthHandle, err)
		}
	}
	if err := releases.resolveBundleSchemaURLs(ctx, stmts, input.ProjectID, schemas, schemaByHandle, failures); err != nil {
		return err
	}
	flows, err := lenient.prepareBundleFlows(ctx, stmts, bundle, schemaByHandle, failures)
	if err != nil {
		return err
	}
	if err := releases.checkBundleIDPImmutables(ctx, stmts, input.ProjectID, idps, failures); err != nil {
		return err
	}
	if len(failures.Resources) > 0 {
		return failures
	}

	for i, schema := range schemas {
		if schema.url != "" || schema.model.ObjectType == nil {
			continue
		}
		handle := *schema.model.ObjectType
		before, err := newestUserSchema(ctx, stmts, releases.builtinBases, input.ProjectID, handle)
		if err != nil && !errors.Is(err, domain.ErrJSONSchemaNotFound()) {
			return err
		}
		stored, err := releases.schemas.resolveOrCreateSchema(ctx, stmts, input.ProjectID, bundle.Schemas[i].Document, schema.model, "")
		if err != nil {
			return err
		}
		// A match with an older revision is not what the newest says: the file is saved again.
		if before != nil && stored != schema.model && stored.URL != before.URL {
			if err := releases.schemas.createSchema(ctx, stmts, schema.model); err != nil {
				return err
			}
			stored = schema.model
		}
		if before == nil || stored.URL != before.URL {
			output.Saved = append(output.Saved, loginResource(domain.ReleasePointerKindSchema, handle))
		}
	}
	for _, flow := range flows {
		before, err := newestFlow(ctx, stmts, input.ProjectID, flow.Name)
		if err != nil {
			return err
		}
		stored, err := releases.flows.resolveOrCreateFlow(ctx, stmts, input.ProjectID, flow)
		if err != nil {
			return err
		}
		if before != nil && stored != flow && stored.ID != before.ID {
			if err := releases.flows.createFlowDefinition(ctx, stmts, flow); err != nil {
				return err
			}
			stored = flow
		}
		if before == nil || stored.ID != before.ID {
			output.Saved = append(output.Saved, loginResource(domain.ReleasePointerKindFlowDefinition, flow.Name))
		}
	}
	for _, idp := range idps {
		before, err := stmts.GetIDPConnection(ctx, idpConnectionBy(input.ProjectID, domain.IDPConnectionFieldSlug, idp.slug))
		if err != nil && !isNoRowFound(err) {
			return err
		}
		stored, err := releases.idps.resolveOrCreate(ctx, stmts, input.ProjectID, idp.slug, idp.document)
		if err != nil {
			return err
		}
		if before == nil || stored.Connection.RevisionID != before.RevisionID {
			output.Saved = append(output.Saved, loginResource(domain.ReleasePointerKindIDP, idp.slug))
		}
	}
	for _, policy := range policies {
		before, err := getPolicy(ctx, stmts, input.ProjectID, policy.name)
		if err != nil && !isNoRowFound(err) {
			return err
		}
		stored, err := releases.policies.resolveOrPublish(ctx, stmts, input.ProjectID, policy.name, policy.config)
		if err != nil {
			return err
		}
		if before == nil || stored.RevisionID != before.RevisionID {
			output.Saved = append(output.Saved, loginResource(domain.ReleasePointerKindPolicy, policy.name))
		}
	}
	if prepared != nil {
		before, err := latestBranding(ctx, stmts, input.ProjectID)
		if err != nil {
			return err
		}
		stored, err := releases.branding.resolveOrCreateBranding(ctx, stmts, input.ProjectID, prepared)
		if err != nil {
			return err
		}
		if before != nil && stored != prepared && stored.ID != before.ID {
			if err := releases.branding.createBranding(ctx, stmts, prepared); err != nil {
				return err
			}
			stored = prepared
		}
		if before == nil || stored.ID != before.ID {
			output.Saved = append(output.Saved, loginResource(domain.ReleasePointerKindBranding, domain.ReleaseBrandingHandle))
		}
	}
	if oauth != nil {
		settings, err := stmts.ListOAuthSettings(WithAuthzListUnrestricted(ctx), oauthsettings.ListOptions(input.ProjectID, 1))
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to read the project's OAuth settings")
		}
		stored, err := releases.oauth.resolveOrCreateOAuthSettings(ctx, stmts, input.ProjectID, oauth)
		if err != nil {
			return err
		}
		if len(settings.Items) == 0 || settings.Items[0].ID != stored.ID {
			output.Saved = append(output.Saved, loginResource(domain.ReleasePointerKindOauth, domain.ReleaseOAuthHandle))
		}
	}
	return nil
}

// errorText is the text a refusal carries, in its message or its details.
func errorText(err error) string {
	refusal, ok := errors.AsType[domain.Error](err)
	if !ok {
		return err.Error()
	}
	if details, ok := refusal.Details.(string); ok && details != "" {
		return refusal.Message + " " + details
	}
	return refusal.Message
}

// newestFlow returns the newest revision of the flow stored under name, nil
// when there is none.
func newestFlow(ctx context.Context, stmts AllStatements, projectID, name string) (*domain.FlowDefinition, error) {
	flows, err := stmts.ListFlowDefinitions(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.FlowDefinitionField]{
		Filter: database.And(
			database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
			database.Equal(database.Col(domain.FlowDefinitionFieldName), name),
		),
		Pagination: database.Page[domain.FlowDefinitionField]{Limit: 1},
	}, FlowDefinitionQueryOptions{LatestRevisionPerName: true})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the Login's flows")
	}
	if len(flows.Items) == 0 {
		return nil, nil
	}
	return flows.Items[0], nil
}

// loginFlows returns the newest revision of each flow the Login owns.
func loginFlows(ctx context.Context, stmts AllStatements, projectID, login string) ([]*domain.FlowDefinition, error) {
	flows, err := stmts.ListFlowDefinitions(WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.FlowDefinitionField]{
		Filter:     database.Equal(database.Col(domain.FlowDefinitionFieldProjectID), projectID),
		Pagination: database.Page[domain.FlowDefinitionField]{Limit: maxProjectFlows},
	}, FlowDefinitionQueryOptions{LatestRevisionPerName: true})
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the Login's flows")
	}
	owned := slices.DeleteFunc(flows.Items, func(flow *domain.FlowDefinition) bool {
		owner, _ := domain.SplitLoginFlowName(flow.Name)
		return owner != login
	})
	slices.SortFunc(owned, func(a, b *domain.FlowDefinition) int { return strings.Compare(a.Name, b.Name) })
	return owned, nil
}

// maxProjectFlows bounds the flows one project's Logins own together.
const maxProjectFlows = 1000

// saveApplications stores each application whose document differs from the
// one the project holds. The write joins the apply's transaction.
func (s *LoginService) saveApplications(ctx context.Context, bound *DB, releases *releaseService, input ApplyInput, output *ApplyOutput, saved map[string]*CreateApplicationOutput) error {
	if len(input.Applications) == 0 {
		return nil
	}
	applications := *releases.applications
	applications.v2Pool = bound
	for _, application := range input.Applications {
		parsed, document, err := applications.validate(application.Document, false)
		if err != nil {
			return err
		}
		existing, err := applications.get(ctx, input.ProjectID, domain.ApplicationFieldSlug, parsed.Slug)
		if err != nil && !errors.Is(err, domain.ErrApplicationNotFound()) {
			return err
		}
		if existing != nil {
			same, err := sameApplication(existing.Document, document)
			if err != nil {
				return domain.ErrInternal(err).WithMessage("failed to compare application documents")
			}
			if same {
				saved[parsed.Slug] = &CreateApplicationOutput{Application: existing}
				continue
			}
		}
		stored, err := applications.createOrReviseRegistered(ctx, input.ProjectID, application.Document, nil)
		if err != nil {
			return err
		}
		saved[parsed.Slug] = stored
		output.Saved = append(output.Saved, loginResource(domain.ReleasePointerKindApplication, parsed.Slug))
	}
	return nil
}

// sameApplication reports whether a file says what the stored document says.
// A client_id the server minted is not in the file, so it does not count.
func sameApplication(stored, file []byte) (bool, error) {
	var held, sent map[string]any
	if err := json.Unmarshal(stored, &held); err != nil {
		return false, err
	}
	if err := json.Unmarshal(file, &sent); err != nil {
		return false, err
	}
	named := map[any]bool{}
	clients, _ := sent["clients"].([]any)
	for _, client := range clients {
		if entry, ok := client.(map[string]any); ok && entry["client_id"] != nil {
			named[entry["slug"]] = true
		}
	}
	clients, _ = held["clients"].([]any)
	for _, client := range clients {
		if entry, ok := client.(map[string]any); ok && !named[entry["slug"]] {
			delete(entry, "client_id")
		}
	}
	return reflect.DeepEqual(held, sent), nil
}

// notInFolder names the Logins, flows and shared resources the project holds
// that the input does not.
func (s *LoginService) notInFolder(ctx context.Context, stmts AllStatements, input ApplyInput, logins []*domain.Login, output *ApplyOutput) error {
	for _, login := range logins {
		at := slices.IndexFunc(input.Logins, func(applied ApplyLogin) bool { return applied.Slug == login.Slug })
		if at < 0 {
			output.NotInFolder = append(output.NotInFolder, "login/"+login.Slug)
			continue
		}
		flows, err := loginFlows(ctx, stmts, input.ProjectID, login.Slug)
		if err != nil {
			return err
		}
		for _, flow := range flows {
			_, name := domain.SplitLoginFlowName(flow.Name)
			if !slices.ContainsFunc(input.Logins[at].Flows, func(applied FlowDefinitionRequest) bool { return applied.Name == name }) {
				output.NotInFolder = append(output.NotInFolder, loginResource(domain.ReleasePointerKindFlowDefinition, flow.Name))
			}
		}
	}
	policies, err := stmts.ListPolicies(WithAuthzListUnrestricted(ctx), policystore.ListOptions(input.ProjectID, "", maxLoginResources))
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read the project's policies")
	}
	for _, policy := range policies.Items {
		if !slices.ContainsFunc(input.Shared.Policies, func(applied BuildPolicy) bool { return applied.Name == policy.Name }) {
			output.NotInFolder = append(output.NotInFolder, loginResource(domain.ReleasePointerKindPolicy, policy.Name))
		}
	}
	return nil
}

// previewApplications reports, for a dry run, each application's settings as
// the file names them.
func (s *LoginService) previewApplications(input ApplyInput, output *ApplyOutput) {
	for _, application := range input.Applications {
		if application.Login == nil && application.Origins == nil {
			continue
		}
		parsed, err := domain.ParseApplicationDocument(application.Document)
		if err != nil {
			continue
		}
		result := ApplyApplicationResult{Slug: parsed.Slug, Set: true, Origins: []string{}}
		if application.Login != nil {
			result.Login = *application.Login
		}
		if application.Origins != nil {
			result.Origins = *application.Origins
		}
		output.Applications = append(output.Applications, result)
	}
}

// applyUpdates updates every Login that is behind. With AllOrNothing it
// updates none when the update of one would fail.
func (s *LoginService) applyUpdates(ctx context.Context, input ApplyInput, output *ApplyOutput) error {
	behind := func(view *LoginView) bool { return view.Version == "" || len(view.Updates) > 0 }
	if input.AllOrNothing {
		for _, login := range output.Logins {
			if behind(login.View) && !login.View.WouldSucceed {
				output.UpdatesRefused = true
				return nil
			}
		}
	}
	for i := range output.Logins {
		login := &output.Logins[i]
		if !behind(login.View) || !login.View.WouldSucceed {
			continue
		}
		result, err := s.Update(ctx, UpdateLoginInput{ProjectID: input.ProjectID, Slug: login.View.Login.Slug})
		if err != nil {
			refusal, refused := errors.AsType[domain.Error](err)
			details, _ := refusal.Details.(domain.IntegrityRefusalDetails)
			if !refused || len(details.Failures) == 0 {
				return err
			}
			login.View.WouldSucceed, login.View.Reasons = false, details.Failures
			continue
		}
		login.Updated, login.Changed = result.Updated, result.Changed
	}
	return nil
}

// applyApplicationLogins applies the live settings each application's file
// carries. A refused setting is reported and the others still apply.
func (s *LoginService) applyApplicationLogins(ctx context.Context, input ApplyInput, output *ApplyOutput, saved map[string]*CreateApplicationOutput) error {
	for _, application := range input.Applications {
		parsed, err := domain.ParseApplicationDocument(application.Document)
		if err != nil {
			return domain.ErrRequestInvalid().WithParent(err)
		}
		stored := saved[parsed.Slug]
		if stored == nil {
			continue
		}
		result := ApplyApplicationResult{Slug: parsed.Slug, Set: true, Origins: []string{}, Secrets: stored.Secrets}
		if application.Login == nil && application.Origins == nil {
			if len(result.Secrets) > 0 {
				output.Applications = append(output.Applications, result)
			}
			continue
		}
		settings, err := s.SetApplicationLogin(ctx, SetApplicationLoginInput{
			ProjectID:     input.ProjectID,
			ApplicationID: stored.Application.ID,
			Login:         application.Login,
			Origins:       application.Origins,
		})
		if err != nil {
			refusal, refused := errors.AsType[domain.Error](err)
			if !refused || domain.IsServerFault(err) {
				return err
			}
			result.Set = false
			if application.Login != nil {
				result.Login = *application.Login
			}
			if details, listed := refusal.Details.(domain.IntegrityRefusalDetails); listed {
				result.Reasons = details.Failures
			} else {
				result.Reasons = []domain.IntegrityFailure{{
					Resource: loginResource(domain.ReleasePointerKindApplication, parsed.Slug),
					Rule:     domain.IntegrityRuleInvalid,
					Message:  refusal.Message,
				}}
			}
		} else {
			result.Login, result.Origins = settings.Login, settings.Origins
		}
		output.Applications = append(output.Applications, result)
	}
	return nil
}
