---
"@zitadel/cli": minor
---

Sign-in runs now send a hash of your user ID with their analytics, so the CLI's events can be linked with the console's for you. The hash is the SHA-256 of the ID, and the ID is never sent. Telemetry still follows the opt-out (`ZITADEL_TELEMETRY=0`, `DO_NOT_TRACK`, `--no-telemetry`).
