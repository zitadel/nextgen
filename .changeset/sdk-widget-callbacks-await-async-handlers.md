---
"@zitadel/sdk-angular": minor
"@zitadel/sdk-vue": minor
---

The Angular and Vue widgets now wait for an `async` event handler before they navigate, as the React, Solid, Svelte and Qwik widgets already do: each component calls your callback itself and registers what it returns on the event detail's `waitUntil`, so a handler that stores a session finishes before the page leaves. Calling `waitUntil` by hand is still needed only for work a handler starts after it returns.

**Breaking:** `@zitadel/sdk-angular`'s widget events are callback inputs, named as every other SDK names them, and no longer Angular outputs, because an output drops whatever its subscribers return. Replace `(flowStep)`, `(flowInput)`, `(flowComplete)`, `(flowRedirect)` and `(flowError)` on `zitadel-auth-login` with `[onFlowStep]`, `[onFlowInput]`, `[onFlowComplete]`, `[onFlowRedirect]` and `[onFlowError]`, and `(signout)` on `zitadel-auth-logout` and `zitadel-auth-session` with `[onSignout]`: bind the function itself rather than a call, as in `[onFlowComplete]="onComplete"`, and it receives the event detail as its one argument. `ZitadelLoginProps`, `ZitadelLogoutProps` and `ZitadelSessionProps` now carry those callbacks too. `@zitadel/sdk-vue` keeps its template syntax, `@signout="onSignout"` and `@flow-complete="onComplete"`, which Vue hands the component as the matching `onSignout` and `onFlowComplete` prop; a handler's returned promise is no longer discarded, so a handler that returned one by accident now delays the widget's navigation by up to two seconds.
