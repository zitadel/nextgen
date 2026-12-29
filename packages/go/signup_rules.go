package zitadel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"go.zitadel.com/zitadel/v5/api"
)

// updateAttempts is how often Update tries while others change the project too.
const updateAttempts = 3

// SignupField is something sign-up asks a person for, stored on their user.
type SignupField struct {
	// Type is what the value is: "string", "number", "integer" or "boolean".
	// The sign-up form picks the input from it.
	Type string `json:"type"`
	// Title is the label on the form. Empty, it is made from the field's
	// name: company_name shows as "Company name".
	Title string `json:"title,omitempty"`
	// Format is a stricter text, such as "email", "uri" or "date".
	Format string `json:"format,omitempty"`
	// Enum are the values to choose from, such as []any{"1-10", "11-50"}.
	Enum []any `json:"enum,omitempty"`
	// Required says that nobody can sign up without it.
	Required bool `json:"-"`
}

// SignupRules are what signing up to a project takes.
type SignupRules struct {
	// Ask is what the sign-up form asks for, by the name the value has on the
	// user. In an update, it names the fields to add or replace, and nil for
	// one to stop asking for. What people already answered stays on their
	// users. What people sign in with, such as "email", always stays required.
	// It is empty when the project lets nobody sign up. New fields come last on
	// the form, by name.
	Ask map[string]*SignupField
	// Password is what a new password must be.
	Password PasswordRules
}

// PasswordRules are what a new password must be.
type PasswordRules struct {
	// MinLength is the fewest characters it may have, 0 when there is no
	// minimum. In an update, 0 leaves the minimum as it is.
	MinLength int
	// HistoryDepth is how many of the person's last passwords it can't repeat,
	// 0 when any may be used again. In an update, 0 leaves it as it is.
	HistoryDepth int
}

// SignupSettings are the rules for signing up to a project: what the form asks
// for, and the password rules. The project needs a first `zitadel deploy`.
type SignupSettings struct {
	api *api.Client
}

// Get reads the rules that are live.
func (s *SignupSettings) Get(ctx context.Context, project Project) (*SignupRules, error) {
	live, err := s.live(ctx, project)
	if err != nil {
		return nil, err
	}
	rules := &SignupRules{
		Ask:      map[string]*SignupField{},
		Password: PasswordRules{MinLength: live.password.MinLength.Or(0), HistoryDepth: live.password.HistoryDepth.Or(0)},
	}
	if live.step == nil {
		return rules, nil
	}
	for _, name := range live.step.Fields {
		property, ok := live.schema.Properties[name]
		if !ok {
			continue
		}
		field := &SignupField{Required: slices.Contains(live.schema.Required, name)}
		if err := convert(property, field); err != nil {
			return nil, err
		}
		rules.Ask[name] = field
	}
	return rules, nil
}

// Update changes the rules and makes them live at once, on the project's
// primary origins. Everything the change doesn't name stays. People who signed
// up before are not asked again. The person must be an admin of the project.
//
// It adds to a change someone else makes at the same time. Only when others
// keep being faster is it refused, with the code "dep.conflict".
func (s *SignupSettings) Update(ctx context.Context, project Project, change SignupRules) error {
	for attempt := 1; ; attempt++ {
		err := s.update(ctx, project, change)
		if refused, is := errors.AsType[*Error](err); !is || refused.Code != "dep.conflict" || attempt == updateAttempts {
			return err
		}
	}
}

