---
"@zitadel/server": patch
---

Password hashes and the stored hashes of tokens, client secrets, authorization codes, invitation links and claim secrets now print as `[redacted]` wherever the server logs, formats or marshals them, so a log line or an error message can no longer carry one.
