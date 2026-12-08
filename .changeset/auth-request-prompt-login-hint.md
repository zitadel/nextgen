---
"@zitadel/server": minor
"@zitadel/api": patch
---

The authorization endpoint keeps what a request asks of the sign-in: its `prompt` values, its `max_age` (`prompt=login` is a `max_age` of 0) and its `login_hint`. It ignores a `prompt` value it does not know, and a `login_hint` longer than 254 bytes or with a NUL. `POST /flows` checks the `auth_request_id` before it picks a flow definition, so the request shapes the flow: `prompt=create` starts the project's registration in place of `purpose`, in the definition `flow_definition_name` names or else the one the audience picks, and signs the user in as `purpose` says when the project has no registration; `login_hint` pre-fills the identifier field. `hint.login_name` now pre-fills that field too, as it never did before, and a request's `login_hint` takes its place. `hint.login_name` is now at most 254 characters; a longer one is refused with `400`. Neither is submitted for the user. A first-party client's `prompt=consent` gets the consent step instead of `unauthorized_client`.
