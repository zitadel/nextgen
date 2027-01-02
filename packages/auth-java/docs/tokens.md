# Tokens

## A token for a job

```java
ZitadelTokenSource job = auth.tokens().service();                 // client credentials
ZitadelAccessToken token = job.token();                           // cached until due
ZitadelHttpClient api = new ZitadelAuthorizedClient(job, new ZitadelJdkHttp(), "https://orders.example.com");
```

The source caches the token and renews it before it expires. A `ZitadelTokens` keeps at most 256 sources; the least recently used one is dropped and its cached token is fetched again. The client adds the token only for the listed origins. A request to another origin is sent without it.

Tokens and secrets print as redacted; `reveal()` gives the value. No call that carries a token follows a redirect.

## A service account with a key file

```java
ZitadelTokenSource robot = auth.tokens().assertion(userId, ZitadelKeyFileSigner.of(json), null, null, null);
```

## A token for one more API

A login asks for `openid` and `offline_access`, which gives a refresh token. If you set `scopes` in the configuration, your list replaces `offline_access`, so name it there to keep the refresh token.

`auth.tokens().accessTokenFor(session, resource)` returns a session that also holds a token for the resource (RFC 8707). Save that session. The resource must be one of `resources` of the login, or the call fails with `config_invalid`. ZITADEL v4 ignores the resource, so name its project in `projects`. A `ZitadelResourceTokenException` carries the session with the rotated refresh token: save it.

`service(scopes, resource, projects, credential)` asks for a token of one API. The credential is a `ZitadelSecretCredential`, a `ZitadelSignedCredential` (`private_key_jwt`) or your own `ZitadelCredential`.

## Revoke a token

`auth.tokens().revoke(token)` cancels an access or refresh token (RFC 7009). The token sources give it no more, and the service token is removed from the cache.
