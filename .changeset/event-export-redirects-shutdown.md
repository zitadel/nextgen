---
"@zitadel/server": minor
---

A sink of the event export (`events.export`) that takes longer than 30 seconds for a page of events is not sent the same events over and over. Shutdown ends the running delivery instead of waiting for every project.

**Breaking:** the export no longer follows a webhook sink's redirect. A 301, 302 or 303 used to lose the event, and counted as delivered. If your sink answers with any redirect, 307 and 308 included, set its `url` to the address it redirects to: until then it gets no events, and the server logs `event shipper: deliver failed` with the status.
