---
"@zitadel/server": minor
---

A user's team list (`listUserTeams`, `listMyTeams`) now says which team is the user's personal team (`personal`) and which role they hold on each team (`role`: `admin`, `editor` or `viewer`, absent when they hold none). A user read with `expand: ["teams"]` carries `personal` too. **Breaking for the hosted cloud:** billing now follows team roles (ADR 099). Only a team's active admins see and change its billing (portal, checkout) and make its Stripe customer; an editor, a viewer or a member with no role no longer does. The personal team comes from the server instead of the earliest team the person joined. `role` is reported for any listed membership, pending ones included; a client deciding access should also check `membership_status`.
