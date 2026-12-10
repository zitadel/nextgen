package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/authz/appmodel"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// AuthorizationService serves a project's own authorization model: the
// relations it writes about its objects and the checks it asks
// (docs/design/api/on-ramp.md §5). The model is the `authorization` resource
// of the live login config.
type AuthorizationService struct {
	db      StatementPool
	live    func(ctx context.Context, projectID string) (LiveConfig, error)
	clients DecisionClientAuthenticator
	tokens  DecisionTokenVerifier
	apis    DecisionAPIResolver
	models  authorizationModelCache
}

// NewAuthorizationService builds the service. live reads the project's live
// login config ([LiveConfigService.Live]); clients, tokens and apis serve
// checkRelation's client authentication and tokens, as for decisions.
func NewAuthorizationService(
	db StatementPool,
	live func(ctx context.Context, projectID string) (LiveConfig, error),
	clients DecisionClientAuthenticator,
	tokens DecisionTokenVerifier,
	apis DecisionAPIResolver,
) *AuthorizationService {
	return &AuthorizationService{db: db, live: live, clients: clients, tokens: tokens, apis: apis}
}

// LiveModel is the project's live authorization model and its revision;
// nil when the live login config carries none.
func (s *AuthorizationService) LiveModel(ctx context.Context, projectID string) (_ *appmodel.Model, _ *domain.AuthorizationModel, err error) {
	ctx, end := startSpan(ctx, "AuthorizationService.LiveModel")
	defer end(&err)

	live, err := s.live(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	return s.models.releaseModel(ctx, s.db.Statements(), live.Release)
}

// LiveRevision is the live login config and the authorization model
// revision it pins; nil when it pins none.
func (s *AuthorizationService) LiveRevision(ctx context.Context, projectID string) (_ LiveConfig, _ *domain.AuthorizationModel, err error) {
	ctx, end := startSpan(ctx, "AuthorizationService.LiveRevision")
	defer end(&err)

	live, err := s.live(ctx, projectID)
	if err != nil {
		return LiveConfig{}, nil, err
	}
	_, revision, err := s.models.releaseModel(ctx, s.db.Statements(), live.Release)
	return live, revision, err
}

// RelationChange is one write or delete of writeRelations, as the caller
// wrote it.
type RelationChange struct {
	Object   string
	Relation string
	Subject  string
}

// WriteRelations writes and deletes relations in one transaction. A write
// the live model does not allow refuses the whole call, naming its index
// counted over writes then deletes. Writing an existing relation or
// deleting a missing one changes nothing and emits nothing.
func (s *AuthorizationService) WriteRelations(ctx context.Context, projectID string, writes, deletes []RelationChange) (err error) {
	ctx, end := startSpan(ctx, "AuthorizationService.WriteRelations")
	defer end(&err)

	if len(writes)+len(deletes) == 0 {
		return relationInvalid("send at least one write or delete")
	}
	if len(writes)+len(deletes) > domain.MaxRelationChanges {
		return relationInvalid(fmt.Sprintf("at most %d writes and deletes in one call", domain.MaxRelationChanges))
	}
	model, _, err := s.LiveModel(ctx, projectID)
	if err != nil {
		return err
	}
	if model == nil {
		return domain.ErrRelationNoModel()
	}
	parsedWrites := make([]appmodel.Relation, len(writes))
	for i, change := range writes {
		relation, err := appmodel.ParseRelation(change.Object, change.Relation, change.Subject)
		if err == nil {
			err = model.CheckWrite(relation)
		}
		if err != nil {
			return relationInvalidAt(i, fmt.Sprintf("writes[%d]: %s", i, err))
		}
		parsedWrites[i] = relation
	}
	// A delete needs no model: it may clean up what an older model allowed.
	parsedDeletes := make([]appmodel.Relation, len(deletes))
	for i, change := range deletes {
		relation, err := appmodel.ParseRelation(change.Object, change.Relation, change.Subject)
		if err != nil {
			return relationInvalidAt(len(writes)+i, fmt.Sprintf("deletes[%d]: %s", i, err))
		}
		parsedDeletes[i] = relation
	}

	err = s.db.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		for _, relation := range parsedWrites {
			tuple := relationTuple(projectID, relation)
			written, err := stmts.WriteRelation(ctx, &tuple)
			if err != nil {
				return err
			}
			if written {
				if err := emitRelationEvent(ctx, stmts, domain.EventTypeAuthzRelationWritten, projectID, relation); err != nil {
					return err
				}
			}
		}
		for _, relation := range parsedDeletes {
			deleted, err := stmts.DeleteRelation(ctx, relationTuple(projectID, relation))
			if err != nil {
				return err
			}
			if deleted {
				if err := emitRelationEvent(ctx, stmts, domain.EventTypeAuthzRelationDeleted, projectID, relation); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return mapStorageError(err)
}

func relationTuple(projectID string, r appmodel.Relation) domain.RelationTuple {
	return domain.RelationTuple{
		ProjectID:       projectID,
		ObjectType:      r.Object.Type,
		ObjectID:        r.Object.ID,
		Relation:        r.Relation,
		SubjectType:     r.Subject.Type,
		SubjectID:       r.Subject.ID,
		SubjectRelation: r.Subject.Relation,
	}
}

func emitRelationEvent(ctx context.Context, stmts AllStatements, typ domain.EventType, projectID string, r appmodel.Relation) error {
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       typ,
		Category:   domain.EventCategoryAuthz,
		ProjectID:  projectID,
		EntityType: domain.EventEntityRelation,
		EntityID:   r.Object.String(),
		Payload: domain.AuthzRelationPayload{
			Object:   r.Object.String(),
			Relation: r.Relation,
			Subject:  r.Subject.String(),
		},
	})
}

// RelationQuery filters queryRelations. Object and Subject are `type:id`
// (a subject may name `team:<id>#member`) or a bare type; empty matches any.
type RelationQuery struct {
	Object    string
	Relation  string
	Subject   string
	Limit     int
	PageToken string
}

// RelationPage is one page of stored relations.
type RelationPage struct {
	Items         []*domain.RelationTuple
	NextPageToken string
}

// Paging bounds of queryRelations.
const (
	DefaultRelationPageSize = 20
	MaxRelationPageSize     = 100
)

// QueryRelations lists stored relations in key order. It reads what is
// stored, whatever the live model says now.
func (s *AuthorizationService) QueryRelations(ctx context.Context, projectID string, query RelationQuery) (_ *RelationPage, err error) {
	ctx, end := startSpan(ctx, "AuthorizationService.QueryRelations")
	defer end(&err)

	filter := domain.RelationFilter{Relation: query.Relation, Limit: query.Limit}
	if filter.Limit <= 0 {
		filter.Limit = DefaultRelationPageSize
	}
	if filter.Limit > MaxRelationPageSize {
		return nil, relationInvalid(fmt.Sprintf("limit is at most %d", MaxRelationPageSize))
	}
	if query.Object != "" {
		filter.ObjectType, filter.ObjectID, err = parseRelationFilterRef(query.Object, false)
		if err != nil {
			return nil, relationInvalid("object: " + err.Error())
		}
	}
	if query.Subject != "" {
		var subjectRef string
		filter.SubjectType, subjectRef, err = parseRelationFilterRef(query.Subject, true)
		if err != nil {
			return nil, relationInvalid("subject: " + err.Error())
		}
		if subjectRef != "" {
			subject, err := appmodel.ParseSubject(query.Subject)
			if err != nil {
				return nil, relationInvalid("subject: " + err.Error())
			}
			filter.SubjectID, filter.SubjectRelation = subject.ID, subject.Relation
		}
	}
	if query.PageToken != "" {
		after, err := decodeRelationPageToken(query.PageToken)
		if err != nil {
			return nil, relationInvalid("page_token is not one this call returned")
		}
		filter.After = after
	}
	// One more than the page says whether another page follows.
	want := filter.Limit
	filter.Limit++
	items, err := s.db.Statements().QueryRelations(ctx, projectID, filter)
	if err != nil {
		return nil, mapStorageError(err)
	}
	page := &RelationPage{Items: items}
	if len(items) > want {
		page.Items = items[:want]
		page.NextPageToken = encodeRelationPageToken(page.Items[want-1])
	}
	return page, nil
}

// parseRelationFilterRef reads a filter's `type` or `type:id`; the id is
// returned only to say one was given.
func parseRelationFilterRef(text string, subject bool) (string, string, error) {
	if !strings.Contains(text, ":") {
		if _, err := appmodel.ParseRef(text + ":x"); err != nil {
			return "", "", fmt.Errorf("%q is not a type", text)
		}
		return text, "", nil
	}
	if subject {
		parsed, err := appmodel.ParseSubject(text)
		if err != nil {
			return "", "", err
		}
		return parsed.Type, parsed.ID, nil
	}
	ref, err := appmodel.ParseRef(text)
	if err != nil {
		return "", "", err
	}
	return ref.Type, ref.ID, nil
}

type relationPageToken struct {
	ObjectType      string `json:"ot"`
	ObjectID        string `json:"oi"`
	Relation        string `json:"r"`
	SubjectType     string `json:"st"`
	SubjectID       string `json:"si"`
	SubjectRelation string `json:"sr,omitempty"`
}

func encodeRelationPageToken(t *domain.RelationTuple) string {
	raw, _ := json.Marshal(relationPageToken{t.ObjectType, t.ObjectID, t.Relation, t.SubjectType, t.SubjectID, t.SubjectRelation})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeRelationPageToken(token string) (*domain.RelationTuple, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, err
	}
	var t relationPageToken
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	return &domain.RelationTuple{
		ObjectType: t.ObjectType, ObjectID: t.ObjectID, Relation: t.Relation,
		SubjectType: t.SubjectType, SubjectID: t.SubjectID, SubjectRelation: t.SubjectRelation,
	}, nil
}

// CheckRequest is one call of checkRelation: a client of the project asks
// whether subject, or the user the token is for, holds relation on object.
type CheckRequest struct {
	ClientID     string
	ClientSecret string
	// ProjectID names the project when Subject is given; with a token, the
	// token's issuer names it and a ProjectID given must agree.
	ProjectID string
	Subject   string
	Token     string
	Relation  string
	Object    string
}

// CheckRelation answers whether the subject holds the relation on the
// object. It records nothing: a check that should be on record goes through
// a decision.
func (s *AuthorizationService) CheckRelation(ctx context.Context, in CheckRequest) (_ bool, err error) {
	ctx, end := startSpan(ctx, "AuthorizationService.CheckRelation")
	defer end(&err)

	if (in.Subject == "") == (in.Token == "") {
		return false, relationInvalid("send either subject or token")
	}
	projectID := in.ProjectID
	if in.Token != "" {
		tokenProjectID, err := tokenProject(in.Token)
		if err != nil {
			return false, err
		}
		if projectID != "" && projectID != tokenProjectID {
			return false, relationInvalid("project_id names another project than the token's issuer")
		}
		projectID = tokenProjectID
	}
	if projectID == "" {
		return false, relationInvalid("project_id is required with subject")
	}
	if err := authenticateClient(ctx, s.clients, projectID, in.ClientID, in.ClientSecret); err != nil {
		return false, err
	}

	var subject appmodel.Subject
	if in.Token != "" {
		subject, err = s.tokenSubject(ctx, projectID, in.ClientID, in.Token)
		if err != nil {
			return false, err
		}
	} else {
		subject, err = appmodel.ParseSubject(in.Subject)
		if err != nil {
			return false, relationInvalid("subject: " + err.Error())
		}
	}
	object, err := appmodel.ParseRef(in.Object)
	if err != nil {
		return false, relationInvalid("object: " + err.Error())
	}
	checker, err := s.Checker(ctx, projectID)
	if err != nil {
		return false, err
	}
	if checker == nil {
		return false, domain.ErrRelationNoModel()
	}
	return checker.Check(ctx, subject, in.Relation, object)
}

// tokenSubject is who a token is for: its user, or the client when it acts
// as itself. For a token where someone acts for the user, the token must
// hold a scope of an API the calling client serves.
func (s *AuthorizationService) tokenSubject(ctx context.Context, projectID, clientID, raw string) (appmodel.Subject, error) {
	token, err := s.tokens.VerifyDecisionToken(ctx, projectID, raw)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidToken()) || errors.Is(err, domain.ErrTokenRevoked()) {
			return appmodel.Subject{}, domain.ErrDecisionTokenInvalid().WithParent(err)
		}
		return appmodel.Subject{}, err
	}
	if token.DelegationEnded {
		return appmodel.Subject{}, domain.ErrDecisionTokenInvalid()
	}
	if token.Caller.Delegated() {
		served, err := s.servesTokenAPI(ctx, projectID, clientID, token)
		if err != nil {
			return appmodel.Subject{}, err
		}
		if !served {
			return appmodel.Subject{}, relationInvalid("the token acts for a user and holds no scope of an API the calling client serves")
		}
	}
	if token.Caller.UserID != "" {
		return appmodel.Subject{Type: appmodel.TypeUser, ID: token.Caller.UserID}, nil
	}
	return appmodel.Subject{Type: appmodel.TypeClient, ID: token.Caller.ClientID}, nil
}

