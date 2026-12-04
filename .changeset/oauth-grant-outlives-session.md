---
"@zitadel/server": minor
---

A refresh grant, and so an agent or MCP client a person connected, no longer ends with the session the person consented in: signing out, revoking that session or the session expiring leave it working. A grant now lasts 30 days without a refresh and at most 90 days after it was given, and still ends when its user is deleted or no longer active, when the person revokes their consent to its client, when someone else sets the person's password, and when a refresh token it replaced is presented again. An access token issued from a grant carries the new `grant_id` claim beside `sid`, and the API checks that grant and its user on every call instead of the session, so a deactivated person's token is refused at once.
