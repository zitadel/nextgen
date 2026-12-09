# Console ADR 0008: Product analytics in the console

> **Status:** Proposed (page views, project selection and completed actions implemented)
> **Date:** 2026-12-02
> **Implementation state:** §1 to §4 are implemented. The user both the CLI
> and the console name (§4) is [ADR 096](../../../../docs/adrs/096-shared-analytics-identifier.md)'s.
> **Scope:** `apps/console` and the server's `/console/runtime.json`. Amends
> [Console ADR 0006](0006-cloud-addon.md): the cloud's add-on is no longer
> the only place analytics leave the console from. Amends
> [Console ADR 0004](0004-console-deployment-modes.md) §3: the runtime
> document carries one more server fact.

## Context

Until this ADR only the hosted cloud's build sent anything: Vercel's page
views and a few custom events, through its add-on (ADR 0006). The console the
Go server embeds sent nothing, so the developers of the preview, who run it
from `zitadel start` or host it themselves, were invisible.

Product wants to see how developers use the console during the preview,
self-hosted installs included, in the Mixpanel project the CLI sends to
([#2233](https://github.com/zitadel/nextgen/issues/2233),
[#2125](https://github.com/zitadel/nextgen/issues/2125)). The consent prompt
of [#2237](https://github.com/zitadel/nextgen/issues/2237) is planned before
the next generation becomes the default for new customers, not for the
preview.

The console is open source and ships in every self-hoster's server. Whatever
it sends has to be small, easy to read, and the operator's to turn off.

## Decision

### 1. Generic events, read off the router

The console sends `viewed_page` once per resolved navigation that changed the
path or the open tab (`src/analytics/page-views.ts`). `page` is the matched route's pattern
without the deployment prefix (`/users/$userId`), never the address, so it
holds no id and no search parameter; an address no route matches is
`not_found`. `view` is what the route declares.

A screen that keeps its tabs in its address declares them
(`staticData.tabs`: the search parameter and every tab it may hold), and its
page views carry `tab`. Opening another tab is a page view of its own, and a
link opens the tab it names. Only a declared tab is ever sent: anything else
under the parameter is reported as the first tab, which is what the screen
shows. Tabs held in component state go unreported, so a screen whose tabs
should count moves them into its address.

`selected_project` is sent when the person moves from one signed-in page to
another that holds a different project (`src/analytics/project-selection.ts`),
with the page they chose it on and never the project. The selection lives in
the address (ADR 0004 §5), so the switcher, the Projects list, search and a
link all count alike. The project a page was opened with, the one the page
after signing in gets, and going up to the root's own screens send nothing.

No screen has tracking code of its own, so a new screen, an add-on's
included, is covered when its route exists. The console sends no click or
form event; one that is added later follows the same rule and is sent from
a shared component, not from a screen.

### 1a. One event for every change the API confirmed

The console sends `completed_action` each time the server answers one of its
changes with success (`src/analytics/actions.ts`). `operation` is the API
operation's name (`createUser`, `rollbackDeployment`), and `page` and `view`
say where it was done from. Which operations change something is the API's
own operation table's to say (`readOnly`), not the method: a query sent as a
`POST` is a read.

The console's API client names every operation it was answered
(`onAnswered` in `src/api/zitadel.ts`), and the event is sent from there. No
form, button or dialog has tracking code, so a change to a screen cannot lose
the event, and a new form is covered once it calls the API. The name is the
API contract's, which outlives any screen.

It counts what happened, not what was clicked: a form the browser refused to
submit and a call the server refused send nothing. Nothing of the request or
its answer is sent. The four invitation events (root ADR 086 §9) stay events
of their own: they carry the role and the journey, which this one cannot.

### 2. The server's operator decides

`console.analytics.enabled` (`NEXTGEN_CONSOLE_ANALYTICS_ENABLED`) is on by
default. While it is on, `/console/runtime.json` carries `analytics` with the
deployment's kind, which the header of every event needs, and its
environment:

```json
{ "mode": "standalone", "oauth_enabled": false,
  "analytics": { "server_kind": "self_hosted", "environment": "production" } }
```

`environment` is `production` for a released server and for the cloud's
production deployment, else `development`.

The document does not carry the server's version, so the events carry no
`console_version`. Anyone can read the document without signing in, and an
exact version tells them which known vulnerabilities to try. Which versions
run is the service ping's to report, from the server itself.

Off, the field is absent, as it is from a server that predates it. The
console sends only when it reads the field: without it, it builds no event,
stores no identifier and makes no request. It also sends nothing under a
test runner or in a browser a script drives.

### 3. A sender of the console's own

`src/analytics/mixpanel.ts` holds everything specific to Mixpanel, so another
destination replaces that one file; `src/analytics/send.ts` decides whether
a page sends and calls it. It posts each event to Mixpanel's track API through
the hosted cloud's proxy, the endpoint the CLI uses (`/telemetry/mixpanel/*`
in the repo-root `vercel.json`). Mixpanel's browser library is not used: it
brings autocapture and session recording, which the console must not have.
The console's report-only Content-Security-Policy names the proxy's origin
in `connect-src`.

A production build of the console on a deployment the server calls
`production` sends to the production project. Everything else (the dev
server, a server built outside a release, a preview deployment of the cloud)
sends to the development project, with `environment` saying which, as the
CLI does. A delivery that fails is
dropped: analytics never changes what the console does.

### 4. A random id per browser, and a hash of the person signed in

The sender keeps a random id in the browser's local storage, written the
first time it sends, and sends it as `$device_id`. Beside it, it keeps the
hash of the person the id was last sent with, and replaces the id once that
person signs out or another signs in. No location is derived
from the request's address (`ip=0`), and the request carries no `Referer`.
Chromium still names the console's origin in the `Origin` header of the
POST, which reaches the proxy; no event property holds it. Mixpanel stores the request's
`User-Agent` with each event, as it does for any request: the console adds
no property for it and cannot withhold it.

While someone is signed in, an event also carries `user_hash`, the SHA-256
of their user id, which Mixpanel receives as `$user_id` and `distinct_id`.
The id itself never leaves the browser.
It is the value the CLI sends for a run that holds a sign-in
([ADR 096](../../../../docs/adrs/096-shared-analytics-identifier.md)), so
Mixpanel can follow one person from the CLI into the console. Product accepted this for
self-hosted servers too; the server's off switch stops it with everything
else.

Mixpanel joins a browser's id to the person the first time one event
carries both, for good. It then counts that id's other events as that
person's too: the ones from before the sign-in, such as the sign-in page.
What follows a sign-out carries a new id, so the next person in the same
browser is not counted as the last one. The hash is not keyed, so someone who knows a user
id can compute it.

## Consequences

- The embedded console contains analytics code, which ADR 0006 kept out of
  it. It is one folder with no dependency, and does nothing unless the
  server says so.
- `page` follows the route tree: moving a route changes its value in
  Mixpanel, and a report over both periods has to name the old and the new
  pattern.
- A route declares its `view` (`staticData.view`); a spec fails for a screen
  that declares none.
- Custom events still leave through the add-on's `track`
  (`src/addon/analytics.ts`) to Vercel, in the cloud build only. Sending
  one to Mixpanel as well means handing it to `sendEvent` there.
- Page views cannot be broken down by release. Sending the version would
  take a response that needs a session to carry it.
