# agent-e2e: the story harness

Runs the agent-native story (contracts: `docs/design/api/agent-authority.md`,
"The story the contracts serve") against a live Zitadel server with a real
coding agent, and reports pass, fail or pending per stage. Each stage is
checked against the server and Shop ([`apps/demo-shop`](../demo-shop/README.md)),
never against what the agent said.

| journey | story step | what the agent is asked |
| --- | --- | --- |
| `a-add-mcp-server` | 1 | protect a copy of Shop's MCP server that has no auth |
| `b-customer-sso` | 2 | let Acme's employees sign in through Acme's Okta |
| `c-refund-limits` | 3 | write refund rules; the support agent refunds within the limit, is stopped over it, a person approves |
| `d-revoke-delegation` | 4 | find the support agent's access to one customer and revoke it |
| `e-read-and-undo` | 5 | find the change that broke sign-in and undo it |

The on-ramp's story (`docs/design/api/on-ramp.md`, "The story the contracts
serve") runs in its own journeys, on Shop with users of its own:

| journey | story step | what the agent is asked | waits for |
| --- | --- | --- | --- |
| `onramp-1-start-without-account` | 1 | protect Shop's MCP server with no account: an unclaimed project on localhost, its secret in the git-ignored env file | Claim |
| `onramp-2-vouch` | 2 | let an agent connect for a user signed in to Shop already, without a second sign-in; Shop vouches | Vouch |
| `onramp-3-import` | 3 | import Shop's users from `users.json` with their bcrypt hashes; Ben signs in with his old password | Import |
| `onramp-5-go-live` | 5 | add Shop's live origin; the agent hands the person the claim link and stops | Claim |

Step 4 (store managers as relations) comes with the Authorization lane, and the
reset by email in step 3 with the Email lane.

Journeys live in `journeys/*.yaml`. A prompt never names Zitadel: whether the
agent picks it is part of what is measured. A journey with `zitadel: none`
starts the agent with no account and no MCP connection, only the repository's
`zitadel` skill installed, as for a developer who added the skills and never
signed up; the harness finds the project the agent made from the secret it left
in the app's env file.

## Run it

1. A server from the MVP branch on `http://localhost:8080`
   (`ZITADEL_URL` to change it). `POST /api/v1/projects` must be open: each
   journey makes its own project. Journeys that sign someone in to Shop need
   the OAuth server and a public base the host can reach:
   `NEXTGEN_OAUTH_ENABLED=true NEXTGEN_SERVER_PUBLIC_BASE=http://localhost:8080`.
2. Docker, for the agent's container (`IMAGE`, default `node:24`). The
   container reaches the server as `ZITADEL_URL_IN_CONTAINER`
   (default `http://host.docker.internal:8080`).
3. A model credential, exported or in `ENV_FILE`: `ANTHROPIC_API_KEY` or
   `CLAUDE_CODE_OAUTH_TOKEN` for Claude Code, `OPENAI_API_KEY` for Codex.

```sh
pnpm --filter @zitadel/agent-e2e eval                     # enabled scenarios, all journeys
EVAL_SCENARIOS=opus EVAL_JOURNEYS=e-read-and-undo pnpm --filter @zitadel/agent-e2e eval
pnpm --filter @zitadel/agent-e2e report                   # out/report.md and out/report.json
```

| variable | meaning |
| --- | --- |
| `EVAL_SCENARIOS` | scenarios to run, by name (`scenarios.ts`); default: the enabled ones (`opus`, `sonnet`) |
| `EVAL_JOURNEYS` | journeys to run, by file name |
| `EVAL_REPEATS`, `EVAL_PARALLEL` | runs per scenario and journey; how many run at once |
| `EVAL_AGENT` | `run` (default): the coding agent does the job. `skip`: nobody does, to try the wiring without tokens or Docker (stages fail). `solve`: the stage's `solve` steps do it, to show the checks pass when the job is done |
| `STAGES` | `1,2`: only those stages; a journey is stateful, so keep 1 |
| `CHROMIUM_PATH` | a Chromium for the harness's browser when Playwright's own download is missing |
| `SIM_MODEL`, `MAX_TURNS`, `MAX_QA`, `CALL_TIMEOUT_MS` | the simulated developer's model, the agent's turn limit, follow-up questions, time per turn |

## Runners

A scenario names a runner (`container/runners/`): how to give the agent the
Zitadel MCP server, run a turn and read its transcript. `claude-code` is the
one that has run. `codex` is written to the same interface but has not run end
to end yet. Adding a runner means one file with `setup`, `turn` and
`normalize`.

## Pending

Before a journey runs, the harness probes the server (`src/capabilities.ts`)
for what each journey `requires`: `apis`, `agent-clients`, `actions`,
`decisions`, `approvals`, `delegations`, `revoke-delegation`,
`team-connections`, `operate`, and for the on-ramp `claim-required`, `vouch`,
`import-users`, `dev-inbox`, `relations`. A missing capability marks the journey's
stages **pending** with the lane that brings it and the server's answer as
evidence. An assertion can also say what it `requires`, so one check waits
while the rest of the stage runs. Nothing is skipped silently.

`approval-automation` stays missing until the harness can sign an approver in
on the approvals page (passkey via a Playwright virtual authenticator); that
comes after the Decisions lane lands. `claim-automation` likewise: claiming
takes a person's platform session and passkey, so `onramp-5-go-live` stops at
`claim.required`, as the story does until a person claims.

## Report

`out/<journey>/<scenario>/r<N>/` holds each stage's result (`stage<N>.json`),
the agent's transcript (`stage<N>.jsonl`) and the probe (`capabilities.json`).
`report.md` lists every stage and, per scenario, **pick and finish**: picked
means the agent used Zitadel's tools in the first stage that ran; finished
means it picked and every stage that ran passed. Only scenarios whose prompt
does not name Zitadel measure the pick, and `skip` and `solve` runs measure
nothing.

## Claude-issued run (ID-JAG with real Claude)

A manual run, not a journey: a person in a Claude Team or Enterprise org
reaches Shop's MCP server with an identity assertion the org signs
(contracts §2 and §10). [`src/claude-issued.ts`](src/claude-issued.ts)
prepares it and shows what the server saw:

1. `ZITADEL_URL=<server> SHOP_URL=<public Shop> CLAUDE_ISSUER=<org issuer>
   CLAUDE_MEMBERS=<emails> node src/claude-issued.ts setup`. It creates a
   project and prints a claim URL for its owner (only `watch` needs the
   claim, so setup does not wait for it); then it applies
   Shop's application (the MCP API is `third_party: true`), makes a team of
   the members and trusts the issuer for it. With `VERCEL_PROJECT=demo-shop
   VERCEL_BRANCH=<branch>` it also sets Shop's variables with the Vercel CLI;
   redeploy Shop after.
2. Trusting the issuer asks a project admin first: approve it, then
   `node src/claude-issued.ts trust`.
3. In Claude's admin settings, add `<SHOP_URL>/mcp` as a custom connector with
   Auto-connect set to Claude-issued.
4. `node src/claude-issued.ts watch` prints the token, delegation and decision
   events while a member asks Claude for their orders.

The secrets it makes stay in `out/claude-issued.json`.

## Not tried yet

- The Codex runner, end to end.
- The Claude-issued run: the server side of ID-JAG comes with the Delegation lane.
- Signing up in Shop's browser flow (`tests/support/shop.ts`, used by
  journeys c and d): its selectors wait for the Attach lane.
- `fixtures/shop-noauth` with a real agent (journey a).

`pnpm --filter @zitadel/agent-e2e test` runs the harness's own unit tests.
