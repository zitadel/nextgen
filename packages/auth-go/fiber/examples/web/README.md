# web

A Fiber application with a login, a protected page and a logout.

You need Go 1.27, Docker and `make`. The ports 3000 and 8080 must be free.

```sh
make serve
```

It starts the mock login server and the app. Open http://localhost:3000. Type a user name such as `ada` on the login page of the mock, and leave the second field empty. The page says `Hello ada`. Select "Log out" to end the session. Press Ctrl+C to stop the app and the mock.

To use your own Zitadel application, copy `.env.example` to `.env` and set the values. Its redirect URI is `http://localhost:3000/auth/callback`, and its post-logout URI is `http://localhost:3000/auth/logout/callback`. Then run these commands:

```sh
set -a; . ./.env; set +a
GOWORK=off go run .
```
