---
"@zitadel/server": patch
---

The server now caches pinned policy, branding, and OAuth settings revisions, active project encryption keys, user-schema designations, and resolved `/console/runtime.json` metadata in memory to reduce repeated database reads.
