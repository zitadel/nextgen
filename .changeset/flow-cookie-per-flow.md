---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": patch
"@zitadel/testing": patch
"@zitadel/cli": patch
---

Each login flow keeps its state in a cookie of its own, `_zflow_{flow_id}`, in place of the one `_zflow` per host, so two sign-ins in one browser no longer end each other. A response whose flow `id` changed, after a pivot or a pop, moves the cookie to the new `id` and deletes the old one. A browser keeps the cookies of at most three flows: `POST /flows` deletes the oldest flow cookies the request carried beyond that, which ends those flows. `GET /flows/{flow_id}` and `POST /flows/{flow_id}/submit` no longer declare a `_zflow` cookie parameter, so the generated clients lose it: a client that is not a browser sends back the `_zflow_{flow_id}` cookie the last response set. Without it, `GET /flows/{flow_id}` answers `404` with `flow.not_found` and a submit answers `401` with `flow.cookie_invalid`. The operations name the cookie in a new spec extension, `x-zitadel-cookie`, which the `operations` export of `@zitadel/api` carries as `cookie`, and from which the CLI still refuses to call them. `<zitadel-login>` starts a new flow when the one in the URL answers `404` or `410`, and `@zitadel/testing`'s `seedSession` carries the per-flow cookie.
