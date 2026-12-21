---
"@zitadel/server": minor
---

The server can now terminate TLS itself. Set `server.tls.cert_file` and `server.tls.key_file` (or `NEXTGEN_SERVER_TLS_CERT_FILE` and `NEXTGEN_SERVER_TLS_KEY_FILE`) to serve HTTPS on `server.tls.address` (`:8443`), with the certificate reloaded when its files change and `server.tls.min_version` set to `1.2` or `1.3`. The plain listener stays on unless `server.tls.plain_disabled` is set.
