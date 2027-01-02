# Web example

A web application with login, a protected page, an admin page, a report page and logout. `WebApp.kt` answers the routes of the library under `/auth` and guards each page with its own guard.

| Path | Guard | Answer for a refused request |
| --- | --- | --- |
| `/` | none; it shows a link to log in, or a link to the profile for a signed-in user | Not guarded. It renews the session cookies of the user. |
| `/auth/login`, `/auth/callback`, `POST /auth/logout` | served by `auth.routes()` | Not guarded by the application. |
| `/profile` | login | A browser page load without a session is sent to the login. Any other request without a session gets 401 with `WWW-Authenticate`. |
| `/admin` | role `admin` | The same rules as the login. A signed-in user without the role gets 403. |
| `/reports` | scope `reports:read` | The same rules as the login. A signed-in user without the scope gets 403. |

A login, role or scope guard redirects only a browser page load, which is a GET or a HEAD without an `Authorization` header that accepts `text/html`. Every other request without a session gets 401 with a `WWW-Authenticate` challenge. A refusal has no body, so it is sent as its bare status with its headers, and a `StatusPages` handler of an application can see it.

The library reads Nextgen (ZITADEL v5) by default, so this example passes no dialect. For a ZITADEL v4 server, pass `ZitadelV4Dialect()` to `ZitadelAuthOptions.builder().dialect(...)` before you build the instance.

`make serve` starts a mock login server with Docker and the application on <http://localhost:3000>. The values in `run.sh` are test values that work only with the mock, and `mock.json` gives the user `ada` the role `admin` and the scope `reports:read`. To use your own ZITADEL, copy `.env.example` to `.env`, fill it in and run the class `WebAppKt` with those values.
