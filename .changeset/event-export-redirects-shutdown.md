---
"@zitadel/server": patch
---

The event export (`events.export`) no longer follows a webhook sink's redirect: a redirect is a failed delivery and the event is sent again, so configure the address the sink ends up at. A sink that takes longer than 30 seconds for a page of events is not sent the same events over and over. Shutdown ends the running delivery instead of waiting for every project.
