---
"@zitadel/components": patch
"@zitadel/sdk-core": patch
"@zitadel/api": patch
---

A sign-in or sign-out made with the components in one tab now updates the session elements and the SDK session hooks such as `useSession` in the site's other open tabs, which fire a `zitadel-session-changed` event on `document`.
