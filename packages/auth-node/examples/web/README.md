# web example

A web application with login and one protected page.

Copy `.env.example` to `.env` and fill in the values. Then run `npm install` and `npm start`.

## Try it without a ZITADEL server

The package is not on npm yet. Run `pnpm build && pnpm pack` in `packages/auth-node`, then run `npm install ../../zitadel-auth-*.tgz` in this folder.

Run `node src/fake-login.ts` in a second terminal and keep it open. Copy the two printed variables to `.env`, then run `npm start`.

Set `ZITADEL_REDIRECT_URL` to `http://localhost:3000/auth/callback`, `ZITADEL_SECRET` to 32 characters or more, `ZITADEL_SESSION_IDLE` to `3600` and `ZITADEL_SESSION_MAX` to `7200`. Set `ZITADEL_CLIENT_SECRET` to any text. Then open `http://localhost:3000/`. The page shows `Hello user-1`.
