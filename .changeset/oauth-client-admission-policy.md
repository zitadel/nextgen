---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/config": minor
"@zitadel/cli": minor
---

A server can name the hosts whose OAuth clients it admits without registration: set `oauth.client_document_hosts` (`NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS`), for example to `claude.ai,chatgpt.com`. A client document on any other host is never fetched, and a client whose host leaves the list is refused its next refresh. The list is the new `auth.client.admit` [policy](https://preview.zitadel.com/docs/concepts/policies), which `zitadel policy test` evaluates too.
