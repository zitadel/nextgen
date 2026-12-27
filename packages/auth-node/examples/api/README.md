# api example

An API that accepts tokens of ZITADEL.

Copy `.env.example` to `.env` and fill in the values. Then run `pnpm install` and `pnpm turbo run build --filter=@zitadel/auth` in the repository, and `pnpm start` in this folder.

## Try it without a ZITADEL server

Run `node src/fake-login.ts` in a second terminal and keep it open. Copy the two printed variables to `.env`, then run `pnpm start`.

Set `ZITADEL_CLIENT_SECRET` to any text and `ZITADEL_AUDIENCE` to the printed client ID. Then send the printed token: `curl -H "authorization: Bearer TOKEN" http://localhost:3000/`.
