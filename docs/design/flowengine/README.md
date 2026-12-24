# Sessions, Bot Protection and Login Templates

This folder held the design of the flow engine, the server-driven state machine
behind stored login flows. [ADR 104 §10](../../adrs/104-sign-in-calls-from-a-browser.md)
retired both. Its docs are in the git history
([last version](https://github.com/zitadel/nextgen/tree/f4a3aa52a7924b8b83506fab893d40cdb01471a5/docs/design/flowengine)).

What decides a login today:

| Question | Where |
|---|---|
| What has to happen in a sign-in or sign-up? | [ADR 103](../../adrs/103-sign-in-calls-for-an-app-drawn-login.md): three calls whose answers list what to show next |
| How does a page in the browser call them? | [ADR 104](../../adrs/104-sign-in-calls-from-a-browser.md) |
| Which challenges and proofs are underneath? | [`authn-and-auth-flows.md`](../api/authn-and-auth-flows.md): the `auth_attempts` state machine |
| Which factors are required? | [ADR 097](../../adrs/097-authentication-requirements.md) and the [policies](../policies/README.md) |

## Documents

| Document | Status | Description |
|---|---|---|
| [Session API](session-api.md) | Preliminary | Factor accumulation primitive. Assurance-level model is directional, not final. |
| [Bot Detection](bot-detection.md) | Preliminary | Composable captcha, fingerprinting, and risk evaluation. Depends on policy engine. |
| [Minimal signup proof of work](bot-protection-implementation.md) | Current | The captcha every sign-up solves by default. |
| [Login Template Security Model](template-security.md) | In Review | XSS attack vectors, trust boundaries, and defense-in-depth for LiquidJS + innerHTML rendering. |

[`testdata/`](testdata/README.md) holds the public vectors of the proof of work.
