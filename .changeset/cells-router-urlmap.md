---
"@zitadel/server": minor
---

With `ROUTER_URLMAP`, `nextgen-router` runs a cells URL map as Google's global load balancer runs it, so Docker Compose and the cells e2e lane route by the rules production uses. It refuses to start when `ROUTER_SERVICES` lacks a cell's service, instead of skipping the cell's rules. `deploy/cells/router.json` and the `bearer_project` condition are gone.