func (s *SignupSettings) update(ctx context.Context, project Project, change SignupRules) error {
	if len(change.Ask) == 0 && change.Password == (PasswordRules{}) {
		return nil
	}
	live, err := s.live(ctx, project)
	if err != nil {
		return err
	}
	projectID := api.ProjectID(project.ID)
	if len(change.Ask) > 0 {
		if live.step == nil {
			return fmt.Errorf("zitadel: nobody can sign up to project %s: no login flow of it registers", project.ID)
		}
		for _, name := range slices.Sorted(maps.Keys(change.Ask)) {
			if err := live.ask(name, change.Ask[name]); err != nil {
				return err
			}
		}
		schema, err := live.schema.document()
		if err != nil {
			return err
		}
		// The schema first: a flow is checked against it.
		schemaRes, err := s.api.PublishSchema(ctx, api.NewUserSchemaPublishSchemaReq(schema), api.PublishSchemaParams{ProjectID: projectID})
		newSchema, err := answer[*api.Schema](schemaRes, err)
		if err != nil {
			return err
		}
		flowRes, err := s.api.PublishFlowDefinition(ctx, &api.CreateFlowDefinitionRequest{FlowDefinition: live.flow}, api.PublishFlowDefinitionParams{ProjectID: projectID})
		newFlow, err := answer[*api.FlowDefinitionResponse](flowRes, err)
		if err != nil {
			return err
		}
		live.pin(api.ReleasePointerKindSchema, live.flow.UserSchema, newSchema.ID)
		live.pin(api.ReleasePointerKindFlowDefinition, live.flow.Name, newFlow.ID)
	}
	if change.Password != (PasswordRules{}) {
		if change.Password.MinLength != 0 {
			live.password.MinLength = api.NewOptInt(change.Password.MinLength)
		}
		if change.Password.HistoryDepth != 0 {
			live.password.HistoryDepth = api.NewOptInt(change.Password.HistoryDepth)
		}
		res, err := s.api.PublishPolicy(ctx, api.NewPasswordSetPolicyInputPublishPolicyRequest(
			api.PasswordSetPolicyInput{Policy: api.PasswordPolicyNamePassword, Config: live.password}), api.PublishPolicyParams{ProjectID: projectID})
		newPolicy, err := answer[*api.Policy](res, err)
		if err != nil {
			return err
		}
		live.pin(api.ReleasePointerKindPolicy, "password", string(newPolicy.PasswordSetPolicy.RevisionID))
	}

	var pins []api.CreateReleasePointer
	for _, pointer := range live.pointers {
		pins = append(pins, api.CreateReleasePointer{Kind: pointer.Kind, RevisionID: pointer.RevisionID})
	}
	res, err := s.api.CreateRelease(ctx, &api.CreateReleaseRequest{Pointers: pins}, api.CreateReleaseParams{ProjectID: projectID})
	var release api.ReleaseID
	if reused, ok := res.(*api.CreateReleaseOK); ok {
		release = reused.ID
	} else {
		built, err := answer[*api.CreateReleaseCreated](res, err)
		if err != nil {
			return err
		}
		release = built.ID
	}
	deployed, err := s.api.CreateDeployment(ctx, &api.CreateDeploymentRequest{
		ReleaseID:            api.NewOptReleaseID(release),
		Targets:              api.NewDeploymentPrimaryTargetDeploymentTargetsRequest(api.DeploymentPrimaryTargetPrimary),
		ExpectedDeploymentID: api.NewOptDeploymentID(live.deployment),
	}, api.CreateDeploymentParams{ProjectID: projectID})
	if _, unchanged := deployed.(*api.CreateDeploymentOK); unchanged {
		return nil
	}
	_, err = answer[*api.CreateDeploymentCreated](deployed, err)
	return err
}

// liveSignup are the documents sign-up is made of, as the project's primary
// origins serve them.
type liveSignup struct {
	deployment api.DeploymentID
	// pointers are what the live release pins, and pin changes one of them.
	pointers []api.ReleasePointer
	flow     api.FlowDefinition
	// step is the first step of signing up, which holds the fields, nil when no
	// flow of the project signs people up.
	step     *api.FlowDefinitionStep
	schema   userSchema
	password api.PasswordSetConfig
}

// pin replaces the revision of a document in the release, or adds it.
func (l *liveSignup) pin(kind api.ReleasePointerKind, handle, revision string) {
	l.pointers = slices.DeleteFunc(l.pointers, func(p api.ReleasePointer) bool { return p.Kind == kind && p.Handle == handle })
	l.pointers = append(l.pointers, api.ReleasePointer{Kind: kind, Handle: handle, RevisionID: revision})
}

// ask adds or changes a field, or takes it away when field is nil.
func (l *liveSignup) ask(name string, field *SignupField) error {
	signsIn := name == l.schema.rest["x-identifier"]
	if field == nil && signsIn {
		return fmt.Errorf("zitadel: sign-up has to ask for %s, because people sign in with it", name)
	}
	l.schema.Required = slices.DeleteFunc(l.schema.Required, func(required string) bool { return required == name })
	if field == nil {
		l.step.Fields = slices.DeleteFunc(l.step.Fields, func(asked string) bool { return asked == name })
		return nil
	}
	property := l.schema.Properties[name]
	if property == nil {
		property = map[string]any{}
		l.schema.Properties[name] = property
	}
	for _, keyword := range []string{"type", "title", "format", "enum"} {
		delete(property, keyword)
	}
	if err := convert(field, &property); err != nil {
		return err
	}
	if !slices.Contains(l.step.Fields, name) {
		l.step.Fields = append(l.step.Fields, name)
	}
	if field.Required || signsIn {
		l.schema.Required = append(l.schema.Required, name)
	}
	return nil
}

