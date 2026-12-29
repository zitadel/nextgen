# @zitadel/sdk-core

The shared runtime contract behind the framework SDKs: JWT verification,
middleware primitives, runtime resolution, and the session types every
`@zitadel/sdk-*` package re-exports. Application code usually consumes a
framework SDK (`@zitadel/sdk-next`, `@zitadel/sdk-nuxt`, or one of the SPA
SDKs) instead of this package directly — reach for `sdk-core` when you are
building your own middleware or need the types without a framework wrapper.

## Entry points

| Import | What it carries |
| --- | --- |
| `@zitadel/sdk-core` | The middleware, JWT, and runtime-resolution exports in one namespace. The `/types` widget contract is **not** re-exported from the root — import it from `@zitadel/sdk-core/types` |
| `@zitadel/sdk-core/types` | The SPA widget contract (`ZitadelLoginStepDetail` and the other widget event/config/handler/props types the SPA SDKs re-export) |
| `@zitadel/sdk-core/jwt` | `verifyJwt`, `decodeJwt`, `isJwtShaped`, `JWKS_TTL_MS` |
| `@zitadel/sdk-core/session` | The browser's view of the session: `sessionStore()`, the shared, subscribable read of `GET /projects/{project_id}/sessions/me` that the SPA SDKs bind their hooks to, plus the `signIn()` and `signOut()` functions every SDK re-exports |
| `@zitadel/sdk-core/zitadel` | Zitadel as a person signed in to it: `createZitadel()`, `onSignup()` for [what happens when they sign up](#when-someone-signs-up), `signIn` for [your own login page](#your-own-login-page), and `audit` for [who did what](#who-did-what) |
| `@zitadel/sdk-core/middleware` | The middleware layer: `ZitadelAuthSession`, `ZitadelAuthResult`, `ZitadelMiddlewareOptions`, route matching (`matchesProtectedRoutes` for the routes that need a session, `matchesRoutes` for those to skip), response-header filtering (`filterResponseHeaders`, `HOP_BY_HOP`), session judgement (`resolveSession`, the opaque session check `checkOpaqueSessionToken`), and the session cookie per project (`sessionCookieName`, `proxySessionCookies`, `serializeSessionCookie`) |

It also exports `resolveZitadelRuntime` / `resolveZitadelRuntimeEnv` and
`ZitadelRuntimeError` for resolving the runtime environment
(`development` / `preview` / `production`).

## When someone signs up

This is for the people of Zitadel itself: those who have teams and projects, as
in its console. The users of your own app live inside one of those projects, and
can't sign up this way.

`onSignup` holds what a new person starts with. It returns a function to call
after every sign-in: it runs your code for a person who was never on a team,
once, however many tabs they have open, and does nothing for anyone else.

```ts
import { createZitadel, onSignup } from "@zitadel/sdk-core/zitadel";

const welcome = onSignup(async ({ person, zitadel }) => {
  const team = await zitadel.teams.create({ name: `${person.name}'s team` });
  const project = await zitadel.projects.create({ name: "My first project", team });
  return { team, project };
});

// After every sign-in, with the person's access token:
const zitadel = createZitadel({ url: "https://zitadel.example.com", token });
await welcome(zitadel);
```

Create the person's team first: it is what lets only one run through. In every
other tab, and for anyone who signed up before, `welcome` resolves with
`undefined` without waiting. If your code fails after the team is made, `welcome`
rejects and is not run for that person again, so let them create what is missing.

Whoever creates a team is its admin. `person.name` is never empty. The token
needs the scopes `user.read`, `team.read`, `team.write` and `project.write`.

## What sign-up asks for

`signup` changes what people are asked for when they sign up to a project, and
its password rules. The project is one of your own, whose app has users, or any
other you are an admin of. The change is live when `update` resolves: the
sign-up form shows the new field at once, and nothing has to be restarted.

```ts
import { createZitadel } from "@zitadel/sdk-core/zitadel";

