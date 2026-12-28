# Errors

Each failure is a `ZitadelAuthError` with a stable `code`, `httpStatus` and `temporary`. The message holds no secret and not the text of the server. A temporary error means that the same call can work later. Guards answer it with 503 and `retry-after: 5`, or 429 for `proof_limit_reached`. `ZitadelProblem` writes an RFC 9457 answer.

```swift
do {
    try await auth.ready()
} catch let error as ZitadelAuthError where error.code == .serverUnavailable {
    print("Try again later")
}
```

| Code | Meaning |
| --- | --- |
| `assurance_required` | The login is not strong or recent enough |
| `callback_invalid` | The answer of the login does not match the attempt |
| `config_invalid` | A setting is missing or wrong. `field` names it. An issuer that differs from the server's metadata, such as one with a trailing slash, is `config_invalid` with field `issuer` |
| `credential_failed` | The application cannot prove who it is |
| `issuer_mismatch` | The login answer names another issuer |
| `issuer_not_allowed` | The issuer is not in the allowed list |
| `login_refused` | The login did not succeed |
| `login_required` | The user must log in |
| `permission_missing` | The caller lacks a role, scope, or action |
| `proof_invalid` | The request proof is wrong or missing |
| `proof_limit_reached` | One user and client sent too many proofs. The answer is 429. It is temporary |
| `proof_repeated` | A proof came twice |
| `renewal_refused` | The server did not renew the session |
| `server_refused` | The server refused a request |
| `server_unavailable` | The server does not answer. It is temporary |
| `session_too_large` | The session does not fit into cookies |
| `store_unavailable` | A store or cache fails |
| `token_expired` | The token is too old |
| `token_invalid` | The token is wrong |
| `try_again` | Another process is busy with the same work |
| `webhook_invalid` | The webhook call is wrong, old, or repeated |

The codes and statuses are those that the error tests in `Tests/ZitadelAuthTests/Failure/FailureTests.swift` check. `ZitadelServices(observer:)` receives an event for each step that you can record; `ZitadelAttributes` holds the span and attribute names of the other libraries.
