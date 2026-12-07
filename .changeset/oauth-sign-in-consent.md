---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
"@zitadel/config": minor
---

A sign-in now answers an OAuth authorization request: [`createFlow`](https://preview.zitadel.com/docs/reference/api/flows/createFlow) with `auth_request_id` ends in a redirect to the client with its code, and asks the person for consent first when the client is not the project's own. `<zitadel-login>` reads the request from the page's `auth_request` parameter and renders the consent step with the new `<zl-consent>` atom, which the built-in and the ejectable templates place; a template that leaves it out gets it back before its first button. The person chooses which scopes to grant: reading starts ticked, every change and delete takes a deliberate tick, and the client gets a token for the chosen scopes only. The scopes are in a section per access (view, create and change, delete), each closed to one line: a checkbox that grants all of it, how many of its scopes are granted, and a button that opens them. A login UI of your own names the grant in the `accept` submission's `fields.scopes`; when the request asks for an API's scopes, an accept that grants none of them, or leaves `fields.scopes` out, is refused with `400 flow.consent_scopes_invalid`. Word your API's scopes in your app's `locales` (`consent.scope.<scope>`).

**Breaking:** a flow definition can no longer name a step `consent` or `account_choice`: the server inserts those steps itself, and the server, the meta-schema and the config validator refuse a definition that uses either name, so rename the step. `createFlow` now refuses an `auth_request_id` unless the browser holds the cookie the authorization endpoint set for that request and sends the request from the issuer's origin; it answers `400` with the new error code `flow.auth_request_invalid`.
