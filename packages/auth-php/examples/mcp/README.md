# MCP example

An MCP server with three tools: `whoami` needs a login, `list_todos` needs the scope `todos:read`, and `delete_todo` needs the scope `todos:delete`.

## ZITADEL

Create an application of the type API with a client secret, so that the server can ask about opaque tokens. Set `ZITADEL_PROJECT_ID` to the ID of the project, because ZITADEL v4 puts it into `aud`. The gate logs a warning for this shared audience.

## Run

```sh
composer install
cp .env.example .env
```

Fill in `.env`. `ZITADEL_RESOURCE_URL` is `http://localhost:3002/mcp`.

```sh
set -a && . ./.env && set +a
php -S localhost:3002 -t public public/index.php
```

Connect an MCP client to `http://localhost:3002/mcp`. The discovery document is at `http://localhost:3002/.well-known/oauth-protected-resource/mcp`.
