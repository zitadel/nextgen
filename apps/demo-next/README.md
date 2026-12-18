# demo-next

A minimal Next.js application demonstrating [Zitadel Auth](../../packages/sdk-next) end-to-end: login, protected routes, and sign-out.

## Running locally

Use **Turborepo** from the repo root (`corepack pnpm install` first).

Build the SDK (and its transitive dependencies) once before the first run:

```bash
turbo run build --filter=@zitadel/sdk-next
```

### 1. Configure environment

Copy the example env file and adjust as needed:

```bash
cp apps/demo-next/.env.example apps/demo-next/.env.local
```

Or pass them inline when starting the dev server (step 2).

| Variable                          | Default                 | Description                                        |
| --------------------------------- | ----------------------- | -------------------------------------------------- |
| `ZITADEL_URL`                      | `http://localhost:8080` | URL of the Zitadel auth server                     |
| `NEXT_PUBLIC_ZITADEL_PROJECT_ID`  | `demo`                  | Project ID passed to `<zitadel-login project-id>`  |

### 2. Start

Two terminals:

```bash
# Terminal 1 — mock auth server on port 8080
turbo run start --filter=@zitadel/api-mock

# Terminal 2 — Next.js on port 3002
turbo run dev --filter=@zitadel/demo-next

# …or with inline env overrides, through pnpm (turbo hides unlisted variables):
# ZITADEL_URL=https://my-instance.zitadel.cloud NEXT_PUBLIC_ZITADEL_PROJECT_ID=abc123 \
#   corepack pnpm --filter @zitadel/demo-next dev
```

The mock takes another port from `PORT` the same way:
`PORT=8090 corepack pnpm --filter @zitadel/api-mock start`.

Open [http://localhost:3002/login](http://localhost:3002/login). Any email/password combination is accepted by the mock server.

### Running against the Go server

Instead of the mock, you can run against the real Go server with its default
SQLite database. This gives you persistent state, real user creation, and the
full flow engine.

#### 1. Start the server

From the repo root:

```bash
pnpm run cli -- start
```

This builds the embedded console and login UIs, then starts the Go server on
`http://localhost:8080` with SQLite at
`.zitadel/local/nextgen-data/zitadel.db`. The server is ready when you see
`Local Zitadel server is ready.`

#### 2. Create a project

```bash
curl -s -X POST http://localhost:8080/api/v1/projects \
  -H 'Content-Type: application/json' \
  -d '{"name": "demo"}' | jq .
```

The response contains the `id` and `project_secret`:

```json
{
  "id": "proj_01JXXXXXXXXXXXXXXXX",
  "project_secret": "eyJhbGci..."
}
```

#### 3. Configure `.env.local`

Update `apps/demo-next/.env.local` with the values from step 2:

```env
ZITADEL_URL=http://localhost:8080
NEXT_PUBLIC_ZITADEL_PROJECT_ID=proj_01JXXXXXXXXXXXXXXXX
```

The demo only needs the project `id` — `project_secret` authenticates
server-side project-management calls and is not read by the demo app.

#### 4. Start demo-next

```bash
turbo run dev --filter=@zitadel/demo-next
```

Open [http://localhost:3002/login](http://localhost:3002/login). Use the
register flow to create a new user — unlike the mock, credentials are
persisted across restarts.

---

**UI-only iteration** (no Next.js, no TCP mock): the Storybook workbench runs
the Lit atoms, the paired React components, and the `<zitadel-login>`
orchestrator (MSW in the browser via `msw-storybook-addon`):

```bash
turbo run dev --filter=@zitadel/storybook
# → http://localhost:6006
```

After changing the widget elements in `packages/components`, rebuild before refreshing:

```bash
turbo run build --filter=@zitadel/components
```

The demo imports the package from `dist/`, not source.

## What it shows

| Route      | Behaviour                                                                 |
| ---------- | ------------------------------------------------------------------------- |
| `/login`   | `<zitadel-login>` web component; redirects to `/admin` after sign-in. `?purpose=invite#token=…` runs the user-activation redeem flow |
| `/admin`   | Protected — middleware redirects to `/login` if no valid session exists   |

## How it works

**Middleware** (`src/proxy.ts`) uses `zitadelMiddleware` from `@zitadel/sdk-next` to proxy `/__nextgen/*` requests to the auth backend, verify the session JWT on every request, and redirect unauthenticated users away from `/admin`.

**Login page** renders the `<zitadel-login>` web component, loaded through `@zitadel/sdk-next/client`, inside a client-only dynamic import to avoid SSR.

**Admin page** calls `getAuth()` on the server to read the verified session and display the signed-in user's email, with the `<zitadel-logout>` component in the header.

**Login widget** (`src/app/login/widget.tsx`) dynamically imports `@zitadel/sdk-next/client` with `ssr: false` so custom elements register only in the browser. The app depends on `@zitadel/sdk-next` alone; the SDK owns the widget, API and design-token packages.

**Fonts and branding** — the mock server sets no font, and `<zitadel-login>` loads no typeface of its own, so the login renders in the `--zl-font-family-sans` stack (Arimo where installed, else the system font) and the page makes no request to a font CDN. Root `layout.tsx` sets `body { margin: 0; font-family: sans-serif; }`. To render a face, load it in the app (for example with `next/font`), or set branding `typography.font_url`: a `variant="page"` login links it in the document `<head>` — **not** the shadow root, because browsers ignore `@font-face` declared inside a shadow tree — and a widget leaves loading to the app.
