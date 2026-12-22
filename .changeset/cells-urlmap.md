---
"@zitadel/server": minor
---

`nextgen-router cells-urlmap` writes a deployment's URL map from one list of cells, `deploy/cells/cells.json`, in the form Google's global load balancer can run: path prefixes and templates, header and query matches, no regular expressions. Adding a cell is one entry in the list; its project paths, its secrets (`zs_<cell>_…`) and its creates get their rules from it. `deploy/cells/urlmap.json` is the committed map, checked against the servers' own split of paths.
