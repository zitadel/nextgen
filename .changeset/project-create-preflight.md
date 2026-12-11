---
"@zitadel/cli": patch
---

`zitadel project create` checks every file it writes before it creates the project, and writes the `.gitignore` rules first: a link where a secret goes, a folder where a file goes, or a file or folder it may not write is refused while nothing exists on the server, on a dry run too. An env file that already sets another project's `ZITADEL_` values is refused, naming the keys, unless `--force` is passed. A failure after the project was created names the project's id. A `.mcp.json` that cannot be written, or that already connects the `zitadel` server to another endpoint, is a warning.
