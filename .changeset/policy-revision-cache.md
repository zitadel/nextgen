---
"@zitadel/server": patch
---

The server keeps the policy revisions a release pins in memory, so a sign-in, sign-up or password change no longer reads the same policy from the database on every request. The cache reports its hits and misses as `policy_revision`.
