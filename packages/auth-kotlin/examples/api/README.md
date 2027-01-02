# API example

An API that accepts access tokens of ZITADEL: `/orders` needs the scope `orders:read`, and `/admin/orders` also needs the role `admin`.

## ZITADEL

Create an application of the type API with a client secret. ZITADEL v4 access tokens are opaque by default, so the API asks ZITADEL about each token and needs that secret. Set `ZITADEL_PROJECT_ID` to the ID of the project, because ZITADEL v4 puts it into `aud`. The example passes `ZitadelV4Dialect()` to `ZitadelAuthOptions`. The library reads Nextgen (ZITADEL v5) by default, so a ZITADEL v5 server needs no dialect.

## Run

Copy `.env.example` to `.env` and fill it in. `ZITADEL_RESOURCE_URL` is `http://localhost:3000`. Then run:

```sh
make serve
```

## How it is secured

`Api.kt` builds its resources with `auth.resource(address, options)`, and `ZitadelGuardPlugin` puts the guard of each resource in front of its route.

- The resource checks the access token: signature or introspection, expiry and audience (`ZITADEL_PROJECT_ID`).
- It requires the scope `orders:read`, and accepts users and services.
- `/admin/orders` also requires the role `admin`.
- `/.well-known/oauth-protected-resource` tells a client where to log in (RFC 9728).

The resource answers each refusal with its status and an RFC 9457 problem body (`application/problem+json`), because `problemDetails` is on. A resource guard only refuses and never redirects, so a browser gets the same answer as any other client. A refusal without the problem body is sent as its bare status with its headers, so a `StatusPages` handler of the application can see it.

## Try it

The discovery document returns 200:

```sh
curl -i "http://localhost:3000/.well-known/oauth-protected-resource"
```

A call without a token returns 401:

```sh
curl -i "http://localhost:3000/orders"
```

A call with a token returns 200. A token without the scope returns 403. Set `TOKEN` to an access token of your project first:

```sh
curl -i -H "Authorization: Bearer $TOKEN" "http://localhost:3000/orders"
```
