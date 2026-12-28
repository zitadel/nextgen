# Errors

Every error is a `ZitadelAuthException` with a `Code`, `Temporary` and `HttpStatus`. Messages never hold secrets.

| Code | Status | Temporary | Meaning |
| --- | --- | --- | --- |
| `assurance_required` | 401 | no | The login is too weak or too old for the rule (RFC 9470). The rule needs mfa, an acr value, or a login that is newer than maxAgeSeconds. For mfa, the acr of the login must be one of mfaAcrValues, or the amr claim must contain mfa (RFC 8176) |
| `callback_invalid` | 400 | no | The login answer does not match a login attempt: unknown or used state, an attempt older than 10 minutes, or no code |
| `config_invalid` | 500 | no | A setting or a part is wrong or missing, or a question about an object has no decider. field names the value |
| `credential_failed` | 503 | yes | A signer or a key service of the application failed, so the library cannot prove the identity of the application |
| `issuer_mismatch` | 400 | no | The metadata or the login answer names another issuer (RFC 9207) |
| `issuer_not_allowed` | 500 | no | An MCP server names a login server that the application does not accept |
| `login_refused` | 403 | no | ZITADEL refused the login, such as with access_denied or invalid_scope, or the login hook refused it |
| `login_required` | 401 | no | There is no session, or it ended. loginUrl starts a new login |
| `permission_missing` | 403 | no | The caller lacks a scope, a role or a team, the caller is of the wrong kind, or the decider said no |
| `proof_invalid` | 401 | no | A DPoP proof or an HTTP signature does not match the token or the request |
| `proof_limit_reached` | 429 | yes | One user and client sent too many proofs |
| `proof_repeated` | 401 | no | A proof or a message was already used |
| `renewal_refused` | 500 | no | ZITADEL refused the renewal of a session. ZITADEL v4 sends invalid_request for this, and the library treats it like invalid_grant |
| `server_refused` | 502 | no | The server refused a standard that the application uses, such as PAR or a client credential, or its metadata lacks a required address. The library never retries with less security |
| `server_unavailable` | 503 | yes | The server did not answer in time, the network failed, or the server answered 429 or 5xx |
| `session_too_large` | 500 | no | The sealed session is larger than a browser accepts in a cookie. The application must keep the session in a store with ZitadelStoredSession |
| `store_unavailable` | 503 | yes | The session store, the cache or the locker failed |
| `token_expired` | 401 | no | The token is no longer valid in time, also after leeway |
| `token_invalid` | 401 | no | The signature, the issuer, the audience, the kind or the algorithm of the token is wrong, or the token cannot be opened |
| `try_again` | 503 | yes | Another worker renews the same session at this moment, or the rule of FR-028 applies after a refused renewal. The same request can work a moment later |
| `webhook_invalid` | 401 | no | The signature or the time of a webhook from ZITADEL is wrong |

```csharp
try
{
    await auth.ReadyAsync();
}
catch (ZitadelAuthException error) when (error.Code == ZitadelErrorCode.ServerUnavailable)
{
    Console.WriteLine("Try again later");
}
```

Telemetry: the library writes spans and metrics to the `ActivitySource` and `Meter` named `ZitadelAttributes.SourceName`. It needs no package.
