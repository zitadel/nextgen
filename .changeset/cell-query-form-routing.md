---
"@zitadel/server": patch
---

Zitadel Cloud: the console's calls that name a project by `?project_id=` (deployments, applications, events, users and the other project resources) go to the nearest cell, as calls on `/projects/{id}/...` already did, so a project in the US is no longer reached through Europe. What the control plane keeps itself (grants, invitations, sessions, search, a person's own reads) still goes there: a cell that receives such a call relays it rather than answering from its own database.
