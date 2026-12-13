---
"@zitadel/server": minor
"@zitadel/api": minor
---

Each item of `GET /users/me/consents` (`listMyConsents`) now carries `client_name`, the name the client is shown under, such as `Support assistant`, so a client can show who the person consented to instead of its client ID. The name is the client's name in the application it belongs to, or the application's name when the client has none, and it is read for the page in one query. It is absent for a client that identifies itself by the URL of its metadata document, since no name is stored for it, and for a client no application of the project holds.