func (s *AuthorizationService) servesTokenAPI(ctx context.Context, projectID, clientID string, token *DecisionToken) (bool, error) {
	for _, audience := range token.Audience {
		api, err := s.apis.ResolveDecisionAPI(ctx, projectID, audience)
		if errors.Is(err, domain.ErrApplicationNotFound()) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !slices.Contains(api.Clients, clientID) {
			continue
		}
		for _, scope := range token.Caller.Scopes {
			if slices.Contains(api.Scopes, scope) {
				return true, nil
			}
		}
	}
	return false, nil
}

// Checker answers checks against the project's live model; nil when the
// live login config carries none. Decisions use it for allowed().
func (s *AuthorizationService) Checker(ctx context.Context, projectID string) (_ *RelationChecker, err error) {
	ctx, end := startSpan(ctx, "AuthorizationService.Checker")
	defer end(&err)

	model, _, err := s.LiveModel(ctx, projectID)
	if err != nil || model == nil {
		return nil, err
	}
	return &RelationChecker{checker: appmodel.Checker{Model: model, Store: relationStore{stmts: s.db.Statements()}, ProjectID: projectID}}, nil
}

// DecisionChecker is [AuthorizationService.Checker] for decision rules.
func (s *AuthorizationService) DecisionChecker(ctx context.Context, projectID string) (_ RelationAllower, err error) {
	ctx, end := startSpan(ctx, "AuthorizationService.DecisionChecker")
	defer end(&err)

	checker, err := s.Checker(ctx, projectID)
	if err != nil || checker == nil {
		return nil, err
	}
	return checker, nil
}

