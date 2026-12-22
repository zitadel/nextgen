---
"@zitadel/server": minor
"@zitadel/cli": patch
---

The server can now terminate TLS itself. Set `server.tls.cert_file` and `server.tls.key_file` to serve HTTPS on `server.tls.address`. The certificate reloads when its files change, and `TLS_CERT_FILE` and `TLS_KEY_FILE` work too, and `server.tls.min_version` sets the lowest TLS version. The plain listener stays on unless `server.tls.plain_disabled` is set.
