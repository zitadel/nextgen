---
"@zitadel/server": minor
---

Telemetry names more of what a request reached and which build served it. The server span of a request outside the API, such as the MCP endpoint, the OAuth endpoints, the IdP callback or the CSP report, is named after the path pattern that took it and carries it as `http.route`, where it carried only the method. `instrumentation.service_version` (`NEXTGEN_INSTRUMENTATION_SERVICE_VERSION`) sets the `service.version` of every signal in place of the release version, so a backend can tell deployments of one release apart; and a binary built with a commit stamped in names it and the repository as resource attributes (`vcs.ref.head.revision`, `vcs.repository.url.full`), which Datadog links errors and spans to the source by. See [Telemetry identity](https://github.com/zitadel/nextgen/blob/main/docs/quick-start/configuration.md#telemetry-identity).
