---
"@zitadel/server": minor
---

Agents get tokens at a customer project's token endpoint. `client_credentials` gives a confidential client a token for one declared API in its own name. Token exchange (RFC 8693) trades a user's access token from a client of the same application for one the agent acts with: it carries `act` and a `delegation_id`, records a delegation whose parent is the subject token's, and ends with the user's session or when the delegation chain is revoked. Every access token of a user's session now carries `sid`. The metadata of a customer project lists both grants.
