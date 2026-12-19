---
"@zitadel/server": minor
"@zitadel/cli": minor
---

An external sign-in's callback URI now names its project when the project's id names a cell: `<app origin>/__nextgen/idp/<project id>/<slug>/callback`. A deployment with cells routes the provider's redirect to the project's cell by that path, as it routes the project's API. `sso enable` prints the new URI and returns it as `callback_uri`.

A project whose id names no cell, created before cells, keeps `/__nextgen/idp/<slug>/callback`, which its providers already have registered. A callback on that path whose state names a project of another cell is sent on, `303`, to the project's own path on the same origin.

**Breaking:** a project whose id names a cell must register the new callback URI with its provider.
