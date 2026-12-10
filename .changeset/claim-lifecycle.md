---
"@zitadel/server": minor
---

A project created without an account now has a lifecycle. It takes loopback origins only (`claim.origin_needs_claim` otherwise), and a public origin sent with its project secret answers `403 claim.required` with the claim link a person opens. The claim link is one per project and lives until the claim window ends, so asking again returns the same link. The project's own secret reads its events before the claim. `getProject` returns `claim` (`status`, `window_ends_at`, `deletes_at`); 14 days after creation an unclaimed project stops (`claim.project_stopped` everywhere but `getProject` and `getProjectClaimWindow`), and 7 days later the `claims.lapse` job deletes it, writing `project.deleted` with reason `claim_window_lapsed`. The console's claim page now says the window closed rather than asking for a new link.
