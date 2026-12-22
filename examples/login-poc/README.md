# Login proof of concept

Two small shops that draw their own login and keep their users and sessions in Zitadel: [`go`](go) is server-rendered with the standard library, [`next`](next) uses Next.js. Neither uses a Zitadel component or a stored login flow. **This is a proof of concept, not a supported example.**

Each shop's server calls Zitadel. The browser only shows the pages, the passkey prompt and the captcha widget.

| Call | What it does |
| --- | --- |
| `createSignUp` (`POST /projects/{project_id}/sign_ups`) | Creates the account and signs the person in |
| `createSignIn` (`POST /projects/{project_id}/sign_ins`) | Signs in with a password, or answers what the page can offer |
| `verifySignIn` (`POST /projects/{project_id}/sign_ins/{attempt_id}/verify`) | Sends the browser's passkey answer |

Every answer has the same shape: `state` says whether the person is signed in, `allowed` lists the methods the project offers, and `missing` lists what this person still has to prove. The pages draw what the answer says, so requiring a second factor needs no change in the shops.

The helper an SDK would ship is one file per language: [`go/zitadel/zitadel.go`](go/zitadel/zitadel.go) and [`next/lib/zitadel.ts`](next/lib/zitadel.ts).

## Run it

1. Start a Zitadel server built from this branch and create a project with the CLI built from this branch.
2. Allow the origins `http://localhost:3000` (Go) and `http://localhost:3001` (Next.js) in the project.
3. Set the sign-up policy in `.zitadel/policies/sign_up.json`:

   ```json
   { "policy": "sign_up", "config": { "open": true, "challenge": "turnstile" } }
   ```

4. Set the project's secret variable `TURNSTILE_SECRET_KEY` to the secret key of your Cloudflare Turnstile widget, then deploy.
5. Export `ZITADEL_URL`, `ZITADEL_PROJECT_ID`, `ZITADEL_PROJECT_SECRET` and `TURNSTILE_SITE_KEY`, then start a shop:

   ```sh
   cd go && GOWORK=off go run .
   cd next && APP_ORIGIN=http://localhost:3001 pnpm dev
   ```

## What is missing

- Nothing limits how often one account's password can be tried.
- `zitadel_pow`, the default sign-up challenge, cannot be checked by `createSignUp` yet, so a project has to choose `turnstile`. The stored login flow, in turn, cannot show `turnstile`.
- Sign-up needs a password. Sign-in through a provider, email verification, password reset and consent have no call yet.
- A project that requires a second factor still has to carry a stored flow with a passkey step, although the shops never use it.
- A sign-up with a taken email says so.
