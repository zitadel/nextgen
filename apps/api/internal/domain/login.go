package domain

import (
	"strings"
	"time"
)

// PrefixLogin is the error code prefix of a Login.
const PrefixLogin ResourcePrefix = "logins"

// PrefixLoginVersion prefixes the id of a Login's version.
const PrefixLoginVersion ResourcePrefix = "lver"

// Login owns flow definitions and has versions. A project in the
// pinned_logins integrity mode serves an application through the Login the
// application chose.
type Login struct {
	ProjectID string
	Slug      string
	// Name is what people call the Login. Empty when none was given.
	Name      string
	CreatedAt time.Time
}

// LoginFlowName is the name a flow of a Login is stored under: no other
// Login's flow shares it.
func LoginFlowName(login, flow string) string {
	return login + "/" + flow
}

// SplitLoginFlowName returns the Login that owns a stored flow name and the
// name the Login knows the flow by. The Login is empty for a flow of none.
func SplitLoginFlowName(stored string) (login, flow string) {
	login, flow, owned := strings.Cut(stored, "/")
	if !owned {
		return "", stored
	}
	return login, flow
}

// LoginVersion is what a Login served from one update or revert on. The
// newest version of a Login is the live one.
type LoginVersion struct {
	ProjectID string
	ID        string
	Login     string
	ReleaseID string
	// DeploymentID is the deployment written with the version, for the code
	// that reads a deployment. The version does not depend on its targets.
	DeploymentID string
	CreatedAt    time.Time
}

// ApplicationLogin holds an application's live settings: the Login it chose
// and the origins that belong to it.
type ApplicationLogin struct {
	ProjectID     string
	ApplicationID string
	// Slug is the application's, read with the settings.
	Slug string
	// Login is empty when the application chose none.
	Login string
	// Origins are sorted, and an origin belongs to at most one application.
	Origins []string
}

// ErrLoginNotFound reports that the project has no Login with the slug.
func ErrLoginNotFound() Error {
	return newError(PrefixLogin.ErrorCodePrefix("not_found"), "the Login was not found", nil, nil)
}

// ErrLoginAlreadyExists reports that the project already has a Login with the slug.
func ErrLoginAlreadyExists() Error {
	return newError(PrefixLogin.ErrorCodePrefix("already_exists"), "a Login with this slug already exists", nil, nil)
}

// ErrLoginInvalid reports a Login that cannot be created as sent.
func ErrLoginInvalid() Error {
	return newError(PrefixLogin.ErrorCodePrefix("invalid"), "the Login cannot be created as sent", nil, nil)
}

// ErrLoginOriginNotServed reports that no Login serves the origin of a
// request to a project in the pinned_logins integrity mode.
func ErrLoginOriginNotServed(origin string) Error {
	return newError(PrefixLogin.ErrorCodePrefix("origin_not_served"), "no Login serves this origin or client", map[string]string{"origin": origin}, nil)
}

// ErrLoginVersionNotFound reports that a version is not one the Login served.
func ErrLoginVersionNotFound() Error {
	return newError(PrefixLogin.ErrorCodePrefix("version_not_found"), "the Login never served this version", nil, nil)
}
