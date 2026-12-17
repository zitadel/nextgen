---
"@zitadel/sdk-nuxt": patch
---

A signed-in user is no longer read as signed out when the project id is all digits. Nuxt parses such an id from the environment as a number, and the SDK now turns it back into a string.
