# auth-testdata

Test data that the four Zitadel auth libraries read. There is one copy.

| Path | Content |
| --- | --- |
| `certs/` | A test CA and a server certificate for `localhost`. The password of `server.p12` is `password`. |
| `navikt/config.json` | Issuers and claims of the mock OAuth 2 server. |
| `conformance/` | The OpenID test plans and the script that runs them against a web example. It needs a running conformance suite. |
| `vectors/` | Inputs and expected answers. Each library runs them in its unit tests. The file `dpop.json` is not there, because DPoP is not in version 1. |
| `zitadel/` | A real ZITADEL v4 with Docker Compose, with test credentials only. |
| `parity.json` | `shared` has the values that all libraries must have. `go`, `rust`, `php` and `node` map an area to its public names, and each library compares its section with its code. `differences` maps a type name to the reason why a library does not have it. |
| `layout.json` | The modules, source files and test cases that every library has, and the files of a library that are exceptions. |
| `parity.test.mjs` | The `parity` task. It compares the types of the sections with each other, and the files of a library with `layout.json`. |

Do not use any of these keys or passwords outside a test.
