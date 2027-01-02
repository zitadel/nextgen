# Laravel web example

A Laravel application with a PKCE login, a protected page and logout. It uses `zitadel/auth-laravel`, which adds the routes `/auth/login`, `/auth/callback` and `/auth/logout`.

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

Laravel reads `.env` itself. `APP_KEY` is `base64:` followed by the output of `openssl rand -base64 32`. `ZITADEL_SECRET` has at least 32 characters. The two session times are seconds. For a public application, delete the line `ZITADEL_CLIENT_SECRET`.
