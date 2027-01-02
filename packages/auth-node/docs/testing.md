# Testing

`ZitadelFakeIssuer` is a login server inside the test process. It signs real tokens.

```ts
import { ZitadelAuth } from "@zitadel/auth";
import { ZitadelFakeIssuer } from "@zitadel/auth/testkit";

const issuer = await ZitadelFakeIssuer.create();
const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
const token = await issuer.token();
```

`issuer.logIn(user)` sets the user of the next login. `issuer.requests` lists the calls. `issuer.answers` replaces an answer.

For a test with a real browser or a second process, `ZitadelFakeIssuer.listen()` of `@zitadel/auth/node` serves the issuer on a local port.

```ts
import { ZitadelFakeIssuer } from "@zitadel/auth/node";

await using issuer = await ZitadelFakeIssuer.listen();
console.log(issuer.issuer);
```

## The tests of this package

`npm test` runs the unit tests. `npm run test:e2e` needs Docker and a build. It starts the mock OAuth 2 server.
