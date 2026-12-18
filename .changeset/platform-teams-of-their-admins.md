---
"@zitadel/server": minor
---

A person signed in to the platform can now create teams there without a role in the platform project, and becomes each one's first member and team admin. Team admins and platform admins rename the team, add and remove its members, and deactivate it (with a token that has `team.delete`); other members read it. Nobody but an operator takes a user out of the personal team they got at sign-up or deactivates it, and team names of the form personal teams get are refused.
