---
"@zitadel/sdk-svelte": patch
---

A server render no longer writes `locales` onto the widget element. The property has no attribute
form, so it was stringified as `locales="[object Object]"` into the markup every visitor received
on the first paint; it is now bound on the client only, as the project handle already was.
