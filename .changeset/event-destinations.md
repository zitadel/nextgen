---
"@zitadel/server": minor
"@zitadel/api": minor
---

A project can send its events to the customer's own systems. `createDestination` (`POST /destinations`) takes a `webhook` or an `otlp` destination and answers a webhook's signing secret once; `listDestinations`, `getDestination` and `deleteDestination` read and remove them. A webhook receives signed `POST`s of `{ "events": [ ... ] }` (`Zitadel-Signature: t=<unix>,v1=<hex HMAC-SHA256 of "<t>.<body>">`), in order and at least once; OTLP receives one log record per event. A failing destination is retried with backoff and paused after 24 hours, which `getDestination` shows. Creating and deleting one needs the project's `admin` role and writes `destination.created` and `destination.deleted`. The reserved `webhook.*` scopes are replaced by `destination.read`, `destination.write` and `destination.delete`.
