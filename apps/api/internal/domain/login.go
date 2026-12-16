package domain

import "time"

// PrefixLogin is the error code prefix of a Login.
const PrefixLogin ResourcePrefix = "logins"

// Login is a named set of a project's primary origins and the flow
// definitions it serves. A project in the pinned_logins integrity mode serves
// an origin through the Login that lists it.
type Login struct {
	ProjectID string
	Slug      string
	// Origins are sorted, and an origin belongs to at most one Login.
	Origins []string
	// Flows are the names of the flow definitions the Login serves, sorted.
	Flows     []string
	CreatedAt time.Time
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
	return newError(PrefixLogin.ErrorCodePrefix("origin_not_served"), "no Login serves this origin", map[string]string{"origin": origin}, nil)
}

// ErrLoginVersionNotFound reports that a version is not one the Login served.
func ErrLoginVersionNotFound() Error {
	return newError(PrefixLogin.ErrorCodePrefix("version_not_found"), "the Login never served this version", nil, nil)
}
