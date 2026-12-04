---
"@zitadel/server": minor
---

`platform.project_id` (`NEXTGEN_PLATFORM_PROJECT_ID`) no longer makes an ordinary project the platform project. The server now refuses to start when it is set to anything but `proj_platform`: an ordinary project as the platform project let its editors change the sign-in configuration of accounts that can be granted any project, including platform operators'. Set `platform.bootstrap_project` instead, or leave both empty, and the Console signs in to the first project created, as before. `proj_platform` without `bootstrap_project` keeps working for a platform project created before seeding.
