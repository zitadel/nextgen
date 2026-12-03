---
"@zitadel/sdk-qwik": minor
---

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` forward each `on…$` callback the way the other SDKs forward theirs, and no longer buffer terminal events until the callbacks attach.

**Breaking:** a terminal event that fires before the wrapper attaches its listeners is no longer replayed, and the widget does not wait for async work in a Qwik callback before it navigates. Finish any work that must complete before navigation somewhere the widget does not navigate away from first.
