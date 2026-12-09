---
"@zitadel/server": patch
---

Two identical requests to add or remove a team member at the same instant no longer write `team.membership.updated` twice.
