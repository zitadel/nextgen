---
"@zitadel/server": minor
"@zitadel/api": patch
---

Every response of a flow started with `auth_request_id` names the client that asks in a new `client` field: its `client_id`, its `application_id` when it belongs to an application, its name, the host of its redirect URI, the host of its metadata document for a client nobody registered, and `first_party`. A page can say what the user signs in to. The request's application now picks the flow definition by `audience.app_ids` in place of the page's `hint.app_id`, and a request whose client is gone is refused when the flow starts, with `flow.auth_request_invalid`.
