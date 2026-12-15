---
title: See where each application comes from, and list them
summary: The console's application page says whether a release declares an application or the API registered it, and where each client's secret lives. POST /applications/query lists a project's applications, and a retried POST /applications no longer loses the client secrets.
date: 2026-11-30T11:20Z
cloud: true
pulls: [3365, 3387, 3425]
---

An application has one writer for its whole life: a release declares it in code, or `POST /applications` registers it. The console's application page now says which, **Code** or **Registered**, and each client shows its secret: configured, for a registered client, or the variable that holds it, for a declared one. For a declared application, the page tells you to edit the client locally and deploy.

- `POST /applications/query` lists a project's applications, declared and registered, each marked by `declared`, with `slug` and `created_at` to filter and sort by and cursor paging. It never returns a client secret. From the CLI's next release, `zitadel application list` and `zitadel application get <id>` read them.
- `POST /applications` honors an `Idempotency-Key` header for 24 hours. A retry with the same key and body writes no new revision; it replaces the secrets of the clients the first request created and returns the new ones, so a lost response no longer loses the secrets. The same key with another body is refused with `422 app.idempotency_key_reused`.

[Query applications](https://preview.zitadel.com/docs/reference/api/applications/queryApplications), [Publish an application](https://preview.zitadel.com/docs/reference/api/applications/publishApplication)
