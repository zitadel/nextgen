---
"@zitadel/server": minor
---

`rotateApplicationClientSecret` (`POST /applications/{application_id}/client_secret/rotate`) replaces a confidential client's secret and returns the new one once. `previous_secrets: revoke` ends the secrets the client held at once, for a secret that leaked; `keep_one_day` keeps them working for 24 hours, so a planned change signs nobody out. The call records `application.client_secret.rotated`, whose payload now says when the previous secrets end. On the MCP endpoint it is a tool that asks the person before it runs and says that its answer holds a credential.
