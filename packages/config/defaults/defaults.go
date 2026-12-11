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

//go:embed default-password-policy.json
var defaultPasswordPolicy []byte

//go:embed default-user-create-policy.json
var defaultUserCreatePolicy []byte

//go:embed README-schemas.md
var schemasReadme []byte

//go:embed README-flows.md
var flowsReadme []byte

// DefaultHumanUserSchema returns a copy of the default human user schema template.
func DefaultHumanUserSchema() []byte {
	return append([]byte(nil), defaultHumanUserSchema...)
}

// DefaultLoginFlowDefinition returns a copy of the default login flow template.
func DefaultLoginFlowDefinition() []byte {
	return append([]byte(nil), defaultLoginFlowDefinition...)
}

// DefaultPasswordPolicy returns a copy of the recommended password policy:
// the one `project create` writes, and the platform project's.
func DefaultPasswordPolicy() []byte {
	return append([]byte(nil), defaultPasswordPolicy...)
}

// DefaultUserCreatePolicy returns a copy of the free sign-up protection every
// project starts with: the guard's own built-in challenge, written down as a
// policy (ADR 088 §5). `project create` writes it and the platform project deploys
// it; a server test keeps it equal to the guard, so deleting it loosens
// nothing.
func DefaultUserCreatePolicy() []byte {
	return append([]byte(nil), defaultUserCreatePolicy...)
}

// SchemasReadme returns the README content the CLI copies to
// `.zitadel/schemas/README.md` when it creates a project.
func SchemasReadme() []byte {
	return append([]byte(nil), schemasReadme...)
}

// FlowsReadme returns the README content the CLI copies to
// `.zitadel/flows/README.md` when it creates a project.
func FlowsReadme() []byte {
	return append([]byte(nil), flowsReadme...)
}
