---
"@zitadel/sdk-core": patch
---

`withDetail` is exported from `@zitadel/sdk-core/types`. It hands a widget event's detail to an app
callback and registers what the callback returns on the detail's `waitUntil`, which is how every
SDK's wrappers forward the `zitadel-*` events. It is plumbing rather than API, so it carries
`@internal` and stays out of the docs, but it is in the published declarations.
