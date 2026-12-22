---
"@zitadel/server": patch
---

An invitation's metadata is now sealed with the platform project's key instead of the invited project's. Invitations are part of a project's access, which the platform keeps, so the platform can invite people to a project whose keys are held by another cell. Invitations sealed with their project's key by an earlier release are still read.
