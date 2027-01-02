# Symfony web example

A Symfony application with a PKCE login, a protected page and logout. It uses `zitadel/auth-symfony`, which gives the routes `/auth/login`, `/auth/callback` and `/auth/logout`.

The files that connect the library are `config/packages/zitadel.yaml`, `config/packages/security.yaml` and `config/routes.yaml`.

## Run

You need Docker, PHP 8.5 and Composer. Run this command in this folder:

```sh
make serve
```

It installs the packages, starts the mock login server on port 8080 and the application on port 3000. Open http://localhost:3000, select "Log in" and type any user name. Press Ctrl+C to stop both.

To use ZITADEL, create an application of the type web with PKCE. Register `http://localhost:3000/auth/callback` as a redirect address and `http://localhost:3000/auth/logout/callback` as a post logout redirect address. Copy `.env.example` to `.env`, set each value, and start the server:

```sh
composer install
php -S localhost:3000 -t public public/index.php
```

`ZITADEL_SECRET` has at least 32 characters. The two session times are seconds. For a public application, delete the line `client_secret` in `config/packages/zitadel.yaml`.