// RelationChecker checks relations of one project against one model.
type RelationChecker struct {
	checker appmodel.Checker
}

// Check reports whether subject holds relation on object. A relation or
// object type the model does not declare is rln.invalid; a check that reads
// too much is rln.too_complex.
func (c *RelationChecker) Check(ctx context.Context, subject appmodel.Subject, relation string, object appmodel.Ref) (bool, error) {
	if err := c.checker.Model.CheckQuestion(subject, relation, object); err != nil {
		return false, relationInvalid(err.Error())
	}
	allowed, err := c.checker.Check(ctx, subject, relation, object)
	if errors.Is(err, appmodel.ErrTooComplex) {
		return false, domain.ErrRelationCheckTooComplex().WithParent(err)
	}
	if err != nil {
		return false, mapStorageError(err)
	}
	return allowed, nil
}

// Allowed answers allowed() in a decision rule: as [RelationChecker.Check],
// but a question that does not fit the model, or reads too much, wraps
// [policy.ErrDecisionRelation], since the rule, not the caller, asked it.
func (c *RelationChecker) Allowed(ctx context.Context, subject appmodel.Subject, relation string, object appmodel.Ref) (bool, error) {
	if err := c.checker.Model.CheckQuestion(subject, relation, object); err != nil {
		return false, fmt.Errorf("%w: %v", policy.ErrDecisionRelation, err)
	}
	allowed, err := c.checker.Check(ctx, subject, relation, object)
	if errors.Is(err, appmodel.ErrTooComplex) {
		return false, fmt.Errorf("%w: %v", policy.ErrDecisionRelation, err)
	}
	if err != nil {
		return false, mapStorageError(err)
	}
	return allowed, nil
}

