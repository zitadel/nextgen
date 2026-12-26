package service

import (
	"context"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/ianlancetaylor/jsonschema"

	"github.com/zitadel/nextgen/internal/domain"
)

// signInSchema is a user schema the live release pins, and the ways in it
// turns on.
type signInSchema struct {
	// name is the schema's objectType, the handle a release pins it by.
	name              string
	id                string
	document          *jsonschema.Schema
	password, passkey bool
	// providers are the slugs of the identity providers it lists.
	providers []string
}

// userSchemas are the live release's schemas that let a person sign in, by
// name. A release without one lets nobody in, whatever page asks.
func (s *signInService) userSchemas(ctx context.Context, projectID string) ([]signInSchema, error) {
	resolution := RuntimeResolutionFromContext(ctx)
	if resolution == nil || resolution.Release == nil {
		return nil, domain.ErrReleaseNotDeployed(nil)
	}
	var schemas []signInSchema
	for name, pin := range resolution.Release.Pins(domain.ReleasePointerKindSchema) {
		schema, err := s.schemas.GetJSONSchemaByID(ctx, projectID, pin.RevisionID)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read a user schema the release pins")
		}
		document, err := schema.Document()
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to parse a user schema the release pins")
		}
		enabled, err := domain.NewSchemaReader(document).AuthMethods()
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to read the sign-in methods of a user schema")
		}
		found := signInSchema{name: name, id: pin.RevisionID, document: document, password: enabled.IsEnabled("password"), passkey: enabled.IsEnabled("passkey")}
		if enabled.IsEnabled("sso") {
			found.providers = enabled.SSOProviders()
		}
		if found.password || found.passkey || len(found.providers) > 0 {
			schemas = append(schemas, found)
		}
	}
	if len(schemas) == 0 {
		return nil, domain.ErrSignInMethodNotAllowed().WithMessage("No user schema of the project enables password, passkey or a provider in x-auth-methods.")
	}
	slices.SortFunc(schemas, func(a, b signInSchema) int { return strings.Compare(a.name, b.name) })
	return schemas, nil
}

func chooseUserSchema(schemas []signInSchema, name string) (signInSchema, error) {
	if name == "" && len(schemas) == 1 {
		return schemas[0], nil
	}
	for _, schema := range schemas {
		if schema.name == name {
			return schema, nil
		}
	}
	return signInSchema{}, domain.ErrUserInvalid().WithMessage("schema must name one of the project's user schemas")
}

// signInWays are the ways in a person may use.
type signInWays struct {
	password, passkey bool
	// providers are slugs, for a person nobody knows yet.
	providers []string
	// connections are the providers of a person the sign-in knows. Nil allows
	// every one of the project.
	connections *PinnedSignIn
}

// enabledMethods are the ways in that any of the user schemas turns on.
func enabledMethods(schemas []signInSchema) (methods signInWays) {
	for _, schema := range schemas {
		methods.password = methods.password || schema.password
		methods.passkey = methods.passkey || schema.passkey
		for _, slug := range schema.providers {
			if !slices.Contains(methods.providers, slug) {
				methods.providers = append(methods.providers, slug)
			}
		}
	}
	return methods
}

// ownMethods are the ways in that the user schema of the attempt's person turns
// on: another schema of the project may allow a method theirs turned off.
func (s *signInService) ownMethods(ctx context.Context, attempt *domain.AuthAttempt) (signInWays, error) {
	stmts := s.db.Statements()
	user, err := activeUser(ctx, stmts, attempt.ProjectID, attempt.ResolvedUserID())
	if err != nil {
		return signInWays{}, domain.ErrInternal(err).WithMessage("failed to get the user who signs in")
	}
	if user == nil {
		return signInWays{}, domain.ErrSignInRefused(nil)
	}
	enabled, err := pinnedSignInMethods(ctx, stmts, attempt.ProjectID, user.SchemaURL)
	if err != nil {
		return signInWays{}, err
	}
	if enabled.Unpinned {
		// What another schema enables says nothing about the users of one that
		// was taken out of the configuration.
		return signInWays{connections: &PinnedSignIn{}}, nil
	}
	return signInWays{password: enabled.Password, passkey: enabled.Passkey, connections: &enabled}, nil
}

func (m signInWays) allowConnection(id string) bool {
	return m.connections == nil || m.connections.SSOAll || slices.Contains(m.connections.SSOConnectionIDs, id)
}

// allow reports whether every check this attempt verified is a way in the
// person may use.
func (m signInWays) allow(attempt *domain.AuthAttempt) bool {
	if _, held := attempt.FactorByType(domain.AuthCheckTypePassword); held && !m.password {
		return false
	}
	if _, held := attempt.FactorByType(domain.AuthCheckTypePasskey); held && !m.passkey {
		return false
	}
	provider, held := domain.CheckAs[*domain.AuthFactorSSO](attempt, domain.AuthCheckTypeSSO)
	return !held || m.allowConnection(provider.ConnectionID)
}

