---
"@zitadel/cli": patch
---

An interrupted CLI run no longer leaves an app file half written. The CLI now stops on a read-only file instead of replacing it.
