# web

An Echo application with a sign-in, a signed-in page, a logout, an admin page that needs the role `admin`, an API that takes bearer tokens with the scope `todos:read`, an upload route with a body limit of 1 KiB, and an answer of its own for each refusal.

The Echo connector does not support MCP. The MCP example is in [../../../examples/mcp](../../../examples/mcp).

You need Go 1.27, Docker and `make`. The ports 3000 and 8080 must be free.

## Run it with the mock

```sh
make serve
```

It starts the mock login server in `compose.yaml` and the app. Open http://localhost:3000. Type a name such as `ada` on the mock's login page and leave the second field empty. The page says `Hello ada`. Select "Log out" to end the session. Press Ctrl+C to stop the app and the mock.

The mock is in `mock.json`, which this folder owns. Its tokens carry the audience `http://localhost:3000/api`, so the API route accepts them. The mock gives its users no role, so `/admin` answers 403 for every signed-in user.

## Call the API

While `make serve` runs, get a token from the mock in another terminal and call the API:

```sh
TOKEN=$(curl -s -X POST http://localhost:8080/zitadel/token \
  -d "grant_type=client_credentials&client_id=web-example&client_secret=demo-secret" \
  | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')
curl -i http://localhost:3000/api/todos
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3000/api/todos
curl -i -X POST -H "Authorization: Bearer $TOKEN" --data-binary @<(head -c 2048 /dev/zero) http://localhost:3000/api/upload
```

The first call gets 401 with a challenge, the second gets 200 with the todos, and the third gets 413 with the app's own JSON, because the body is larger than 1 KiB.

## Use your own Zitadel

Copy `.env.example` to `.env` and set the values. Its redirect URI is `http://localhost:3000/auth/callback`, and its post-logout URI is `http://localhost:3000/auth/logout/callback`. Then start the app without the mock:

```sh
set -a; . ./.env; set +a
GOWORK=off go run .
```

The app expects an access token whose audience is `http://localhost:3000/api`. A real Zitadel puts the ID of your project or the client ID into `aud`, so change `apiAddress` in `main.go` to the audience your tokens carry. Give the role `admin` to a user in the project to open `/admin`.

## What to read

`main.go` holds the whole application. `run` builds the auth object, registers the library, and lists the routes with their guards. `refused` is the app's own answer to each refusal. The README of the module, [../../README.md](../../README.md), explains each part.
