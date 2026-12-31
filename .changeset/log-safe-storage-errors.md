---
"@zitadel/server": patch
---

Logs no longer carry the database driver's error text, which could quote stored values such as the hash of an email address. A storage error now logs its kind, table, constraint and driver error code, and points at the statement that failed.
