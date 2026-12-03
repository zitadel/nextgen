---
"@zitadel/sdk-qwik": minor
---

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` no longer hold the widget's terminal events until their Qwik callbacks attach. The `on…$` callbacks are now plain Qwik QRL handlers. A terminal event that fires before the wrapper attaches its listeners can be missed, and async work in a callback can be cut off when the widget navigates. This limit is documented in the component TSDoc.
