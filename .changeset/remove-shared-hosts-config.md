---
"@zitadel/server": patch
---

The `origins.shared_hosts` server setting is gone, and so is the `origin.unbounded` error code that nothing returned. The setting had no effect: the server already accepted every wildcard preview pattern as written. A configuration that still has it is ignored.
