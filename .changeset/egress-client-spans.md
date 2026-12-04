---
"@zitadel/server": minor
---

A request the server sends to another host, to read a client's metadata document, exchange a code with an identity provider or fetch a schema by URL, is traced as a client span under the span that sent it. The span names the method, host, port, scheme and status, and nothing of the URL's path or query. Before, that time showed only as unexplained time in the parent span: two thirds of a production token request.