const zitadel = createZitadel({ url: "https://zitadel.example.com", token });
const project = { id: "proj_123" };

await zitadel.signup.update(project, {
  ask: { company_name: { type: "string", required: true } },
  password: { minLength: 12 },
});

const { ask, password } = await zitadel.signup.get(project);
```

A field takes:

| Key | Meaning |
| --- | --- |
| `type` | `"string"`, `"number"`, `"integer"` or `"boolean"` |
| `title` | The label on the form. Left out, it is made from the name: "Company name" |
| `required` | Whether nobody can sign up without it. Left out, answering is optional |
| `enum` | The values to choose from, such as `["1-10", "11-50"]` |
| `format` | A stricter text: `"email"`, `"uri"` or `"date"` |

Only what you name changes. A field you name is replaced as a whole, and `null`
stops asking for it, also when nobody was asked: `ask: { company_name: null }`.
What people sign in with, such as `email`, can't be taken away. Fields inside an
object, such as `address.city`, change with `zitadel deploy`. `get` returns
every other field the form asks for, the ones a new project starts with
included. Answers are stored on the user under the field's name, and stay when
you stop asking. People who signed up before are not asked again.

`password` takes `minLength`, and `historyDepth`: how many of the person's last
passwords a new one can't repeat.

A refused call rejects with an error whose `code` says why, such as
`auth.permission_denied`, and leaves what is live as it was. When someone else
changes the project at the same time, `update` starts over on top of their
change, so both stay, and for the same field the later one does. After three
tries it gives up with `dep.conflict`.

`token` is an access token of an admin of the project, or the project secret. An
access token needs the scopes `deployment.read`, `schema.read` and `policy.read`,
and to change something `release.write`, `deployment.write`, and `schema.write`
for fields or `policy.write` for the password.

The project needs a first `zitadel deploy`, with one user schema. When its configuration is kept as
files in `.zitadel/`, change the files instead: the next `zitadel deploy` puts
back what they say.

## Your own login page

[`<ZitadelLogin/>`](../components) is a finished login for your app. To draw the
page yourself, call `signIn` on your server with what the person typed. It
checks the password and the project's rules, and answers with a session or with
what is still missing.

```ts
import { createZitadel } from "@zitadel/sdk-core/zitadel";

const zitadel = createZitadel({ url: "https://zitadel.example.com", token: projectSecret });
const project = { id: "proj_123" };
const origin = "https://shop.example.com"; // where your login page runs

const result = await zitadel.signIn(project, { origin, identifier: email, password });
if (result.done) {
  // result.userId says who signed in
  setSessionCookie(result.sessionToken); // HttpOnly, and Secure over https
}
```

Name the cookie `sessionCookieName({ projectId, secure })`, from
`@zitadel/sdk-core`, and the framework SDKs know who is signed in: their
middleware and `getAuth()` read it. Without one of them, see
[Sessions](https://preview.zitadel.com/docs/reference/api/sessions) for reading and
ending the session.

`done` is `false` when the project asks for more, such as a second factor. Then
`actions` lists what the person can do, and any one of them is enough. Send the
answer with the `attempt` of the last result, until `done` is `true`:

```ts
const next = await zitadel.signIn(project, { origin, attempt: result.attempt, passkey });
```

| `type` of an action | What your page does |
| --- | --- |
| `password` | Asks for the password, and for the identifier when the action has an `identifier` |
| `passkey` | Asks for a passkey: `navigator.credentials.get({ publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options) })` |
| `passkey_register` | Sets up a new passkey: `navigator.credentials.create({ publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options) })` |

`passkey` in your call is what the browser returned, as `credential.toJSON()`.
To sign in with a passkey alone, start with `signIn(project, { origin })`: the
`passkey` action has the `options`. Passkeys work on `localhost` and over HTTPS.

A refused call rejects with an error whose `code` says why. A wrong password and
an unknown person are both `sign_in.refused`, so your page can't tell strangers
who has an account. Keep `attempt` on your server or in an `HttpOnly` cookie.

Send `visitor: { ip, userAgent }` along, so that the project's events show the
person's address and browser instead of your server's.

`origin` has to be one of the project's origins: `zitadel origin add` adds one. The project secret stays on your server. The project needs a first `zitadel deploy`. For providers such as Google,
use `<ZitadelLogin/>` or the
[sign-in calls](https://preview.zitadel.com/docs/reference/api/sign-in).

## Who did what

`audit.list` says who changed what in a project and which way they came in, newest
first, and what someone tried and was refused. Sign-ins aren't in it: the project's
[events](https://preview.zitadel.com/docs/reference/api/events) hold those.

```ts
import { createZitadel } from "@zitadel/sdk-core/zitadel";