func (s *SignupSettings) live(ctx context.Context, project Project) (*liveSignup, error) {
	projectID := api.ProjectID(project.ID)
	deployment, err := s.livePrimary(ctx, projectID)
	if err != nil {
		return nil, err
	}
	pinned := deployment.Release.Value
	live := &liveSignup{deployment: deployment.ID, pointers: pinned.Pointers}

	for _, pointer := range pinned.Pointers {
		if pointer.Kind != api.ReleasePointerKindFlowDefinition || live.step != nil {
			continue
		}
		res, err := s.api.GetFlowDefinition(ctx, api.GetFlowDefinitionParams{ProjectID: projectID, FlowDefinitionID: pointer.RevisionID})
		read, err := answer[*api.FlowDefinitionResponse](res, err)
		if err != nil {
			return nil, err
		}
		live.flow = read.FlowDefinition
		first := slices.IndexFunc(live.flow.Steps, func(step api.FlowDefinitionStep) bool {
			return step.Name == live.flow.Purposes["register"]
		})
		if first >= 0 {
			live.step = &live.flow.Steps[first]
		}
	}
	for _, pointer := range pinned.Pointers {
		switch {
		case pointer.Kind == api.ReleasePointerKindSchema && live.step != nil && pointer.Handle == live.flow.UserSchema:
			res, err := s.api.GetSchema(ctx, api.GetSchemaParams{ProjectID: projectID, SchemaID: pointer.RevisionID})
			read, err := answer[*api.Schema](res, err)
			if err != nil {
				return nil, err
			}
			if live.schema, err = newUserSchema(read.Schema); err != nil {
				return nil, err
			}
		case pointer.Kind == api.ReleasePointerKindPolicy && pointer.Handle == "password":
			res, err := s.api.GetPolicyRevision(ctx, api.GetPolicyRevisionParams{ProjectID: projectID, RevisionID: api.PolicyRevisionID(pointer.RevisionID)})
			read, err := answer[*api.Policy](res, err)
			if err != nil {
				return nil, err
			}
			live.password = read.PasswordSetPolicy.Config
		}
	}
	return live, nil
}

// livePrimary is the deployment the project's primary origins serve, with its
// release.
func (s *SignupSettings) livePrimary(ctx context.Context, projectID api.ProjectID) (*api.Deployment, error) {
	params := api.ListDeploymentsParams{
		ProjectID: projectID,
		Live:      api.NewOptBool(true),
		Expand:    []api.DeploymentExpand{api.DeploymentExpandRelease},
		Limit:     api.NewOptLimit(100),
	}
	for {
		res, err := s.api.ListDeployments(ctx, params)
		page, err := answer[*api.ListDeploymentsResponse](res, err)
		if err != nil {
			return nil, err
		}
		for _, deployment := range page.Deployments {
			if deployment.Kind == api.DeploymentKindPrimary && deployment.Release.Set {
				return &deployment, nil
			}
		}
		next := page.NextPageToken.Or("")
		if next == "" {
			return nil, fmt.Errorf("zitadel: nothing is deployed for project %s yet: run zitadel deploy first", projectID)
		}
		params.PageToken = api.NewOptPageToken(next)
	}
}

// userSchema is a user schema with the parts sign-up changes at hand.
type userSchema struct {
	Properties map[string]map[string]any `json:"properties"`
	Required   []string                  `json:"required"`
	rest       map[string]any
}

func newUserSchema(document api.SchemaDocument) (schema userSchema, err error) {
	if err := convert(document, &schema); err != nil {
		return schema, err
	}
	if schema.Properties == nil {
		schema.Properties = map[string]map[string]any{}
	}
	if err := convert(document, &schema.rest); err != nil {
		return schema, err
	}
	// A changed schema is a new revision, so it can't keep the $id of the one
	// it was read from.
	delete(schema.rest, "$id")
	return schema, nil
}

func (s userSchema) document() (document api.UserSchema, err error) {
	s.rest["properties"] = s.Properties
	s.rest["required"] = s.Required
	err = convert(s.rest, &document)
	return document, err
}

// convert reads from's JSON into to.
func convert(from, to any) error {
	body, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, to)
}
