---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
---

A project's OAuth server now issues tokens only for the APIs its login config declares: a `resource` no API declares answers `invalid_target`, a scope the API does not define `invalid_scope`, and a client the API is not open to `invalid_target`. A token for an API lives as long as its `access_token_lifetime`. A project that declares an API with `third_party: true` admits MCP clients by their client ID metadata document, and the consent step carries the API's `resource_name` and each scope's `description`, which the consent screen shows when no locale text names the scope.
