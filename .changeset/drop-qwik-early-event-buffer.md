---
"@zitadel/sdk-qwik": minor
---

`ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` no longer hold the widget's terminal events until their Qwik callbacks attach. Each `on…$` callback is forwarded the way the other SDKs forward theirs. A Qwik callback loads lazily, so the widget does not wait for its async work, and a terminal event that fires before the wrapper attaches its listeners can be missed. This limit is documented in the component TSDoc.
