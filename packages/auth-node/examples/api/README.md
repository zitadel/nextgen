# api example

An API that accepts tokens of ZITADEL.

Copy `.env.example` to `.env` and fill in the values. Then run `npm install` and `npm start`.

## Try it without a ZITADEL server

The package is not on npm yet. Run `pnpm build && pnpm pack` in `packages/auth-node`, then run `npm install ../../zitadel-auth-*.tgz` in this folder.

Run `node src/fake-login.ts` in a second terminal and keep it open. Copy the two printed variables to `.env`, then run `npm start`.

Set `ZITADEL_CLIENT_SECRET` to any text and `ZITADEL_AUDIENCE` to the printed client ID. Then send the printed token: `curl -H "authorization: Bearer TOKEN" http://localhost:3000/`.
