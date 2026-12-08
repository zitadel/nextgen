package openapi

//go:generate corepack pnpm exec tsx ../../../scripts/generate-meta-schemas.ts
// The platform's account operations come from the project's, before anything reads the spec.
//go:generate go run ./cmd/gen_platform_paths
//go:generate go run ./cmd/gen_error_schemas
//go:generate go run ./cmd/gen_event_schemas
//go:generate go run ./cmd/gen_openapi_errors
//go:generate go tool ogen --config .ogen.yaml --target ../internal/api/generated --clean openapi/openapi-spec.yaml
//go:generate go tool ogen --config .ogen-client.yaml --target ../../../packages/go/api --package api --clean openapi/openapi-spec.yaml
//go:generate go run ./cmd/gen_docs_links ../../../packages/go/api
// Then Redocly-bundle the contract the binary embeds (error YAML must exist first).
//go:generate node ../../../scripts/bundle-openapi.mjs --api
// After the bundle: the cell router's list of the control plane's operations.
//go:generate go run ./cmd/gen_control_plane ../internal/cell/control_plane_gen.go
