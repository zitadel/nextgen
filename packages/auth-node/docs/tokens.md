# Tokens

## A token for a job

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { authorizedFetch } from "@zitadel/auth/token";

const source = auth.tokens.service({
  resource: ZitadelResourceUrl.from("https://orders.example.com"),
});
const api = authorizedFetch(source, { origins: ["https://orders.example.com"] });
await api("https://orders.example.com/orders");
```

The source caches the token and renews it before it expires. The token goes only to the listed origins. A request to another origin is sent without it.

## A service account with a key file

```ts
import type { ZitadelAuth } from "@zitadel/auth";

declare const auth: ZitadelAuth;
import { ZitadelKeyFileSigner } from "@zitadel/auth/node";
import { ZitadelScope } from "@zitadel/auth/identifier";

const signer = await ZitadelKeyFileSigner.open("key.json");
const source = auth.tokens.assertion(signer.subject, signer, {
  scopes: [ZitadelScope.from("openid")],
});
console.log((await source.token()).reveal().length);
```

## A token for one more API

A login asks for `openid` and `offline_access`, which gives a refresh token. If you set `scopes` in the configuration, your list replaces `offline_access`, so name it there to keep the refresh token.

`auth.tokens.accessTokenFor(session, resource)` returns a session that also holds a token for the resource (RFC 8707). Save that session. ZITADEL v4 ignores the resource. The resource must be one of `resources` of the login, or the call fails with `config_invalid`. On v4, name its project in `projects`. A new token without the resource, or on v4 without the project, fails with `token_invalid`. Without a project on v4, the token must name the resource. The error is then a `ZitadelResourceTokenError`: save its `session`, because the server rotated the refresh token.

ZITADEL v5 grants each API with a login of its own. For a resource without a grant, the call fails with `login_required`. Send the browser to its `loginUrl`, which is `/auth/login?resource=…`. ZITADEL does not support this yet. Support is coming in a future release.

## Revoke a token

`auth.tokens.revoke(token)` cancels an access or refresh token (RFC 7009). The token sources give it no more, and the service token is removed from the cache.
