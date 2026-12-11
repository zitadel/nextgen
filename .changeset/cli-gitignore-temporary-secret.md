---
"@zitadel/cli": patch
---

New projects also ignore the temporary copy of `.zitadel/secret` that an interrupted run can leave behind, so it cannot be committed by accident.
