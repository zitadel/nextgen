# Acceptance — `application create` (declared web)

Executable acceptance for [#3294](https://github.com/zitadel/nextgen/issues/3294)
NEW ACs: `zitadel application create` writes a declared confidential web
client, then variable set + preview/deploy.

Tip under test: [#3410](https://github.com/zitadel/nextgen/pull/3410)
(`cursor/application-create-slice4-5407`, based on `#3406` — not `#3409`).

| File | Covers |
| --- | --- |
| [`applications-create.feature`](applications-create.feature) | Declared web create, Coming soon spa/native, Help me choose, `--json` next_commands, oauth enable, post-create journey |
| [`oauth-public-clients-manual.feature`](oauth-public-clients-manual.feature) | **Parked with `#3409`** — public-client OAuth runtime; not required for tip create |

Not wired into CI. Walk against a local binary built from the tip.

## How to run

1. Build the CLI from this checkout (`turbo run build --filter=@zitadel/cli`).

2. Use a project with `.zitadel/secret`, env cascade credentials, and
   `ZITADEL_ISSUER` set to the app origin.

3. Run the scenarios in `applications-create.feature` (CLI only for create;
   deploy scenarios need a reachable server).

4. Append a dated report under [`results/`](results/) — do not overwrite a
   prior run. Redact local IDs and secrets.

## Latest walk

Prior registered-create walk:
[`results/2026-11-27-slice4-tip.md`](results/2026-11-27-slice4-tip.md)
(superseded by declared-web tip — re-walk after this rewrite).
