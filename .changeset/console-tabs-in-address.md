---
"@zitadel/server": patch
---

A user's details keep the open tab in the address, so a link or a reload opens the same tab. The console's `viewed_page` event now also says which tab of a page was open, on Authentication, Teams and a user's details, and a new `selected_project` event is sent when you switch to another project: it names the kind of page you switched on, never the project. Both stop with `console.analytics.enabled: false`.
