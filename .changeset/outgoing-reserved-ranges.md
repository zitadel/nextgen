---
"@zitadel/server": patch
---

The server's built-in list of addresses it fetches nothing from also has the documentation, multicast and reserved ranges, such as `240.0.0.0/4`. If you host something there, add its address or range to `httpclient.allow_list`; if you set `httpclient.deny_list` yourself, add the ranges you want denied to it.
