---
"@zitadel/server": patch
---

Reading projects, deployments, and individual users now takes one database round trip instead of two by returning origins, deployment targets, and user attributes in the same query.
