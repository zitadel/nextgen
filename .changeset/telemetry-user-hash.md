---
"@zitadel/cli": minor
---

Sign-in runs will send a hash of your user ID with their analytics, so the CLI's events can be linked with the console's once the console sends the same value. The hash is the SHA-256 of the ID, and the ID is never sent. Telemetry still follows the opt-out (`ZITADEL_TELEMETRY=0`, `DO_NOT_TRACK`, `--no-telemetry`).
