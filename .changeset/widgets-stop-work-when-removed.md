---
"@zitadel/components": patch
---

`<zitadel-login>`, `<zitadel-session>` and `<zitadel-logout>` no longer navigate the browser, exchange a handoff or add a history entry once removed from the page. Requests they started still finish, and `zitadel-flow-complete` still fires with the handoff, so a widget that is only moved in the page keeps working. A `<zitadel-login>` that dropped a navigation starts a new flow when it is attached again. A sign-up whose check is running is no longer lost when the widget is moved.