// relationStore reads stored relations for [appmodel.Checker].
type relationStore struct {
	stmts AllStatements
}

func (r relationStore) HasRelation(ctx context.Context, projectID string, object appmodel.Ref, relation string, subject appmodel.Subject) (bool, error) {
	return r.stmts.HasRelation(ctx, domain.RelationTuple{
		ProjectID: projectID, ObjectType: object.Type, ObjectID: object.ID, Relation: relation,
		SubjectType: subject.Type, SubjectID: subject.ID, SubjectRelation: subject.Relation,
	})
}

func (r relationStore) HasTeamRelation(ctx context.Context, projectID string, object appmodel.Ref, relation, userID string) (bool, error) {
	return r.stmts.HasTeamRelation(ctx, projectID, object.Type, object.ID, relation, userID)
}

func (r relationStore) IsTeamMember(ctx context.Context, projectID, teamID, userID string) (bool, error) {
	return r.stmts.IsActiveTeamMember(ctx, projectID, teamID, userID)
}

func (r relationStore) Related(ctx context.Context, projectID string, object appmodel.Ref, relation, targetType string, limit int) ([]string, error) {
	return r.stmts.RelatedObjects(ctx, projectID, object.Type, object.ID, relation, targetType, limit)
}

// authenticateClient authenticates a client of the project as decisions
// do: only a refusal reads as a bad credential.
func authenticateClient(ctx context.Context, clients DecisionClientAuthenticator, projectID, clientID, secret string) error {
	if clientID == "" || secret == "" {
		return domain.ErrDecisionClientUnauthorized()
	}
	err := clients.AuthenticateDecisionClient(ctx, projectID, clientID, secret)
	if err == nil {
		return nil
	}
	if domain.IsServerFault(err) || errors.Is(err, domain.ErrUnavailable()) {
		return err
	}
	return domain.ErrDecisionClientUnauthorized().WithParent(err)
}

