---
"@zitadel/server": minor
---

An API's backend can now ask whether an action may run: `POST /decisions` with HTTP Basic as one of the API's clients, the access token it received, the action and its context. Zitadel verifies the token, applies the action's rules, and answers allow, deny or ask. `GET /decisions/{decision_id}` reads a decision, and `POST /decisions/{decision_id}/outcome` reports whether the action succeeded or failed. An allowed decision with no outcome is recorded as unknown when it expires. Every decision and outcome is an event in the new `authz` category.
