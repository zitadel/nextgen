# Tokens

`ZitadelUserSession::access_token()` returns the token of the user. `access_token_for(resource)` returns a token for one API (RFC 8707).

The login must ask for the API with `ZitadelLoginStartOptions::new().resource(..)`, and on ZITADEL v4 also with `.project(resource, id)`. `auth.tokens().access_token_for(&session, &resource)` then returns a new session, which you save. An API that the login did not ask for gives `config_invalid`. A new token for another audience gives `token_invalid`. In that case the error has a `session` with the new refresh token, so save it too.

`auth.service_tokens(scopes, resources)` returns tokens of the application itself. Use it for a job without a user.

A secret is sent in the `Authorization` header. `ZitadelSecretCredential::in_body()` sends it in the body. `ZitadelSignedCredential` signs a short assertion and needs no secret.

`ZitadelAuthorizedClient` adds the token to requests for your API only.

A secret or a token that you serialize is written as `[redacted]`. `reveal()` returns the value.

`auth.assertion_tokens(user, signer, scopes, resources)` returns a token for a user from a signed assertion (RFC 7523).

`ZitadelServiceTokenSource::credential(credential)` uses another credential for one source. That source has no shared cache.

`ZitadelRevocation::new(client).revoke(token)` cancels an access or refresh token (RFC 7009). The service token sources of the client give it no more, and it is removed from the cache.

Your own claims of a token are read with `principal.claim::<T>(name)`, where `T` is any type that `serde` can deserialize. It returns `Ok(None)` when the token does not have the claim and an error when the claim has another shape. Only a principal reads claims this way, because a principal is made only from a token whose signature and times were checked. Every connector gives its principal: `ZitadelAxumPrincipal` and `ZitadelActixPrincipal` deref to it, and Warp, Rocket, Poem and Salvo return it from `principal()`.