// authorizationModelCache keeps compiled models by revision: a revision
// never changes, so it compiles once.
type authorizationModelCache struct {
	mu     sync.Mutex
	models map[string]*appmodel.Model
}

// maxCachedAuthorizationModels bounds the cache; it is emptied when full.
const maxCachedAuthorizationModels = 256

// releaseModel is the model release pins, compiled; nil when it pins none.
func (c *authorizationModelCache) releaseModel(ctx context.Context, stmts AllStatements, release *domain.Release) (*appmodel.Model, *domain.AuthorizationModel, error) {
	if release == nil {
		return nil, nil, nil
	}
	var revisionID string
	for _, pointer := range release.Pointers {
		if pointer.Kind == domain.ReleasePointerKindAuthorization {
			revisionID = pointer.RevisionID
		}
	}
	if revisionID == "" {
		return nil, nil, nil
	}
	revision, err := stmts.GetAuthorizationModel(ctx, release.ProjectID, revisionID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil, domain.ErrInternal(err).WithMessage("the live authorization model revision is missing")
		}
		return nil, nil, mapStorageError(err)
	}
	model, err := c.compile(revision)
	if err != nil {
		return nil, nil, err
	}
	return model, revision, nil
}

func (c *authorizationModelCache) compile(revision *domain.AuthorizationModel) (*appmodel.Model, error) {
	c.mu.Lock()
	model, ok := c.models[revision.ID]
	c.mu.Unlock()
	if ok {
		return model, nil
	}
	model, err := appmodel.Compile(revision.Model)
	if err != nil {
		// applyLoginConfig refuses a model that does not compile, so this is
		// a revision written before a check: the server cannot answer.
		return nil, domain.ErrInternal(err).WithMessage("the live authorization model does not compile")
	}
	c.mu.Lock()
	if c.models == nil || len(c.models) >= maxCachedAuthorizationModels {
		c.models = make(map[string]*appmodel.Model)
	}
	c.models[revision.ID] = model
	c.mu.Unlock()
	return model, nil
}

