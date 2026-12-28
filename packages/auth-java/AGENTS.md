# Java auth library

- Run `mvn -B verify` here. Tests read `../auth-testdata/vectors` and keep no copies.
- The `auth` artifact (`core/`) has no required dependency.
- Behaviour follows `../auth-node`; cookie, record and cache-key formats are shared by all languages.
- Never publish a package.
