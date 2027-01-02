# Try the Node library

You need Node 24, pnpm and Docker. There are four programs: a web app (port 3000), an API (port 3001), an MCP server (port 3002) and a web app with the hosted login (port 3000). This page covers the web app and the API, and each program has its own page, linked below.

| Program | Start it | Page |
| --- | --- | --- |
| Web app with login, port 3000 | `make serve`, with the mock login server that the Makefile starts | [web](web/README.md) |
| API that accepts tokens, port 3001 | `pnpm start`, with the mock login server of this page | [api](api/README.md) |
| MCP server, port 3002 | `make serve`, with your own ZITADEL server | [mcp](mcp/README.md) |
| Web app with the hosted login, port 3000 | `make serve`, with your own ZITADEL server | [hosted](hosted/README.md) |

## Start the mock login server

Run this command in this folder, for the API. The mock takes port 8080, so stop it before `make serve` in the web program:

```sh
docker run --rm -d --name zitadel-mock -p 127.0.0.1:8080:8080 \
  -e JSON_CONFIG_PATH=/config.json \
  -v "$PWD/web/mock.json:/config.json:ro" \
  ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5
```

## Write the configuration

Make a file `.env` in the folder of the API with these lines. The values are test values for the mock server.

```sh
ZITADEL_ISSUER=http://localhost:8080/zitadel
API_AUDIENCE=web-example
```

The mock signs its tokens for the client `web-example`, so the API takes that value as its audience. Do not commit `.env`.

### A real Zitadel

Put the values of your application into the same names, and set these things in Zitadel. Zitadel v4 needs the dialect `ZitadelV4Dialect` from `@zitadel/auth/dialect` in the options of `new ZitadelAuth(...)`, which the programs of this folder do not set; these programs were not run against Zitadel v4.

- The application is a web application with the grant types "authorization code" and "refresh token".
- Its redirect URI is `http://localhost:3000/auth/callback`, and its post-logout URI is `http://localhost:3000/auth/logout/callback`. For `http` addresses, turn on the development mode of the application.
- Its access token type is JWT, and "user roles in the access token" is on.
- The project has the role `admin`, and your user has a grant with that role. Without the role, the API refuses you.
- `API_AUDIENCE` is the ID of the project.

## Run the programs

Build the library once from the repository root, with `pnpm install` and `pnpm turbo run build --filter=@zitadel/auth`. Then start each program in its own terminal. For the API, in its folder:

```sh
pnpm start
```

For the web app, in its folder, run `make serve`, as [the web page](web/README.md) describes.

## Get a token and call the API

The mock gives a token with the client credentials grant, as [the web page](web/README.md) shows. Put it into a variable:

```sh
TOKEN=paste-the-token-here
```

Then call the API:

```sh
curl -i http://localhost:3001/orders                                      # 401
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:3001/orders    # Orders of ada
```

## Stop

Press Ctrl+C in each terminal, then run `docker stop zitadel-mock`.
