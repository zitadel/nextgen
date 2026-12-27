# web example

A web application with login and one protected page.

Copy `.env.example` to `.env` and fill in the values. Then run `pnpm install` and `pnpm turbo run build --filter=@zitadel/auth` in the repository, and `pnpm start` in this folder.

## Try it without a ZITADEL server

Run `node src/fake-login.ts` in a second terminal and keep it open. Copy the two printed variables to `.env`, then run `pnpm start`.

Set `ZITADEL_REDIRECT_URL` to `http://localhost:3000/auth/callback`, `ZITADEL_SECRET` to 32 characters or more, `ZITADEL_SESSION_IDLE` to `3600` and `ZITADEL_SESSION_MAX` to `7200`. Set `ZITADEL_CLIENT_SECRET` to any text. Then open `http://localhost:3000/`. The page shows `Hello user-1`.
