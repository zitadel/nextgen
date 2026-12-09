---
"@zitadel/server": patch
"@zitadel/api": patch
---

The console sends a `completed_action` event to Zitadel's product analytics when the server confirms a change you made in it, such as adding a user or starting a deployment. The event names the API operation (`createUser`) and the kind of page you were on, never what you entered, an ID or the server's answer. It stops with `console.analytics.enabled: false`, like the console's other events. In `@zitadel/api`, the `onResponse` hook of `createZitadelApi` is now also told which operation was answered, as its second argument.
