---
"@zitadel/server": patch
---

Zitadel Cloud runs one function per region: each cell's function serves its cell, and the lead's (`NEXTGEN_PLATFORM_LEAD`, `eu1` by default) also runs the control plane beside it. Every other cell sends what is the control plane's to the lead, so moving the control plane to another region is a change of that variable and a redeploy.
