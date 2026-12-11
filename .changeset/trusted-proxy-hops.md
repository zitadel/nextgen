---
"@zitadel/server": minor
---

A server behind a proxy that appends to `X-Forwarded-For`, such as a Google load balancer, can now be told how many entries its proxies add with `server.trusted_proxy_hops` (`NEXTGEN_SERVER_TRUSTED_PROXY_HOPS`). The caller's address in sessions and events is then the entry the proxies added, and one a client sent itself is ignored. The default `0` keeps today's behaviour, the first entry. When a client reaches the load balancer through a proxy of its own, such as an SDK's, the address recorded is that proxy's.
