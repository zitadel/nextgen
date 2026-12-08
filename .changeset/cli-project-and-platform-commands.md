---
"@zitadel/cli": minor
"@zitadel/server": patch
"@zitadel/api": patch
---

The CLI tells project commands from platform commands. Its help is split in two halves: **project commands** (`user`, `team`, `variable`, `deploy`, `api`, …) act on the project the folder is linked to, or on the one `--project <id>` names; **platform commands** act as you, signed in with `zitadel login` or with a personal access token in `ZITADEL_TOKEN`: `login`, `logout` and `personal-access-token` under "You", `project` under "Projects", and `platform user`, `platform team` and `platform session` under "Platform accounts".

Every project command takes `--project <id>`. The folder's project secret is sent only to the project it is for (a `zsk_<project>.…` secret names it); any other project is acted on as you, with `ZITADEL_TOKEN` or your sign-in, and a run with neither is refused with `E_CREDENTIAL_MISSING` instead of being asked for a secret it would keep in the wrong folder. A folder with no secret is acted on as you too, once you signed in.

`zitadel project use <id>` chooses the project commands act on where nothing else names one, as `gcloud config set project` does: `--project` and a folder linked to a project still win, the choice is kept per person in the CLI's config directory with the server it was chosen on, and `zitadel project use --unset` forgets it. A coding agent acting as you is refused a project only that default names, so it passes `--project` every time. `proj_platform` is the platform, not a project: `--project proj_platform` and `project use proj_platform` are refused, pointing at `zitadel platform …`.

`zitadel project list` lists the projects you can act on, as you, wherever it runs (`GET /platform/me/projects`, without the platform's own project); before, it listed only the one project the folder's secret is for. `project get` and `project update` act as you too, and take no `--env` or `--env-file`.

`zitadel setup` and `zitadel env add` no longer preselect the data residency nearest the machine's time zone: where a project's data is kept is asked with nothing chosen, because it cannot be changed later.
