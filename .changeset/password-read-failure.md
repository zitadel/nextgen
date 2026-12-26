---
"@zitadel/server": patch
---

When the database fails while a password is checked, the person no longer reads that the password is wrong. The request gets a server error, and no failed check is recorded.
