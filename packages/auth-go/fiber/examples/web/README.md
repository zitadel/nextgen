# web

A Fiber application that shows the whole of the connector: a sign-in, a signed-in page, a sign-out, an API that takes a bearer token with a scope, an admin page that needs a role, an upload route with a body limit, and an app-styled answer to each refusal.

The routes are these. `GET /` is the signed-in page, and a browser that is not signed in is sent to the login page. `POST /auth/logout` ends the session. `GET /admin` needs the role `admin` in the active team of the caller. `GET /api/orders` needs a bearer token with the scope `todos:read`, and the token must name the client ID in its audience. `POST /api/notes` needs the same token and accepts at most 1024 bytes. Each refused API request gets a JSON answer, and each refused page gets a short HTML answer. Both keep the `WWW-Authenticate` challenge and any cookie that the guard set.

The Model Context Protocol is not part of this connector, so this example has no MCP route. The MCP example is in [packages/auth-go/examples/mcp](../../../examples/mcp).

You need Go 1.27, Docker and `make`. Ports 3000 and 8080 must be free.

## Run it with the mock

```sh
make serve
```

The target starts the mock login server in Docker and then the app, and it stops both when you press Ctrl+C. Open http://localhost:3000. On the login page of the mock, type a user name such as `ada` and leave the second field empty. The page then says `Hello ada`. Select "Log out" to end the session.

## Run it with your own application

Copy `.env.example` to `.env` and set the values. Its redirect URI is `http://localhost:3000/auth/callback`, and its post-logout URI is `http://localhost:3000/auth/logout/callback`. Then run these commands from this folder:

```sh
set -a; . ./.env; set +a
GOWORK=off go run .
```

The app reads the names in `.env.example` and nothing else. Keep `.env` out of version control.

## What the mock does not yet give

The bearer routes and the admin page depend on claims that the shipped mock does not set. A bearer token must carry an `aud` that names the client ID, and a `sub` that names the caller. The mock's `mock.json` sets neither, so `GET /api/orders` answers 401 with `invalid_token` on the mock until `mock.json` adds an `audience` and a `sub` to its token callbacks. The admin page needs a `urn:zitadel:iam:org:project:roles` claim with `admin` in the caller's organization. I did not test the admin page through a browser sign-in against the mock, so it may refuse every caller there. With your own Zitadel application, the login must give the caller that role in the active team.

## Files

`main.go` holds the whole app. `run` builds the auth object, registers the routes and then listens on port 3000. `limited` wraps a guard with a body limit, and `refused` is the app's own answer to a refusal. `Makefile` starts the mock and the app with the test values of the mock, and `compose.yaml` and `mock.json` in [packages/auth-go/examples/web](../../../examples/web) configure the mock.
