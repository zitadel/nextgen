---
"@zitadel/testing": patch
---

`stop()` of a local instance now resolves only once Node has reaped the server process, so its pid answers no signal afterwards. Before, a stop could resolve while the exited server was still a zombie when the event loop was busy as it exited.
