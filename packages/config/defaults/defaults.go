// Package defaults embeds the versioned Zitadel config defaults shared by the CLI and server fallback path.
package defaults

import _ "embed"

// DefaultBuiltinSchemaBase is the namespace the built-in schemas are named
// under, and the server's default `schema.builtin_public_base`. It is an
// identifier, not an address: it is stamped into schema documents and stored
// rows, and nothing under it is fetched. TypeScript's twin is
// DEFAULT_BUILTIN_SCHEMA_BASE in packages/config/src/defaults.ts.
const DefaultBuiltinSchemaBase = "https://zitadel.com/schemas/v1"

// DefaultFlowSchemaURI is the canonical flow definition authoring schema URI.
const DefaultFlowSchemaURI = DefaultBuiltinSchemaBase + "/flow-definition.json"

//go:embed default-human-user.json
var defaultHumanUserSchema []byte

//go:embed default-login.json
var defaultLoginFlowDefinition []byte

//go:embed platform-login.json
var platformLoginFlowDefinition []byte

//go:embed default-password-policy.json
var defaultPasswordPolicy []byte

//go:embed default-user-create-policy.json
var defaultUserCreatePolicy []byte

// DefaultHumanUserSchema returns a copy of the default human user schema template.
func DefaultHumanUserSchema() []byte {
	return append([]byte(nil), defaultHumanUserSchema...)
}

// DefaultLoginFlowDefinition returns a copy of the default login flow template.
func DefaultLoginFlowDefinition() []byte {
	return append([]byte(nil), defaultLoginFlowDefinition...)
}

// PlatformLoginFlowDefinition returns a copy of the platform project's login
// flow: the default sign-in and sign-up without email verification or
// password recovery. The platform project has no mail provider, so a code
// would land in the dev inbox, where nobody signing up to the cloud can read
// it.
func PlatformLoginFlowDefinition() []byte {
	return append([]byte(nil), platformLoginFlowDefinition...)
}

// DefaultPasswordPolicy returns a copy of the recommended password policy:
// the one `setup` writes when given no minimum, and the platform project's.
func DefaultPasswordPolicy() []byte {
	return append([]byte(nil), defaultPasswordPolicy...)
}

// DefaultUserCreatePolicy returns a copy of the free sign-up protection every
// project starts with: the guard's own built-in challenge, written down as a
// policy (ADR 088 §5). `setup` writes it and the platform project deploys
// it; a server test keeps it equal to the guard, so deleting it loosens
// nothing.
func DefaultUserCreatePolicy() []byte {
	return append([]byte(nil), defaultUserCreatePolicy...)
}
