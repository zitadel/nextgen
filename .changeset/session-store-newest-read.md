---
"@zitadel/api": minor
"@zitadel/sdk-core": minor
---

`configureZitadel()` dispatches a `zitadel-configured` event on `document` the first time it stores a configuration, exported as `ZITADEL_CONFIGURED_EVENT`. The session store reads again on it, so a page that subscribes before configuring itself moves from the `session.no_project` error to its real answer. A sign-in or sign-out that lands while a read is running now starts a new read instead of taking the earlier one's answer, and `settled()` and `refresh()` keep the store alive until their answer arrives, even with nothing subscribed.