// CreateAuthorizationModelInput is the `authorization` resource of a login
// config.
type CreateAuthorizationModelInput struct {
	Model string
}

// prepareAuthorizationModel checks a model before anything is stored.
func prepareAuthorizationModel(input CreateAuthorizationModelInput) error {
	_, err := appmodel.Compile(input.Model)
	if refusals, ok := errors.AsType[appmodel.Refusals](err); ok {
		details := domain.AuthorizationModelInvalidDetails{Refusals: make([]domain.AuthorizationModelRefusal, len(refusals))}
		for i, refusal := range refusals {
			details.Refusals[i] = domain.AuthorizationModelRefusal(refusal)
		}
		return domain.ErrAuthorizationModelInvalid(details)
	}
	if err != nil {
		return domain.ErrInternal(err)
	}
	return nil
}

// resolveOrCreateAuthorizationModel reuses the newest revision with the same
// text, or stores a new one.
func resolveOrCreateAuthorizationModel(ctx context.Context, stmts AllStatements, projectID, model string) (*domain.AuthorizationModel, error) {
	found, err := stmts.FindAuthorizationModel(ctx, projectID, model)
	if err == nil {
		return found, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return nil, err
	}
	revision := &domain.AuthorizationModel{ProjectID: projectID, Model: model}
	if err := stmts.CreateAuthorizationModel(ctx, revision); err != nil {
		return nil, err
	}
	return revision, nil
}

// authorizationModelChange checks a login config change against the stored
// relations: a type or relation the change removes while relations use it
// is azm.in_use, with the counts.
func authorizationModelChange(ctx context.Context, stmts AllStatements, projectID string, current, next *appmodel.Model) error {
	types, relations := current.Removed(next)
	var inUse []domain.AuthorizationModelInUse
	for _, typeName := range types {
		n, err := stmts.CountRelationsUsingType(ctx, projectID, typeName)
		if err != nil {
			return mapStorageError(err)
		}
		if n > 0 {
			inUse = append(inUse, domain.AuthorizationModelInUse{Type: typeName, Relations: n})
		}
	}
	for _, removed := range relations {
		n, err := stmts.CountRelationsUsingRelation(ctx, projectID, removed[0], removed[1])
		if err != nil {
			return mapStorageError(err)
		}
		if n > 0 {
			inUse = append(inUse, domain.AuthorizationModelInUse{Type: removed[0], Relation: removed[1], Relations: n})
		}
	}
	if len(inUse) > 0 {
		return domain.ErrAuthorizationModelInUse(domain.AuthorizationModelInUseDetails{InUse: inUse})
	}
	return nil
}

// relationInvalid is rln.invalid with its reason.
func relationInvalid(reason string) error {
	return domain.ErrRelationInvalid(domain.RelationInvalidDetails{Reason: reason})
}

// relationInvalidAt is rln.invalid for the write or delete at index.
func relationInvalidAt(index int, reason string) error {
	return domain.ErrRelationInvalid(domain.RelationInvalidDetails{Reason: reason, Index: &index})
}