// personProven reports that a check proved the attempt's person, in this sign-in
// or in the session it continues.
func personProven(attempt *domain.AuthAttempt) bool {
	return attempt.IsCompleted() || attempt.RequirementsUnmet
}

// personKnown reports that the sign-in knows who signs in: a check proved it, or
// a provider named an account that exists.
func personKnown(attempt *domain.AuthAttempt) bool {
	return personProven(attempt) || collision(attempt) != nil
}

// provenLately reports whether the person of the session this sign-in continues
// proved who they are within the time the page allows. A sign-in without that
// limit always meets it.
func provenLately(attempt *domain.AuthAttempt) bool {
	if attempt.SignIn.MaxAge == nil {
		return true
	}
	oldest := attempt.CreatedAt.Add(-*attempt.SignIn.MaxAge)
	return slices.ContainsFunc(attempt.Checks, func(check domain.AuthCheck) bool {
		factor, ok := check.(domain.AuthFactor)
		return ok && factor.Type().IsCredential() && !factor.GetLastVerifiedAt().Before(oldest)
	})
}

// loginName is the field a password sign-in asks for. A project whose schemas
// name different identifiers gets one plain field for all of them, because the
// sign-in looks for the person in every schema.
func loginName(schemas []signInSchema) (domain.SignInField, error) {
	var found []domain.SignInField
	for _, schema := range schemas {
		if !schema.password {
			continue
		}
		field, ok, err := domain.IdentifierField(schema.document)
		if err != nil {
			return field, domain.ErrInternal(err).WithMessage("failed to read the identifier of a user schema")
		}
		if ok && !slices.ContainsFunc(found, func(f domain.SignInField) bool { return f.Name == field.Name }) {
			found = append(found, field)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return domain.SignInField{Name: "identifier", Type: domain.SignInFieldTypeText, Required: true, Autocomplete: domain.AutocompleteUsername}, nil
}

const passkeyOriginMessage = "origin: browsers run passkeys on localhost or on a domain name with HTTPS, not on an IP address and not over plain HTTP"

// passkeysRunOn reports whether browsers run passkeys on the origin. They bind
// one to a domain name, never to an IP address, and offer them only to a page
// they consider secure: one with HTTPS, or one on the local machine.
func passkeysRunOn(origin *url.URL) bool {
	if net.ParseIP(origin.Hostname()) != nil {
		return false
	}
	return origin.Scheme == "https" || domain.IsLoopbackOrigin(origin.String())
}

// actionList collects what the person can do next, without the actions the
// login page has no screen for.
type actionList struct {
	can     []domain.SignInActionType
	needed  []domain.SignInActionType
	actions []SignInAction
	// noPasskeys leaves the passkeys out, on a page where browsers run none.
	noPasskeys bool
}

func newActionList(attempt *domain.AuthAttempt) *actionList {
	return &actionList{can: attempt.SignIn.Can}
}

// on tells the list which origin the login page runs on. Every list that may
// hold a passkey needs it.
func (l *actionList) on(origin url.URL) *actionList {
	l.noPasskeys = !passkeysRunOn(&origin)
	return l
}

func isPasskeyAction(action domain.SignInActionType) bool {
	return action == domain.SignInActionPasskey || action == domain.SignInActionPasskeyRegister
}

// wants reports whether to offer an action that would take the person further.
func (l *actionList) wants(action domain.SignInActionType) bool {
	if !slices.Contains(l.needed, action) {
		l.needed = append(l.needed, action)
	}
	return slices.Contains(l.can, action) && !(l.noPasskeys && isPasskeyAction(action))
}

func (l *actionList) add(action SignInAction) { l.actions = append(l.actions, action) }

// because is [actionList.result] for a person who is known.
func (l *actionList) because(reason domain.SignInReason, attempt *domain.AuthAttempt) (*SignInResult, error) {
	result, err := l.result(attempt)
	if err != nil {
		return nil, err
	}
	result.Reason = reason
	return result, nil
}

// result is the answer with these actions. It refuses a sign-in whose page can
// show none of them, and one nobody can finish.
func (l *actionList) result(attempt *domain.AuthAttempt) (*SignInResult, error) {
	if len(l.actions) == 0 {
		if len(l.needed) == 0 {
			return nil, domain.ErrSignInMethodNotAllowed()
		}
		if l.noPasskeys && slices.ContainsFunc(l.needed, isPasskeyAction) {
			return nil, domain.ErrOriginInvalid().WithMessage(passkeyOriginMessage)
		}
		return nil, domain.ErrSignInActionNotSupported(l.needed)
	}
	return &SignInResult{ID: attempt.ID, ExpiresAt: attempt.ExpiresAt(), Actions: l.actions}, nil
}
