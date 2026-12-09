---
name: zitadel-nextjs
description: >-
  Add sign-up and sign-in with Zitadel to a Next.js App Router app, end to
  end, with this MCP server's tools and @zitadel/sdk-next: the project and
  its origin, the env, the proxy, the register and login pages, a protected
  page and sign-out, and a check that it works. Use it whenever the user asks
  to add login, registration or auth to a Next.js app.
---

# Add sign-up and sign-in to a Next.js app

The sign-in runs inside the app: `<zitadel-login>` (from
`@zitadel/sdk-next`) renders each step of the project's login flow and calls
the project's flow API through the app's own origin, which the SDK's proxy
forwards to Zitadel. No redirect to another site and no OAuth client. The
project's secret stays on the app's server: the proxy adds it to the one
call that needs it, the exchange that turns a finished sign-in into a
session.

## 1. The project

1. For a new app, scaffold it first so `.env.local` has a place:
   `npx create-next-app@latest <dir> --ts --app --eslint --use-npm --yes`.
   Read the app: its Next.js major (`next` in `package.json`), whether it
   uses `src/app` or `app`, and the port it runs on (3000 unless its `dev`
   script says otherwise).
2. Find the project with `listMyProjects`, or ask the user whether to create
   one: `createProject` with `{"body": {"name": "…", "origins":
   [{"pattern": "http://localhost:3000", "kind": "primary"}]}}`, with the
   app's real port. For a project that exists, `getProject` lists its
   origins; add a missing one with `addProjectOrigin` and `{"project_id":
   "…", "body": {"pattern": "http://localhost:3000", "kind": "primary"}}`.
3. The project's sign-up and sign-in by email and password are live on that
   origin already: `getLoginConfig` shows them. The recommended password
   policy asks for 15 characters or more; tell the user, since they sign up
   next. Change any of it only if the user asks, with
   `skill://zitadel-login-config/SKILL.md`.
4. `createProject` answers `project_secret` once, and a `preview_secret`
   the app does not need. Write the project secret straight into
   `.env.local` (step 2) and nowhere else: not into a committed file, your
   reply or a log. Without it, sign-up and sign-in fail at their last step
   with a `401` from `/sessions/exchange`. For a project that exists, ask
   the user for its secret; it is shown only when the project is created.

## 2. Install and configure

```bash
npm install @zitadel/sdk-next@latest   # or pnpm add / yarn add, as the app does
```

`.env.local` (git ignores it in a Next.js app; check `.gitignore`):

```bash
ZITADEL_URL=<the Zitadel server>
ZITADEL_PROJECT_ID=<project id>
NEXT_PUBLIC_ZITADEL_PROJECT_ID=<project id>
ZITADEL_PROJECT_SECRET=<project_secret from createProject>
```

`ZITADEL_PROJECT_SECRET` never takes the `NEXT_PUBLIC_` prefix: the browser
must not see it.

The Zitadel server is the URL this MCP server is on without its
`/api/v1/mcp` path, such as `http://localhost:8080` or
`https://<region>.zitadel.cloud`. Ask the user if you cannot tell.

## 3. The proxy

Next 16: `proxy.ts` exporting `proxy`. Next 15: `middleware.ts` exporting
`middleware`. Put it beside the `app` directory (in `src/` when the app uses
`src/app`).

```ts
import { zitadelMiddleware } from "@zitadel/sdk-next/middleware";
import type { NextRequest } from "next/server";

export function proxy(req: NextRequest) {
  return zitadelMiddleware(req, {
    url: process.env.ZITADEL_URL,
    protectedRoutes: ["/account*"],
    loginPath: "/login",
  });
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|favicon.ico).*)"],
};
```

It forwards `/__nextgen/*` to Zitadel, checks the session on
`protectedRoutes`, and sends a signed-out visitor there to `loginPath` with
`?next=`.

## 4. The sign-in widget

The widget renders in the browser only. One client module serves both pages:

```tsx
// app/login/widget.tsx
"use client";
import dynamic from "next/dynamic";

const Login = dynamic(
  async () => {
    const { ZitadelLogin, configureZitadel } = await import("@zitadel/sdk-next/components");
    const project = configureZitadel({
      projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID!,
      proxyPath: "/__nextgen",
    });
    return function Widget({ purpose }: { purpose: "login" | "register" }) {
      return <ZitadelLogin project={project} purpose={purpose} postSignInUrl="/account" />;
    };
  },
  { ssr: false },
);

export function LoginWidget({ purpose }: { purpose: "login" | "register" }) {
  return <Login purpose={purpose} />;
}
```

```tsx
// app/login/page.tsx
import { LoginWidget } from "./widget";

export default function LoginPage() {
  return <main><h1>Sign in</h1><LoginWidget purpose="login" /></main>;
}
```

```tsx
// app/register/page.tsx
import { LoginWidget } from "../login/widget";

export default function RegisterPage() {
  return <main><h1>Create an account</h1><LoginWidget purpose="register" /></main>;
}
```

## 5. A protected page and sign-out

```tsx
// app/account/page.tsx
import { getAuth } from "@zitadel/sdk-next/server";
import { Suspense } from "react";
import { SignOut } from "./sign-out";

export default function AccountPage() {
  return <Suspense fallback={<p>Loading…</p>}><Account /></Suspense>;
}

async function Account() {
  const auth = await getAuth();
  if (!auth.isAuthenticated) return <p>Not signed in</p>;
  return (
    <main>
      <p>Signed in as {auth.session.display ?? auth.session.identifier}</p>
      <SignOut />
    </main>
  );
}
```

```tsx
// app/account/sign-out.tsx
"use client";
import dynamic from "next/dynamic";

export const SignOut = dynamic(
  async () => {
    const { ZitadelLogout, configureZitadel } = await import("@zitadel/sdk-next/components");
    const project = configureZitadel({
      projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID!,
      proxyPath: "/__nextgen",
    });
    return function Widget() {
      return <ZitadelLogout project={project} postSignOutUrl="/login" />;
    };
  },
  { ssr: false },
);
```

`getAuth()` reads the request, so anything that awaits it renders inside
`<Suspense>`. The widget links sign-in and sign-up to each other already;
link to `/login` from the app's own header or home page.

## 6. Check that it works

1. Build: `npx next build` must pass.
2. Start the app (`npm run dev`, or `npm start` after the build) and ask Zitadel for a sign-up through the
   app's own origin:

   ```bash
   curl -s -X POST http://localhost:3000/__nextgen/api/v1/flows \
     -H 'content-type: application/json' -H 'origin: http://localhost:3000' \
     -d '{"project_id":"<project id>","purpose":"register"}'
   ```

   It answers a flow whose step is the register step. `proj.origin_not_allowed`
   or a refused origin means step 1 missed the origin; a `404` means the
   proxy file is not where Next.js reads it.
3. Check the proxy holds the project secret: an exchange of a made-up
   token must be refused as a bad token, not as a missing credential.

   ```bash
   curl -s -X POST 'http://localhost:3000/__nextgen/api/v1/sessions/exchange?project_id=<project id>' \
     -H 'content-type: application/json' -d '{"handoff_token":"x"}'
   ```

   `sess.invalid_handoff_token` (400) is right. `auth.unauthorized` (401)
   means `ZITADEL_PROJECT_SECRET` is missing or wrong; restart the app after
   you fix `.env.local`.
4. `/account` signed out redirects to `/login?next=%2Faccount`.
5. Tell the user to open `/register`, create an account and land on
   `/account`. After they have, `aggregateEvents` with `event_type:
   ["user.created"]` and `group_by: ["day"]` shows the sign-up.
