---
"@zitadel/server": minor
---

`POST /search` ([Search](https://preview.zitadel.com/docs/reference/api/search)) now answers `searched_project_ids`, the projects it read, newest first, beside `more_projects`. An empty result now says where nothing was found, which matters most when a console session or a person's token searches without `project_id`.
