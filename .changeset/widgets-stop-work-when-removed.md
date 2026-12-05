---
"@zitadel/components": patch
---

`<zitadel-login>`, `<zitadel-session>` and `<zitadel-logout>` no longer act on an answer that arrives after they were removed from the page: they do not navigate the browser, exchange a handoff or add a history entry. A widget that is only moved in the page keeps working, and so does one that a host's own `zitadel-flow-complete` or `zitadel-signout` listener removes. A `<zitadel-login>` that missed a finished sign-in or a trip to a provider starts a new flow when it is attached again. A `<zitadel-session>` or `<zitadel-logout>` whose sign-out finished while it was removed shows nobody signed in when it is attached again. A sign-up whose check is running is no longer lost when the widget is moved.
