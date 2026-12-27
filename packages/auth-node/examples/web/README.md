# web example

A web application with login and one protected page.

## Start it with the mock login server

You need Docker. In this folder, run `make serve`. Then open `http://localhost:3000/`, type any name in the login form and leave the second field empty. The page shows `Hello` and the name.

The command builds the library and starts the mock server on port 8080 and the application on port 3000. Press Ctrl+C to stop both.

## Start it with ZITADEL

Copy `.env.example` to `.env` and fill in the values. `ZITADEL_REDIRECT_URL` is `http://localhost:3000/auth/callback` and `ZITADEL_SECRET` has 32 characters or more. Then run `pnpm install` and `pnpm turbo run build --filter=@zitadel/auth` in the repository, and `pnpm start` in this folder.