const zitadel = createZitadel({ url: "https://zitadel.example.com", token });
const project = { id: "proj_123" };

for (const entry of await zitadel.audit.list(project, { limit: 20 })) {
  // user_123 did project.updated via console
  // user_456 was refused updateProject via mcp
  console.log(entry.who, entry.denied ? "was refused" : "did", entry.action, "via", entry.via);
}
```

| Key | Meaning |
| --- | --- |
| `at` | When, as a `Date` |
| `who` | The id of the user. Left out when nobody was signed in, as with the project secret |
| `via` | `"console"`, `"cli"`, `"mcp"` for an agent, or `"api"` for any other call, this SDK's included. Left out for what Zitadel did on its own |
| `action` | What happened, such as `project.updated` ([every type](https://preview.zitadel.com/docs/reference/api/event-webhooks)). When `denied`, the operation that was tried, such as `updateProject` |
| `target` | What it happened to: `{ type: "project", id: "proj_123" }`. Left out when it is about nothing in particular |
| `denied` | `true` when the person wasn't allowed to. Then nothing changed |

What a person may do is the same whichever way they come in, and so is the error
when they may not: its `code` is `auth.permission_denied`. A project they may not
even know about answers as if it didn't exist, `audit.list` with `evt.not_found`,
and that try is not in its log.

`limit` is 50 when left out, and can be any number. A project no team owns yet
answers with an empty list. A refused try shows up within a few seconds, and can be
missing when the server is overloaded. `cli` is the CLI's own word, which nothing
checks.

`token` needs the scope `events.read`, and is refused with `auth.scope_insufficient`
without it. It may also be the project secret, on your server only.

## How JWT verification works

This is the canonical description of the verification pipeline every SDK
middleware runs (`verifyJwt`):

1. The bearer token from the `Authorization` header is checked first; the
   session cookie is the fallback (see
   [The session cookie](#the-session-cookie)).
2. The JWT header is decoded to extract `kid` and `alg`.
3. Tokens with an `alg` not in `allowedAlgorithms` (`RS256`, `ES256` by
   default) are rejected immediately — no JWKS fetch.
4. Tokens with a `typ` not in `allowedTokenTypes` are rejected immediately.
5. The public key is fetched from `{url}/auth/keys` (JWKS) using the Web
   Crypto API, with a timeout (`jwksTimeoutMs`), and cached per `kid`
   (`JWKS_TTL_MS`).
6. The signature is verified **before** any claim checks.
7. `iss` must be present and equal `url` — tokens without an issuer are
   rejected.
8. `exp` must be present and in the future (with `clockSkewMs` tolerance) —
   tokens without an expiry are rejected.
9. `nbf` and `iat` are validated with `clockSkewMs` tolerance when present.
10. `aud` must name the app's project (`projectId`).

Opaque (non-JWT) session tokens are validated against the backend's
`GET /projects/{project_id}/sessions/me` instead, bounded by `opaqueTokenTimeoutMs`
(`checkOpaqueSessionToken`). That is a call to the server, so a middleware
whose render layer checks the session itself can skip it where it decides
nothing: with `checkOpaqueSession: false`, `resolveSession` hands the token on
unchecked and touches no cookie. The Next.js middleware does so off its
protected routes, where `getAuth()` checks the session.

A session belongs to one project, while a browser sends the session cookie
to every app on the same host, including the Console of a local server. So a
session counts as signed in only in the app's own project: `projectId`, which
each SDK otherwise reads from `ZITADEL_PROJECT_ID` (then its framework's public
project id variable, as `zitadel project create --public-prefix` writes both). The backend refuses an
opaque session of another project (`403 sess.project_mismatch`), and the SDK
checks the project the answer names as well. A session of another project
reads as signed out and keeps its cookie, since it is live in its own app.
With no project configured, no session counts as signed in.

Only the backend's refusal makes the session cookie dead, and only then does
the middleware clear it: a `401`, or a `404` with the `sess.not_found` code for
a session that is gone. A JWT session cookie is dead when it fails verification
or names no user of this project. Any other outcome (a `5xx`, no answer in
time, a network error) is not a refusal: the request counts as signed out, the
cookie stays, and a protected route answers `503 Service Unavailable` rather
than send a user who may well be signed in to the login page. A Bearer token
that signs no one in here leaves the cookie to be judged on its own.

`resolveSession` is the one implementation of these rules; every server SDK's
middleware calls it.

## The session cookie

The server sets and reads one session cookie: `__Host-zitadel_session`, or
`zitadel_session` over plain http to a loopback host, where it has no `Secure`
for Safari and so cannot carry the prefix (`serverSessionCookieName`, ADR 083).
A browser shares a host's cookies across every port, so under that name alone
the Console of a local server and every app on `localhost` would keep their
sessions in one slot and sign each other out. An app with a server SDK therefore
keeps its session in a cookie of its own, `sessionCookieName({ projectId, secure })`:
`__Host-zitadel_session_<projectId>`, or `zitadel_session_<projectId>` over
plain http to a loopback host (ADR 073). The app reads only its scheme's names:
over https it never reads an unprefixed cookie, which any sibling host can
plant.

- **The proxy** (`proxySessionCookies`) turns the server's `Set-Cookie`, under
  either name, into the app's on the way to the browser: the value and expiry
  kept, with `Path=/`, `HttpOnly`, `SameSite=Lax`, no `Domain`, and `Secure` for
  the app's scheme. On the way to the server it sends the app's cookie once,
  under the canonical `__Host-zitadel_session` (`SERVER_SESSION_COOKIE`),
  whichever transport it reaches the server over. No other session cookie, the
  Console's or another app's, goes up.
- **The middleware** (`resolveSession`) reads the app's cookie, and clears only
  that cookie when the backend refuses its session.
- **A session kept under the server's name**, on `localhost` by the Console, is
  read only where the server holds it to the app's project: by the middleware,
  and by the proxy for the session probe `GET /projects/{project_id}/sessions/me`. A
  session that signs a user of this project in is copied to the app's cookie,
  and the server's cookie stays: the Console may share the project. When the
  app next signs a user in (`POST /projects/{project_id}/sessions/exchange`) or out
  (`DELETE /projects/{project_id}/sessions/me`), the proxy retires it: cleared when it holds a session
  of this project (and on sign-out that session is ended), or a dead one; left
  when it holds another project's.
- **Every response that sets a session cookie** sends
  `Cache-Control: private, no-store` (`SESSION_COOKIE_CACHE_CONTROL`), and
  `Secure` and the names follow the server's rule on the scheme and host a
  proxy in front of the app forwarded (`X-Forwarded-Proto`, `X-Forwarded-Host`).
- **Without a project**, the proxy passes the cookies through unchanged.

Framework-specific steps (header tunnelling, `getAuth()` re-verification) are
documented in each framework SDK's README on top of this pipeline.

## Requirements

TypeScript 5.0 or newer.
