---
"@zitadel/server": minor
"@zitadel/api": minor
---

A signed-in person can now remove one of their own external sign-in links with `DELETE /users/me/identity_links/{identity_link_id}`, and a removal that would leave them with no other way to sign in is refused with `409 user.last_sign_in_method`.
