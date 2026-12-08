---
"@zitadel/server": patch
---

Zitadel Cloud runs one function per region: each cell's function serves its cell, and the lead's (`NEXTGEN_PLATFORM_LEAD`, `eu1` by default) also runs the control plane beside it, in the same process with a database connection of its own. Every other cell sends what is the control plane's to the lead, keeping the caller's host and address and leaving redirects to the caller, so moving the control plane to another region is a change of that variable and a redeploy. A deployment without cells runs the control plane alone in the lead's function, and the other regions send it everything.
