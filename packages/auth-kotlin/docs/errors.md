# Errors

Each failure is a `ZitadelAuthException` with a stable code. The message holds no secret.

```kotlin
try {
    auth.ready()
} catch (e: ZitadelAuthException) {
    if (e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE) {
        println("Try again later")
    }
}
```

`wire()` and `httpStatus()` of a `ZitadelErrorCode` are the same in all Zitadel auth libraries. `temporary()` says whether a retry can help, and `ZitadelAuthException.temporary()` gives the same answer for the code of an exception. `field()` names the setting of a `config_invalid` error.

| Code | Meaning |
| --- | --- |
| `assurance_required` | The login is not strong or recent enough |
| `callback_invalid` | The answer of the login does not match the attempt |
| `config_invalid` | A setting is missing or wrong. `field()` names it |
| `credential_failed` | The application cannot prove who it is |
| `issuer_mismatch` | The server names another issuer |
| `issuer_not_allowed` | The issuer is not in the allowed list |
| `login_refused` | The login did not succeed |
| `login_required` | The user must log in. `loginUrl()` can say where |
| `permission_missing` | The caller lacks a role, scope, or action |
| `proof_invalid` | The request proof is wrong or missing |
| `proof_limit_reached` | One user and client sent too many proofs. The answer is 429. It is temporary |
| `proof_repeated` | A proof came twice |
| `renewal_refused` | The server did not renew the session |
| `server_refused` | The server refused a request. `serverError()` has its OAuth error. A `consent_required` refusal keeps `consentUrl()` and `consentCause()` |
| `server_unavailable` | The server does not answer. It is temporary |
| `session_too_large` | The session does not fit into cookies |
| `store_unavailable` | A store or cache fails |
| `token_expired` | The token is too old |
| `token_invalid` | The token is wrong |
| `try_again` | Another process is busy with the same work |
| `webhook_invalid` | The webhook call is wrong, old, or repeated |

A refusal of a guard carries the same code. In Ktor, `ZitadelKtor.refusal(call)` gives that refusal with its status and code, as shown in [guards](guards.md).

## Telemetry

Give a `ZitadelTelemetry` in the `telemetry` option. The library calls its `observe` function around each operation, with the name of a span and its attributes. `ZitadelAttributes` holds the names of the spans, such as `ZitadelAttributes.SPAN_LOGIN_START`.
