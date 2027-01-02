# web

A web application that logs users in with Zitadel and guards its routes with the library. It shows sign-in, sign-out, a signed-in page, an API that takes a bearer token with a scope rule, an API with a role rule, the protected resource metadata of the API, and a page for the role `admin`. Each refusal keeps the status and the headers that the library gives, and the application answers with its own body.

## Routes

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | signed in | Without a session the browser is sent to the login page (302). |
| `/auth/login`, `/auth/callback`, `POST /auth/logout`, `/auth/backchannel-logout` | served by `auth.routes()` | Not guarded by the application. |
| `GET /api/todos` | bearer token with the scope `todos:read` | JSON `{"status": 401 or 403, "message": "..."}`. A missing or bad token gets 401 with `WWW-Authenticate`. A token without the scope gets 403 with `error="insufficient_scope"`. |
| `GET /api/admin` | bearer token with the role `admin` | The same JSON. A token without the role gets 403. |
| `GET /reports` | browser page with the role `admin` | A browser page without a session is sent to the login page (302). Any other request without a session gets 401 with a `WWW-Authenticate` header. A signed-in user without the role gets 403 as an HTML page. |
| `GET /.well-known/oauth-protected-resource/api` | public | The RFC 9728 metadata of the API. |

The audience of the API is the client ID, `web-example` in the mock. Other paths answer 404.

## Run it with the mock

Docker must run. In this folder, run `make serve`. It starts the mock login server in `compose.yaml` and then the application, and it stops both when you press Ctrl+C. The values in the `Makefile`, `run.sh` and `mock.json` are test values for the mock only.

```sh
make serve
```

The application listens on `APP_ORIGIN`, which defaults to `http://localhost:3000`, and the mock listens on `MOCK_PORT`, which defaults to 8080. When those ports are taken, set both:

```sh
make serve APP_ORIGIN=http://localhost:13000 MOCK_PORT=18080
```

Open the application at its origin and sign in. The mock shows a form, and a name such as `ada` signs the user in. The page then says `Hello ada.`.

## Get a token for the API

The mock signs tokens for the client `web-example`, with the scope `todos:read` and the role `admin`. While `make serve` runs, get a token with the client credentials grant and put it into a variable:

```sh
TOKEN=$(curl -s -X POST "http://localhost:8080/zitadel/token" \
  -d "grant_type=client_credentials&client_id=web-example&client_secret=demo-secret" \
  | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')
```

## Try the routes

With the application on port 3000:

```sh
curl -i http://localhost:3000/api/todos
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/todos
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/admin
curl -i -H "Authorization: Bearer not.a.token" http://localhost:3000/api/todos
curl -i http://localhost:3000/.well-known/oauth-protected-resource/api
```

Expected: the first call answers 401 with a JSON body and `WWW-Authenticate`. The second answers 200 with the JSON of the two to-dos. The third answers 200 with `"role": "admin"`. The fourth answers 401 with `error="invalid_token"`. The fifth answers 200 with the metadata.

For the browser pages, open `http://localhost:3000/` and sign in, then open `http://localhost:3000/reports`. Expected: the page titled `Reports` with the text `Reports for ada.`, and a signed-out request to `/` is redirected to the login page.

## Start it with ZITADEL

Copy `.env.example` to `.env` and fill in the values of your application, as the [page of the examples](../README.md) describes. `ZITADEL_REDIRECT_URL` is `http://localhost:3000/auth/callback`, `APP_ORIGIN` is `http://localhost:3000`, and `ZITADEL_SECRET` has 32 characters or more. Do not commit `.env`.

Then run `pnpm install` and `pnpm turbo run build --filter=@zitadel/auth` in the repository, and `pnpm start` in this folder.

The API audience is `ZITADEL_CLIENT_ID`, so the access token of your application must name that client ID in `aud`. The role `admin` must be granted to your user in the project. Zitadel v4 needs the dialect `ZitadelV4Dialect` from `@zitadel/auth/dialect` in the options of `new ZitadelAuth(...)`; this example does not set it and it was not run against Zitadel v4.
