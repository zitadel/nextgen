# api example

An API that accepts tokens of ZITADEL.

Copy `.env.example` to `.env` and fill in the values. Then run `pnpm install` and `pnpm turbo run build --filter=@zitadel/auth` in the repository, and `pnpm start` in this folder.

## Try it without a ZITADEL server

Run `node src/fake-login.ts` in a second terminal and keep it open. Copy the two printed variables to `.env`, then run `pnpm start`.

Set `ZITADEL_CLIENT_SECRET` to any text and `ZITADEL_AUDIENCE` to the printed client ID. Then send the printed token: `curl -H "authorization: Bearer TOKEN" http://localhost:3000/`.

## How it is secured

- `ZitadelAuth` reads the settings from the environment.
- `auth.resource` in `src/main.ts` describes this API. A token must name `ZITADEL_AUDIENCE` in its `aud` claim.
- `orders.guard()` checks the token before the handler runs. The handler answers with the caller of the token.
- The 401 answer points to the protected resource metadata. `orders.document` serves it at `/.well-known/oauth-protected-resource`, so the example answers that path too.

## Try it

With the server running:

```sh
curl -i http://localhost:3000/
```

The answer is 401, because the call has no token.

```sh
curl -i http://localhost:3000/ -H "authorization: Bearer TOKEN"
```

With a valid token, the answer is 200 and names the caller. With a wrong token, the answer is 401 with `invalid_token`.
