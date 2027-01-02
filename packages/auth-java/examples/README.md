# Examples

Each example is its own Maven module with a README that says how to run it. The `web` example (port 3000) logs users in and guards a web application, an API and an MCP server. The `api` example (port 3001) checks access tokens on a REST API. The `mcp` example (port 3002) runs a to-do list as a Model Context Protocol server. The `hosted` example (port 3000) shows the hosted login, which needs a Zitadel server of the next version.

The examples use the library's default dialect, which is the Nextgen one. To read ZITADEL v4 (tested with v4.2.0), pass `ZitadelAuthOptions.builder().dialect(new ZitadelV4Dialect()).build()` to the `ZitadelAuth` constructor in the program, as the README of the `api` example shows.

Every example uses the `auth` library from `core/`, so the names of its settings come from `ZitadelAuthConfig.fromEnv`. Put the values in a `.env` file next to the example you run; `.env` is never committed. The `web` and `api` examples use the mock login server of `web/compose.yaml`, which `make serve` in the `web` folder starts.

## The mock login server

The `web` and `api` examples work with the mock login server of `web/compose.yaml`. Start it with `make serve` in the `web` folder, which also starts the web application and stops the mock when you press Ctrl+C; run the command below while it is up. Its issuer is `http://localhost:8080/zitadel`, and its client `web-example` has the secret `demo-secret`. Get a token for the API with the client credentials grant and put it into `TOKEN`:

```sh
TOKEN=$(curl -s -X POST http://localhost:8080/zitadel/token \
  -d grant_type=client_credentials -d client_id=web-example -d client_secret=demo-secret \
  | sed -n 's/.*"access_token" *: *"\([^"]*\)".*/\1/p')
```
