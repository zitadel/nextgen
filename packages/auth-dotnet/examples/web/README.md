# Web example

A web application with login, a profile page, an admin page and logout.

## ZITADEL

Create an application of the type web with the authorization code grant and PKCE. Register `http://localhost:3000/auth/callback` as a redirect address and `http://localhost:3000/auth/logout/callback` as a post logout redirect address. For the admin page, give your user the role `admin` in the project and assert the roles on authentication.

## Run

Copy `.env.example` to `.env` and fill it in. `ZITADEL_SECRET` is at least 32 random characters, for example from `openssl rand -hex 32`. For a public application, delete the line `ZITADEL_CLIENT_SECRET`: an empty secret is refused.

```sh
set -a && . ./.env && set +a
dotnet run
```

Open `http://localhost:3000`.

## Quick start

Run `make serve` in this folder. It starts the mock login server and the application on <http://localhost:3000>. You do not need a `.env` file for this.
