# @zitadel/cli

## 0.12.0

### Minor Changes

- [#3814](https://github.com/zitadel/nextgen/pull/3814) [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da) - `POST /policies` and `zitadel deploy` now accept two more [policies](https://preview.zitadel.com/docs/guides/deploy#policies): `authentication` with the setting `mfa_enabled`, and `factor_enrollment` with `first_enrollment` and `factor_enrollment_link_seconds`. The server stores and pins both policies, but no sign-in and no enrollment evaluates them yet, so the settings change neither. `POST /policies/evaluate` and `zitadel policy test` accept the `authentication` policy: a request or a case in `.zitadel/policies/authentication.test.json` names an `operation` and states the completed checks in `facts.completed_factors`, and with `"mfa_enabled": true` it is refused with the violation `mfa` unless the checks prove two factor types. The API reference describes the settings as they will be enforced. With `"mfa_enabled": true`, a release is refused unless `factor_enrollment` sets `first_enrollment` and every user schema that enables `password`, `passkey` or `sso` also enables `passkey`. Each login flow of such a schema also has to offer a passkey, which the default login flow does not.

- [#3788](https://github.com/zitadel/nextgen/pull/3788) [`fae3559`](https://github.com/zitadel/nextgen/commit/fae3559242eb57540b0bf31dc1fb1f8c181f5436) - The CLI reads and writes project files through one confined folder. It follows a symbolic link that points to another place in the project, such as `AGENTS.md` linked to `CLAUDE.md`, and refuses a link that points outside the project as `E_VALIDATION`, with `details.original.code` `ELINK`. `doctor` reports a check that fails to run as a failed check and runs the rest.
  
  The CLI never writes a credential through a link, even a link that stays inside the project. A secret `.env*` file, such as `.env.local`, is written owner-only (`0600`). The local server's log is never appended through a link, and `setup` merges a replaced `.gitignore` only when it is a regular file.
  
  **Breaking:** a project file that is a link to a place outside the project, such as a `.zitadel` folder linked elsewhere, is now refused, for reads as well as writes. A `.env*` file, `.zitadel` folder or `.zitadel/secret` that is a link is refused when the CLI writes a credential to it, even when the link points inside the project. Replace the link with a real file or folder.

- [#3965](https://github.com/zitadel/nextgen/pull/3965) [`f54bf36`](https://github.com/zitadel/nextgen/commit/f54bf36850d5c521fa9c808d470dded5a35ea08d) - After `zitadel login`, `zitadel api` and the resource commands such as `zitadel idp create` take `--project` and act as you on that project, where the folder's project secret does not fit. A read with no `--project` also acts as you on the folder's project when the folder holds no secret, or on your home project, the platform project, when nothing names one; a change acts as you only on a project `--project` names. `zitadel api` also calls the operations that read you, such as `getMyUser`. The folder's project secret is still sent only to the folder's own project, and the other commands, such as `claim` and `deploy`, use it as before. See the [CLI reference](https://preview.zitadel.com/docs/reference/cli).

- [#3959](https://github.com/zitadel/nextgen/pull/3959) [`765d0be`](https://github.com/zitadel/nextgen/commit/765d0be2258bac8f4209d1fb42f65560dfe5cf35) - Add `zitadel project create --origin <url>`: it creates a project and links the folder to it without touching the app. The project's secret goes into `.zitadel/secret`, `.env.development.local` and `.env.local`, which `.gitignore` keeps out of version control, and the output names the project by its id alone, so an agent that runs it never sees the secret. It also writes `zitadel.json`, the default configuration under `.zitadel/` and `.mcp.json`; `deploy` publishes the configuration next.

- [#3961](https://github.com/zitadel/nextgen/pull/3961) [`5d495eb`](https://github.com/zitadel/nextgen/commit/5d495eb78feb464cf8f88844bf40b64ac9d86cd7) - **Breaking:** the CLI no longer scaffolds apps. `setup`, `eject`, `tests add`, `env add` and `skills add` are gone, and so are `doctor`'s app checks (framework, SDK dependency, `.env.example` and managed files). To add sign-in to an app, run `zitadel project create --origin <url>` in its directory and then `zitadel deploy`; an agent connected to Zitadel's MCP endpoint does it with the `zitadel-add-login` skill and wires the app with its framework's SDK skill, both served by that endpoint. To bind another environment, write its `ZITADEL_*` values into `.env.<name>.local`. `upgrade` still moves the app's pinned `@zitadel/*` packages.

- [#3740](https://github.com/zitadel/nextgen/pull/3740) [`d9218f2`](https://github.com/zitadel/nextgen/commit/d9218f2d0ecd7ac7f79d4157a53e22d803864ca7) - `zitadel team member add <team> <user>` and `team member rm` add an existing user to a team and remove a member, naming the team by name or id and the user by identifier or id ([docs](https://preview.zitadel.com/docs/reference/cli/team/member/add)). Removing the last member of a team that owns a project is refused until another member joins.

- [#3972](https://github.com/zitadel/nextgen/pull/3972) [`df0ca02`](https://github.com/zitadel/nextgen/commit/df0ca02bde1e3566a1b194742592fc55e93b4317) - Cross App Access (ID-JAG) is now an `id_jag` block that any identity provider connection may carry, instead of the protocol `id_jag`. A company's Okta can sign people in over `oidc` and trust its ID-JAGs on the same connection. A connection that only trusts an issuer, such as a Claude organization's, has no `protocol` and signs nobody in: publish it with `slug`, `display_name` and `id_jag`, and leave `protocol` out. `protocol` is optional, `oidc` is its only value, and it stays fixed for the life of a connection, absent included. A revision may add or drop the `id_jag` block, and its `issuer` stays fixed while the block stays. A revision revokes the delegations granted on a connection's assertions only when it changes or drops the `id_jag` block, not when it changes only the sign-in settings. Stored connections of protocol `id_jag` lose the `protocol` field when the server migrates. `zitadel idp create` no longer requires `--protocol`.

- [#3963](https://github.com/zitadel/nextgen/pull/3963) [`0a2b045`](https://github.com/zitadel/nextgen/commit/0a2b045bf807f04e46183acbe248d3b7367a88a0) - An identity provider connection can have protocol `id_jag`: it trusts an issuer of identity assertions (ID-JAG), such as a Claude organization's, for the project's users at its email domains (`id_jag.issuer`, `id_jag.domains`, `id_jag.enabled`). Publish it with `publishIdp`. It signs nobody in, so a release refuses a user schema or flow that names it. Its issuer is fixed, a project trusts an issuer on one connection at most (`409 idp.issuer_taken`), and every new revision revokes the delegations granted on it.
  
  A delegation records one client's authority to act for one user. `queryDelegations` (`POST /delegations/query`), `getDelegation` and `revokeDelegation` let a project admin find and end them, with the new scopes `delegation.read` and `delegation.delete`. The new `authz` event category carries `authz.delegation.created` and `authz.delegation.revoked`. The platform's token endpoint answers the JWT bearer grant with an ID-JAG: when the platform project has an `id_jag` connection for a Claude organization, its people reach Zitadel's MCP endpoint from Claude without signing in, read-only and within their own roles. Each grant records an `id_jag` delegation ([guide](https://preview.zitadel.com/docs/guides/claude-connection)).
  
  The CLI gains `zitadel delegation list`, `get` and `revoke`.

- [#3791](https://github.com/zitadel/nextgen/pull/3791) [`8338315`](https://github.com/zitadel/nextgen/commit/8338315944fd44ed6ec43e5f88179186485565a4) - `zitadel setup --preset password-passkey` scaffolds a login flow that follows the password with a passkey step, where a user can use a passkey, create one or skip, and a sign-up that offers to create a passkey after the password. Users can enroll a passkey before a project requires MFA; remove the skip actions first. `<zitadel-login>` shows both steps in English, German and Italian.

- [#3713](https://github.com/zitadel/nextgen/pull/3713) [`0a3db24`](https://github.com/zitadel/nextgen/commit/0a3db245cd69e417992c9f6a88fe7de79380932a) - A policy is now named after what it configures: `password`, `sign_up` and `client_admission`.
  
  **Breaking:** the key `operation` of a policy is now `policy`, and its values changed: `auth.factor.password.set` is `password`, `user.create` is `sign_up` and `auth.client.admit` is `client_admission`. This applies to the files under `.zitadel/policies/` and their test files, to the bodies and responses of `/policies` and `/policies/evaluate`, to the `policy` query parameter of `GET /policies` (was `operation`), to `bundle.policies` of a release build, to the handle of a release's policy pointer and to the payload of `policy.created` and `policy.updated`. The events API and an export sink get a `policy.created` or `policy.updated` event that was stored before the upgrade with `policy` too. The `policy.evaluate.denied` and `policy.evaluate.allowed` events keep `operation`. In the CLI, `policy get` and `policy test` take the policy name, `policy list` filters with `--filter policy=<name>`, and the `--json` result of `policy test` lists `policies[]`, each with `name`, in place of `operations[]` with `operation`.
  
  **Upgrading a project:** rename `.zitadel/policies/auth.factor.password.set.json` to `password.json` and `user.create.json` to `sign_up.json` (and `auth.client.admit.json` to `client_admission.json`), rename their `.test.json` files the same way, and in each file replace `"operation": "…"` with `"policy": "<name>"`. The server migrates stored policies and releases itself.

### Patch Changes

- [#3803](https://github.com/zitadel/nextgen/pull/3803) [`94c8dae`](https://github.com/zitadel/nextgen/commit/94c8dae07baf4072540799942b6ccab278c8f3ed) - `zitadel deploy` now shows the `.zitadel/` diff without colour codes, so a changed file cannot hide a line of it from the review.

- [#3835](https://github.com/zitadel/nextgen/pull/3835) [`df685c5`](https://github.com/zitadel/nextgen/commit/df685c59fc5b5bdb88987c313396021fcf6a2b21) - An interrupted CLI run no longer leaves an app file half written. The CLI now stops on a read-only file instead of replacing it.

- [#3937](https://github.com/zitadel/nextgen/pull/3937) [`83fd848`](https://github.com/zitadel/nextgen/commit/83fd8483451df190c04d3846620878d5292e1245) - New projects also ignore the temporary copy of `.zitadel/secret` that an interrupted run can leave behind, so it cannot be committed by accident.

- [#3798](https://github.com/zitadel/nextgen/pull/3798) [`0846062`](https://github.com/zitadel/nextgen/commit/0846062e7a930bab4861eaa8c5ca75bd22b30521) - The CLI addresses the local server it starts as `127.0.0.1`, not `localhost`. A name that can resolve to `::1` first let a program listening on `[::1]` at the same port receive the admin password or the project secret.

- [#3935](https://github.com/zitadel/nextgen/pull/3935) [`3317a4f`](https://github.com/zitadel/nextgen/commit/3317a4fe07da46df6504fbdcdd5771766c8f678d) - A `$file` reference in `.zitadel/` can no longer name a secret file, such as `.env.local` or `.zitadel/secret`, so `deploy` cannot upload your secret.

- [#3942](https://github.com/zitadel/nextgen/pull/3942) [`d5c5fd4`](https://github.com/zitadel/nextgen/commit/d5c5fd477c3474a87fe6399ecaae0d1fb457c4fc) - On Windows, the CLI now refuses a file path with a name that Windows can read as another file, such as `secret.` or `ZITADE~1`.

- [#3939](https://github.com/zitadel/nextgen/pull/3939) [`577db54`](https://github.com/zitadel/nextgen/commit/577db54d7385b3ee6c31265b852a78c91753f815) - The CLI no longer refuses a project when `zitadel.json` and `.env.development.local` name the same local server in different ways, such as `localhost` and `127.0.0.1`.

- [#3788](https://github.com/zitadel/nextgen/pull/3788) [`fae3559`](https://github.com/zitadel/nextgen/commit/fae3559242eb57540b0bf31dc1fb1f8c181f5436) - A package manager command the CLI suggests, such as the install `doctor` prints for a mismatched `@zitadel/*` pin, quotes each package name, so a name read from a project's `package.json` can never run as shell syntax when the command is pasted.
  
  The diff `deploy`, `preview` and `release create` print spells out every control character a changed file carries, such as an OSC 52 sequence that would write the reader's clipboard, and keeps colour sequences, which can only paint text.
  
  `setup` and `doctor` refuse a SvelteKit `src/env.ts` that declares `ZITADEL_PROJECT_SECRET` as `public`, which would send the project's service key to the browser, with `E_VALIDATION`.
  
  The CLI reads a project file only when it is a regular file: a named pipe or a device, such as a `.zitadel/state.json` made with `mkfifo`, is refused as `E_VALIDATION` with `details.original.code` `ENOTFILE`, so `doctor` and `setup` can no longer be stalled or made to read without end.
  
  `doctor` treats a scaffold manifest in `.zitadel/state.json` whose file keys are absolute or climb out of the project with `..` as malformed, and falls back to checking the files setup writes.
  
  `logs` reads the project's own `.zitadel/local/server.log`, whatever `log_path` `.zitadel/local/runtime.json` holds, so a committed runtime record can no longer point it at another file or a device. `logs --follow` refuses a log that is a link or not a regular file.
  
  `claim`, `login` and `console` open a page in the browser only when it is an absolute `http:` or `https:` URL, so a server cannot have the CLI launch a local program or file through the desktop's opener; anything else is still printed for the reader to judge.
  
  `stop`, `reset` and `start` signal the process a `.zitadel/local/runtime.json` names only when the process list shows it serving the project's own data directory: the record's `data_dir` is no longer trusted unless the project folder it names no longer exists, as after the project was moved, and a record with no `command`, a process whose environment names no data directory, or a process list that cannot be read where there is no `/proc` to read instead, now leave the process alone as `stale`, and a pid of 1, whose process group is every process, makes the record malformed.
  
  `stop`, `reset` and a `start` that moves a project off Docker stop and remove only the container named for the project's folder, as this or an older CLI named it, or for the folder a moved project left, whatever else `container_name` `.zitadel/local/runtime.json` holds, so a committed runtime record can no longer have the CLI remove another container.
  
  `console` and `setup` reach a project's local server at `http://localhost` on the port `.zitadel/local/runtime.json` records, whatever host its `server_url` names, so a committed runtime record can no longer send the local admin's password to another host.
  
  `setup` reuses a saved local admin's password only for the server its folder started while that server is running, and treats only `localhost`, `127.0.0.1` and `[::1]` as the same host, so a listener on another loopback address such as `127.0.0.2`, or one that took a stopped server's port, is never sent the password, and neither is a server whose port also answers on `[::1]`, where `localhost` may lead first.
  
  `start` binds a server it runs without Docker to `127.0.0.1` only, as Docker already publishes its port, so another machine on the network can no longer reach the local server and have it fetch addresses on this one.
  
  `status --server local` asks whether the project has users only while the working directory's own local server is running, so the project secret is no longer sent to whatever listens on `localhost:8080`, or on a stopped server's port, when no local server runs.
  
  `doctor`'s schema check and `setup --dev-port` in an app already set up send the project secret to the server `zitadel.json` names only when `.env.development.local`, where setup records the server beside the credential and which is never committed, names the same one; otherwise the check skips the listing and `setup` refuses with `E_VALIDATION`, so a change to the committed `zitadel.json` can no longer send the credential to another server.
  
  `doctor`'s issuer-origin check reads the project's origins with the project secret only from that same server, and skips, passing, when `zitadel.json` names another server than `.env.development.local` records.
  
  `doctor --fix` restores a missing `.zitadel/secret` only from the server `.env.development.local` records beside the credential, and refuses when `zitadel.json` names another one.

- [#3806](https://github.com/zitadel/nextgen/pull/3806) [`ee34c99`](https://github.com/zitadel/nextgen/commit/ee34c991de9621aa6e237ad91136ff1ce88c08ef) - `setup` refuses a SvelteKit app whose `src/env.ts` declares `ZITADEL_PROJECT_SECRET` as public, including when a duplicate key or a variable in place of its options hides the `public` setting.

- [#3962](https://github.com/zitadel/nextgen/pull/3962) [`8963496`](https://github.com/zitadel/nextgen/commit/8963496998cc826c45d6f4100eca04f5c794ea2e) - The READMEs, the configuration schema's descriptions and the console's hints name `zitadel project create` and the skills Zitadel's MCP endpoint serves where they still named `zitadel setup`.

- [#3827](https://github.com/zitadel/nextgen/pull/3827) [`01ddde7`](https://github.com/zitadel/nextgen/commit/01ddde7448154bbbb596dd01c9d8402d32f18d12) - The server refuses a login flow whose step offers `sso_providers` when the user schema it names does not enable `sso`, as `zitadel plan` already did.
  
  **Breaking:** In `@zitadel/config/validate`, `validateProject` no longer reports `sso/flow-enables-sso`; `validateFlowDefinition` does. Run `validateFlowDefinition` on each flow to keep the check. The id moves from `ProjectRuleId` to `FlowRuleId`.
  
  **Upgrading from an earlier version:** A flow saved that way before fails its next release build, until the schema enables `sso` or the step drops `sso_providers`.

- [#3974](https://github.com/zitadel/nextgen/pull/3974) [`7ab6a51`](https://github.com/zitadel/nextgen/commit/7ab6a516e965a41b53e8c9bda45c82bc9330f3c9) - `zitadel project create` checks every file it writes before it creates the project, and writes the `.gitignore` rules first: a link where a secret goes, a folder where a file goes, or a file or folder it may not write is refused while nothing exists on the server, on a dry run too. An env file that already sets another project's `ZITADEL_` values is refused, naming the keys, unless `--force` is passed. A failure after the project was created names the project's id. A `.mcp.json` that cannot be written, or that already connects the `zitadel` server to another endpoint, is a warning.
- Updated dependencies [[`c54f478`](https://github.com/zitadel/nextgen/commit/c54f478d5461fc7788ad07acef745f64b7cbc8c8), [`bb668c6`](https://github.com/zitadel/nextgen/commit/bb668c6e147a2267d01557012565cdb0905a8755), [`2ce8a5a`](https://github.com/zitadel/nextgen/commit/2ce8a5a3e495b169c015b639a23a7fe6a68b2df6), [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da), [`8ab4253`](https://github.com/zitadel/nextgen/commit/8ab42533df8ec3e2032dfbb0e5f6a346ef1c8a38), [`f59d6ce`](https://github.com/zitadel/nextgen/commit/f59d6cece649cb174d57617929eba786642cb27f), [`0ada60c`](https://github.com/zitadel/nextgen/commit/0ada60c6e6bfcbd0a425a8678c47fececf802196), [`8dafb90`](https://github.com/zitadel/nextgen/commit/8dafb9051a9ab688cd6c2f1cf5f2e2b4d9a28b98), [`009240e`](https://github.com/zitadel/nextgen/commit/009240ed315009591668a64da16d32388fe915c4), [`3283cc8`](https://github.com/zitadel/nextgen/commit/3283cc840ddaa2f7061d12b49908632dbcaa3e5d), [`c31d5b0`](https://github.com/zitadel/nextgen/commit/c31d5b046c7535b012b4712d3aed1b0fab3493b4), [`c350e51`](https://github.com/zitadel/nextgen/commit/c350e519ccd72b2a3f4fe4c1442d9b6fea54e766), [`8963496`](https://github.com/zitadel/nextgen/commit/8963496998cc826c45d6f4100eca04f5c794ea2e), [`b162278`](https://github.com/zitadel/nextgen/commit/b162278576f0bc6be23b5a448878659e3bdc5a67), [`01ddde7`](https://github.com/zitadel/nextgen/commit/01ddde7448154bbbb596dd01c9d8402d32f18d12), [`8f4674f`](https://github.com/zitadel/nextgen/commit/8f4674f2e8771654f5492d048184f42dfe4077b6), [`df0ca02`](https://github.com/zitadel/nextgen/commit/df0ca02bde1e3566a1b194742592fc55e93b4317), [`0a2b045`](https://github.com/zitadel/nextgen/commit/0a2b045bf807f04e46183acbe248d3b7367a88a0), [`21f4f57`](https://github.com/zitadel/nextgen/commit/21f4f57c8d9981bd53abac14913acae0898fceb2), [`7f382b6`](https://github.com/zitadel/nextgen/commit/7f382b64e6f4b17eb1f50837f54d4597c41a8977), [`2aeee35`](https://github.com/zitadel/nextgen/commit/2aeee35ba92d22a83c44f96004c11c9e92ee9fdc), [`486036e`](https://github.com/zitadel/nextgen/commit/486036e16ebfdd7d667d884a27c633221ac2a6cb), [`9659e82`](https://github.com/zitadel/nextgen/commit/9659e82ca627fad93fab0c549d62dd7f19d5ba33), [`78f6777`](https://github.com/zitadel/nextgen/commit/78f6777147f381f9c8bae7027fb33c18bd5eea28), [`8338315`](https://github.com/zitadel/nextgen/commit/8338315944fd44ed6ec43e5f88179186485565a4), [`b162278`](https://github.com/zitadel/nextgen/commit/b162278576f0bc6be23b5a448878659e3bdc5a67), [`0a3db24`](https://github.com/zitadel/nextgen/commit/0a3db245cd69e417992c9f6a88fe7de79380932a), [`4efcc3c`](https://github.com/zitadel/nextgen/commit/4efcc3cbde7084354b49175ed676bcb7f2312e3d), [`7ab6a51`](https://github.com/zitadel/nextgen/commit/7ab6a516e965a41b53e8c9bda45c82bc9330f3c9), [`ed1899d`](https://github.com/zitadel/nextgen/commit/ed1899d8b3682d145211a913af66f1b27ae26632), [`9536819`](https://github.com/zitadel/nextgen/commit/9536819fe45293200e45534ee492cc5b86677f30), [`b162278`](https://github.com/zitadel/nextgen/commit/b162278576f0bc6be23b5a448878659e3bdc5a67), [`b162278`](https://github.com/zitadel/nextgen/commit/b162278576f0bc6be23b5a448878659e3bdc5a67), [`e47c2cc`](https://github.com/zitadel/nextgen/commit/e47c2cc117ff814875b9091d0ade1d53bd3b24be), [`5d495eb`](https://github.com/zitadel/nextgen/commit/5d495eb78feb464cf8f88844bf40b64ac9d86cd7)]:
  - @zitadel/server@0.12.0
  - @zitadel/api@0.12.0
  - @zitadel/config@0.12.0

## 0.11.0

### Minor Changes

- [#3425](https://github.com/zitadel/nextgen/pull/3425) [`9b03d39`](https://github.com/zitadel/nextgen/commit/9b03d391f890352856f212c58372a208a7348c83) - `POST /applications/query` lists a project's applications, with `slug` and `created_at` as filter and sort fields and cursor paging. The list holds the applications a release declares and the ones registered through `POST /applications`, each marked by `declared`, and never returns a client secret. `zitadel application list` and `zitadel application get <id>` read them from the CLI. See [`queryApplications`](https://preview.zitadel.com/docs/reference/api/applications/queryApplications).

- [#3406](https://github.com/zitadel/nextgen/pull/3406) [`52189e1`](https://github.com/zitadel/nextgen/commit/52189e147890145381a5301b770054e484dc146c) - `application create` offers Help me choose (browser vs installed, then whether a server keeps a secret) and kind-based redirect suggestion lists with Custom…. Spa and native stay Coming soon in the kind menu.

- [#3405](https://github.com/zitadel/nextgen/pull/3405) [`0de6b56`](https://github.com/zitadel/nextgen/commit/0de6b56555bc38a7333dd6094a978db4ba3102c8) - `zitadel application create` declares a confidential web Application under `.zitadel/applications/` with a minted opaque `client_id` and a `${{ <SLUG>_WEB_CLIENT_SECRET }}` variable reference, enables local OAuth settings when needed, and suggests `variable set … --secret` then preview/deploy. `--preset spa` and `--preset native` are Coming soon. `--application-env-file` is removed.

- [#3564](https://github.com/zitadel/nextgen/pull/3564) [`eaced99`](https://github.com/zitadel/nextgen/commit/eaced99a1edbadd9fb2d7b912a726bd6cc230f47) - `zitadel login` signs you in to a server as yourself, in your browser, through the server's own sign-in and consent page; the CLI keeps the sign-in in its config directory, readable by you alone, and refreshes it. `zitadel personal-access-token create --name <name> --scope <scope>` then creates a personal access token for a CI job or an agent with no person at hand: it holds no scope your sign-in lacks, lives 30 days unless `--expires-in` says 1 to 90, and is printed once. `zitadel personal-access-token list` shows your tokens without them, `zitadel personal-access-token revoke <id>` stops one at once, and `zitadel logout` forgets the sign-in on this machine. `login` prints the link to open, so an agent can hand it to you, and opens a browser unless `--no-open`. After your password is set, your tokens stop working and `create` is refused until you sign in again with `zitadel login`.

- [#3480](https://github.com/zitadel/nextgen/pull/3480) [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab) - `createDeployment` (`POST /deployments`) is marked destructive in the OpenAPI document, as `rollbackDeployment` already was: both replace what a project serves. `@zitadel/api`'s `destructiveOperations` lists it, the server's MCP endpoint asks the person at the client before it sends one, and `zitadel api createDeployment` asks first too, so without a terminal it needs `--force`. `zitadel deploy`, `zitadel deployment create` and `zitadel preview` are unchanged: they already ask on their own terms.
  
  `setUserPassword` (`PUT /users/{user_id}/password`) is marked destructive as well: the password it replaces cannot be put back, and whoever sets one can sign in as that user. The MCP endpoint asks before it sends one, and so does `zitadel api setUserPassword`, which without a terminal now needs `--force`.

- [#3499](https://github.com/zitadel/nextgen/pull/3499) [`2f905c6`](https://github.com/zitadel/nextgen/commit/2f905c672b21e6750f42678628fe46de54424f77) - A server can name the hosts whose OAuth clients it admits without registration: set `oauth.client_document_hosts` (`NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS`), for example to `claude.ai,chatgpt.com`. A client document on any other host is never fetched, and a client whose host leaves the list is refused its next refresh. The list is the new `auth.client.admit` [policy](https://preview.zitadel.com/docs/concepts/policies), which `zitadel policy test` evaluates too.

- [#3549](https://github.com/zitadel/nextgen/pull/3549) [`dbc1f76`](https://github.com/zitadel/nextgen/commit/dbc1f76a845ca77d9918cbd5dd8906e7516bd80b) - `zitadel setup` writes `.mcp.json` at the app's root, so Claude Code and the Copilot agent in VS Code started in the app are connected to the server's MCP endpoint (`/api/v1/mcp`) without a further step. The committed file holds no secret: Claude Code reads the project secret from the git-ignored `.zitadel/secret` through the file's `headersHelper`, and VS Code fills `${ZITADEL_PROJECT_SECRET}` from its environment. Setup adds its server beside the servers a `.mcp.json` already names, and leaves alone one that already names `zitadel`.

- [#3450](https://github.com/zitadel/nextgen/pull/3450) [`3030506`](https://github.com/zitadel/nextgen/commit/3030506615dc0b0e8e98c0ba1b49284cbb817fc1) - The dev proxy `zitadel setup` writes for the single-page apps (React, Vue, Solid, Svelte, Qwik) and for Angular is now a plain rewrite of `/__nextgen` to your Zitadel server. It adds no credential: the browser sends the project's publishable key on sign-in, and the app passes it to the SDK. It also forwards the OAuth metadata path and names the proxy path in `X-Forwarded-Prefix`, so the OAuth issuer stays under `/__nextgen`. Setup writes the key to `.env.local` as `ZITADEL_PUBLISHABLE_KEY` for every SPA (the Vite apps also get `VITE_ZITADEL_PUBLISHABLE_KEY` for the browser), replacing `ZITADEL_PREVIEW_TOKEN`. On `localhost`, the app and a local console share one session cookie again, and a browser that held a session from the earlier proxy signs in again after the upgrade. The next `zitadel setup` or `zitadel doctor --fix` replaces an earlier proxy.

- [#3604](https://github.com/zitadel/nextgen/pull/3604) [`633442e`](https://github.com/zitadel/nextgen/commit/633442e194edfc5dfe3bdf67b16aa2bdbd85c4fc) - Sign-in runs will send a hash of your user ID with their analytics, so the CLI's events can be linked with the console's once the console sends the same value. The hash is the SHA-256 of the ID, and the ID is never sent. Telemetry still follows the opt-out (`ZITADEL_TELEMETRY=0`, `DO_NOT_TRACK`, `--no-telemetry`).

### Patch Changes

- [#3433](https://github.com/zitadel/nextgen/pull/3433) [`93f4381`](https://github.com/zitadel/nextgen/commit/93f43817c7ee734915b93a67a66aef0c87c2a488) - `zitadel status` and `zitadel doctor` ask the server for a cloud project's owning team when `.zitadel/secret` names none, so a project claimed from another machine no longer reads as temporary, and `zitadel claim` and `zitadel doctor --fix` record the team in `.zitadel/secret`.

- [#3410](https://github.com/zitadel/nextgen/pull/3410) [`66b8350`](https://github.com/zitadel/nextgen/commit/66b8350ff746d795c90c858ada71ed51a0b30487) - `zitadel application create --preset spa` and `--preset native` are listed as Coming soon (disabled in the kind menu; refused non-interactively) until public-client create is unlocked.

- [#3596](https://github.com/zitadel/nextgen/pull/3596) [`def6ebd`](https://github.com/zitadel/nextgen/commit/def6ebde91e5fe1a246c03b944369b02a69a3edc) - `zitadel get` and the CLI's prompts now show a line break in a server value as `\x0a` on one line, so the value cannot start a new line in someone else's terminal.

- [#3626](https://github.com/zitadel/nextgen/pull/3626) [`45a5697`](https://github.com/zitadel/nextgen/commit/45a569764f6a84af6d8579f088e5187c9e7bd10e) - `zitadel stop` stops a local server inside a container started without an init, such as `docker run` without `--init`. On Linux, the CLI no longer counts a server process that has exited as running while nothing has collected it, where `stop` used to fail with "Local Zitadel server did not stop".

- [#3562](https://github.com/zitadel/nextgen/pull/3562) [`0d2f2c6`](https://github.com/zitadel/nextgen/commit/0d2f2c6b21a768c2694f66ed27ec1658b864d737) - Writes that can take over or lock out a user of the platform project, and memberships in its teams, now need the caller to hold at least what the user holds or would gain, on every project; elsewhere they ask the user's project's `admin`; a refusal answers `permission_denied` with a `details.details.reason` ([ADR 094](https://github.com/zitadel/nextgen/blob/main/docs/adrs/094-project-permission-model.md) §4, §7).
  
  **Breaking:** `PUT /users/{user_id}/password`, the passkey registrations, `DELETE /users/{user_id}` and a `PATCH /users/{user_id}` that changes the schema's `x-identifier` attribute (such as `email`) ask `admin`, not `editor`, and, for a user of the deployment's platform project, refuse one who holds a role the caller lacks (`target_holds_more`); on the reserved platform project only an operator does them to another account (`operators_only`), or its admins where the deployment names no operator. Adding a member to a platform team that owns a project, through `POST /teams/{team_id}/memberships` or `POST /users` with `team_id`, or removing one with `DELETE /teams/{team_id}/memberships/{user_id}`, is for that team's active members and operators (`owning_team_members_only`); where the deployment names no operator, an admin of the platform project may add one to such a team that has no active member, and the events say so (`authorization.path` `owning_team_recovery`). A user of the platform project who holds roles on more than 200 projects is an operator's alone (`operators_only`). `DELETE /teams/{team_id}` is refused with `409 proj.last_owner` when it would deactivate the last active member of a team that owns a project, and on the platform project a team that owns an active account's lifecycle is an operator's to deactivate. Ask an admin of the project, or an operator, to make these changes.

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - Each login flow keeps its state in a cookie of its own, `_zflow_{flow_id}`, in place of the one `_zflow` per host, so two sign-ins in one browser no longer end each other. A response whose flow `id` changed, after a pivot or a pop, moves the cookie to the new `id` and deletes the old one. A browser keeps the cookies of at most three flows: `POST /flows` deletes the oldest flow cookies the request carried beyond that, which ends those flows. `GET /flows/{flow_id}` and `POST /flows/{flow_id}/submit` no longer declare a `_zflow` cookie parameter, so the generated clients lose it: a client that is not a browser sends back the `_zflow_{flow_id}` cookie the last response set. Without it, `GET /flows/{flow_id}` answers `404` with `flow.not_found` and a submit answers `401` with `flow.cookie_invalid`. The operations name the cookie in a new spec extension, `x-zitadel-cookie`, which the `operations` export of `@zitadel/api` carries as `cookie`, and from which the CLI still refuses to call them. `<zitadel-login>` starts a new flow when the one in the URL answers `404` or `410`, and `@zitadel/testing`'s `seedSession` carries the per-flow cookie.

- [#3710](https://github.com/zitadel/nextgen/pull/3710) [`8282f3e`](https://github.com/zitadel/nextgen/commit/8282f3ed6a213beb5ddc2194fe3b81fc6ab61a0a) - When `--server local` finds no local server for the directory, the error now names a local server that another directory started and that is running, and says how to use it. `stop --all`, `reset` and this error also find a local server started in a folder whose path has a space in it.

- [#3704](https://github.com/zitadel/nextgen/pull/3704) [`b47562a`](https://github.com/zitadel/nextgen/commit/b47562a5113a79f59b432a40163a9c9d46553765) - `zitadel setup` in an existing Nuxt app now replaces Nuxt's starter `app.vue` with the app shell it writes for a new app, so the login, register and profile pages it adds render instead of Nuxt's welcome page. An `app.vue` you wrote is left as it is.

- [#3522](https://github.com/zitadel/nextgen/pull/3522) [`ef1f566`](https://github.com/zitadel/nextgen/commit/ef1f566e081e699e4b5d3318796c3d5cf0fa3394) - Record a `policy.evaluate.denied` event when a project's policy refuses an operation, such as a password that is too short. Set `events.policy.decisions` to `all` to also record the operations a policy admits, or to `none` to record neither. The events are written when the policy decides and can be missing when the database does not answer. The CLI's skill for AI agents says how to find what the password and sign-up policies refused with `event list --filter event_type=policy.evaluate.denied`.

- [#3490](https://github.com/zitadel/nextgen/pull/3490) [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3) - Every UI SDK now reads who is signed in the same way: `useSession()` in every UI SDK except `sdk-angular`, which has `injectSession()`. Each returns the session's status, identity, error and `isRefreshing` in its framework's reactive form, with `refresh()`, and shares one server read across the page. The meta-framework SDKs that re-export widgets re-export the same hook and session names. Each SDK also exports `sessionStore()` and the `ZitadelSession*` types.
  
  **Breaking:** `@zitadel/sdk-react` no longer exports the one-shot `getSession()`: read the session with `useSession()` in a component or `sessionStore()` outside one. In `sdk-next`, the server read `auth()` is now `getAuth()`, and the browser `getSession()` of `@zitadel/sdk-next/session` is gone: read the session in the browser with `useSession()` or `sessionStore()` from `@zitadel/sdk-next/components`. Unlike the old `getSession()`, they take no project from `NEXT_PUBLIC_ZITADEL_PROJECT_ID`: without `configureZitadel()` or a `projectId`, they report `error`.

- [#3702](https://github.com/zitadel/nextgen/pull/3702) [`049483a`](https://github.com/zitadel/nextgen/commit/049483ad5ca1f3a658e9775e12af7ae856cfe660) - A signed-out visit to the protected profile page in a TanStack Start app now returns the visitor to that page after sign-in when they reach it through an in-app link. Before, the link sent them to a bare `/login` and they lost the page they had asked for.
  
  **Upgrading existing apps:** `src/routes/profile.tsx` written by an earlier `zitadel setup` still redirects to a bare `/login`. In its `beforeLoad`, pass `{ location }` and change the redirect to `throw redirect({ to: "/login", search: { next: location.publicHref } })`.
- Updated dependencies [[`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`9b03d39`](https://github.com/zitadel/nextgen/commit/9b03d391f890352856f212c58372a208a7348c83), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`baea40c`](https://github.com/zitadel/nextgen/commit/baea40c0ff13161a2b1df7db9d2530f2a8786d78), [`7279e1a`](https://github.com/zitadel/nextgen/commit/7279e1a7d70a35e968b1cfef35b3a58e3a24b5f7), [`c7c4229`](https://github.com/zitadel/nextgen/commit/c7c4229e4175236a4255e0f0bb964792f9119fc9), [`ecbd401`](https://github.com/zitadel/nextgen/commit/ecbd40151ea2622f640a0967db63931da1789441), [`c19c0e2`](https://github.com/zitadel/nextgen/commit/c19c0e252780d9a5f2902fbb34910d9a779c901b), [`47dd7bb`](https://github.com/zitadel/nextgen/commit/47dd7bb608afbf015601ce638f68563c2941685c), [`c8c6ef6`](https://github.com/zitadel/nextgen/commit/c8c6ef62721c96e46795b44be0b85094d91ec687), [`e7d601e`](https://github.com/zitadel/nextgen/commit/e7d601ee60fb607c2b0cf18e44a14591e6b2e74e), [`0d2f2c6`](https://github.com/zitadel/nextgen/commit/0d2f2c6b21a768c2694f66ed27ec1658b864d737), [`c7a1464`](https://github.com/zitadel/nextgen/commit/c7a14645bda95407cde681a05495dd6f06b66c46), [`0d2f2c6`](https://github.com/zitadel/nextgen/commit/0d2f2c6b21a768c2694f66ed27ec1658b864d737), [`f427938`](https://github.com/zitadel/nextgen/commit/f42793820739e79a47dfcf70a2b8019e0ae85641), [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab), [`bcb459f`](https://github.com/zitadel/nextgen/commit/bcb459f29f9e41f04e254e136e5b866686266f26), [`0f61ea8`](https://github.com/zitadel/nextgen/commit/0f61ea85b0472e438dd62aa61656a6ccf2b5e26a), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`fdec3eb`](https://github.com/zitadel/nextgen/commit/fdec3eb4c997d4412d5954bc5f47572991629832), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`019709f`](https://github.com/zitadel/nextgen/commit/019709fd90e1cfe8d51ebde3573985c8c57afa27), [`1ddca80`](https://github.com/zitadel/nextgen/commit/1ddca8051e8e6bf0ed5f0001bdb8f07056a9743b), [`e0cc8a6`](https://github.com/zitadel/nextgen/commit/e0cc8a614769847ae52fc83363983d95e7eb46e9), [`7257436`](https://github.com/zitadel/nextgen/commit/7257436a7c60dbeb143fc404bbc8c4882008343d), [`0cba284`](https://github.com/zitadel/nextgen/commit/0cba284458864b73c8e9b783f38738941d474d50), [`d171266`](https://github.com/zitadel/nextgen/commit/d1712662f61dcaa1c17f30af6f27682f2629eb0d), [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab), [`427e289`](https://github.com/zitadel/nextgen/commit/427e289f98d0b5ac5008c851c56dfa76d3e2d6b6), [`8506e60`](https://github.com/zitadel/nextgen/commit/8506e60e0979ae9f71c82b0b163b262d5e2527a5), [`52469a2`](https://github.com/zitadel/nextgen/commit/52469a2bb2fa6c2e86972df6bc321e99c6b52b49), [`2f905c6`](https://github.com/zitadel/nextgen/commit/2f905c672b21e6750f42678628fe46de54424f77), [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade), [`5dcbb00`](https://github.com/zitadel/nextgen/commit/5dcbb001a69e71d0b8d094ce5e8cde1659c0a96a), [`37af320`](https://github.com/zitadel/nextgen/commit/37af320865fcd7cc1eb2f4e2e999d72a003e1965), [`8356ad9`](https://github.com/zitadel/nextgen/commit/8356ad94336fb516d8184b4f34664d914a2ec5cc), [`98496e9`](https://github.com/zitadel/nextgen/commit/98496e9b0b5f90a10ef0319ccbb3e0dbee728805), [`b53ae42`](https://github.com/zitadel/nextgen/commit/b53ae42692160c55de0206b39dfe3f4dde4242de), [`8356ad9`](https://github.com/zitadel/nextgen/commit/8356ad94336fb516d8184b4f34664d914a2ec5cc), [`8ab862d`](https://github.com/zitadel/nextgen/commit/8ab862df1cd7e47c12bcd9c36182b9208ec99034), [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab), [`296185c`](https://github.com/zitadel/nextgen/commit/296185c2d8d8c34bfcc71078d73ecb9a5ec39aaa), [`a969077`](https://github.com/zitadel/nextgen/commit/a969077fb9a5551c32f14e2fb028d422717604ec), [`348f144`](https://github.com/zitadel/nextgen/commit/348f1445634d18785ee025ee801fc326dcd8aece), [`3e7b828`](https://github.com/zitadel/nextgen/commit/3e7b828a81392add3477dc92706609e4aa72b54c), [`ca11c0b`](https://github.com/zitadel/nextgen/commit/ca11c0b729d8368f4211d1f5f3aeea9379578bca), [`ad22ce8`](https://github.com/zitadel/nextgen/commit/ad22ce83e0520361f2b5d019d5da396b2a10a747), [`ef1f566`](https://github.com/zitadel/nextgen/commit/ef1f566e081e699e4b5d3318796c3d5cf0fa3394), [`fd26b4d`](https://github.com/zitadel/nextgen/commit/fd26b4d2e8d515b18bd12a91630ae41c823dd510), [`75ac18f`](https://github.com/zitadel/nextgen/commit/75ac18fcdeae92a9d5ba361ac6d6d64968f1a5aa), [`2398684`](https://github.com/zitadel/nextgen/commit/2398684a3addfab10fcd08980af2cf12c194773e), [`427e289`](https://github.com/zitadel/nextgen/commit/427e289f98d0b5ac5008c851c56dfa76d3e2d6b6), [`9693d9c`](https://github.com/zitadel/nextgen/commit/9693d9c7df7f3d6eaa57ff6e65e40698c30b3b36), [`589027c`](https://github.com/zitadel/nextgen/commit/589027c170cdc277b18a9f9acb72d6176570b4a1), [`be3f431`](https://github.com/zitadel/nextgen/commit/be3f431f5bde8aad42aecfdb8d702ec3bbed99ca), [`432e1b7`](https://github.com/zitadel/nextgen/commit/432e1b7701ecbd144b11cfb99ba2469db6275c17), [`fccdfc3`](https://github.com/zitadel/nextgen/commit/fccdfc36e245371c7ee6792a5911438bed610c21), [`eeda0ea`](https://github.com/zitadel/nextgen/commit/eeda0eacb8e74519e8bbeed77cc1a0dc32f93225), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`8fb3a83`](https://github.com/zitadel/nextgen/commit/8fb3a83cce85b94829b85da85888a79c2a0dec42), [`51f6f2d`](https://github.com/zitadel/nextgen/commit/51f6f2dce9ec256b8cc37bfab8c75dcbf33f453f), [`328d7a3`](https://github.com/zitadel/nextgen/commit/328d7a3aa2e4192170cc4bf5af4edddb19db5c0b), [`18a313e`](https://github.com/zitadel/nextgen/commit/18a313e1360cfb298b5c04a06696b17b3492d251), [`a625978`](https://github.com/zitadel/nextgen/commit/a625978b24fb01f9e1932096f24f28ee5d780870)]:
  - @zitadel/server@0.11.0
  - @zitadel/api@0.11.0
  - @zitadel/config@0.11.0

## 0.10.0

### Minor Changes

- [#3267](https://github.com/zitadel/nextgen/pull/3267) [`53b5bc6`](https://github.com/zitadel/nextgen/commit/53b5bc6000b45984906002bdc2a77934e915d840) - A command now takes `--dry-run` only when it changes something. A dry run says `Would <verb> <subject> (dry run)`, and its `--json` `data` carries `verb`, `topic` and `id`. The cross-flag errors of `logs`, `start` and `doctor` use oclif's wording.
  
  **Breaking:** a command that only reads, such as `variable get`, `deployment list` or `status`, now refuses `--dry-run` as an unknown flag, and `deploy`, `release create`, `preview` and `env add` headline their dry runs differently. Stop passing `--dry-run` to reads, and match on `data.verb` rather than on the headline text.

- [#3196](https://github.com/zitadel/nextgen/pull/3196) [`229660e`](https://github.com/zitadel/nextgen/commit/229660e3c0865c97e5eee46eb2fd7af624dc5844) - The CLI reports how developers move through its journeys: the setup wizard and OIDC provider setup as flows with their steps and outcomes, and every command's outcome with the facts it knows, such as the sign-in method, the identity provider kind, the access level a grant gives, and the stage and configuration a deploy changed. Nothing is sent without the existing telemetry consent, and no entered value is ever included.

- [#3267](https://github.com/zitadel/nextgen/pull/3267) [`53b5bc6`](https://github.com/zitadel/nextgen/commit/53b5bc6000b45984906002bdc2a77934e915d840) - `--server` is taken only by a command that reads a server, and the commands those suggest next no longer carry it.
  
  **Breaking:** `start`, `stop`, `reset`, `logs`, `tests add`, `skills add`, `upgrade`, `eject` and `branding eject` never used `--server` and now refuse it as an unknown flag. Remove it from scripts that pass it to them.

- [#3378](https://github.com/zitadel/nextgen/pull/3378) [`074a400`](https://github.com/zitadel/nextgen/commit/074a400c74c8929a5b3359fab0fb827c7ed2a8b6) - `zitadel settings oauth enable` turns the project's OAuth authorization server on: it writes `.zitadel/oauth/oauth.json`, the one settings file beside the branding descriptor, and `zitadel deploy` ships it as the release's `oauth` resource. A release without the file leaves the authorization server off. `@zitadel/config` exports the file's `oauthConfigSchema`, its `oauth-settings.json` meta-schema and `OAUTH_FILE_SCHEMA_REF`, and the OpenAPI description of the OAuth settings names the file.

- [#3201](https://github.com/zitadel/nextgen/pull/3201) [`1bae790`](https://github.com/zitadel/nextgen/commit/1bae7903716aa288e1985239190d870753a5b2e8) - A release can declare applications: `POST /releases/build` takes `applications`, served by the deployments of that release ([docs](https://preview.zitadel.com/docs/reference/api/releases/buildRelease)), and a deploy is refused while a declared client's `${{ NAME }}` secret variable has no value, holds a plain value, or holds a secret that is empty or not a string. `GET /applications/revisions/{revision_id}` reads what a release pins, and the console's release detail lists the applications and OAuth settings it pins.
  
  `zitadel deploy` sends the applications under `.zitadel/applications/<slug>.json` with the release, and `deploy --dry-run` shows an added, changed or removed application in its diff. Before anything is uploaded, a deploy refuses a file that breaks the application schema, a client without a `client_id`, a confidential client that does not name its secret as a `${{ NAME }}` variable, two files with one slug, two clients with one `client_id`, and a secret variable another client or a connection names, and it refuses a secret variable the project lacks or holds as a plain value. `setup` copies the schema to `.zitadel/meta/application.json`, so editors check the file's shape. `@zitadel/config` exports `applicationConfigSchema` and `declaredApplicationIssues`.

- [#3371](https://github.com/zitadel/nextgen/pull/3371) [`9765b76`](https://github.com/zitadel/nextgen/commit/9765b76066bc46b9100bf87671d7e427a47f4d50) - Events carry a `correlation_id` that joins the requests of one sign-in, invitation or project claim. `GET /events` ([docs](https://preview.zitadel.com/docs/reference/api/events/listEvents)), `zitadel event list --filter correlation_id=…` and the console's Events search filter by it. A sign-in keeps one ID from its authorization request to its token. An invitation's `journey_id` is that ID. A traced request's event names its trace in `metadata.trace_id`.

- [#3321](https://github.com/zitadel/nextgen/pull/3321) [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb) - Every SDK now has a warning-free API reference that documents each export, prop, event and option, and exports the same names for the same things. Each framework SDK also exports the widgets of its UI SDK from a `./components` entry, so an app imports everything for its framework from one package. The Angular components use signal inputs and outputs.
  
  **Breaking:** the names that carried the alpha codename now say Zitadel: `createNextgenHandle`, `createNextgenOnRequest`, `createNextgenRequestMiddleware`, `createNextgenMiddleware` and `nextgenMiddleware` are `createZitadelHandle`, `createZitadelOnRequest`, `createZitadelRequestMiddleware`, `createZitadelMiddleware` and `zitadelMiddleware`; `NextgenSession` is `ZitadelAuthSession`; `NextgenMiddlewareOptions` is `ZitadelMiddlewareOptions`; `NextgenProvider` is `ZitadelProvider`; `NextgenHandle` is `ZitadelHandle`; in TanStack Start `NextgenRequestOptions`, `NextgenRequestDecision` and `handleNextgenRequest` are `ZitadelRequestOptions`, `ZitadelRequestResult` and `handleZitadelRequest`; the `nextgenAuth` key on `event.locals`, `event.context` and the Qwik shared map is `zitadelAuth`; the internal header is `x-zitadel-auth-token`; the Qwik Router route file is `plugin@zitadel.ts`; and the Nuxt module key and variables are `zitadel` and `NUXT_ZITADEL_*`, `useState("nextgen-auth")` is `useState("zitadel-auth")`, and `runtimeConfig.public.nextgenProxyPath`, `nextgenApiBase` and `NUXT_PUBLIC_NEXTGEN_*` are `zitadelProxyPath`, `zitadelApiBase` and `NUXT_PUBLIC_ZITADEL_*`. A Nuxt app that keeps any old Nuxt name now fails to build or to start instead of losing its `protectedRoutes`. The legacy `__nextgen_session` cookie is no longer handled; the server already refuses that name. The `/__nextgen` proxy path is unchanged. Also: `@zitadel/sdk-tanstack-start/react` is `@zitadel/sdk-tanstack-start/components`; the Angular classes lose their `Component` suffix and need Angular 19 or newer (`zitadel setup` now refuses Angular 17 and 18); their inputs are read-only signals (`input()`), so code that assigned an input directly (`component.project = value`) must bind it in a template or call `setInput`, and code that read it as a plain value reads `component.project()`; `ZitadelLoginProps` and its siblings are one type per widget, and in Angular they are the inputs only; the flow types come from `@zitadel/sdk-core` (`ZitadelFlowPurpose`, `ZitadelFlowStep`, `ZitadelFlowBehavior`) instead of the generated client; every UI SDK no longer re-exports `ZitadelLoginConfig`, `ZitadelLogoutConfig`, `ZitadelSessionConfig`, the `*Handlers` types, `ZitadelNavigationDetail` or the wrapper attribute types (`ZitadelWidgetAttributes`, `WithZitadelWidgetAttributes`, `Zitadel*ReactProps` and `Zitadel*SvelteProps`); the config, handler and navigation types are in `@zitadel/sdk-core/types`; the `./components` entry of `@zitadel/sdk-tanstack-start` no longer re-exports the session, event and widget-name types; and the helper types `ZitadelWidgetName`, `ZitadelWidgetTag`, `ZitadelStandardAttributeName`, `ZitadelStandardAttributes`, `ZitadelStandardAttributeProps` and the `Zitadel*EventMap` interfaces are no longer exported. The `getSession` option type of `@zitadel/sdk-next` is the `@zitadel/sdk-core` type, which is not a breaking change. Angular's `configureZitadel` is now the shared one, which registers the project once and returns the first handle if it is called again with different values. Every exported type of every SDK now carries the `Zitadel` prefix, so it no longer collides with the types of an app or of an auth library. The most visible renames are `AuthResult` to `ZitadelAuthResult`, `AuthState` to `ZitadelAuthState`, `UnauthState` to `ZitadelUnauthState`, `ClientAuthResult` to `ZitadelClientAuthResult`, `ClientSession` to `ZitadelClientSession`, `AuthOptions` to `ZitadelAuthOptions`, `ProxyHandler` to `ZitadelProxyHandler` and `SessionStore` to `ZitadelSessionStore`.
  
  **Breaking in `@zitadel/components`:** a login flow navigates only to an `http` or `https` URL, so a custom-scheme `redirect_uri` such as `myapp://callback` now fails instead of navigating; `ZitadelFlowStep` is now `name`, `purpose`, `notice` and `error`, so code that reads `step.redirect_url` or `step.fields` fails to compile; `ZitadelRuntimeInput` is `ZitadelRuntimeOptions`; and the sanitiser removes every `on*` attribute, also from `zl-*` elements.
  
  **Behavior:** the login redirect of `@zitadel/sdk-qwik-router` is an absolute URL like the other server SDKs, a proxied redirect keeps a path that starts with several slashes on the origin of the app, and the proxy sends the project secret only on a handoff exchange that the browser marks `Sec-Fetch-Site: same-origin`, or, from an older browser that sends no such header, with an `Origin` that names the host of the app, so a page on another site can no longer sign a visitor in as someone else through the proxy. The Nuxt settings `protectedRoutes`, `ignoredRoutes`, `allowedAlgorithms`, `allowedTokenTypes` and `audience` also accept a comma-separated string. Also: an empty `url` or `projectSecret` now counts as unset in every server SDK and falls back to the next source, `projectSecret` is an option of every server SDK except the Nuxt module, and `protectedRoutes` also matches the percent-decoded path, so `/%61dmin` is protected like `/admin`.
  
  **Breaking in `@zitadel/sdk-core`:** `requiresProjectSecret` takes the request headers as a third argument, `validateOpaqueSessionToken` is removed, `checkOpaqueSessionToken`, `serverSessionCookieName` and `sessionCookieName` take one options object, and `getSession` (also the one of `@zitadel/sdk-next`) throws a `ZitadelRuntimeError` with a `code` instead of a plain `Error`.
  
  **Upgrading:** rename these in your app, or scaffold it again; `zitadel upgrade` does not rename them for you. `@zitadel/api` moves from the dependencies of the SDKs to their development dependencies, and no value export changed.

- [#3287](https://github.com/zitadel/nextgen/pull/3287) [`5b51643`](https://github.com/zitadel/nextgen/commit/5b51643162a614f5cde798bd7a138f607624f78f) - `deploy`, `preview` and `doctor` now warn about eight SSO setups that are valid but cannot work as intended: a connection no schema lists, a schema listing a provider no flow offers, a mapping or verification key no schema defines on a connection nobody lists, a mapping target only some schemas define, verified claims that match nothing the pinned schema defines, a register step offering a provider that never creates users, and automatic user creation that can never fill a required property or verify a required unique one. The warnings do not stop a deploy.

### Patch Changes

- [#3434](https://github.com/zitadel/nextgen/pull/3434) [`b07fbe5`](https://github.com/zitadel/nextgen/commit/b07fbe54c36479ff585006c4ff512bcd5983861d) - `zitadel deploy` and `deploy --dry-run` print the diff of `.zitadel/` once on a terminal, as they already did when piped, instead of twice.

- [#3357](https://github.com/zitadel/nextgen/pull/3357) [`2383162`](https://github.com/zitadel/nextgen/commit/2383162fef0f009e47b2fd59849b76a700d2617c) - `invitation create` now says, under the link it prints, that the link is shown only once, as the console does. `--json` output is unchanged.

- [#3366](https://github.com/zitadel/nextgen/pull/3366) [`c7da794`](https://github.com/zitadel/nextgen/commit/c7da79472009113cfdfe0de49cd51cbcdf71834e) - `setup` no longer warns about, or asks to move off, a dev port held by the app's own dev server: a process running in the app's folder is taken for it, so the app stays on the port it is running on. When another process holds the port, the warning now names it (`node (pid 4242)`) and suggests stopping it or running `setup --dev-port` with a free port.

- [#3319](https://github.com/zitadel/nextgen/pull/3319) [`bb0bb9a`](https://github.com/zitadel/nextgen/commit/bb0bb9a14729e7026d476f9564560c54ab0ca742) - The sign-in, register and profile pages that `zitadel setup` scaffolds for Angular, Qwik, Qwik Router, React, Solid, Solid Start, Svelte, SvelteKit, TanStack Start and Vue now centre the Zitadel widget in the window. Before, the card sat against the top edge of the page.

- [#3301](https://github.com/zitadel/nextgen/pull/3301) [`8328cfa`](https://github.com/zitadel/nextgen/commit/8328cfa0bab9b539bad5371575051b91bf6ab2c7) - `zitadel setup` now finishes when you press Enter at every question: after you pick no external sign-in provider, "Would you like to continue without setting up SSO?" has Yes preselected instead of No, which sent you back to the provider list again and again.
- Updated dependencies [[`e96a106`](https://github.com/zitadel/nextgen/commit/e96a1064af04ce779f288a806ede9aca19937c3b), [`054624f`](https://github.com/zitadel/nextgen/commit/054624f867bccdabe5a284fb9fe95934e3ddac2f), [`074a400`](https://github.com/zitadel/nextgen/commit/074a400c74c8929a5b3359fab0fb827c7ed2a8b6), [`f97f7e6`](https://github.com/zitadel/nextgen/commit/f97f7e61e69855e5a1d1ea97db8ab96dfb680f06), [`d0ecae9`](https://github.com/zitadel/nextgen/commit/d0ecae9c6ac6b46f92ccf73f8009fb3190a6f871), [`44f8d9b`](https://github.com/zitadel/nextgen/commit/44f8d9b3a0583517eab198ddd8075e7f9ad12c61), [`9a4c6f2`](https://github.com/zitadel/nextgen/commit/9a4c6f25ef523526661b5da02152a0c49e7e32c8), [`2bb8ff3`](https://github.com/zitadel/nextgen/commit/2bb8ff38016ce390e2de7f11e5af1edeedc18a68), [`b869030`](https://github.com/zitadel/nextgen/commit/b869030d12f39846ba1717ccbc0d985acadfdf20), [`1eb99e9`](https://github.com/zitadel/nextgen/commit/1eb99e90464e7a2a6691b804ce36588ad5a49af1), [`a944d25`](https://github.com/zitadel/nextgen/commit/a944d252289dd3ade13476187c4d48cef1f696be), [`1bae790`](https://github.com/zitadel/nextgen/commit/1bae7903716aa288e1985239190d870753a5b2e8), [`9765b76`](https://github.com/zitadel/nextgen/commit/9765b76066bc46b9100bf87671d7e427a47f4d50), [`d0b5f3f`](https://github.com/zitadel/nextgen/commit/d0b5f3ff053f2faa2f9799c63bd19d777050b1e8), [`1bae790`](https://github.com/zitadel/nextgen/commit/1bae7903716aa288e1985239190d870753a5b2e8), [`1b95cfd`](https://github.com/zitadel/nextgen/commit/1b95cfdfd270d3251ce6df8ed697947758ddea6d), [`7c699e1`](https://github.com/zitadel/nextgen/commit/7c699e18cef5a6806a2aea0b690573bcace19d89), [`478000d`](https://github.com/zitadel/nextgen/commit/478000d0d112b17a98a3f97dec3b0f61a04b97ee), [`59e66d2`](https://github.com/zitadel/nextgen/commit/59e66d27885df30d8f19cb29b275c799ae0dd43b), [`1d947b8`](https://github.com/zitadel/nextgen/commit/1d947b853aaf7ef8c227dff50f6e0a7bfa0b07b1), [`20d1a9f`](https://github.com/zitadel/nextgen/commit/20d1a9f8ffa09eaf630bbb8fcbeb75cff4ae57fb), [`0e71400`](https://github.com/zitadel/nextgen/commit/0e71400dc331fe759fec81bbcad35f96f5d9900a), [`938e678`](https://github.com/zitadel/nextgen/commit/938e6787b788e8a61dae7b88ffde01f6e7a57cc1), [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb)]:
  - @zitadel/api@0.10.0
  - @zitadel/server@0.10.0
  - @zitadel/config@0.10.0

## 0.9.0

### Patch Changes

- [#3252](https://github.com/zitadel/nextgen/pull/3252) [`e15e31c`](https://github.com/zitadel/nextgen/commit/e15e31cb1c830242249d72dbe3671d2877d89a48) - A line the CLI logs for a person, such as the wait for the browser step in `claim`, is no longer written to stdout when it is not a terminal, so a script reading a pipe is given only the command's result. `server console` and `env add` now carry their links and the file they wrote in that result. `--debug` detail goes to stderr when stdout is not a terminal.
- Updated dependencies [[`a106883`](https://github.com/zitadel/nextgen/commit/a106883f23592c2715d74477bcfa0d9b0d5067db), [`15cfcc3`](https://github.com/zitadel/nextgen/commit/15cfcc3e861a584936aac54dd4735b856bf73027)]:
  - @zitadel/server@0.9.0
  - @zitadel/api@0.9.0
  - @zitadel/config@0.9.0

## 0.8.0

### Minor Changes

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - `zitadel api` reads its JSON body from `--file <path>` (or `--file -` for stdin), matching the body flag on the create and update commands and freeing `--input` for a whole invocation as JSON. The flows README that ships into customer projects names the new flag.
  
  **Breaking:** `api --input <path>` is now `api --file <path>`.

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - `version`, `commands`, `which`, `help` and `autocomplete` answer `--json` with the same envelope as every other command, and a flag they refuse is the failure envelope with its exit code instead of oclif's whole error object. They still take their own flags (`commands --hidden`, `--tree`, `--columns`, `help --nested-commands`, `autocomplete --refresh-cache`).
  
  **Breaking:** `version --json` and `commands --json` print their result as the envelope's `data`, and `commands --json` holds its list under `data.result`.

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - A command line the CLI refuses, including a flag typed twice, is one coded failure with the command's help as its next step, like every other failure, and no longer repeats the framework's own error text in the `--json` envelope.
  
  **Breaking:** a script that read `details.original` from such a failure no longer finds it.

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - Every command that prints a list or a record takes `--fields`, and it cuts the records under `--json` as well as the table: `user list --fields id,email --json` and `variable get NAME --fields value --json` return only those paths, and a field the command does not carry is refused with the ones it does.
  
  **Breaking:** `--json` ignored `--fields` before, so a script that passed it and read the whole record must stop passing it.

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - Every command now takes its whole invocation as one JSON document with `--input` (inline JSON, `@file.json` or `-` for stdin), also spelled `--flags-file` and `--cli-input-json`: the keys are the command's flag names, `args` holds the positionals, and only the global flags may stand beside it. A document cannot set `server`, `env`, `env-file`, `project` or `cwd`, so one read from elsewhere cannot point the run's credentials at another server or project; a document that is not JSON is refused without quoting its text, and a file that is not a regular file of at most 8 MB is refused.

- [#2929](https://github.com/zitadel/nextgen/pull/2929) [`7f682da`](https://github.com/zitadel/nextgen/commit/7f682da73d3f38f8fd5f9268b7fafe3e6d13abdb) - `zitadel invitation create`, `list`, `get` and `cancel` invite people into a project with a shareable link, under "Users and access" in `zitadel --help`. `create` asks who the invitation is for and which role it grants, then prints the link, which expires in 72 hours; `--replaces` makes a new link for an earlier invitation. `list` leaves accepted invitations out unless `--status` asks for them, and `--status` can be repeated. `cancel` names who the invitation is for and its role before it asks, removes an expired or declined invitation as well as a pending one, refuses an accepted one with `E_VALIDATION`, and without an id offers the pending, expired and declined invitations to pick from. `create` and `cancel` report an anonymous `invitation_created` or `invitation_cancelled` event once the server confirms, carrying the role and a random journey ID, never a name, an invitation ID or the link; cancelling an expired or declined invitation reports none.

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - `variable get`, `invitation get`, a resource's `get`, and a created or updated resource print the same plain text off a terminal as on one, and `--json` is the one way to get JSON.
  
  **Breaking:** these commands printed JSON when stdout was not a terminal, so a script that parsed it without `--json` must now pass `--json`.

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - An update that sets a field to `null` removes it, so it now asks first on a terminal and needs `--force` when nothing can be asked, as a deletion does, and a refused one sends nothing. Every list also reports `truncated` beside `next_page_token`, `true` exactly when more remain.
  
  **Breaking:** a script that updated with `:=null` must now pass `--force`.

- [#3264](https://github.com/zitadel/nextgen/pull/3264) [`caf1506`](https://github.com/zitadel/nextgen/commit/caf1506f461ffa52996f3811e4aeb3bf25778afe) - `@zitadel/sdk-react` now tells your own components who is signed in: the `useSession()` hook returns the session's status and the user's identity, shares one server read across the page and offers `refresh()`. Outside components, `sessionStore()` gives route guards and loaders the same read, and `getSession()` makes a single one. `zitadel setup` points React apps' agents at the hook.

### Patch Changes

- [#3206](https://github.com/zitadel/nextgen/pull/3206) [`8adf043`](https://github.com/zitadel/nextgen/commit/8adf04326b745d92f37b8de7c0dd07630525a4d5) - `zitadel api` says which server it called and which secret it sent when the server answers `401`, and its help shows how to update a user (`zitadel api updateUser <user_id> -F attributes.age=1`). A secret belongs to the project on one server, so the hint points at `ZITADEL_URL`, `ZITADEL_PROJECT_SECRET`, `--env` and `--env-file`.

- [#3203](https://github.com/zitadel/nextgen/pull/3203) [`0d82cf5`](https://github.com/zitadel/nextgen/commit/0d82cf5f8cde4697b8a53e6d456eb34a6533e605) - `deploy` and `deploy --dry-run` now warn when `theme.light.logo_url` or `theme.dark.logo_url` is a public `https` URL that does not serve an image, and name the field. Before, only the top-level `logo_url` and `hero_url` were checked.

- [#3210](https://github.com/zitadel/nextgen/pull/3210) [`8884826`](https://github.com/zitadel/nextgen/commit/888482697cb5539700206d9c037a25d2be7a6a3c) - `zitadel doctor --fix` restores a missing `.zitadel/secret` from the project's credentials in `.env.development.local` and the origins the server reports, so a deleted secret no longer loops between `doctor --fix` and `setup`, which skips an app that is already set up. When `.env.development.local` does not hold the credentials, the repair says what is missing.

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - `FORCE_COLOR=0` and `FORCE_COLOR=false` now turn colour off, as the variable's convention says, instead of forcing it on.

- [#3183](https://github.com/zitadel/nextgen/pull/3183) [`ac397d4`](https://github.com/zitadel/nextgen/commit/ac397d4e1c059b0f77bda6b9edc79a73e05cdffc) - The CLI names its hosted server once, `preview.zitadel.com`, and reads it everywhere: the default server, the examples and hints, and the check for the hosted cloud. A host under `zitadel.cloud` is no longer taken for the hosted cloud.

- [#3245](https://github.com/zitadel/nextgen/pull/3245) [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d) - An id of `.` or `..`, and a control character in an id or in an `api` path value, is refused as a validation failure before a request is made, and `api` sends a path id without surrounding whitespace.

- [#3033](https://github.com/zitadel/nextgen/pull/3033) [`5901843`](https://github.com/zitadel/nextgen/commit/590184327aaa72270f71d0096b8d525ed6f1b77c) - `zitadel setup` now creates Next.js apps on Next.js 16.4.6 instead of 16.4.2, which lacked the security fixes in 16.4.5, React, Vue, Solid, Svelte and Qwik apps with create-vite 9.3.4, and Qwik Router apps with create-qwik 2.0.0-rc.5.

- [#3205](https://github.com/zitadel/nextgen/pull/3205) [`2cd806d`](https://github.com/zitadel/nextgen/commit/2cd806d52f52252ab9de9b4736a1259eed33fb4a) - `deploy` no longer records a release as built from an uncommitted tree because of a file outside `.zitadel/`. A modified `package.json` or app file leaves the release clean, so the next `deploy --dry-run` still shows a diff.

- [#3181](https://github.com/zitadel/nextgen/pull/3181) [`179776f`](https://github.com/zitadel/nextgen/commit/179776fcc6efff5b5b7d128f726e6a372fd03b26) - A failure of the local server now carries the same hint and next commands from every command, not only the server commands. A malformed runtime record or admin file found in a parent folder points its recovery commands at that folder, a server that no longer answers points `zitadel start` at the folder that recorded it, and the recovery for a malformed admin file removes the file before it resets.

- [#3164](https://github.com/zitadel/nextgen/pull/3164) [`055c0d5`](https://github.com/zitadel/nextgen/commit/055c0d5d1222ab7294dad865d3c5a3e273bc9c74) - A refusal that named a command in its hint, such as a login flow still using a method, the last way to sign in, or `--input -` or `--file -` with nothing piped in, now lists it under `next_commands` too, so it carries the `--cwd`, `--env`, `--env-file` and `--server` the run was given.

- [#3183](https://github.com/zitadel/nextgen/pull/3183) [`ac397d4`](https://github.com/zitadel/nextgen/commit/ac397d4e1c059b0f77bda6b9edc79a73e05cdffc) - `--server` is now declared by the commands that take a server, through one shared definition, rather than by every command. Every command that accepted it still does, with the same help text and the same server resolution, and a failure that comes before the flags are parsed still names the server it was given.

- [#3188](https://github.com/zitadel/nextgen/pull/3188) [`1ed5058`](https://github.com/zitadel/nextgen/commit/1ed50580301384f552a1ffdd7083f422883667c5) - The local server now starts on Windows, which it did not before because its SQLite location was not a valid URI for a drive path. `zitadel setup` scaffolds beside a running local server instead of renaming its `.zitadel` folder, which Windows refuses while the server holds files open, and `zitadel doctor` no longer reports a file mode Windows cannot hold.
- Updated dependencies [[`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`224b845`](https://github.com/zitadel/nextgen/commit/224b8451c3ebd7ffa9c37eccf25e0d47cb9453d8), [`a242dac`](https://github.com/zitadel/nextgen/commit/a242dacc9badeac3a451b89d2c6ef1e81031ccbf), [`7642a50`](https://github.com/zitadel/nextgen/commit/7642a50a60e397af8a3782366b93eb36a2004b4b), [`106a76d`](https://github.com/zitadel/nextgen/commit/106a76d6f6aa13fe6bd5846b0c80884c151f2dfc), [`891ab88`](https://github.com/zitadel/nextgen/commit/891ab88b99c376f89a260a93b14e04aedac057ba), [`f764fd6`](https://github.com/zitadel/nextgen/commit/f764fd69f3fff15a23d46746fc03c99730207f28), [`f764fd6`](https://github.com/zitadel/nextgen/commit/f764fd69f3fff15a23d46746fc03c99730207f28), [`a72fa58`](https://github.com/zitadel/nextgen/commit/a72fa58b120b3bbc90f786d0bd9955ef5b7293ef), [`727e952`](https://github.com/zitadel/nextgen/commit/727e952a78b789189552b2cb77a683711790737c), [`51050fc`](https://github.com/zitadel/nextgen/commit/51050fc1b8d164c0a532db5ced883c887780326d), [`44bd34c`](https://github.com/zitadel/nextgen/commit/44bd34c0a460b658974566bc771af0ae15d041a1), [`8c8514f`](https://github.com/zitadel/nextgen/commit/8c8514f289a6d8b1aad2089a5e177feb50305b6a), [`1ed5058`](https://github.com/zitadel/nextgen/commit/1ed50580301384f552a1ffdd7083f422883667c5)]:
  - @zitadel/config@0.8.0
  - @zitadel/server@0.8.0
  - @zitadel/api@0.8.0

## 0.7.0

### Minor Changes

- [#3094](https://github.com/zitadel/nextgen/pull/3094) [`92df356`](https://github.com/zitadel/nextgen/commit/92df35690cce6e742689556a1b9cce8f02bf9259) - `GET /branding` now pages like every other list: it takes `limit` and
  `page_token` and answers `{ branding: […], next_page_token }`, so a project's
  whole branding history is readable rather than its newest 100 revisions
  ([API reference](https://preview.zitadel.com/docs/reference/api/branding/listBranding)).
  `zitadel branding list` takes `--limit`, `--page-token` and `--all` with it.
  
  **Breaking:** the response of `GET /branding` is an object, no longer a bare
  array. Read the revisions from its `branding` field, and follow
  `next_page_token` for more than one page: a page holds 20 revisions unless
  `limit` asks for up to 100. In `@zitadel/api`, `listBranding` returns that
  object; use `listBranding.all(…)` for every revision. In the Go client,
  `ListBrandingResponse` is a struct with `Branding` and `NextPageToken`.
  `zitadel branding list` prints one page; pass `--all` for every revision.

- [#3160](https://github.com/zitadel/nextgen/pull/3160) [`720e1f2`](https://github.com/zitadel/nextgen/commit/720e1f211f4b6aa1532e7113a40402bfe76dfc26) - `zitadel console` now opens the console of the server a project uses when no local server was started there: a project on the hosted cloud gets `/console/`, and one on a self-hosted server gets `/ui/console/`, instead of the "local server is not running" error that pointed to `zitadel start`. `zitadel claim` on a project that already belongs to a team now prints the link to its console, in the text and as `data.console_url` in `--json`.

- [#3159](https://github.com/zitadel/nextgen/pull/3159) [`1cfbd95`](https://github.com/zitadel/nextgen/commit/1cfbd95008140268ca62a239df4ef929bf64d7e1) - The command list that `zitadel --help` prints is now grouped by the task you are on: Getting started, Local server, Users and access, Sign-in, Project settings, Releases, API and events, and CLI. `doctor` sits with Getting started, `upgrade` with Project settings, and the generated resource commands follow the same groups. The headings are navigation only; no command changed its name or flags.

- [#2379](https://github.com/zitadel/nextgen/pull/2379) [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd) - Only `zitadel setup` draws a chain and a boxed summary; every other command prints its answer at the left margin with one dim footer line saying where it ran, and asks its questions without the gutter.
  
  **Breaking:** what every command prints for a person changed, and so did what a pipe reads from `deploy`, `pull`, `status`, `env` and the lists. `--json` keeps the shape of its envelope, but some `message`, `hint`, `next_actions` and `title` strings were reworded, and a hint that names a command now spells it out as `npx @zitadel/cli@<version> …`.

- [#2379](https://github.com/zitadel/nextgen/pull/2379) [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd) - Every failure reads `Error: <sentence> (E_CODE)`, with the hint under it and the commands to run next under `Next:`. A refused command line is answered in the CLI's own words, with its help offered under `Next:`, and cancelling says one word, `Cancelled`, everywhere. A failing command also says which project and server it failed against.
  
  **Breaking:** the code moved from the front of the failure line to the end, so anything that reads stderr for `Error E_…:` must read `Error: … (E_…)`. `--json` and the exit codes keep their shape.

- [#3037](https://github.com/zitadel/nextgen/pull/3037) [`c21a99e`](https://github.com/zitadel/nextgen/commit/c21a99e07aa58eeb9c14d7cf3ed5b09cdd669f69) - `zitadel release revoke` on a release an origin still serves now names the first three origins that serve it, each with its kind and deployment, and counts the rest. It suggests `deploy` or `deployment rollback` for a primary origin and `preview rm` for the first three previews.
  
  **Breaking:** with `--json`, the refusal's `details` is now `{ release_id, origins }`, listing every serving origin as `{ origin, deployment_id, kind }`, instead of the server's `status`, `url` and `body`. Read the origins from `details.origins` instead of `details.body.details.origins`.

- [#3109](https://github.com/zitadel/nextgen/pull/3109) [`80fc7e8`](https://github.com/zitadel/nextgen/commit/80fc7e8855d10e0127875c67bea19754864b4b79) - Every `zitadel` resource command names its resource in the singular, as
  `zitadel release`, `zitadel deployment` and `zitadel variable` already did:
  `zitadel user list`, `zitadel policy test`
  ([CLI reference](https://preview.zitadel.com/docs/reference/cli)). The plural
  of every noun still runs the same command, so `zitadel users list` keeps
  working; help, completion and the reference show only the singular.
  
  **Breaking:** nothing you type stops running, but what the CLI prints names
  the singular whichever spelling you typed. With `--json`, the envelope's
  `command` is `user:list` where it was `users:list`, and the `topic` that
  `zitadel resources` and a `--dry-run` report is `user`, for `users`, `teams`,
  `sessions`, `events`, `grants`, `idps`, `projects`, `schemas`, `policies` and
  `flow-definitions` alike. `zitadel commands` lists the singular ids only. A
  script that compares one of those values needs the new name. A plural typed
  alone, such as `zitadel users`, no longer prints that topic's help: it fails
  as an unknown command and names `zitadel user --help` as its next command.

- [#3059](https://github.com/zitadel/nextgen/pull/3059) [`edfbdf6`](https://github.com/zitadel/nextgen/commit/edfbdf67ff1d5ecfb3925bcad4069f755cd6d524) - `zitadel tests add` adds end-to-end tests to a Next.js app that `zitadel setup` wired up: a Playwright config on `@zitadel/testing`, a test of the sign-in, a test that starts signed in, and a `test:e2e` script. Each run boots its own Zitadel server; `setup` still installs no test tooling: https://preview.zitadel.com/docs/guides/test-your-app

- [#3082](https://github.com/zitadel/nextgen/pull/3082) [`a958163`](https://github.com/zitadel/nextgen/commit/a958163f9b7939bed707bc6f211f3a2468ce99ca) - The Vite dev proxy `setup` writes for React, Vue, Solid, Svelte and Qwik reads the server's address from `ZITADEL_URL`, falling back to the server setup ran against, so a test run can point the app at its own server. See [Test your app](https://preview.zitadel.com/docs/guides/test-your-app#other-frameworks).
  
  **Upgrading an app set up before:** `doctor --fix` updates its proxy. With the app's env files unchanged it reaches the same server; a `ZITADEL_URL` the shell or CI exports now applies.

- [#3154](https://github.com/zitadel/nextgen/pull/3154) [`c7efb90`](https://github.com/zitadel/nextgen/commit/c7efb9008b11b8bf3c9985a97db4ed91f7303d37) - `zitadel deployment list` shows each deployment's `kind` (primary or preview) and, for a live preview deployment, the live expiry of its preview, which is empty for any other deployment. `--plain` rows gain these two columns at the end.

- [#3027](https://github.com/zitadel/nextgen/pull/3027) [`f666929`](https://github.com/zitadel/nextgen/commit/f66692920e7d324dd74c33b7272de86b6424e4b7) - Events now carry `user_id`, the user they concern whoever acted, and `GET /events?user_id=…` lists what happened to one account from an index: sign-ins with rejected passwords, sessions, credentials and changes ([Events](https://preview.zitadel.com/docs/reference/api/events)). `zitadel event list --filter user_id=…` and the console's User filter read it. Events recorded before the upgrade have no `user_id`.

- [#2943](https://github.com/zitadel/nextgen/pull/2943) [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd) - Flow definitions no longer take a `status`: every flow a release pins is served, and the release alone decides which flows are live.
  
  **Breaking:** a flow definition that still sends `status` is refused. Delete the `"status"` line from each file in `.zitadel/flows/` before the next `zitadel deploy`. A `draft` flow is served as soon as a release pins it, including a release deployed before the upgrade, so move a draft out of `.zitadel/flows/` and deploy before upgrading if it should stay off.

- [#3007](https://github.com/zitadel/nextgen/pull/3007) [`b66b18f`](https://github.com/zitadel/nextgen/commit/b66b18f08de82f858fa5e3a8d4f703e4476e51e4) - API operation names now follow one scheme: a camelCase verb and the resource
  they act on, with no `ById` suffix, and every path parameter names its
  resource (`{schema_id}` instead of `{id}`). No URL or request changes on the
  wire ([API reference](https://preview.zitadel.com/docs/reference/api)).
  
  **Breaking:** 34 operations are renamed, and with them the `@zitadel/api`
  functions and types, the Go client's methods (`go.zitadel.com/zitadel/v5`),
  the names `zitadel api` takes and the API reference page URLs (the old pages
  redirect). `GetUserByID`, `PatchUserByID` and `DeleteUserByID` are `getUser`,
  `updateUser` and `deleteUser`; the other `…ById` reads drop the suffix;
  `getVariables` and `updateVariables` are `listVariables` and `setVariables`,
  `getDeploymentVariables` is `listDeploymentVariables`; `deleteTeam` is
  `deactivateTeam`; `patchMyUser` and `patchProject` are `updateMyUser` and
  `updateProject`; passkey registration is `createUserPasskeyRegistration` and
  `completeUserPasskeyRegistration`; the claim operations are
  `createProjectClaim`, `getProjectClaimStatus`, `completeProjectClaim` and
  `getProjectClaimWindow`; `addOrigin`, `removeOrigin`, `listPreviews` and
  `removePreview` are `addProjectOrigin`, `removeProjectOrigin`,
  `listProjectPreviews` and `removeProjectPreview`; `issueChallenge`,
  `verifyChallengeProof` and `createHandoff` are `createAuthAttemptChallenge`,
  `verifyAuthAttemptChallenge` and `createAuthAttemptHandoff`; and the writes
  that publish a revision are `publishSchema`, `publishFlowDefinition`,
  `publishBranding`, `publishIdp` and `publishApplication`. Rename the calls in
  your code; `zitadel api ls` lists the current names.

- [#3054](https://github.com/zitadel/nextgen/pull/3054) [`95e3594`](https://github.com/zitadel/nextgen/commit/95e359410545820646d25649a79faeaa2ea2f86f) - The SDK READMEs and the `zitadel` CLI's agent skill now point at `@zitadel/testing`, the test kit that runs your app's end-to-end tests against a real local Zitadel server. A new guide shows how to sign seeded users in, start tests signed in and test passkeys: https://preview.zitadel.com/docs/guides/test-your-app

- [#2839](https://github.com/zitadel/nextgen/pull/2839) [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce) - `zitadel setup` now writes the sign-up policy, `.zitadel/policies/user.create.json`, beside the password policy. It names the challenge every password or passkey sign-up solves, Zitadel's built-in proof of work, which applies with or without the file. Deploy it like any [policy](https://preview.zitadel.com/docs/guides/deploy#policies); `POST /policies` and `zitadel policy test` take `user.create` too.

### Patch Changes

- [#3003](https://github.com/zitadel/nextgen/pull/3003) [`4e35e73`](https://github.com/zitadel/nextgen/commit/4e35e73b7de0d186634833ca6b36b32c347db857) - `zitadel api` calls the server your project's environment names (`ZITADEL_URL`, as every other project command reads it) and takes `--env` and `--env-file`. It used to call the cloud unless you passed `--server`, sending a local or self-hosted project's secret there.

- [#3114](https://github.com/zitadel/nextgen/pull/3114) [`bce4a0a`](https://github.com/zitadel/nextgen/commit/bce4a0a90da02219ec834783ab2c1e67f0d1a3fa) - `zitadel setup` no longer writes your project's ID into an Angular app's `src/app/app.ts`. The app imports it from a git-ignored `src/app/zitadel-project.ts`, which `zitadel-ng.cjs` writes from `ZITADEL_PROJECT_ID` (environment or `.env.local`) when your `npm run dev`, `build` and `test` scripts run `ng`, rewriting it only when the ID changes. Build with `npm run build`, not `ng build`.

- [#3062](https://github.com/zitadel/nextgen/pull/3062) [`8646178`](https://github.com/zitadel/nextgen/commit/86461786e472cfd9de4db5bea9480e1475ebd6be) - The `git commit` that `zitadel deploy` suggests now quotes its message and directory the way every other suggested command does, so a message written over several lines stays one word you can paste, and a plain directory is no longer quoted.

- [#3062](https://github.com/zitadel/nextgen/pull/3062) [`8646178`](https://github.com/zitadel/nextgen/commit/86461786e472cfd9de4db5bea9480e1475ebd6be) - `zitadel eject` now suggests removing the SDK with the project's own package manager, such as `pnpm remove @zitadel/sdk-next`, instead of always suggesting `npm uninstall`.

- [#2379](https://github.com/zitadel/nextgen/pull/2379) [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd) - `zitadel variable list`, `origin list`, `env list` and `resources` answer an empty result with `No <things> found.`, like every other list. A blank display name, client id or client secret is reported as empty rather than as an instruction to type one; it reaches `--json` only as an error `message`.

- [#3071](https://github.com/zitadel/nextgen/pull/3071) [`d5fc33d`](https://github.com/zitadel/nextgen/commit/d5fc33d02ac7123ccdd983f695d877103c543c8d) - The update check that `zitadel doctor` and `zitadel --version` run asks the npm registry again within the hour after a lookup that failed, instead of waiting a day, so one failed request no longer hides a new release. `zitadel upgrade` now also tells you to check that the registry serves the release's dist-tag when the registry answers but does not name the latest release.

- [#3163](https://github.com/zitadel/nextgen/pull/3163) [`5294e9b`](https://github.com/zitadel/nextgen/commit/5294e9bf7ba5281115f7b70373dc6da7067ed170) - A configuration that holds a client secret as a value now answers with the `variable set` command to publish it under `next_commands`, where the hint used to carry the command inside its sentence, so the command is rendered with the environment the deploy addressed like every other suggestion.

- [#3171](https://github.com/zitadel/nextgen/pull/3171) [`26bc885`](https://github.com/zitadel/nextgen/commit/26bc885e727b02cd4c339e4af6bea01084d85b0d) - `zitadel stop --all` no longer stops a process just because its command names `zitadel-server.js`, such as `tail -f` or an editor open on that file: only a JavaScript runtime running the script counts. It also reads each process's whole command, so a server installed under a long path is no longer missed when `COLUMNS` is set. The server question in `zitadel setup` now lists a local server another CLI release started as unavailable and says to restart it, where it used to offer it and fail halfway, and a custom URL typed there is checked and shortened to its origin the way `--server` is. Two `zitadel start` runs in one directory can no longer report the local admin credential as malformed while the other is still writing it, and a start that died while clearing a stale start lock no longer lets two later starts run at once.

- [#2379](https://github.com/zitadel/nextgen/pull/2379) [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd) - Commands answer in the same words, and every confirmation about a project names the project and the server it acts on, for example `Remove FOO from project proj_1 on api.zitadel.cloud?`. The first release `setup` or `env add` creates is now recorded as "Initial deployment from setup" or "…from env add".

- [#3116](https://github.com/zitadel/nextgen/pull/3116) [`ebf146d`](https://github.com/zitadel/nextgen/commit/ebf146d0459409c837c35cac4d8b702119999e54) - The `@zitadel/cli` README on npm documents the commands the CLI has now. Its command reference had fallen behind, and its guide still told you to run `zitadel plan` and `zitadel apply`, which `zitadel deploy` replaced.

- [#3090](https://github.com/zitadel/nextgen/pull/3090) [`3d773d7`](https://github.com/zitadel/nextgen/commit/3d773d7467bb5c498720a7968216e70752228cca) - `zitadel setup` no longer leaves `.env.example` git-ignored in SvelteKit, Nuxt and SolidStart apps, and `zitadel doctor --fix` un-ignores it in apps an earlier setup left that way.

- [#3103](https://github.com/zitadel/nextgen/pull/3103) [`02c5ece`](https://github.com/zitadel/nextgen/commit/02c5ecec3885e958838b509ad7068a0d1509cea7) - `zitadel setup --framework nuxt`, `angular` and `tanstack-start` now install dependencies once, after adding the SDKs, and not at all with `--skip-install`; the framework's own generator no longer runs an npm install of its own first.

- [#3113](https://github.com/zitadel/nextgen/pull/3113) [`999040c`](https://github.com/zitadel/nextgen/commit/999040c0fbfd5b1998f3d768f22c7f507b86d064) - `zitadel setup --framework tanstack-start` now generates a new app's `src/routeTree.gen.ts` after installing and commits it with the routes it adds, so the app type-checks right away and its first dev run leaves the git working tree clean.

- [#3150](https://github.com/zitadel/nextgen/pull/3150) [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0) - `zitadel setup` writes the Vite import it adds `loadEnv` to as formatters print it, `import { defineConfig, loadEnv } from 'vite'`, so a formatter no longer rewrites that line in your app.

- [#3014](https://github.com/zitadel/nextgen/pull/3014) [`b4250a0`](https://github.com/zitadel/nextgen/commit/b4250a0f3e6df4cdcc00ae28fe40157267c6355d) - Every command the CLI suggests running next (`next_commands`, the `Next:` lines, the retry a refusal names) now carries the `--cwd`, `--env`, `--env-file` and `--server` the run was given, and a retry or a dry run's real command keeps every flag the run was typed with except the ones that only say how it answers (`--json`, `--non-interactive`, `--no-color`, `--verbose`, `--debug`, `--no-telemetry`). Suggestions name flags by their long form (`deploy --message '<what changed>'`, not `-m`), and a placeholder value is quoted so a shell does not read it as a redirection (`--client-id '<client-id>'`).

- [#3088](https://github.com/zitadel/nextgen/pull/3088) [`d3f1cc3`](https://github.com/zitadel/nextgen/commit/d3f1cc312f6595875e87f326bf34cb35cce53903) - `zitadel setup --framework sveltekit` now installs dependencies once, after adding the SDKs, and not at all with `--skip-install`; it no longer has `sv create` run an npm install of its own first.

- [#3010](https://github.com/zitadel/nextgen/pull/3010) [`dba0293`](https://github.com/zitadel/nextgen/commit/dba029359521c837befd220ca33b7460399745d4) - A `zitadel` command that does not exist now fails like every other command: under `--json` it prints one `E_VALIDATION` error envelope on stdout, naming the command and suggesting the `--help` of the commands it was close to and of its topic, instead of printing nothing. It still exits 127; an extra word after a command that exists exits 3, as that command's other refusals do. On a terminal it no longer asks "Did you mean …?" and offers to run a different, possibly destructive, command with your flags dropped; it prints the error and names the close matches to type.

- [#3062](https://github.com/zitadel/nextgen/pull/3062) [`8646178`](https://github.com/zitadel/nextgen/commit/86461786e472cfd9de4db5bea9480e1475ebd6be) - The CLI now finds the package manager of an app inside a workspace from the repository's root, where a workspace keeps its lockfile and `packageManager` field, so `setup`, `upgrade`, `doctor` and `eject` use and suggest `pnpm`, `yarn` or `bun` for a member app instead of falling back to npm. It never reads above the repository, or above a project that is in none.

- [#3150](https://github.com/zitadel/nextgen/pull/3150) [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0) - Update dependencies to their latest minor and patch releases.

- [#3084](https://github.com/zitadel/nextgen/pull/3084) [`050f361`](https://github.com/zitadel/nextgen/commit/050f361d28a0e6f900bc00e47a461b0938cd54e1) - A deployment's targets no longer declare `expires_at`. The server never returned it; a preview's expiry is on `GET /projects/{project_id}/previews`.
  
  `zitadel deployment rollback` and the diff and lockout checks of `zitadel deploy` now read a deployment's `kind`, so a preview deployment is no longer taken for a primary one. `zitadel preview` reports each URL's expiry from its live preview.
  
  **Breaking:** in the Go client, `api.DeploymentTarget` has no `ExpiresAt` field. In `@zitadel/api`, a deployment target has only `origin`.

- [#3003](https://github.com/zitadel/nextgen/pull/3003) [`4e35e73`](https://github.com/zitadel/nextgen/commit/4e35e73b7de0d186634833ca6b36b32c347db857) - `zitadel event list --fields` and `event get --fields` accept every event type's payload fields, such as `payload.operation_id` and `payload.status` for an API request. Only the `variable.set` payload's fields were accepted before.

- [#2882](https://github.com/zitadel/nextgen/pull/2882) [`7adc978`](https://github.com/zitadel/nextgen/commit/7adc9786b1361b5dad97c7fea9900dee162761e5) - `zitadel setup` creates Nuxt, Angular, SvelteKit, SolidStart and TanStack Start apps with a tested release of each framework's CLI, and Nuxt apps from a fixed copy of the Nuxt starter, instead of whatever was released last, so a broken upstream release no longer breaks setup on the day it ships.

- [#2881](https://github.com/zitadel/nextgen/pull/2881) [`8ff8273`](https://github.com/zitadel/nextgen/commit/8ff8273110523e15480118027b97b68ae3bbe3f6) - The package READMEs, the test kit's hints for running inside this repository, and the CLI skill's login-UI reference name the repository's Turborepo commands instead of moon's.
- Updated dependencies [[`eedebf1`](https://github.com/zitadel/nextgen/commit/eedebf10695859770992487f65bdd73a1acb8ac4), [`faac989`](https://github.com/zitadel/nextgen/commit/faac989cf8b4a471d68bb0ee2b60314aa65b578a), [`39ebc7f`](https://github.com/zitadel/nextgen/commit/39ebc7f5e38762340a1e28294796026d7f4356bb), [`92df356`](https://github.com/zitadel/nextgen/commit/92df35690cce6e742689556a1b9cce8f02bf9259), [`0c5c523`](https://github.com/zitadel/nextgen/commit/0c5c523d267b61b631f047ec4e29d8c0278ef462), [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd), [`80fc7e8`](https://github.com/zitadel/nextgen/commit/80fc7e8855d10e0127875c67bea19754864b4b79), [`7d82e59`](https://github.com/zitadel/nextgen/commit/7d82e595668f8b91378959bcd12f54ceb248f0d2), [`dfe9169`](https://github.com/zitadel/nextgen/commit/dfe9169e00c99e916c0cc60bf9cc62c892968bd8), [`4bd942e`](https://github.com/zitadel/nextgen/commit/4bd942e38cc6d2f7154279a4c197354037a4eda0), [`6cb0c1a`](https://github.com/zitadel/nextgen/commit/6cb0c1ab82432a54bf92475472bb839957d420ef), [`2e61fba`](https://github.com/zitadel/nextgen/commit/2e61fba8250e1e2600d09b848d7b244b89d40941), [`456d3d9`](https://github.com/zitadel/nextgen/commit/456d3d946af2083573d290ab9d6121fd504405b5), [`5b75eaa`](https://github.com/zitadel/nextgen/commit/5b75eaaed0f6b80514a13113f02a156d72230d54), [`c491222`](https://github.com/zitadel/nextgen/commit/c491222d48895057f74c82f365ef1f22492ae57b), [`4ecf004`](https://github.com/zitadel/nextgen/commit/4ecf00413e988557fce239821e85b2e931a6727b), [`19261be`](https://github.com/zitadel/nextgen/commit/19261bebe79c6c7f29df0a62d5bbe5aab9cbde54), [`abe0207`](https://github.com/zitadel/nextgen/commit/abe02078fe2d7679a0bf76f7121ee74059e076fb), [`4b443a1`](https://github.com/zitadel/nextgen/commit/4b443a17c11297dcb17d613ccb70e744ff3d9009), [`e40ac5a`](https://github.com/zitadel/nextgen/commit/e40ac5ac081267db7dacbbd5ed9d27cb7c525212), [`9b92c49`](https://github.com/zitadel/nextgen/commit/9b92c49f2d16ec61a5065230824f3ccb95622562), [`46eeae1`](https://github.com/zitadel/nextgen/commit/46eeae170a68aa7796eaa28960184b96bc39d399), [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0), [`050f361`](https://github.com/zitadel/nextgen/commit/050f361d28a0e6f900bc00e47a461b0938cd54e1), [`0860713`](https://github.com/zitadel/nextgen/commit/086071351ac81424f2b53e810d1173dd8389cd9e), [`3d6fba7`](https://github.com/zitadel/nextgen/commit/3d6fba7485989700f730319527f494899df6ab1a), [`7c6fa14`](https://github.com/zitadel/nextgen/commit/7c6fa14003f4c43dcb6312f662afc3bb21b9a41c), [`f666929`](https://github.com/zitadel/nextgen/commit/f66692920e7d324dd74c33b7272de86b6424e4b7), [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd), [`adf0112`](https://github.com/zitadel/nextgen/commit/adf0112b58fab5c5fb6eba233680a74f9a566d32), [`9ffa302`](https://github.com/zitadel/nextgen/commit/9ffa302ac7c5b063fe1abe061ebd0ffba1c72728), [`c53fade`](https://github.com/zitadel/nextgen/commit/c53fadeb520321da33e3a71bc0415e1f29ee95fe), [`02a415d`](https://github.com/zitadel/nextgen/commit/02a415d6dd4d53d731c6b6775d4f0c72ced7e90c), [`f6eada4`](https://github.com/zitadel/nextgen/commit/f6eada4fb23fafe1d59301afbf76cde631f01c30), [`15afc63`](https://github.com/zitadel/nextgen/commit/15afc6395b3f0f07a0578a2235c32c371fdfd5ab), [`b66b18f`](https://github.com/zitadel/nextgen/commit/b66b18f08de82f858fa5e3a8d4f703e4476e51e4), [`06d55b4`](https://github.com/zitadel/nextgen/commit/06d55b49e70b3193da5cc2bb668134772707488e), [`9379df0`](https://github.com/zitadel/nextgen/commit/9379df0c077481ac9eecaa24d292239241422355), [`d74c989`](https://github.com/zitadel/nextgen/commit/d74c989193ff87eca616365a0d5c66d1f5c3466c), [`7d1dfa6`](https://github.com/zitadel/nextgen/commit/7d1dfa61b17b31c576eeb114eadd9bcb1662e696), [`83b3cfb`](https://github.com/zitadel/nextgen/commit/83b3cfbfe6624a3ae0471b11293267b4388a88a8), [`8bac5fd`](https://github.com/zitadel/nextgen/commit/8bac5fde36160591dbff98e8d79be4d030484469), [`d2a7120`](https://github.com/zitadel/nextgen/commit/d2a7120caea4ee433f67d29616d645fc85741a42), [`a041cf6`](https://github.com/zitadel/nextgen/commit/a041cf6c66518402d43981ee76092e51365e189f), [`dea482f`](https://github.com/zitadel/nextgen/commit/dea482fe7c6778d312015c264c31068043596f9c), [`4e5152b`](https://github.com/zitadel/nextgen/commit/4e5152be02f1cd2659aafaf3202770a7a93f5d76), [`e81ee75`](https://github.com/zitadel/nextgen/commit/e81ee75a40bb9e91f2894266c64a3b8a24d6dc5e), [`e81ee75`](https://github.com/zitadel/nextgen/commit/e81ee75a40bb9e91f2894266c64a3b8a24d6dc5e), [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce)]:
  - @zitadel/server@0.7.0
  - @zitadel/api@0.7.0
  - @zitadel/config@0.7.0

## 0.6.0

### Minor Changes

- [#2889](https://github.com/zitadel/nextgen/pull/2889) [`4860117`](https://github.com/zitadel/nextgen/commit/486011736d8891f7527ae684b15b6b295fa8ad38) - Every command now reads, checks and writes `.zitadel/` through one configuration library, so they all hold the files to the same rules and refuse with the same errors. `@zitadel/config` adds `referencedClientIdVariable` and `referencedClientSecretVariable`, which read a credential reference as the variable it names.
  
  **Breaking:** `deploy`, `preview` and `release create` refuse an invalid configuration with one `E_VALIDATION`, "Configuration validation failed (N issues)", whose `details.issues` lists `{rule, path, steps?, message}`; the separate "Flow validation failed", "SSO configuration is not consistent" and "Missing environment variables" errors and the `handle` and `step` fields are gone, a missing variable is an `environment/missing-variable` issue for each file that references it, and warnings name the file. `setup` writes the configuration and publishes it in its first deploy instead of creating each resource on its own. When that deploy is refused, `setup` still succeeds, keeps the project and files, and suggests `deploy`. The `auth-method` commands refuse when any file under `.zitadel/` does not parse, fails its contract or fails the per-file checks `deploy` makes (a literal `client_secret`, a branding template or `$file` that cannot be read, an unknown connection field, endpoint problems), even a file the command does not change, and refuse to write or remove a file whose path resolves outside `.zitadel/`, through a symlink for one. `auth-method` results report `notices` instead of `kept` and `untouched`. New `.zitadel/state.json` files have no `resources` section, so an older CLI fails on them. `setup`, `branding eject` and `doctor --fix` never replace a `.zitadel/meta/` schema when the project pins a newer `@zitadel/*` package. `doctor`'s schema check validates every file under `.zitadel/`. `auth-method sso enable` now keeps a provider route it did not write and says so, instead of resetting it. `deploy` no longer only warns when a release would leave existing users unable to sign in: it asks first, and a non-interactive run, `deploy --dry-run` included, refuses with `E_CONFIRMATION_REQUIRED` unless it is given the new `--force`. A lockout check that could not finish still only warns. Deploy's lockout check no longer follows a transition into another flow, and a literal `client_secret` is refused by the `connection/literal-secret` rule. `deploy` also refuses a schema or flow step that lists the same provider twice (`sso/duplicate-provider`), a connection with a field its contract does not know (`sso/unknown-connection-field`) and a claim name with surrounding whitespace (`sso/claim-name-whitespace`). It warns about a claim whose scope the connection does not request (`sso/claim-needs-scope`), a claim mapped to a property of another type (`sso/claim-type-mismatch`), a verification source that is not a boolean claim (`sso/verification-source-not-boolean`) and a subject claim that can change (`sso/subject-claim-unstable`).
  
  `doctor`'s schema check may list the project's connections on the server, using `zitadel.json` and `.zitadel/secret`, when `sso/subject-claim-unstable` could apply; it and `deploy` leave that warning out when the listing cannot be read, and `doctor` checks no environment, so `environment/missing-variable` is `deploy`'s alone. A flow is matched to a local schema by `objectType`, `$id`, the id in `.zitadel/state.json` or the file name at the end of its `user_schema` URL, so flow and SSO rules can apply where they did not. `pull` refuses before it writes anything for an unsafe handle, two broken files holding one handle or two pinned handles resolving to one file. `setup --dev-port` lists providers by connection slug and stops when `.zitadel/idps` cannot be read, and `policies test` reports an invalid policy file in `details.issues`. A file under `.zitadel/` that cannot be written because a directory it needs is a file is refused with `<path> cannot be written (ENOTDIR)` and a hint to remove that file. A directory where a file is to be removed is refused with `<path> cannot be removed (EISDIR)`. A file under `.zitadel/` that is not valid JSON is refused with its path and the line and column of the error, such as `.zitadel/branding/branding.json: cannot be parsed: invalid JSON at line 5, column 18`, and never with a piece of the file.

- [#2176](https://github.com/zitadel/nextgen/pull/2176) [`75139be`](https://github.com/zitadel/nextgen/commit/75139be2963e6d0fa2f9c6d786dca7fa50150e31) - `auth-method sso enable` now describes a provider's connection as a short notice, and `sso enable --dry-run` shows it too; `setup` adds the same description to its closing box. It reads as sentences: one line per user attribute saying which claim fills it and what verifies it; the scopes the connection requests; the attributes the signing-in schemas define that no claim fills yet, each marked required or optional; and which user schemas sign in through the connection, so a mapping change says who it affects. `sso enable` no longer prints a separate list of claim mappings. `--json` reports the connection's `claim_mapping`, `verified_claims`, `scopes`, `unmapped` and `used_by` in `data.sso[]` from `setup` and in `data.connection` from `sso enable`.

- [#2687](https://github.com/zitadel/nextgen/pull/2687) [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b) - User attributes must now match their schema's `format`. Creating a user, patching one and signing up all refuse a value like `not-an-email` for a `format: email` property, with `attributes_invalid` naming the attribute, so `zitadel users create` and `users update` do too. This covers the standard JSON Schema formats, such as `email`, `uri`, `uuid`, `date` and `date-time`. Any other format, such as `phone`, stays a label.
  
  **Breaking:** values stored before this change get no exception. A patch to a user holding a value that fails its `format` is refused until the same request corrects it, and a stored identifier that fails its `format` no longer signs in or starts recovery. Correct such values through `PATCH /users/{id}` or `zitadel users update`.
  
  In a login flow, a blank optional field with a format counts as unset, and a `date-time` field gets a date and time input.
  
  A `--user-file` document that creates a user with a bad value now stops the server from starting.

- [#2688](https://github.com/zitadel/nextgen/pull/2688) [`d4e7203`](https://github.com/zitadel/nextgen/commit/d4e720361e3428eb0454aafff9c0d37e89ad2824) - Find a user by the start of the value they carry as `identifier`: `POST /users/query` and `zitadel users list --filter` accept `identifier` with the new `starts_with` operation, and the Console's Users list has a search field that uses it across every page. The match ignores case, is answered from an index, and returns the users ordered by identifier. A filter value containing a NUL byte or invalid UTF-8 now answers 400 on any text filter.

- [#2957](https://github.com/zitadel/nextgen/pull/2957) [`fbb6680`](https://github.com/zitadel/nextgen/commit/fbb66804cec65e2ee87ae43ae7693b9a57570f93) - `variable resolve` now takes an optional deployment id, so `zitadel variable resolve dep_...` shows the variables that deployment froze, live or not. Without it the command reads the live deployment as before. A deployment id together with `--origin` is refused, since the id already says which deployment to read.

### Patch Changes

- [#2905](https://github.com/zitadel/nextgen/pull/2905) [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e) - A value the API spec refuses by pattern (an ID, a slug, a URL, a colour or a font stack) is now refused in plain words that say what a valid value looks like, in place of a raw regex.

- [#2905](https://github.com/zitadel/nextgen/pull/2905) [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e) - `deploy` now says each refused branding value once, at its own field and in plain words (a font URL, a font stack, a logo URL or a palette colour), instead of a raw regex or a `(root)` finding, and still says so when another field in the file is also wrong.

- [#2917](https://github.com/zitadel/nextgen/pull/2917) [`a886e61`](https://github.com/zitadel/nextgen/commit/a886e611089d469bae832a6cc8186c31749ba8bc) - `deployment get`, `deployment rollback`, `deployment create --release`, `release revoke`, and the generated `users`, `sessions` and `release` commands that take an id, now refuse a value that is not the kind of id they take, such as a release id given to `deployment rollback`, before they ask for confirmation or call the server. Surrounding whitespace around an id is trimmed, including for `claim --challenge-id`, and a value that is not a valid id is refused with a message saying what one looks like.

- [#2979](https://github.com/zitadel/nextgen/pull/2979) [`8229cdb`](https://github.com/zitadel/nextgen/commit/8229cdb9fb46bc093d2af785026785f37685c1ec) - `zitadel auth-method sso enable` now prints the callback URI to register with the provider for each deployed origin of the project, and a note for each preview origin pattern, since providers take no wildcards. Previously it printed only the local development callback URI, so sign-in failed on the deployed app and its previews.

- [#2940](https://github.com/zitadel/nextgen/pull/2940) [`c2350c9`](https://github.com/zitadel/nextgen/commit/c2350c9a0c60482326c0c57ccee3296222e7d923) - The console has a Logs screen: a project's events, newest first. Opening it swaps the sidebar for Logs' own list of views (audit events, API requests, all) and filters (time range, category, type, actor, resource, request, session, login flow), and a search field takes an ID or an event type. `GET /events` and `GET /events/{id}` now accept the console's session cookie. `GET /events` answers its filters from indexes instead of reading every event, and matches a combination no index holds over a bounded number of events per request: such a page can hold fewer events than `limit`, or none, and still carry `next_page_token` ([Events](https://preview.zitadel.com/docs/reference/api/events)). `zitadel events list` names the next page under an empty one.
  
  **Upgrading:** the migration builds seven indexes on `events`. On Postgres it builds them without blocking writes, and takes longer the more events you keep. A client that stopped at the first short or empty page of `GET /events` must follow `next_page_token` until a response has none.

- [#2721](https://github.com/zitadel/nextgen/pull/2721) [`40f0426`](https://github.com/zitadel/nextgen/commit/40f042651e5845b5257805b41ae169810fd9a4b4) - When `zitadel deploy` is refused over a connection, the line now names the field it may not change, such as `oidc.issuer`, or the endpoints it left out.

- [#2965](https://github.com/zitadel/nextgen/pull/2965) [`180ff09`](https://github.com/zitadel/nextgen/commit/180ff090bda4c96ae14b867371082faf8843dda0) - `GET /events` filters API requests by `operation_id` and by `status_class` (`4xx` and `5xx` are the failed requests), and answers these and `entity_type` from an index, so their pages fill however many other events the project holds ([Events](https://preview.zitadel.com/docs/reference/api/events)). `zitadel events list` takes both as `--filter`. Requests recorded before the upgrade are not matched by the two new filters.
  
  **Upgrading:** the migration adds two columns and three indexes to `events`. On Postgres it builds the indexes without blocking writes, and takes longer the more events you keep.

- [#2556](https://github.com/zitadel/nextgen/pull/2556) [`94691fb`](https://github.com/zitadel/nextgen/commit/94691fb75101efb5c2ee48130c216631aa3d20be) - `zitadel deployment rollback` and the console now name the origins a rollback stops or starts serving ([Roll back a deploy](https://preview.zitadel.com/docs/guides/deploy#roll-back-a-deploy)).
  
  **Breaking:** a rollback deploys to the origins of the deployment it goes back to, not to the project's current primary origins. An origin added since then refuses sign-in until the next `zitadel deploy`, and an origin that deployment named serves its release again. `--json` lists them in `data.dropped_origins` and `data.restored_origins`, and origins the project no longer lists in `data.unserved_origins`.

- [#2919](https://github.com/zitadel/nextgen/pull/2919) [`d2409a3`](https://github.com/zitadel/nextgen/commit/d2409a323308123f9881b752ffc292d7a475bad6) - `setup` now asks for the sign-in button's name before the connection's name, and suggests the connection's name from it: "Zitadel Cloud" offers `zitadel-cloud`, which the developer accepts or edits. A typed or flagged slug is still used as given.

- [#2920](https://github.com/zitadel/nextgen/pull/2920) [`d081c01`](https://github.com/zitadel/nextgen/commit/d081c011122b13c46446a4f81c0ec7addf59093d) - `setup` now says to use Space to select a sign-in provider and Enter to continue. Pressing Enter with none ticked asks whether to continue without setting up SSO, where No goes back to the list, so a provider is no longer skipped by accident.

- [#2726](https://github.com/zitadel/nextgen/pull/2726) [`e741248`](https://github.com/zitadel/nextgen/commit/e741248d1f4447ecda85c05395d209a011946bed) - On a user schema's root or a property, a key JSON Schema does not define, such as a misspelt `minimumLength`, or an `x-` key Zitadel does not define, is now refused instead of silently constraining nothing. `zitadel deploy --dry-run` and `zitadel doctor` report it before upload, naming the schema, the property and the key.

- [#2776](https://github.com/zitadel/nextgen/pull/2776) [`6a8b0df`](https://github.com/zitadel/nextgen/commit/6a8b0df30ec2a9ba18222f4e2e7d4fb8d0b1eb50) - `variable set` now says the new value applies after the next `deploy` and suggests that command, because a sign-in keeps using the variables the last deploy froze.
- Updated dependencies [[`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`8f2033e`](https://github.com/zitadel/nextgen/commit/8f2033e8404f2eddbf77fd4438fdb8a5421ca950), [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`a886e61`](https://github.com/zitadel/nextgen/commit/a886e611089d469bae832a6cc8186c31749ba8bc), [`4860117`](https://github.com/zitadel/nextgen/commit/486011736d8891f7527ae684b15b6b295fa8ad38), [`2b16271`](https://github.com/zitadel/nextgen/commit/2b162714413297cfcf23108eaa7e887b50698f2c), [`933369f`](https://github.com/zitadel/nextgen/commit/933369fa563f9547fc4ac85fb6b97068473a02ce), [`1815568`](https://github.com/zitadel/nextgen/commit/18155680197e1defa78a1364166ba845ae29caad), [`c2350c9`](https://github.com/zitadel/nextgen/commit/c2350c9a0c60482326c0c57ccee3296222e7d923), [`ca9e0c6`](https://github.com/zitadel/nextgen/commit/ca9e0c68685d4860165f40b067668aa11a8dea8d), [`e9ba316`](https://github.com/zitadel/nextgen/commit/e9ba3165ea7d8e0afb48ab8e0b1fdf62ff416cf0), [`52a431b`](https://github.com/zitadel/nextgen/commit/52a431b17cc3f18162623237e5467a74f5329aeb), [`e9ba316`](https://github.com/zitadel/nextgen/commit/e9ba3165ea7d8e0afb48ab8e0b1fdf62ff416cf0), [`227a81f`](https://github.com/zitadel/nextgen/commit/227a81f80846da656c2efd8dd16bc69135903042), [`4dbe7cb`](https://github.com/zitadel/nextgen/commit/4dbe7cbc768b28ddc45df587a2c4293e2522d8b1), [`40e7bad`](https://github.com/zitadel/nextgen/commit/40e7bad45946311c3660c481b3b588e2a8349b8e), [`e86a545`](https://github.com/zitadel/nextgen/commit/e86a54590828730f3bf5d66fc010e486cc8a0b8e), [`3822be1`](https://github.com/zitadel/nextgen/commit/3822be1c22d5c262187bbf38ee0f03b3c6f0fee9), [`540f2d3`](https://github.com/zitadel/nextgen/commit/540f2d3bbbf26e12ea5f24b44d673752d168ea52), [`c7219b7`](https://github.com/zitadel/nextgen/commit/c7219b7e95b0b7221df218e584853b7d52d4bbcb), [`180ff09`](https://github.com/zitadel/nextgen/commit/180ff090bda4c96ae14b867371082faf8843dda0), [`94691fb`](https://github.com/zitadel/nextgen/commit/94691fb75101efb5c2ee48130c216631aa3d20be), [`2147c37`](https://github.com/zitadel/nextgen/commit/2147c378feade44bdaa1137e330646511dfe88a5), [`db2891b`](https://github.com/zitadel/nextgen/commit/db2891b3300477986e07e2bd89a9e67b750e6c73), [`c52126e`](https://github.com/zitadel/nextgen/commit/c52126ed0bad6656dc97d582628479075a476bb1), [`a35eecb`](https://github.com/zitadel/nextgen/commit/a35eecb65882caca3a9c0e2827193a04a5ac1c6b), [`b665fe5`](https://github.com/zitadel/nextgen/commit/b665fe5229180cbc604b6e57085b73236160df94), [`81df24d`](https://github.com/zitadel/nextgen/commit/81df24d34accdf7a135d2930103a7812899b3401), [`f1f54c7`](https://github.com/zitadel/nextgen/commit/f1f54c74f185d1538dcbadff557e3a10b34470a6), [`f4cfc9e`](https://github.com/zitadel/nextgen/commit/f4cfc9ee0d4d7895ca43dca62e860456f7b918ad), [`d2409a3`](https://github.com/zitadel/nextgen/commit/d2409a323308123f9881b752ffc292d7a475bad6), [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b), [`d4e7203`](https://github.com/zitadel/nextgen/commit/d4e720361e3428eb0454aafff9c0d37e89ad2824), [`e741248`](https://github.com/zitadel/nextgen/commit/e741248d1f4447ecda85c05395d209a011946bed), [`fbb6680`](https://github.com/zitadel/nextgen/commit/fbb66804cec65e2ee87ae43ae7693b9a57570f93)]:
  - @zitadel/api@0.6.0
  - @zitadel/config@0.6.0
  - @zitadel/server@0.6.0

## 0.5.0

### Minor Changes

- [#2568](https://github.com/zitadel/nextgen/pull/2568) [`cbab822`](https://github.com/zitadel/nextgen/commit/cbab822b77f9c9dc5d53cf985a983df95cabfa99) - Every CLI command that deletes, revokes or rolls back something now asks first, and needs `--force` when nobody can be asked. When nobody can be asked and `--force` is missing, the command fails with `E_CONFIRMATION_REQUIRED` (exit 3) and puts the question it would have asked in `details.question`, so a coding agent asks the user before it runs the `--force` retry in `next_commands`. `@zitadel/api`'s operation list marks those operations with a new `destructive` field and a `destructiveOperations` list.
  
  **Breaking:** A destructive command refused for want of `--force` now fails with `E_CONFIRMATION_REQUIRED` instead of `E_VALIDATION`; the exit code stays 3. `zitadel api` now asks before an operation that deletes, revokes or rolls back, and refuses it without `--force` when non-interactive. `doctor --fix` asks before making a preview issuer origin primary; when non-interactive it skips that repair with a warning unless its new `--force` is passed. `setup --dev-port` asks before removing the app's previous origin; without `--force` in a non-interactive run it keeps the old origin and warns.

- [#2601](https://github.com/zitadel/nextgen/pull/2601) [`a4a5349`](https://github.com/zitadel/nextgen/commit/a4a53498b29c5e21191d965b705222cfebbce0c7) - `zitadel doctor` now groups its checks into categories with color, and shows them when a check fails instead of only an error. It also says when a newer CLI exists, and so does `zitadel --version` in a box with the command to run. The new `zitadel upgrade` moves the project's exactly pinned `@zitadel/*` packages to the latest release, shows the breaking changes on the way, and refreshes generated files. The update check asks the npm registry at most once a day, skips CI, and `ZITADEL_UPDATE_CHECK=0` turns it off. Every command now colors warnings, errors and next steps the same way, and project ids are no longer yellow, so yellow always means a warning. Piped output is unchanged.

- [#2632](https://github.com/zitadel/nextgen/pull/2632) [`2cb9cec`](https://github.com/zitadel/nextgen/commit/2cb9cec114e6b4a6d52945d05deed25b8b6bb677) - `zitadel api ls` now takes `--plain`, and every list command (`origin list`, `deployment list`, `preview list`, `variable list`, `variable resolve`, `env list`, `resources` and the generated `<resource> list` commands) prints its terminal table, its piped rows and its next-page hint the same way. `variable resolve` now shows its count as `N variables` with the deployment it was frozen by on the line below.

- [#2747](https://github.com/zitadel/nextgen/pull/2747) [`4a1bc20`](https://github.com/zitadel/nextgen/commit/4a1bc209896227eecc009262ce5d49bf724b667e) - `zitadel setup` reports what sign-in is configured to do, in every mode, not
  only in the wizard. Its summary box has a *Sign-in* section, and `--json`
  carries `data.sign_in`: the method the login starts with, every method the
  user schema enables (`password-first` enables passkeys too), each registration
  field and whether it is required, the minimum password length and the external
  providers. The wizard's note now names the optional fields as well.

- [#2781](https://github.com/zitadel/nextgen/pull/2781) [`9128bf1`](https://github.com/zitadel/nextgen/commit/9128bf1451f8fcbd5bbbd46c196ce6b4f34d4b62) - `zitadel deploy` and `deploy --dry-run` now also warn when the config disables a sign-in method that some existing users depend on, such as passkeys for users who signed up with only a passkey. The warning names the schema and the method and counts those users.

- [#2598](https://github.com/zitadel/nextgen/pull/2598) [`503e27b`](https://github.com/zitadel/nextgen/commit/503e27b9017ac0bbf93e785f94b36c32ba361bfd) - `zitadel deploy` and `deploy --dry-run` now warn when the config would lock existing users out. It names the schema and counts the users who lack the property a schema now signs in with (its `x-identifier`), and the users with an SSO link whose schema no flow uses any more. The check only warns and is skipped when the users cannot be read.

- [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a) - **Breaking:** `targets` on `POST /deployments` is `"primary"` or a list of preview URLs. `["primary"]`, which CLIs and test kits released before this send, still deploys to every primary origin until 1.0.0, and its answer carries a `Deprecation` header.
  
  **Breaking:** a `--dry-run --json` from `zitadel deploy` and `zitadel deployment create` prints `data.targets` as the request sends it: `"primary"`, not `["primary"]`.

- [#2533](https://github.com/zitadel/nextgen/pull/2533) [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db) - A login flow now chooses whether `<zitadel-login>` switches between sign-in and sign-up on its own, except on a step offering a provider that creates users, and `{ "purpose": "register" }` alone moves to another purpose. `zitadel deploy --dry-run` warns about a switch left out ([flows and schemas](https://preview.zitadel.com/docs/concepts/flows-and-schemas)).
  
  **Breaking:** a flow definition read back through the API (`GET` and list) leaves out a transition's `target` when the transition only names a `purpose`, and a client generated from an earlier API spec fails to read it because it requires `target`. Upgrade `@zitadel/api`, or regenerate your client from the new spec, before deploying a flow that uses the short form. A transition's `target` may no longer be `""`: leave it out instead.

- [#2553](https://github.com/zitadel/nextgen/pull/2553) [`e7799e9`](https://github.com/zitadel/nextgen/commit/e7799e933cd71dfea188724944d3f8369d952121) - A sign-in runs only what is deployed. `zitadel origin rm` warns that a project with no origins admits no origin except a loopback origin, and the test kit deploys the bootstrapped release to its primary origins, which default to a loopback origin. `zitadel setup --dev-port` deploys the release the old port ran to the new one, and `zitadel doctor --fix` does the same for the issuer it makes primary, or says to deploy. `<zitadel-login>` says to deploy when it cannot start a flow because nothing is deployed.
  
  **Breaking:** a project with no origins no longer serves a flow to an arbitrary host. A flow with no `Origin`, or from a console origin the project does not list, needs a primary deployment and otherwise answers `rel.no_default`. A listed origin or a live preview with nothing deployed answers `rel.not_deployed`, and so does a primary origin added since the last deploy. A loopback origin the project does not list is no longer served the newest primary deployment: it answers `rel.not_deployed` until it is added as a primary origin and deployed to. The test kit registers `appOrigins` as primary origins, so each must be an exact URL; a wildcard pattern is refused.

- [#2821](https://github.com/zitadel/nextgen/pull/2821) [`6885a0e`](https://github.com/zitadel/nextgen/commit/6885a0eea2a4296f9d957c519a5feecbc9622a69) - `PATCH /users/{user_id}` takes `dry_run` in its body to check an update or schema migration without changing anything, and `zitadel users update --dry-run` asks the server the same question. See [Migrate users between schema revisions](https://preview.zitadel.com/docs/guides/migrate-user-schema).
  
  **Breaking:** `zitadel users update --dry-run` now calls the server, so it needs a server and a credential. A failure inside an array item now names the item in `details.details.fields`, such as `attributes.phones.0.fax` instead of `attributes.phones`, so match those names by prefix.

### Patch Changes

- [#2454](https://github.com/zitadel/nextgen/pull/2454) [`1746222`](https://github.com/zitadel/nextgen/commit/174622246ec30e7291ef86610599b865976fe87b) - The API reference explains each operation for developers new to Zitadel: where
  each required ID comes from, what else a call changes, and how to recover from
  a refusal, in short sentences with consistent terms. An operation it names
  carries its method and path, such as `createRelease` (`POST /releases`). The `@zitadel/api` JSDoc
  and the `zitadel` CLI's flag help, which come from the same descriptions,
  follow.

- [#2752](https://github.com/zitadel/nextgen/pull/2752) [`6777ed8`](https://github.com/zitadel/nextgen/commit/6777ed8c876124123732efc9f7887c2e5a056c63) - `zitadel auth-method password|passkey|sso disable --dry-run` now refuses to remove a schema's last way to sign in without `--force`, as the real run does, and `zitadel deploy` warns when a login flow can finish without verifying a password, passkey or SSO sign-in.

- [#2271](https://github.com/zitadel/nextgen/pull/2271) [`43cb628`](https://github.com/zitadel/nextgen/commit/43cb6282838aeb80fd63b26d0e1be497c0114d6a) - `zitadel setup` writes a working link to the worked flow examples into `AGENTS.md` again.

- [#2642](https://github.com/zitadel/nextgen/pull/2642) [`96dab2d`](https://github.com/zitadel/nextgen/commit/96dab2d608bb7d332477e5ebffdfcf70bc4f4bd2) - `zitadel api -h` and `zitadel api help` now show the command's help, as `zitadel api --help` does, instead of failing with `No operation is called help`. `-h` works as `--help` on every command.

- [#2698](https://github.com/zitadel/nextgen/pull/2698) [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6) - `createZitadelClient` now takes a `userAgent`, which it sends on every request it makes. The CLI sets its own `User-Agent` through that option instead of replacing the process-wide undici dispatcher, so a request made by anything else in the process keeps the agent it chose.

- [#2599](https://github.com/zitadel/nextgen/pull/2599) [`6a7cd64`](https://github.com/zitadel/nextgen/commit/6a7cd6426be6584a1bf9a6f1e371280c3a987e87) - `zitadel claim` now waits on its normal, growing delay after the platform rate-limits a status check, and the browser is opened through the `open` package, which takes a `BROWSER` setting as the program to open the link with.

- [#2599](https://github.com/zitadel/nextgen/pull/2599) [`6a7cd64`](https://github.com/zitadel/nextgen/commit/6a7cd6426be6584a1bf9a6f1e371280c3a987e87) - Pressing Ctrl-C while `zitadel claim` waits between status checks now ends the wait at once instead of after the next check.

- [#2638](https://github.com/zitadel/nextgen/pull/2638) [`5a26a18`](https://github.com/zitadel/nextgen/commit/5a26a18ff616f8056fb198411a8d95f1b4845b56) - Every command now checks its flags, their combinations and what it needs from the project before it runs, so a bad value or a missing precondition is refused up front rather than part way through. Each refusal keeps the code that says what went wrong — `E_VALIDATION` for a bad flag, and the code the precondition already used, such as `E_LOCAL_SERVER_NOT_RUNNING` or `E_CONFLICT` — so a caller that branches on the code still can. The wording of some refusals changed.
  
  Colour is decided once for a run, by where its output goes rather than by what is piped into it, so `--color`, `--no-color`, `NO_COLOR` and `FORCE_COLOR` now mean the same thing in every command: `deploy`, `logs`, `preview` and `release` honour `FORCE_COLOR` as their `--color` flag already promised, and output stays coloured when input is redirected but the terminal is still the destination.

- [#2751](https://github.com/zitadel/nextgen/pull/2751) [`ddc2e1c`](https://github.com/zitadel/nextgen/commit/ddc2e1cbd3f7340660fa9dda24805d2621a1852f) - `zitadel auth-method password disable` and `auth-method passkey disable` now say, when a login flow still uses the method, what each step keeps without it, which purpose it starts and which transitions lead to it, instead of only saying to remove the method from those steps.

- [#2761](https://github.com/zitadel/nextgen/pull/2761) [`0474c78`](https://github.com/zitadel/nextgen/commit/0474c788c80bf8f808e31c60830e7165b0e9ec66) - `zitadel doctor` shows the command that repairs a warning right under it, instead of repeating the warning in plain words among the next steps. The local server's row says whether it is running, the hint to run with `-v` moves to the end and says how many checks there are, and the warning about other local servers on the machine says so in plain words.

- [#2674](https://github.com/zitadel/nextgen/pull/2674) [`bd2611e`](https://github.com/zitadel/nextgen/commit/bd2611eca8e6396084771a377d1b65e17b6dbbb1) - `zitadel deploy --dry-run` now stops on a flow whose `user_schema` names a schema that neither `.zitadel/schemas/` nor the project holds, instead of passing it for the deploy to be refused.

- [#2750](https://github.com/zitadel/nextgen/pull/2750) [`00501d1`](https://github.com/zitadel/nextgen/commit/00501d1eced03df108e2cd4c6bb62e36345b3756) - `zitadel auth-method password enable` and `passkey enable` now say what to add to which flow file when no login flow offers the method yet, instead of only that one should.

- [#2645](https://github.com/zitadel/nextgen/pull/2645) [`841266e`](https://github.com/zitadel/nextgen/commit/841266e3e6eae3ed11ed3e7698a4fd10d08f19aa) - `zitadel reset` now says what it deletes before it asks: the local server's database in the project's `.zitadel/local/nextgen-data`, which cannot be undone, and that it keeps the local admin sign-in and the rest of the project.

- [#2753](https://github.com/zitadel/nextgen/pull/2753) [`b83f129`](https://github.com/zitadel/nextgen/commit/b83f129cd79386a2521e253bf61ff72bcc5368c3) - `zitadel auth-method` commands now accept a user schema's `objectType` in `--schema`, the name login flows use, as well as its file name. When a schema is missing or the name fits more than one, the error lists each schema by both names, and `--schema <file>.json` picks the file, as the commands' own suggestions do for such a name.

- [#2771](https://github.com/zitadel/nextgen/pull/2771) [`26f8264`](https://github.com/zitadel/nextgen/commit/26f826422dbd569e68147d0c4c2e6ade9534a60f) - `zitadel setup` tells you how to add social sign-in later when you skip it.

- [#2749](https://github.com/zitadel/nextgen/pull/2749) [`6f4e241`](https://github.com/zitadel/nextgen/commit/6f4e241705f13ee6c074d96aae063a0f76d0b63c) - `zitadel setup` lists `sso` among the sign-in methods in its summary box and in
  `data.sign_in.methods` when you choose an external provider.

- [#2746](https://github.com/zitadel/nextgen/pull/2746) [`1b39fe1`](https://github.com/zitadel/nextgen/commit/1b39fe17997ace2071e67da6014a95c1d512cdb0) - The agent skill bundled with the CLI now says consistently that `zitadel setup`
  deploys `.zitadel/` after it scaffolds the project, so an agent no longer runs
  an extra `deploy` or tells you nothing was published.

- [#2698](https://github.com/zitadel/nextgen/pull/2698) [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6) - A JSON body is now spelled with the escapes JSON itself uses, so `zitadel api` and a `--dry-run` preview stay parseable, and a refusal worth retrying is reported as one: `429` fails with `E_NETWORK` and `410` with `E_NOT_FOUND` rather than `E_VALIDATION`.

- [#2755](https://github.com/zitadel/nextgen/pull/2755) [`cdf3c92`](https://github.com/zitadel/nextgen/commit/cdf3c92cfba15f8c07835a41a41fcd40fc6a0b07) - `zitadel auth-method sso disable` now says what it keeps (the provider's connection file, which every deploy still publishes, its credential variables and its sign-in steps) and how to remove the file and the variables.

- [#2754](https://github.com/zitadel/nextgen/pull/2754) [`913dcb9`](https://github.com/zitadel/nextgen/commit/913dcb99c237dc4af0b48e19192e0b07b622bbdd) - `zitadel auth-method sso disable --provider` now fails with `E_NOT_FOUND` for a provider that nothing offers, the catalog does not list and no connection under `.zitadel/idps/` names, such as a typo, and lists the providers and connections the project has, instead of reporting success.

- [#2758](https://github.com/zitadel/nextgen/pull/2758) [`5a39e2b`](https://github.com/zitadel/nextgen/commit/5a39e2bcc04b158d2062241c863bbb059ef86a09) - `zitadel auth-method sso enable --dry-run` now prints the callback URI and where to register the OAuth client, and lists the connection file, schema and flow updates and credential variables the real run would write (`would_store` in `--json`), without asking for credentials.

- [#2579](https://github.com/zitadel/nextgen/pull/2579) [`4dc2b22`](https://github.com/zitadel/nextgen/commit/4dc2b220df386da7aeebdd7c4a4fe9887966c2fd) - List tables in the `zitadel` CLI now keep their columns lined up after wide text such as Chinese, and show control characters in a value as escapes instead of sending them to your terminal.

- [#2757](https://github.com/zitadel/nextgen/pull/2757) [`2e14564`](https://github.com/zitadel/nextgen/commit/2e145640554b0a4ec4de20a7a02f47c01c1d1d90) - `zitadel deploy --dry-run` and `zitadel doctor` now refuse a user schema whose `x-auth-methods` holds a key that is not an authentication method, such as a misspelt `pasword`, and suggest the method it was likely meant to be. An unknown key inside a method and an empty `x-auth-methods` are refused too. Before, the dry run passed and the deploy failed with a generic request error.

- [#2848](https://github.com/zitadel/nextgen/pull/2848) [`0453aca`](https://github.com/zitadel/nextgen/commit/0453aca3f38c22dca6ca770bbc7b528e8fd37f75) - `zitadel deploy` from an uncommitted tree now says its release records an approximate commit and suggests the commit as the next step, and the CLI skill tells agents to commit `.zitadel/` before every deploy, not to deploy changes they cannot account for, and that a project has no OAuth client, only a project id and secret.

- [#2823](https://github.com/zitadel/nextgen/pull/2823) [`415f995`](https://github.com/zitadel/nextgen/commit/415f9955ded5d21c1060c4177a16ea0045ec0028) - `zitadel deploy --dry-run` and the deploy diff now show changes to the policy files in `.zitadel/policies/`, leaving out its test files, `README.md` and subdirectories, which no release carries.

- [#2597](https://github.com/zitadel/nextgen/pull/2597) [`9b687fe`](https://github.com/zitadel/nextgen/commit/9b687fe88342b80349bea5fecfdce94044fa1799) - `zitadel deploy` now prints which schema or flow the server rejected and why, instead of only `release: invalid`. A schema that fails the meta-schema names the failing property path and keyword. The `warn/password-without-identifier` warning no longer fires for a password step reached through an SSO email collision, so the scaffolded flow deploys without a false `sso-conflict` warning.

- [#2685](https://github.com/zitadel/nextgen/pull/2685) [`183b009`](https://github.com/zitadel/nextgen/commit/183b0095d860482367e2e0c5273ae17addb007bc) - A Next.js app that `zitadel setup` creates titles its sign-in, sign-up and profile pages "Sign in", "Create account" and "Profile" instead of create-next-app's "Create Next App". An existing app keeps its own titles.

- [#2554](https://github.com/zitadel/nextgen/pull/2554) [`6b49566`](https://github.com/zitadel/nextgen/commit/6b4956600d7a3fe03ae3bbf27082eccd15985f47) - A request is served only what its release pins: a flow, user schema, identity provider, branding, or policy the release leaves out is not served, and a request with no release answers `rel.not_deployed`. `setUserPassword` applies the password policy of the release that serves the caller's `Origin`, so a frontend on a preview URL gets that preview's policy; the console's own origin and a caller with no `Origin` get the project's newest primary deployment. `createAuthAttempt` always follows the newest primary deployment. With no primary deployment both answer `409` with `rel.no_default`. A release that pins no flow answers `flowdef.not_found` saying so, `zitadel deploy` warns that such a release strands every existing user, and the console's project page shows the password policy the primary origins' release pins rather than the newest published one.
  
  **Breaking:** publishing a flow, schema, identity provider, branding, or policy no longer changes sign-in or `setUserPassword` until a release that pins it is deployed. That includes a project the test kit starts: what a test publishes after `startZitadel` applies once a release that pins it is deployed.

- [#2824](https://github.com/zitadel/nextgen/pull/2824) [`db8ecc2`](https://github.com/zitadel/nextgen/commit/db8ecc2e5192d43e5042590462eeb7bbde544e31) - `zitadel policies test --help` now says that test cases go in `<operation>.test.json` beside the policy, not on the command line, and that the server evaluates them; the policies README that `setup` writes says that a policy applies once a deployed release carries it, for passwords set through the API too, that a pull request's `preview` applies it only on that pull request's preview URLs, and that a history case needs `history_depth` 2 or more.

- [#2552](https://github.com/zitadel/nextgen/pull/2552) [`a79bc7e`](https://github.com/zitadel/nextgen/commit/a79bc7eed1b624e90fc865a833380ab9398d8ff0) - **Breaking:** `POST /flow` is served the project's newest primary deployment, not the newest revisions, when there is one and the request has no `Origin`. The same holds for a request from an origin the project does not list but the server lets in anyway, such as a loopback origin like `http://localhost:3000` or a console origin like `https://console.example.com`, when nothing is deployed to that origin. That deployment stays live whatever the project lists, so its release cannot be revoked.

- [#2693](https://github.com/zitadel/nextgen/pull/2693) [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede) - Update dependencies that have published security advisories. `@zitadel/cli` now
  requires `undici` 7.30.1 or later, which fixes TLS certificate validation being
  skipped, cache poisoning across redirects and several denial-of-service bugs.
  `@zitadel/cli`, `@zitadel/api` and `@zitadel/config` require `zod` 4.6.6 or
  later, which stops oversized collections from exhausting memory during
  validation. The console embedded in the server picks up the `seroval` and `zod`
  fixes.

- [#2778](https://github.com/zitadel/nextgen/pull/2778) [`9b8b6fe`](https://github.com/zitadel/nextgen/commit/9b8b6fe4f166414cc2d26684c89780baf99b7c70) - `zitadel setup` now creates a new app in a folder whose name is not a valid npm package name, such as one made by `mktemp -d`, instead of stopping with `Fresh app directory name … is not npm-package-safe`. The app is generated in a subfolder with a valid name and moved up into the folder.

- [#2774](https://github.com/zitadel/nextgen/pull/2774) [`930eb66`](https://github.com/zitadel/nextgen/commit/930eb6699809eb22aa3db588e82aa20638e1e476) - `zitadel setup` now asks "Which sign-in method would you like your users to see first?" and words its two answers by what users see first and what is secondary, so email and password and passkey no longer read as the same choice from opposite directions.
- Updated dependencies [[`1332c85`](https://github.com/zitadel/nextgen/commit/1332c85f4211617f19e1d49e02fa5f7c02e7223c), [`7f2568d`](https://github.com/zitadel/nextgen/commit/7f2568d166800273f7aaa42a3e5a2c6fcb5d5cf0), [`1746222`](https://github.com/zitadel/nextgen/commit/174622246ec30e7291ef86610599b865976fe87b), [`6777ed8`](https://github.com/zitadel/nextgen/commit/6777ed8c876124123732efc9f7887c2e5a056c63), [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6), [`cbab822`](https://github.com/zitadel/nextgen/commit/cbab822b77f9c9dc5d53cf985a983df95cabfa99), [`2e14564`](https://github.com/zitadel/nextgen/commit/2e145640554b0a4ec4de20a7a02f47c01c1d1d90), [`e562907`](https://github.com/zitadel/nextgen/commit/e5629070aabf1df50ed541736f8e7ce53e850766), [`c5eb07b`](https://github.com/zitadel/nextgen/commit/c5eb07b33b2239ab4cca0b1903e0b3316b409358), [`43d2a8d`](https://github.com/zitadel/nextgen/commit/43d2a8d6c5533872a5dbb0c3d8eb774bd8db2106), [`6dc824b`](https://github.com/zitadel/nextgen/commit/6dc824bdd5e8745322fe95a6aadc6c7408a18c90), [`f417309`](https://github.com/zitadel/nextgen/commit/f4173093cc23e33be1084b87f964d18ab330b00c), [`c2c8454`](https://github.com/zitadel/nextgen/commit/c2c84543ae6e3f3e53dd1eeb9b30daeb80f32c72), [`bb83d04`](https://github.com/zitadel/nextgen/commit/bb83d04fe20ba045e49350b4adbcc128b80bbbff), [`69df981`](https://github.com/zitadel/nextgen/commit/69df981d45891196b2146156d80d598b1b350560), [`9b687fe`](https://github.com/zitadel/nextgen/commit/9b687fe88342b80349bea5fecfdce94044fa1799), [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a), [`14d27d8`](https://github.com/zitadel/nextgen/commit/14d27d8ede0f092b9a7f2c09b374637cbcbb33e7), [`c2b79af`](https://github.com/zitadel/nextgen/commit/c2b79aff3172dab6158fe1ebe701a02e9932fa65), [`ec3c199`](https://github.com/zitadel/nextgen/commit/ec3c199bad6d467e3f36712ab440ed42f8c740fb), [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db), [`6b49566`](https://github.com/zitadel/nextgen/commit/6b4956600d7a3fe03ae3bbf27082eccd15985f47), [`db8ecc2`](https://github.com/zitadel/nextgen/commit/db8ecc2e5192d43e5042590462eeb7bbde544e31), [`a79bc7e`](https://github.com/zitadel/nextgen/commit/a79bc7eed1b624e90fc865a833380ab9398d8ff0), [`e7799e9`](https://github.com/zitadel/nextgen/commit/e7799e933cd71dfea188724944d3f8369d952121), [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede), [`0aff39f`](https://github.com/zitadel/nextgen/commit/0aff39f917f89d85e0f500147a3a6072ccbde400), [`45c5abe`](https://github.com/zitadel/nextgen/commit/45c5abe88704a97550628122135d6db0980bfd1e), [`bbc6bc5`](https://github.com/zitadel/nextgen/commit/bbc6bc54255991e59d949553c95fe8ded17a7bd4), [`aa65acf`](https://github.com/zitadel/nextgen/commit/aa65acf7a7f7e8ab7f5d319592d20479e1adb0e7), [`8feb3ec`](https://github.com/zitadel/nextgen/commit/8feb3ec225889edccb33b812c5e32bd85573bb93), [`503e27b`](https://github.com/zitadel/nextgen/commit/503e27b9017ac0bbf93e785f94b36c32ba361bfd), [`6885a0e`](https://github.com/zitadel/nextgen/commit/6885a0eea2a4296f9d957c519a5feecbc9622a69)]:
  - @zitadel/api@0.5.0
  - @zitadel/server@0.5.0
  - @zitadel/config@0.5.0

## 0.4.0

### Minor Changes

- [#2357](https://github.com/zitadel/nextgen/pull/2357) [`79d8dd0`](https://github.com/zitadel/nextgen/commit/79d8dd01660b5bb7a2d936aa330c3d591a8d3954) - The server SDKs' `/__nextgen` proxies and the dev proxies `zitadel setup` writes for single-page apps now recognize the session calls under `/api/v1` as well as at their current paths, so sign-in keeps working once the API moves under `/api/v1`. `zitadel doctor` warns about a dev proxy an earlier `zitadel setup` wrote, and `zitadel doctor --fix` updates it. If you wrote your own production proxy for a single-page app, have it add the project secret to `POST /api/v1/sessions/exchange` as well as `POST /sessions/exchange`. `@zitadel/api` exports `API_PREFIX`, the path the API moves to.

- [#2464](https://github.com/zitadel/nextgen/pull/2464) [`3481a07`](https://github.com/zitadel/nextgen/commit/3481a07fcfc471fb326eeca87d17f638ea67fa73) - `zitadel deploy` and `zitadel preview` record a message when `-m` is omitted: a GitHub pull request's title, Vercel's commit message, or the current commit's subject on a clean worktree, so a CI run no longer needs `-m`. `zitadel preview -m` and `zitadel deployment rollback -m` record a message of their own, and a blank or over-long `-m` is refused.

- [#2439](https://github.com/zitadel/nextgen/pull/2439) [`d277b8f`](https://github.com/zitadel/nextgen/commit/d277b8f8eef7e24a64b40db3eb6f60d327cc3950) - `release list` shows when each release was created, `release get` shows the resources a release pins, and `deployment get` shows the variables the deployment froze.

- [#2487](https://github.com/zitadel/nextgen/pull/2487) [`bf6ce2e`](https://github.com/zitadel/nextgen/commit/bf6ce2eb657078c261b7f9a3481073b10f85698c) - `zitadel skills add` gives your project's coding agents the Zitadel skills of the CLI version you run, for Claude Code and most other agents, and the note after `setup` now names it ([Agent setup](https://preview.zitadel.com/docs/get-started/agents)).

- [#2359](https://github.com/zitadel/nextgen/pull/2359) [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a) - The SDKs, the login components, the console and the `zitadel` CLI now call the API under `/api/v1`, where the server serves it. `@zitadel/api`'s client puts `/api/v1` after the proxy path or server origin it is given, and keeps a single prefix when the origin already ends in it. `zitadel api` takes a path with or without the prefix and shows the full URL with it. A call the server knows no operation for now says the server may be older than the client.
  
  **Breaking:** clients from this release need a server that serves `/api/v1`, so upgrade a self-hosted server before the apps that call it. In a single-page app set up by an earlier `zitadel setup`, run `zitadel doctor --fix`: the dev proxy it wrote adds the project secret only to the old path of the session exchange, so sign-in fails until it is updated, and `zitadel doctor` now fails on it. A production proxy you wrote for a single-page app must add the project secret to `POST /api/v1/sessions/exchange`. Until 1.0.0 the server also answers every operation at its old path, with a `Deprecation` header.

- [#2488](https://github.com/zitadel/nextgen/pull/2488) [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da) - The session cookie is now `__Host-zitadel_session`, which a browser accepts only from Zitadel's own host over https, so another site under the same domain can no longer plant a session. On `http://localhost` it is `zitadel_session`, so sign-in keeps working in Safari. An app's own, behind a server SDK or dev proxy, adds `_<project id>`.
  
  **Breaking:** every browser signs in again: cookies named `__nextgen_session` are no longer read. Update the server, the server SDKs, the CLI and `@zitadel/testing` together; an SDK from before this release keeps no session with this server, nor the other way round. In `@zitadel/testing`, `SESSION_COOKIE_NAME` is `__Host-zitadel_session`, and `sessionCookieName(projectId, url)` and the new `browserSessionCookieName(url)` name the cookies for the app's URL. `zitadel doctor` fails on the dev proxy of a single-page app set up before this release until `zitadel doctor --fix` updates it.

- [#2461](https://github.com/zitadel/nextgen/pull/2461) [`b2d9cb9`](https://github.com/zitadel/nextgen/commit/b2d9cb9033e6d91641af451886d04652b34ed721) - `zitadel setup` deploys `.zitadel/` to the app's origin once it has committed the project, so the sign-in it asks you to verify is served the release it built. `data.deployment` reports what it deployed, and a failed deploy is a warning whose `next_commands` lead with the `deploy` that fixes it.

### Patch Changes

- [#2527](https://github.com/zitadel/nextgen/pull/2527) [`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924) - Every paged list method of the [`@zitadel/api` client](https://preview.zitadel.com/docs/sdks/api-client) now has `items()`, `pages()` and `all()`, which follow the cursor for you, and `createZitadelClient` takes `onResponse` and `onError` hooks; `@zitadel/api/client` exports `pagedFunctions`, each paged function's typed readers of a page's items and cursor and the arguments of its next page. The CLI no longer stops `--all`, the resource list commands or `zitadel api --paginate` when a server sends the same page cursor twice: that is a server bug, and the client trusts the paging contract. `deploy`, `preview`, `release create` and `setup`'s first deploy check the release body against the API's own schema before sending it, and name each field it refuses. `@zitadel/testing` no longer re-checks the ids the server answers its bootstrap and seeding with, and types `BootstrappedProject.previewSecret` as always present, as the server always issues one. `@zitadel/config`'s `getDefaultHumanUserSchema` is typed as the user schema document it returns, `$id` included, and exports that type as `UserSchemaDocument`; `getDefaultHumanUserSchemaBody` returns it without `$id`, as an inline schema in a release bundle must be.

- [#2523](https://github.com/zitadel/nextgen/pull/2523) [`9b1ef1e`](https://github.com/zitadel/nextgen/commit/9b1ef1ed0b0d1b8565a7da1e4e2e8d358482e877) - Every command now prints its suggested next steps at the end of a run, including `deploy`, `pull`, `origin add`, `release create`, `deployment create`, `env add` and the resource commands, which used to show them only under `--json`. `env add` lists its next commands once, in that block, instead of also spelling them out in its summary. Where stdout is data a script reads (a piped list's rows, a resource's JSON body) the next steps go to stderr instead. The `--json` output is unchanged.

- [#2499](https://github.com/zitadel/nextgen/pull/2499) [`f34a0a5`](https://github.com/zitadel/nextgen/commit/f34a0a58fa0694f34d0b0ad09a2593d405a112bd) - `zitadel deploy` and `deploy --dry-run` no longer report an empty diff for rapid configuration edits that leave file sizes unchanged.

- [#2495](https://github.com/zitadel/nextgen/pull/2495) [`1894af6`](https://github.com/zitadel/nextgen/commit/1894af64decaf46a8dd3c0d9fe6b4eba725b566e) - `zitadel setup` no longer commits local edits to files marked `skip-worktree` or `assume-unchanged`, never writes a secret's contents into `.git/objects`, and leaves `.env` files and `.zitadel/secret` out of its commit whatever their case. It refuses a merge, rebase or detached HEAD before writing anything. `deploy --json` keeps each file's patch with the right file when `diff.submodule` is set.

- [#2503](https://github.com/zitadel/nextgen/pull/2503) [`665ea7d`](https://github.com/zitadel/nextgen/commit/665ea7db04c57c3abe2b9d60030fcd68f6339e15) - Fix sign-in behind a compressing edge failing with "got no response" after a successful exchange: the SDK proxies no longer forward `content-encoding` for a body `fetch` has already decoded, nor the browser's `accept-encoding`. A response whose body cannot be read now fails as a `NetworkError` with reason `unreadable` and says which status arrived, instead of claiming the server never answered.
- Updated dependencies [[`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924), [`79d8dd0`](https://github.com/zitadel/nextgen/commit/79d8dd01660b5bb7a2d936aa330c3d591a8d3954), [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a), [`8680159`](https://github.com/zitadel/nextgen/commit/8680159e6e483f92119ab3a32cd053c184d85db4), [`02677c2`](https://github.com/zitadel/nextgen/commit/02677c2658d7287e88af9c35b03235f57492a396), [`3f4da33`](https://github.com/zitadel/nextgen/commit/3f4da3399a755ee7c39430844bbba598ffe00c79), [`01ed930`](https://github.com/zitadel/nextgen/commit/01ed930a5a31665d01ad1190944535b56e63e6ae), [`7541fd7`](https://github.com/zitadel/nextgen/commit/7541fd79059226e1b13b0a040972bf3513dfbd88), [`3dd0da3`](https://github.com/zitadel/nextgen/commit/3dd0da3ff84c0b0739982625924e1ba5897d2783), [`d1fe7aa`](https://github.com/zitadel/nextgen/commit/d1fe7aae9db9b1635754f947942a017c6c4e244b), [`26097dd`](https://github.com/zitadel/nextgen/commit/26097dd104c9b6fd6b9e8183921464b54f851a10), [`3b43b2c`](https://github.com/zitadel/nextgen/commit/3b43b2c3956fb4514cc5fde29bc9fe31bf0a493d), [`f34a0a5`](https://github.com/zitadel/nextgen/commit/f34a0a58fa0694f34d0b0ad09a2593d405a112bd), [`eaa07c3`](https://github.com/zitadel/nextgen/commit/eaa07c36f3c76a963214faa8a230f3befa2cff9b), [`665ea7d`](https://github.com/zitadel/nextgen/commit/665ea7db04c57c3abe2b9d60030fcd68f6339e15), [`2cd409d`](https://github.com/zitadel/nextgen/commit/2cd409d650e7ed792a768ff3ecf831518a4476ef), [`aa38122`](https://github.com/zitadel/nextgen/commit/aa3812211a789227b55fe276ff0fdc9e729ae8c8), [`ff2f926`](https://github.com/zitadel/nextgen/commit/ff2f9266979a6882117a469ef2fbdd919f523655), [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da), [`d1ab5d2`](https://github.com/zitadel/nextgen/commit/d1ab5d27431bb966b166b25cabd5b8f00295283a)]:
  - @zitadel/api@0.4.0
  - @zitadel/config@0.4.0
  - @zitadel/server@0.4.0

## 0.3.0

### Minor Changes

- [#2353](https://github.com/zitadel/nextgen/pull/2353) [`1f44571`](https://github.com/zitadel/nextgen/commit/1f445718ef34b78571a5b970665d7556eea79894) - `zitadel policies test` runs the cases in `.zitadel/policies/<operation>.test.json` against your policy. Each case gives the operation's input (for the password policy, the password itself), optionally the facts the operation would look up (`self_service`, `history_matches`), and the decision it expects: `allowed`, and optionally the error `code` and exactly the `violations`. Zitadel evaluates every case as a real password set would, so a case also covers how the password is counted. By default the cases run against the policy file beside them; `--release <id>` runs them against the policy a built release pins, before you deploy it. A failing case fails the command with `E_VALIDATION` and lists what was expected and what Zitadel decided. `deploy` never carries test files, editors validate them against the new `.zitadel/meta/policy-test.json`, and the policies README that `setup` writes shows an example.

- [#2428](https://github.com/zitadel/nextgen/pull/2428) [`2d32dbc`](https://github.com/zitadel/nextgen/commit/2d32dbceca29d5d3541bbf51aa8507c63f3aae8c) - The usage analytics events the CLI sends to Vercel Web Analytics now carry one property of the command's own for `setup` (`framework`), `claim` (`claim_outcome`), `doctor` (`failed_checks`), `api` (`operation`) and `start` (`runtime`). On a failed run it takes the place of `non_interactive`. The kind of data sent does not change: fixed names only, never a path, id or message.

- [#2288](https://github.com/zitadel/nextgen/pull/2288) [`1cab16f`](https://github.com/zitadel/nextgen/commit/1cab16f7a5dd1a4e586cb341daa11c303d3c6fb3) - `zitadel deploy --dry-run --json` now reports what the deploy would change, so a script or an agent can review it before deploying: `data.diff` lists each changed file under `.zitadel/` with its status and its part of the diff the terminal shows, against the release your primary origins serve. `zitadel deploy --json` reports the same diff for what it deployed.

- [#2129](https://github.com/zitadel/nextgen/pull/2129) [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3) - `POST /users/query` can find the users still on an older revision of a schema. The new `schema_object_type` filter field matches the object type every revision of a schema shares, with `equals`, `not_equals` and `contains`, and `schema` now accepts `not_equals`, so `schema_object_type` `equals` a type together with `schema` `not_equals` its newest revision lists the users left to migrate. `zitadel users list --filter` accepts `schema_object_type`.

- [#2321](https://github.com/zitadel/nextgen/pull/2321) [`7722728`](https://github.com/zitadel/nextgen/commit/7722728d7af7d507b41d28ba613dfe82b1dc363b) - `setup` now commits the project it scaffolds, initialising a repository first when there is none, so a release records the commit it was built from and a later `deploy` can show a real diff. Because the commit covers the project directory, setup refuses a repository that already has uncommitted work, untracked files included; only the `.zitadel/local/` and `.gitignore` that `start` leaves are exempt. It also points at the `deploy` that pins `.zitadel/` into a release. `--no-git` opts out of the commit.

### Patch Changes

- [#2416](https://github.com/zitadel/nextgen/pull/2416) [`77d5de8`](https://github.com/zitadel/nextgen/commit/77d5de85a98b7edc1e1b5f55c3315276820cb55a) - Commands that `zitadel setup`, `start`, `doctor` and `env add` suggest after a `--cwd` run now work when pasted into the same shell: `--env-file` paths, the install and dev-server commands, `setup --server local` and `console` name the project directory. A relative `--env-file` is now read from the current directory, where Node itself reads it, instead of from `--cwd`.

- [#2424](https://github.com/zitadel/nextgen/pull/2424) [`6e0234f`](https://github.com/zitadel/nextgen/commit/6e0234f337e6eae38b7fefe7af9554f739aff1e4) - `zitadel doctor` now says when it checks a local server started in a parent folder, in the runtime check and when that server is unhealthy. The unhealthy message names the parent, says that `reset --force` deletes the parent's local data, and suggests a plain `start` to give the current folder a server of its own.

- [#2416](https://github.com/zitadel/nextgen/pull/2416) [`77d5de8`](https://github.com/zitadel/nextgen/commit/77d5de85a98b7edc1e1b5f55c3315276820cb55a) - `zitadel setup --cwd <dir>` creates `<dir>` when it does not exist yet, instead of failing with a raw `ENOENT` error, and removes it again if setup does not finish. A `--cwd` that is a file now fails with a clear message.
- Updated dependencies [[`4e481af`](https://github.com/zitadel/nextgen/commit/4e481af1edbf89059933f02672fca816eae46e85), [`1f44571`](https://github.com/zitadel/nextgen/commit/1f445718ef34b78571a5b970665d7556eea79894), [`556ace1`](https://github.com/zitadel/nextgen/commit/556ace10de72ce2166a5f77c876892fefaeb64fd), [`a15def4`](https://github.com/zitadel/nextgen/commit/a15def481126056232449373a4135a4e8eb923cc), [`4068176`](https://github.com/zitadel/nextgen/commit/40681768008ae6b4f8a06a5ca69fb6480fb09836), [`4cd4d57`](https://github.com/zitadel/nextgen/commit/4cd4d57c3ca429b96103e65e471caa5ce69774c9), [`76a5874`](https://github.com/zitadel/nextgen/commit/76a5874b7f5597809294d76f99b1f7b2a43356f0), [`a6fb3ce`](https://github.com/zitadel/nextgen/commit/a6fb3ce19cc3b2c85da97c111bc9199313507722), [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3), [`79720d6`](https://github.com/zitadel/nextgen/commit/79720d62236427375e74831a67ff2ea62dd0d701), [`bc22739`](https://github.com/zitadel/nextgen/commit/bc22739b93d9575f7a278098569df5cecbdf8f15), [`1ddde86`](https://github.com/zitadel/nextgen/commit/1ddde8646ef7eb7b15df65c0d1ec1e47408c78e0), [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3), [`b31e6f5`](https://github.com/zitadel/nextgen/commit/b31e6f512438337d475a83b57f76a76ea5edc30f), [`556ace1`](https://github.com/zitadel/nextgen/commit/556ace10de72ce2166a5f77c876892fefaeb64fd), [`a921a6a`](https://github.com/zitadel/nextgen/commit/a921a6a7589c6b59927fffa96d10fe8cef2a4c50)]:
  - @zitadel/server@0.3.0
  - @zitadel/config@0.3.0
  - @zitadel/api@0.3.0

## 0.2.0

### Minor Changes

- [#2292](https://github.com/zitadel/nextgen/pull/2292) [`6392fe2`](https://github.com/zitadel/nextgen/commit/6392fe2ce79e9d0c1534a832af3dc356e65b1765) - The CLI's usage analytics events now carry `surface: cli`, which names the Zitadel component that sent them, so they can be read beside the events of other Zitadel components. Nothing else they carry changes.

- [#2402](https://github.com/zitadel/nextgen/pull/2402) [`a7f9216`](https://github.com/zitadel/nextgen/commit/a7f9216f5602bdbbb0a1d78c0a897786adc242c0) - `zitadel claim --no-wait` prints the claim link and exits, with `claim_url`, `challenge_id` and `expires_at` under `--json`, so a script or coding agent can hand the link to a person; `zitadel claim --challenge-id <id>` then waits for that link to be used and records the claim.

- [#2348](https://github.com/zitadel/nextgen/pull/2348) [`89bcfca`](https://github.com/zitadel/nextgen/commit/89bcfca7d347b96173fe370cc3433a64aeaad8bd) - Running `zitadel` alone now lists the commands under six headings named for what you are doing, one row per family such as `users` or `release`. `zitadel users --help` lists its operations, every command's help ends by pointing at the overview, and `zitadel commands` still prints the flat list.

- [#2367](https://github.com/zitadel/nextgen/pull/2367) [`e7b7d61`](https://github.com/zitadel/nextgen/commit/e7b7d61c4b5fa3dc0f8d00f9d920009fe2cd81c5) - `zitadel auth-method sso enable --provider custom` now asks at a terminal for the connection's name, its sign-in button's name, the issuer URL and the scopes you leave out, instead of failing with a list of flags; scripts still need the flags ([docs](https://preview.zitadel.com/docs/reference/cli/auth-method/sso/enable)). A new custom connection also prints its claim mappings and the file to edit them in.

- [#2323](https://github.com/zitadel/nextgen/pull/2323) [`5f49e7d`](https://github.com/zitadel/nextgen/commit/5f49e7dfbc98df76beb9b6a83299e162b307509e) - The CLI's onboarding output now says what to do next: `zitadel start` points to `zitadel setup` instead of a console link, `setup` spells out every choice and shows the sign-in configuration before writing it, and `auth-method sso enable` says to `deploy` the provider, then test sign-in. The note about Zitadel's agent skills shows once per machine.
  
  **Breaking:** `zitadel start --json` no longer has `data.console`, and its `next_actions` and `next_commands` no longer mention the console; a script that reads them gets nothing there. Run `zitadel console --json` for `data.sign_in_url`.

- [#1650](https://github.com/zitadel/nextgen/pull/1650) [`2d78353`](https://github.com/zitadel/nextgen/commit/2d78353e4191d576d8d163d312ae78be0e6c4341) - `zitadel origin add <pattern> --kind primary|preview`, `origin list` and `origin rm` manage the origins a project serves, with the project secret ([docs](https://preview.zitadel.com/docs/reference/cli/origin/add)). A primary origin is an exact URL, and a preview wildcard on a shared host needs a literal label of your own.

- [#2270](https://github.com/zitadel/nextgen/pull/2270) [`08a369b`](https://github.com/zitadel/nextgen/commit/08a369b1b6e2218f284df5950bf65e5249091ea0) - `zitadel deploy` now carries operation policies from `.zitadel/policies/`, one file per operation, checked against the new `.zitadel/meta/policy.json` schema before anything is sent; `zitadel policies list` and `policies get` read them back ([docs](https://preview.zitadel.com/docs/reference/cli/policies/list)). Sign-ins and sign-ups use the policy the deployed release carries, so deploying without a file switches that policy off.

- [#1652](https://github.com/zitadel/nextgen/pull/1652) [`3494326`](https://github.com/zitadel/nextgen/commit/349432696841ece1e5186f912f66d317ef4480aa) - Preview a branch's release on its pull-request URLs with `zitadel preview`. Run inside a preview build, it reads the preview URLs from the hosting platform (Vercel or Netlify; pass Cloudflare Pages URLs with `--origin`) or from `--origin`, builds the same release `deploy` does, validates it without touching your live sign-in providers, and makes it live on those URLs for a time-to-live (`--ttl`, between 60s and 365d; omitted, the project's default applies). Its last line is `NEXT_PUBLIC_ZITADEL_RELEASE=sha256:...` for the build to pin. Outside a preview or development build it does nothing — even with an explicit `--origin` — because production is deployed by `zitadel deploy` after merge, and `--origin primary` or a primary origin's own URL is refused. On a CI platform other than Vercel or Netlify, set `ZITADEL_ENV=preview` in the pull-request build: a CI build that names no environment is skipped too.
  
  `zitadel preview list` shows the project's live previews, and `zitadel preview rm <url>` ends one early. All three authenticate with `ZITADEL_PROJECT_SECRET` for now, because the server does not accept the narrower preview token yet ([#1575](https://github.com/zitadel/nextgen/issues/1575)); they never fall back to the other credential. `preview list` and `preview rm` fail, naming the variable, when it is not set; `zitadel preview` instead warns and still exits successfully unless `--strict` is passed.

- [#1407](https://github.com/zitadel/nextgen/pull/1407) [`5ab100f`](https://github.com/zitadel/nextgen/commit/5ab100fb56da55ece35f43ac442ade1ad2117219) - `zitadel pull` rebuilds `.zitadel/` from what a release pins — the live release by default, a release id (`rel_…`) or a deployment id (`dep_…`) — so the next `deploy` builds the same release ([docs](https://preview.zitadel.com/docs/reference/cli/pull)). It restores schemas and flow definitions, and warns for branding and identity provider connections, which it cannot read back yet.

- [#2307](https://github.com/zitadel/nextgen/pull/2307) [`44029c8`](https://github.com/zitadel/nextgen/commit/44029c80ce5267791f3f25014c4d9cf48b0654e0) - `zitadel start` no longer reports a login URL, because the server no longer serves a login page: sign in through the login page `zitadel setup` adds to your app.
  
  **Breaking:** `zitadel start --json` no longer has `data.urls.login`; a script that reads it gets nothing there.

- [#2253](https://github.com/zitadel/nextgen/pull/2253) [`0529137`](https://github.com/zitadel/nextgen/commit/05291373c78982cf31f8ee303101298db8ca1893) - The CLI now sends its anonymous usage events to Vercel Web Analytics on the Zitadel cloud (`preview.zitadel.com`), with at most eight of their properties, and sends nothing to Mixpanel for now. The existing opt-outs (`--no-telemetry`, `DO_NOT_TRACK=1`, `ZITADEL_TELEMETRY=0`) turn them off, and runs in CI send nothing.

- [#2245](https://github.com/zitadel/nextgen/pull/2245) [`ad626b9`](https://github.com/zitadel/nextgen/commit/ad626b94fc28df60d412b610e694d9dcd768a4b3) - `zitadel logs` now shows the local server's warnings in yellow and errors in red, and `--level warn` shows only those, so the reason a sign-in failed is easy to find. `zitadel start` and `zitadel doctor` say to keep `zitadel logs --follow` open, and `zitadel logs` works from an app inside the directory `zitadel start` ran in.

- [#1651](https://github.com/zitadel/nextgen/pull/1651) [`c21caeb`](https://github.com/zitadel/nextgen/commit/c21caeb5e6c797d092a970129eb2238884d9c9f3) - `zitadel deploy` replaces `plan` and `apply`: it builds `.zitadel/`, identity provider connections included, into one immutable release, shows its git diff against the live one, and makes it live on the project's primary origins ([guide](https://preview.zitadel.com/docs/guides/deploy)). New `release` and `deployment` commands, and their `@zitadel/api` operations, create, list, deploy, roll back and revoke releases directly; a rollback lists the revisions it restores.
  
  **Breaking:** `plan` and `apply` are removed. Use `deploy --dry-run` where you ran `plan`, and `deploy` where you ran `apply`. The generated `releases list` and `releases get` are now `release list` and `release get`, beside `release create` and `release revoke`. Add the origins your project serves with `origin add` before the first deploy — `deploy` needs at least one primary origin. A server refusal because of the state it holds (an HTTP 409) now fails every command with `E_CONFLICT` (exit 5) rather than `E_VALIDATION` (exit 3), and a target the project does not hold as an origin fails with `E_VALIDATION` rather than `E_AUTH`.
  
  **Upgrading a project set up with 0.1.0:** its app URL is registered as a preview origin only, so its first `deploy` fails with "The project has no primary origin to deploy to". Run `zitadel doctor --fix` once to make that URL primary, as `zitadel setup` now does; `zitadel doctor` warns about such a project, and `deploy` suggests the fix. To do it by hand, find the URL with `zitadel origin list`, remove it with `zitadel origin rm <url>`, add it back with `zitadel origin add <url> --kind primary`, then deploy. Adding it again without removing it fails, because the URL is already stored as a preview origin.

- [#1649](https://github.com/zitadel/nextgen/pull/1649) [`bd0905d`](https://github.com/zitadel/nextgen/commit/bd0905d582fedab65979b193d2d8e49c55413054) - Commands that talk to a project now resolve its server, project and credential per environment, so one checkout can serve development, staging and production; `zitadel env` shows what resolved and from where, `env list` lists the environments and `env add` binds one ([docs](https://preview.zitadel.com/docs/reference/cli/env)). Values come from flags, the process environment, `.env.<name>.local`, `.env.local`, `.env.<name>` and `.env`; only `development` reads `.env.local`.
  
  **Breaking:** the server no longer comes from `ZITADEL_API_BASE`, the `server` field of `zitadel.json`, or a cloud default. Set `ZITADEL_URL` in an env file, or pass `--server`; only `setup` still defaults to Zitadel Cloud. `zitadel.json` no longer gets an `environments` block, `environments list` and `environments get` are gone, and `-e` now means `--env`.

- [`492ddf0`](https://github.com/zitadel/nextgen/commit/492ddf008f6786aa291c3d07c7fad8374bd4dea7) - Variables now belong to the project, under a new `variable` group, and hold a primary value, which primary deployments freeze, and a preview value, which previews freeze, with no fallback between them ([docs](https://preview.zitadel.com/docs/reference/cli/variable/set)). A plain `variable set` writes both, a secret only the primary, and `--preview` works with the preview value alone; `variable resolve` shows what a live deployment runs.
  
  **Breaking:** the `variables` commands and the `--project-level` flag are removed. Drop `--project-level`, and use `variable set NAME`, `variable get NAME`, `variable list`, `variable rm NAME` in place of the old `variables set`/`get`/`list`/`delete`.

- [#2279](https://github.com/zitadel/nextgen/pull/2279) [`65e1b78`](https://github.com/zitadel/nextgen/commit/65e1b7834326cfdd82e366df33df026769bf07af) - `zitadel setup` now writes and publishes a password policy for every new project, `.zitadel/policies/auth.factor.password.set.json`, with a minimum of 15 characters, NIST's minimum without a second factor, and a README on its settings. The wizard offers 15, 8 or none; `--password-min-length <n>` sets another, `0` none. Change it in the file and publish it with `zitadel deploy`.
  
  **Breaking:** a scripted `zitadel setup` now publishes a 15-character minimum. If your scripts or tests register users with passwords shorter than 15 characters, use longer ones, or pass `--password-min-length` with the length you need.

- [#2383](https://github.com/zitadel/nextgen/pull/2383) [`d9803f3`](https://github.com/zitadel/nextgen/commit/d9803f30c548df68cb07b9571b33ce025969cee6) - The `src/hooks.server.ts` that `zitadel setup --framework sveltekit` writes now reads `ZITADEL_URL`, `ZITADEL_PROJECT_SECRET` and `ZITADEL_PROJECT_ID` from SvelteKit's `$app/env/private`, declared in `src/env.ts`, so `npm run check` passes without `@types/node`, and a missing setting fails with an error naming it instead of proxying to a default server.
  
  **Breaking:** setup refuses SvelteKit 2 apps, which have no `$app/env/private`, and `zitadel doctor` and `zitadel eject` no longer recognize a SvelteKit 2 app set up by an earlier release. `@zitadel/sdk-sveltekit` now peers on `@sveltejs/kit` 3 only. Upgrade to SvelteKit 3 first.

### Patch Changes

- [#2289](https://github.com/zitadel/nextgen/pull/2289) [`5d164ad`](https://github.com/zitadel/nextgen/commit/5d164adc0c0bc6d03b66583e41416c5677842905) - The `AGENTS.md` section `zitadel setup` writes now says the generated pages and request boundary are the app's to change, as `zitadel doctor` treats them, and points at the documented `--zl-*` tokens and `::part()` names for theming; the CLI's agent skill says to capture output outside the app directory.

- [#2366](https://github.com/zitadel/nextgen/pull/2366) [`2fcf14c`](https://github.com/zitadel/nextgen/commit/2fcf14c45610a664186ba6be87128432b16f2ac0) - Every question the CLI asks now reads as a plain question, such as "What is the client ID of your Google OAuth app?" instead of "Client ID", and the client secret question says which project variable will hold it.

- [#2368](https://github.com/zitadel/nextgen/pull/2368) [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9) - `zitadel doctor` no longer checks a local Zitadel runtime for a project set up against a hosted server, so another app on port 8080 no longer fails it with `E_PORT_IN_USE`.

- [#2368](https://github.com/zitadel/nextgen/pull/2368) [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9) - The `AGENTS.md` section `zitadel setup` writes now says a page heading shown in place of the login's own has to follow its `zitadel-flow-step` event, since the login moves between sign-in and sign-up by itself, instead of suggesting a fixed heading that read "Sign in" during a sign-up.

- [#2386](https://github.com/zitadel/nextgen/pull/2386) [`3c324b5`](https://github.com/zitadel/nextgen/commit/3c324b5ac1a228b5bc2051057f99de64f3acba89) - `zitadel setup` creates React, Vue, Solid, Svelte and Qwik apps again: it pins `create-vite` 9.3.1, since 9.3.2 was published without its templates and setup then failed with "Could not detect a supported app framework".

- [#2299](https://github.com/zitadel/nextgen/pull/2299) [`f2660b2`](https://github.com/zitadel/nextgen/commit/f2660b2d0f5008bd11da45d85866cf5fb21d2e90) - When the server has no endpoint for a command, the CLI now says that the server and the CLI are different versions instead of reporting a missing resource, and still tells apart a `--server` that is not a Zitadel API.

- [#2371](https://github.com/zitadel/nextgen/pull/2371) [`4d4e814`](https://github.com/zitadel/nextgen/commit/4d4e81400bb37674a4c7a765d1924ba09e3d41c2) - `zitadel setup` asks fewer, clearer questions: your app's port only when that port is taken, and the server with the local one listed even when stopped. An empty client ID skips that sign-in provider and prints the `zitadel auth-method sso enable` command that adds it later, and Ctrl-C at any prompt exits with code 130 and no error.

- [#1649](https://github.com/zitadel/nextgen/pull/1649) [`bd0905d`](https://github.com/zitadel/nextgen/commit/bd0905d582fedab65979b193d2d8e49c55413054) - Commands the CLI suggests running next now keep the run's `--env`, `--env-file` or `--server`, so following one targets the same project instead of the default one.

- [#2308](https://github.com/zitadel/nextgen/pull/2308) [`bfdf226`](https://github.com/zitadel/nextgen/commit/bfdf22640561bf5fb7be2e6b3f91f659fa41b01d) - `zitadel start` now waits until the local server's database answers, not only its process, and `zitadel doctor`, `zitadel status` and `zitadel setup` count a local server as healthy only then, asking its `/readyz` instead of `/healthz`.

- [#2368](https://github.com/zitadel/nextgen/pull/2368) [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9) - `zitadel setup --use-case consumer` and `--use-case business` now make a user's given and family name their display name (`x-display`), so a signed-in session reads "Ada Lovelace" instead of only the email, in `getSession()` and `<zitadel-session>`.
  
  **Upgrading a project set up earlier:** add `"x-display": ["givenName", "familyName"]` to its user schema and run `zitadel deploy`; users who sign up after that show their name.

- [#2326](https://github.com/zitadel/nextgen/pull/2326) [`8e651ad`](https://github.com/zitadel/nextgen/commit/8e651adb02a98b392159801bc9e935d99e5e4148) - `zitadel doctor` now warns when the editor schemas in `.zitadel/meta/` are missing or outdated, which leaves a file's `$schema` pointing at nothing or at old rules, and `doctor --fix` writes the current ones; `branding eject` writes `.zitadel/meta/branding.json` the same way.

- [#2373](https://github.com/zitadel/nextgen/pull/2373) [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19) - `<zitadel-login>` now says why it switched between sign-in and sign-up by itself: an email without an account becomes a sign-up, with a note to fix a typo in the email field, and one with an account a sign-in; an identity provider sign-in without an account gets the same note. Flow API steps carry `purpose` and, after a switch, `notice`.
  
  **Upgrading a page or design from an earlier release:** a page that shows its own heading in place of the widget's should follow `step.purpose` from the `zitadel-flow-step` event, not step names, and a design ejected earlier shows the notice once its template renders `messages`, as the designs `zitadel branding eject` copies now do.

- [#2372](https://github.com/zitadel/nextgen/pull/2372) [`bbe402b`](https://github.com/zitadel/nextgen/commit/bbe402bd62421f3e7f37dd5e8cfac9760e799b06) - Adding a route to `protectedRoutes` alone now requires a sign-in on it: `zitadel setup` writes a Next.js `proxy.ts` (`middleware.ts` on Next.js 15) whose `matcher` covers every route but Next.js's build files; before, a route missing from the `matcher` stayed public without a warning.
  
  **Upgrading an app set up earlier:** it keeps its `matcher`; replace it with `["/((?!_next/static|_next/image|favicon.ico).*)"]`, or add each protected route to it.
- Updated dependencies [[`8c0655a`](https://github.com/zitadel/nextgen/commit/8c0655a61c3a98919db42e53086e9791b0444d6b), [`2d78353`](https://github.com/zitadel/nextgen/commit/2d78353e4191d576d8d163d312ae78be0e6c4341), [`08a369b`](https://github.com/zitadel/nextgen/commit/08a369b1b6e2218f284df5950bf65e5249091ea0), [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9), [`9b5a865`](https://github.com/zitadel/nextgen/commit/9b5a8655591384c54c4335acb426958a314dc024), [`b4fba1a`](https://github.com/zitadel/nextgen/commit/b4fba1abc92bc49584d4308ff762a748cb197b08), [`b8fb271`](https://github.com/zitadel/nextgen/commit/b8fb271bacc623010daedf8d2b019fba5b374171), [`cc033b4`](https://github.com/zitadel/nextgen/commit/cc033b4dcde7f207680a24483c354239088b717a), [`53386a7`](https://github.com/zitadel/nextgen/commit/53386a7de897e2e0605495246231d42558b27e87), [`69cfaa3`](https://github.com/zitadel/nextgen/commit/69cfaa32935a9f45026b27143b3a66438d93bf47), [`95ee0c5`](https://github.com/zitadel/nextgen/commit/95ee0c50187946547b83822f9d5bdc0fd4554267), [`6a39340`](https://github.com/zitadel/nextgen/commit/6a39340415b906c05492cfd07e428ad8880fac87), [`fedce7e`](https://github.com/zitadel/nextgen/commit/fedce7e399b15ebe9e1068e072f864f89ffb7bc8), [`d731223`](https://github.com/zitadel/nextgen/commit/d73122392f751aa64ec2f1afae24d74fd638e69c), [`1155fb1`](https://github.com/zitadel/nextgen/commit/1155fb1e1e8c2343aff8b2fbb69b00fa8e55ae7d), [`c51ec40`](https://github.com/zitadel/nextgen/commit/c51ec40c6b112fa2c28b975f48bd0e0dc8734360), [`19c5266`](https://github.com/zitadel/nextgen/commit/19c526658a745cc11ce7f6a566a29817947042b1), [`0cd5179`](https://github.com/zitadel/nextgen/commit/0cd5179e397767313d88484fc30eb9faf79f836f), [`db036a5`](https://github.com/zitadel/nextgen/commit/db036a50ad5ae80f7d7d5159ceaeecca4fb5992d), [`f2660b2`](https://github.com/zitadel/nextgen/commit/f2660b2d0f5008bd11da45d85866cf5fb21d2e90), [`37fa78e`](https://github.com/zitadel/nextgen/commit/37fa78eb565f48ee1a12b38bf2fac0d77e4c086e), [`778bdfb`](https://github.com/zitadel/nextgen/commit/778bdfb56a7e10689869c1fd7af34872446716cb), [`95d7c91`](https://github.com/zitadel/nextgen/commit/95d7c910ac58836ba51a1fd629bca000d6d86401), [`dcc1282`](https://github.com/zitadel/nextgen/commit/dcc1282fc30ae06735cdeb627eb013e3ec35df4f), [`89369c0`](https://github.com/zitadel/nextgen/commit/89369c0935f2f71a6ab3446757aa9f1ca23cafff), [`30a113d`](https://github.com/zitadel/nextgen/commit/30a113d205c5ab64a5784bd55e7ed94a123e81a1), [`c0e9b41`](https://github.com/zitadel/nextgen/commit/c0e9b417cc1814294ef337b1f9e0713553a54bd5), [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19), [`afac09f`](https://github.com/zitadel/nextgen/commit/afac09f7dd03ad9c215f5acd938aa91b693cf998), [`4bcb7c3`](https://github.com/zitadel/nextgen/commit/4bcb7c3a56d988929099e5c5431f705841963f92), [`ae9d6ab`](https://github.com/zitadel/nextgen/commit/ae9d6ab58abe244ce5dc80a403a440b360739652), [`2ecde76`](https://github.com/zitadel/nextgen/commit/2ecde76e573c125fd86b7cf7b918619426b624bd), [`8e962e8`](https://github.com/zitadel/nextgen/commit/8e962e854d1e2840dbd71d420103294c1d61cbb7), [`ce53276`](https://github.com/zitadel/nextgen/commit/ce53276e0a5a4908dd909e54a54477e8e834dc5b), [`89a3471`](https://github.com/zitadel/nextgen/commit/89a34712236d2edc2deb6f482b56a636726956e3), [`33918fa`](https://github.com/zitadel/nextgen/commit/33918faa4ac9300e53d43bf99b55191ba2daa07f), [`5ea7fe4`](https://github.com/zitadel/nextgen/commit/5ea7fe4f9bcaa323c67d2cd347e53e9ba9048d02), [`bfdf226`](https://github.com/zitadel/nextgen/commit/bfdf22640561bf5fb7be2e6b3f91f659fa41b01d), [`c21caeb`](https://github.com/zitadel/nextgen/commit/c21caeb5e6c797d092a970129eb2238884d9c9f3), [`5615b0d`](https://github.com/zitadel/nextgen/commit/5615b0dc05cf641d9890eec9bbe5a4eb4eefb809), [`82463d3`](https://github.com/zitadel/nextgen/commit/82463d3222339733a3832cd8ffa82e90f58c107b), [`63ea1c1`](https://github.com/zitadel/nextgen/commit/63ea1c144be49388e604ad99b99c1b14f8efef91), [`37d36c1`](https://github.com/zitadel/nextgen/commit/37d36c12b7da3d503a979534eb4b93f4c709214b), [`66ea694`](https://github.com/zitadel/nextgen/commit/66ea694fb7bd4a3b979260efc7a85649764d6772), [`8e962e8`](https://github.com/zitadel/nextgen/commit/8e962e854d1e2840dbd71d420103294c1d61cbb7), [`219a504`](https://github.com/zitadel/nextgen/commit/219a5042f2048a11939f8d7f1271b8efd21db107), [`44029c8`](https://github.com/zitadel/nextgen/commit/44029c80ce5267791f3f25014c4d9cf48b0654e0), [`0529137`](https://github.com/zitadel/nextgen/commit/05291373c78982cf31f8ee303101298db8ca1893), [`f85c3e7`](https://github.com/zitadel/nextgen/commit/f85c3e71fe6811e8f4cbd085838fa1d6fa5ba8b5), [`e9ba1b4`](https://github.com/zitadel/nextgen/commit/e9ba1b49b0e10dd83647deaa3df00446dd9bd0f9), [`ae9d6ab`](https://github.com/zitadel/nextgen/commit/ae9d6ab58abe244ce5dc80a403a440b360739652), [`fae2169`](https://github.com/zitadel/nextgen/commit/fae21695f2c88de85c8b5eb0347d281a7f177895), [`464a344`](https://github.com/zitadel/nextgen/commit/464a344d697ded78c7ac9624c85d7385be59af97), [`65e1b78`](https://github.com/zitadel/nextgen/commit/65e1b7834326cfdd82e366df33df026769bf07af), [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1), [`5bdb8f0`](https://github.com/zitadel/nextgen/commit/5bdb8f09e5d8828fe40d95ba1994899269d4a00c)]:
  - @zitadel/server@0.2.0
  - @zitadel/api@0.2.0
  - @zitadel/config@0.2.0

## 0.1.0

### Minor Changes

- [#2187](https://github.com/zitadel/nextgen/pull/2187) [`114c32c`](https://github.com/zitadel/nextgen/commit/114c32c4a86f7b05794528b889faad159d59bf3f) Thanks [@fforootd](https://github.com/fforootd)! - Add `zitadel api`, which calls any operation of the Zitadel API with your project's server and secret, including the ones no command covers yet. Name an operation by its `operationId` (`zitadel api queryUsers`) or its path (`zitadel api /users/query`), set query parameters and body fields with `-F name=value`, typed by the operation's schema, pass a whole body with `--input`, follow every page with `--paginate`, and preview the request as cURL with `--dry-run`. `zitadel api ls` lists the operations, and `--json` returns the response body as `data`. `@zitadel/api` exports the operations as data from `@zitadel/api/generated/operations`: each one's method, path, parameters, authentication and paging.

- [#2215](https://github.com/zitadel/nextgen/pull/2215) [`ab19e1e`](https://github.com/zitadel/nextgen/commit/ab19e1eb2b2cfcfe15000d8d97861d465a2d0c4b) Thanks [@fforootd](https://github.com/fforootd)! - Releases now publish to npm's `latest` tag as `0.x` preview versions, starting at `0.1.0`, instead of `1.0.0-alpha.N` under `alpha`: run the CLI as `npx @zitadel/cli@latest` and install the SDKs with `@latest`. The `1.0.0-alpha.N` versions are deprecated on npm. Until 1.0.0, a breaking change ships in a minor version, and its release note marks it **Breaking:**. `zitadel setup` pins the `@zitadel/*` packages it adds, and the commands it suggests, to the CLI's exact version on every release, and `zitadel start --runtime docker` runs the server image of that version.

### Patch Changes

- [#2190](https://github.com/zitadel/nextgen/pull/2190) [`43b20ea`](https://github.com/zitadel/nextgen/commit/43b20ea687081da0b074b8dfa95deb82ce921d98) Thanks [@mridang](https://github.com/mridang)! - `zitadel setup` now patches an existing SvelteKit, SolidStart, Qwik City or TanStack Start app instead of failing on it. The four patchers wrote the app shell and landing page (SvelteKit's `+layout.svelte` and `+page.svelte`, the other three's `routes/index.tsx`) on every run, so setup stopped with `E_CONFLICT` on any app that already had them and `--force` overwrote the user's own root layout and homepage. Like the Next and Nuxt patchers, they now write those files only when setup created the app skeleton itself and report them as conditionally scaffolded, so a pre-existing app keeps its shell and landing page while still getting the auth boundary and the login, register and profile routes.

- [#2177](https://github.com/zitadel/nextgen/pull/2177) [`9194819`](https://github.com/zitadel/nextgen/commit/919481901283c4dddc6ce32276439b47b53961e8) Thanks [@mridang](https://github.com/mridang)! - Add `@zitadel/sdk-next/components`, a `"use client"` entry that re-exports the React `ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` wrappers, so `project` and `locales` reach the element as properties after server-rendered hydration on React 19 and on React 18, where the raw elements lose them or write `[object Object]` attributes. The Next.js pages `zitadel setup` scaffolds now render the wrappers.
- Updated dependencies [[`114c32c`](https://github.com/zitadel/nextgen/commit/114c32c4a86f7b05794528b889faad159d59bf3f), [`d66f2ee`](https://github.com/zitadel/nextgen/commit/d66f2eecf3ed3814a277c86ae5837fd04c3fef1b), [`f4115f8`](https://github.com/zitadel/nextgen/commit/f4115f84a8c749d40c1d27c5698ef5c2ea88d723), [`b69348e`](https://github.com/zitadel/nextgen/commit/b69348e0741c91073a876daefeb39408d0e2faf6), [`7066bf8`](https://github.com/zitadel/nextgen/commit/7066bf86ad807ab8278e6c588f40e13f5e3be683), [`54000c1`](https://github.com/zitadel/nextgen/commit/54000c1c17aceb0553c462b2195ed32f39b30a30), [`17523dc`](https://github.com/zitadel/nextgen/commit/17523dcf8e55d9d8a07f27a05c6597749f81ef9b), [`8ef9c49`](https://github.com/zitadel/nextgen/commit/8ef9c495c97188893fd8b879c524ce8e097fa52b), [`77a4f86`](https://github.com/zitadel/nextgen/commit/77a4f8630ddec71c66cb442d64b982ba6e14bb38), [`dedd93b`](https://github.com/zitadel/nextgen/commit/dedd93ba07e58108771019e70466e858b504c374), [`1653960`](https://github.com/zitadel/nextgen/commit/16539605bbdeadbcf4d8ac2bbfa7e3e16b1af557), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`f80ea64`](https://github.com/zitadel/nextgen/commit/f80ea64893ce78a1a5511f1baef214d9b9869217), [`0e1ee74`](https://github.com/zitadel/nextgen/commit/0e1ee74cd4aa9239d90c91831fa0f4028003e7c6), [`5dea188`](https://github.com/zitadel/nextgen/commit/5dea1885224ee60b41c268ed501e179e0c648c6a), [`4d661a6`](https://github.com/zitadel/nextgen/commit/4d661a6fd1f392a496424803c320741f8755b628), [`fe8b825`](https://github.com/zitadel/nextgen/commit/fe8b82561af2d28a31ddea18b0ae972c8e7a92a1), [`aae6e07`](https://github.com/zitadel/nextgen/commit/aae6e07dddd858ee21b09a5ce4bf68d269b2bca6), [`831cb81`](https://github.com/zitadel/nextgen/commit/831cb81978e65f1b5d41b41330c31e9c43fd2030)]:
  - @zitadel/api@0.1.0
  - @zitadel/server@0.1.0
  - @zitadel/config@0.1.0

## 1.0.0-alpha.28

### Minor Changes

- [#2157](https://github.com/zitadel/nextgen/pull/2157) [`adf6453`](https://github.com/zitadel/nextgen/commit/adf64530b8a647465ae80888fb52232d05107809) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup --dev-port <port>` now moves an app that's already set up to another port instead of skipping it. It allows the new origin on the server, then updates the dev script or dev-server config, `ZITADEL_ISSUER` in `.env.local` and `zitadel.json` together, so an app whose port is taken (`EADDRINUSE`) signs in on the new port after one command. The README and AGENTS.md sections setup writes name this command.

- [#2071](https://github.com/zitadel/nextgen/pull/2071) [`fa301b9`](https://github.com/zitadel/nextgen/commit/fa301b96daf57512cef6ffb4eb60fdd49cff33e4) Thanks [@fforootd](https://github.com/fforootd)! - The dev proxies `zitadel setup` writes for React, Vue, Angular, Solid, Svelte
  and Qwik apps now keep the app's session in a cookie named after its project,
  `__nextgen_session_<project id>`, as the server SDKs do. On `localhost`, signing
  in to such an app no longer signs you out of the Console of `zitadel start`, and
  signing in to the Console no longer signs you out of the app. The project comes
  from `ZITADEL_PROJECT_ID` in `.env.local`; without it the proxy passes cookies
  through as before.

  For an app set up with an earlier CLI, run `zitadel doctor --fix`: it adds this
  to the dev proxy the CLI wrote, and `zitadel doctor` warns until then. (Running
  `zitadel setup` again leaves an app that is already set up alone.) A dev proxy
  changed by hand since is left as it is, and `zitadel doctor` says the hooks must
  be added by hand. A dev session from before the change is not carried over, so
  sign in to the app once more.

### Patch Changes

- [#2056](https://github.com/zitadel/nextgen/pull/2056) [`d04f94b`](https://github.com/zitadel/nextgen/commit/d04f94b50061418b1dba90f3f8b8ddfa0dee9adf) Thanks [@fforootd](https://github.com/fforootd)! - Built-in schemas are now named under `https://zitadel.com/schemas/v1`, for example `https://zitadel.com/schemas/v1/user-schema.json`, instead of `https://nextgen.com/api/schemas`, a domain Zitadel does not own. The base is an identifier, not an address: the server never fetches a URL in either namespace. Existing projects need no change: a built-in schema's id resolves under either base everywhere the API reads one, including `GET /schemas/{id}`, a flow definition's `user_schema`, a release's schema pointer, the users list's `schema` filter, and bootstrap user documents. A server still configured with the previous base accepts the new ids too. Projects created by `zitadel setup` from now on reference the new URLs, so pair this CLI with a server from this release or later.

- [#2056](https://github.com/zitadel/nextgen/pull/2056) [`d04f94b`](https://github.com/zitadel/nextgen/commit/d04f94b50061418b1dba90f3f8b8ddfa0dee9adf) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` without `--server`, and the setup wizard's Zitadel Cloud choice, now target the hosted preview at `https://preview.zitadel.com` instead of `https://api.zitadel.cloud`. A project whose `zitadel.json` names a server keeps using that server.

- [#2144](https://github.com/zitadel/nextgen/pull/2144) [`122864a`](https://github.com/zitadel/nextgen/commit/122864a9a65bd637a42258da9aaadc65cf462548) Thanks [@fforootd](https://github.com/fforootd)! - A server `zitadel start` runs can now sign users in through an identity provider on this machine, such as a test provider on `http://localhost:9400`. `start` passes `NEXTGEN_HTTPCLIENT_ALLOW_LIST=localhost,127.0.0.0/8,::1/128` to the server unless `.env.local`, `.env` or the shell sets it; set it empty to turn it off. `auth-method sso enable` no longer warns about a localhost issuer on such a server, and on a `--runtime docker` server it warns that the container cannot reach this machine's localhost.

- [#2153](https://github.com/zitadel/nextgen/pull/2153) [`21ac783`](https://github.com/zitadel/nextgen/commit/21ac783d40f0480d93aaea550eb938e8f98a96dd) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel plan` shows an edit inside a list as the lines that changed. A flow's
  steps and a step's actions are matched by `name`, so adding a field to one step
  prints that one line under the step, with the untouched steps summarized as
  hidden, instead of the whole `steps` list removed and added again. Lists of
  values such as `fields` mark the items added or removed.

  `zitadel apply` and `zitadel setup` no longer rewrite your `.zitadel/` files
  with what the server stored: after applying a connection, `.zitadel/idps/*.json`
  no longer gains `pkce_enabled`, `token_endpoint_auth_method` and
  `id_token_mapping`. A field you leave out reads as the server's default, so
  `plan` reports no change after an `apply`. The one file `apply` still rewrites,
  and lists in `files_updated`, is a flow whose `user_schema` pins a schema
  revision id the apply superseded.

- [#2145](https://github.com/zitadel/nextgen/pull/2145) [`4d63c44`](https://github.com/zitadel/nextgen/commit/4d63c44b4f60dd02382d28fbc2fcf5fd1046f065) Thanks [@fforootd](https://github.com/fforootd)! - A Next.js app created by `zitadel setup --framework next` no longer logs ``Could not validate `instant` `` errors in `next dev` on every request to `/`. The home page setup writes still redirects to `/login`, and now opts out of Next.js's instant-navigation check, which Cache Components (on by default in new Next.js apps) runs on every page. The `@zitadel/sdk-next` README's `auth()` examples now render the component that calls `auth()` inside `<Suspense>` and import it from `@zitadel/sdk-next/server`, so they build with Cache Components on.

- [#2148](https://github.com/zitadel/nextgen/pull/2148) [`3d80fcb`](https://github.com/zitadel/nextgen/commit/3d80fcba9cf55a6c19c31912451e67e6cfc5d980) Thanks [@fforootd](https://github.com/fforootd)! - The `/login`, `/register` and `/profile` pages that `zitadel setup` writes for a new Next.js app paint the sign-in page's dark background on the first paint, so they no longer show a white page before the sign-in form loads.

- [#2151](https://github.com/zitadel/nextgen/pull/2151) [`b53ef49`](https://github.com/zitadel/nextgen/commit/b53ef494bce234fc3f1e54c6cb4bd0cf288423c5) Thanks [@fforootd](https://github.com/fforootd)! - Editors no longer flag `zitadel.json` for an unreachable schema. `zitadel setup` now writes the schema of `zitadel.json` to `.zitadel/meta/project.json`, next to the flow and user-schema dialects, and points the file's `$schema` at it, so editors validate the project configuration offline instead of trying to load `https://schemas.zitadel.com/v2/project.schema.json`, which never existed. In a project set up earlier, delete the `$schema` line from `zitadel.json` to silence the warning; only editors read it.

- [#2077](https://github.com/zitadel/nextgen/pull/2077) [`7c3d3dc`](https://github.com/zitadel/nextgen/commit/7c3d3dc557c3be1626c732e61221e33a180e4718) Thanks [@fforootd](https://github.com/fforootd)! - The Qwik meta-framework SDK is `@zitadel/sdk-qwik-router`, named after Qwik Router, which Qwik 2 renamed from Qwik City; it was never published as `@zitadel/sdk-qwik-city`. The CLI calls the framework `qwik-router` too (`zitadel setup --framework qwik-router`), and its docs page moved to `/docs/sdks/qwik-router`.

- [#2076](https://github.com/zitadel/nextgen/pull/2076) [`12b3226`](https://github.com/zitadel/nextgen/commit/12b3226ca941e51534d834c23eea01a872153d9f) Thanks [@fforootd](https://github.com/fforootd)! - The server SDKs now count a session as signed in only when it belongs to the
  app's own project. A session of another project on the same server, such as a
  second app on the same host or the console of a local `zitadel start`, reads
  as signed out in `protectedRoutes`, `auth()` and `getAuth()`, and its cookie is
  left in place for the app it belongs to.

  The project comes from the new `projectId` middleware option, else
  `ZITADEL_PROJECT_ID`, else the framework's public project id variable
  (`NEXT_PUBLIC_`, `VITE_` or `PUBLIC_ZITADEL_PROJECT_ID`). `zitadel setup`
  already writes these to `.env.local`. A deployment that sets none of them must
  set `ZITADEL_PROJECT_ID`, or nobody is signed in. With `@zitadel/sdk-nuxt`, the
  public project id (`NUXT_PUBLIC_ZITADEL_PROJECT_ID`) decides unless
  `nextgen.projectId` names one, so a built server follows it at runtime. A JWT
  session token must name the project in its `aud` claim. `auth()` in
  `@zitadel/sdk-next` also takes the project of `configureZitadel()`; with
  `createProxy(config)`, pass the same project to `auth()` when it lives only in
  that handle.

  `GET /sessions/me` takes an optional `project_id` and answers a session of
  another project with `403 sess.project_mismatch`. The SDKs send it, and so do
  `getSession()` in `@zitadel/sdk-next`, `<zitadel-session>`, `<zitadel-logout>`
  and the console. `getSession()` takes the project from its `projectId` option,
  `configureZitadel()` or `NEXT_PUBLIC_ZITADEL_PROJECT_ID`, and without one reads
  as signed out. Signing out with `<zitadel-logout>` or `<zitadel-session>` no
  longer ends another project's session. The `AGENTS.md` guidance that
  `zitadel setup` writes now tells agents to read the session this way.

  A Bearer token that is not this app's no longer decides what happens to the
  session cookie that came with it: the cookie is judged, and cleared only when
  the backend refuses it, on its own.

  In `@zitadel/api`, `getMySession()` now takes its query parameters first: call
  `getMySession(undefined, init)` where you called `getMySession(init)`. In
  `@zitadel/sdk-core`, `checkOpaqueSessionToken()` and
  `validateOpaqueSessionToken()` take the project id as a fourth argument, and
  `resolveSession()` is the one implementation of these rules behind every server
  SDK's middleware.

  The `@zitadel/sdk-next` middleware also no longer lets a session that has not
  finished signing in through `protectedRoutes`.

- Updated dependencies [[`0f4b901`](https://github.com/zitadel/nextgen/commit/0f4b901f60f2ed20bff71e321564d3b1fc187eab), [`83ffa22`](https://github.com/zitadel/nextgen/commit/83ffa22d6d8945e8234ced513083b3f17d85a5f0), [`d04f94b`](https://github.com/zitadel/nextgen/commit/d04f94b50061418b1dba90f3f8b8ddfa0dee9adf), [`21ac783`](https://github.com/zitadel/nextgen/commit/21ac783d40f0480d93aaea550eb938e8f98a96dd), [`2981820`](https://github.com/zitadel/nextgen/commit/2981820879b27d300c0c39b792c891df1ff9f341), [`61fad70`](https://github.com/zitadel/nextgen/commit/61fad700031c3d7331a1f0bd0dcda188e513254d), [`bd5b5f6`](https://github.com/zitadel/nextgen/commit/bd5b5f67c5adf50067716c012183efa73b175cc3), [`437c7f1`](https://github.com/zitadel/nextgen/commit/437c7f127395ac45c8b014948c627516c1f9b4af), [`aa3454d`](https://github.com/zitadel/nextgen/commit/aa3454dba80ba69124053a975e3d53c7b6a99a2e), [`7c7bd5d`](https://github.com/zitadel/nextgen/commit/7c7bd5d731c90e3624b2b8fbfe62f6f719492adc), [`b53ef49`](https://github.com/zitadel/nextgen/commit/b53ef494bce234fc3f1e54c6cb4bd0cf288423c5), [`628e101`](https://github.com/zitadel/nextgen/commit/628e101e5c254ab8bdaca830fc6e4acbd084b41e), [`767f391`](https://github.com/zitadel/nextgen/commit/767f391de04c1209c7b3d114c8b3ff87bda13667), [`43b52f6`](https://github.com/zitadel/nextgen/commit/43b52f627ce1fb09765f5726102342fb031c5a5e), [`12b3226`](https://github.com/zitadel/nextgen/commit/12b3226ca941e51534d834c23eea01a872153d9f), [`5bf2573`](https://github.com/zitadel/nextgen/commit/5bf257321b290dc54befe3a32b4c39027bd25a2b), [`f2b8ff4`](https://github.com/zitadel/nextgen/commit/f2b8ff40807523e42cc0fc8318f4aceb11e4021e), [`f65cebe`](https://github.com/zitadel/nextgen/commit/f65cebe8142daaab33882a8ae22822a75bd94e6f), [`e90dade`](https://github.com/zitadel/nextgen/commit/e90dade940d52ce4827ed63d0171d0de68cf2959)]:
  - @zitadel/server@1.0.0-alpha.28
  - @zitadel/api@1.0.0-alpha.28
  - @zitadel/config@1.0.0-alpha.28

## 1.0.0-alpha.27

### Patch Changes

- [#2054](https://github.com/zitadel/nextgen/pull/2054) [`de6f94b`](https://github.com/zitadel/nextgen/commit/de6f94b608e6831b57a46555eaa9cac282b9a47d) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now creates new Next.js apps on Next.js 16.4.2 instead of 16.2.4. Next.js 16.2.4 has known advisories, among them a critical remote code execution and several ways around Middleware / Proxy, the layer `nextgenMiddleware` protects routes in. An app created by an earlier `zitadel setup` keeps the version it was created with: upgrade it with `npm install next@^16.4.2`.

- [#2053](https://github.com/zitadel/nextgen/pull/2053) [`67dac68`](https://github.com/zitadel/nextgen/commit/67dac68bff6059f8efe208870ecbbbf3fd786534) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` no longer leaves a half-set-up app behind in a directory it
  creates a new app in. It creates the app only once it has every answer, so
  cancelling a question leaves the directory as it was. When a later step fails,
  such as an unreachable server, a failed upload of the default schema, or Ctrl-C,
  setup removes the app again and puts back what the directory held. The next run
  then sets up a new app, with the `/` → `/login` redirect, instead of treating
  the leftover skeleton as an app that existed before. In an empty directory,
  `--dry-run` no longer runs the framework's generator (such as
  `create-next-app`): it previews the project and writes nothing.

- [#2058](https://github.com/zitadel/nextgen/pull/2058) [`3f81a75`](https://github.com/zitadel/nextgen/commit/3f81a75352439fcccdeada4eac9173e42ca75ae2) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel stop` and `zitadel reset` no longer fail with `spawn docker ENOENT` on a machine without Docker. The default runtime does not need Docker, and where Docker is not installed there is no container to remove, so both now stop or reset the directory's local server as usual. `zitadel start` likewise no longer fails when it moves a directory that used `--runtime docker` back to the default runtime after Docker was uninstalled.

- Updated dependencies [[`0f7a1e4`](https://github.com/zitadel/nextgen/commit/0f7a1e473c4c93b8da95c5b0cff6bbde07dc0701), [`bde5023`](https://github.com/zitadel/nextgen/commit/bde50236d51917b07070fbc443127fed52597ae5), [`2d4f5f0`](https://github.com/zitadel/nextgen/commit/2d4f5f06d635d8451f5e7d1b68312c7370be18c4)]:
  - @zitadel/server@1.0.0-alpha.27
  - @zitadel/api@1.0.0-alpha.27
  - @zitadel/config@1.0.0-alpha.27

## 1.0.0-alpha.26

### Minor Changes

- [#1492](https://github.com/zitadel/nextgen/pull/1492) [`9d41590`](https://github.com/zitadel/nextgen/commit/9d41590a70cd2282eb8bda8b76cbb78638ee535a) Thanks [@mridang](https://github.com/mridang)! - Add the `zitadel auth-method` commands, one per sign-in method: `auth-method password enable|disable`, `auth-method passkey enable|disable`, and `auth-method sso enable|disable --provider <name>`. `auth-method sso enable` takes `--provider google`, or `--provider custom` with `--slug`, `--display-name`, `--issuer` and optional `--scopes` for any other OpenID Connect provider. `zitadel auth-method sso disable` is new: it removes a provider from the schema and the login flows, and keeps its connection and credentials; a custom provider is named by its slug, as in `--provider acme-sso`. `zitadel sso enable` is removed; run `zitadel auth-method sso enable` instead, with the same flags. The commands change only local files, apart from `auth-method sso enable`, which also stores the provider's credentials on the project; `plan` and `apply` publish the schema and flow changes. Before writing or publishing anything, they refuse:

  - disabling a method that a login flow still asks for;
  - changing a method while a flow has errors that prevent checking it;
  - disabling the schema's last way to sign in, unless you confirm in a terminal or pass `--force` (meant for a schema whose users are only managed through the API);
  - enabling password on a schema without `x-identifier`;
  - editing a value that is not the shape these commands edit, or a schema that points at an external URL.

  The console's empty identity-provider list now tells you to run `zitadel auth-method sso enable`.

- [#373](https://github.com/zitadel/nextgen/pull/373) [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7) Thanks [@mridang](https://github.com/mridang)! - Add SvelteKit, TanStack Start, SolidStart and Qwik City meta-framework SDKs, mirroring sdk-next and sdk-nuxt. Each ships a server integration that proxies `/__nextgen/*` to the auth backend (attaching the project secret to the `POST /sessions/exchange` handoff only, and forwarding the identity-provider callback's redirect onto the app), verifies the session JWT via JWKS with the Web Crypto API, and redirects unauthenticated requests on protected routes, plus a `getAuth` helper. The SvelteKit, SolidStart and Qwik City SDKs are server-only; their pages render the login, logout and session widgets with the matching framework component SDK (`@zitadel/sdk-svelte`, `@zitadel/sdk-solid`, `@zitadel/sdk-qwik`). The server glue uses each framework's native primitive: a SvelteKit `handle` hook (`createNextgenHandle`), a SolidStart `onRequest` middleware (`createNextgenMiddleware`), a Qwik City `RequestHandler` (`createNextgenOnRequest`), and a TanStack Start request middleware (`createNextgenRequestMiddleware`, with the framework-agnostic `handleNextgenRequest` core exported too). All JWT verification and proxy logic is shared from `@zitadel/sdk-core`.

  Like the Nuxt SDK, these SDKs sign in only a session that names a user. The backend sets the session cookie before a sign-in verifies any factor, so an anonymous session reads as signed out, and its cookie is kept so its sign-in can still complete. The signed-in session carries the user's `identifier`, `identifierProperty` and `display`, and a dead session cookie is cleared on every unauthenticated response. `protectedRoutes` guards full page loads, while the `ZitadelSession` card covers client-side navigation; each README shows how to guard a page on the server before it renders: a `+page.server.ts` load in SvelteKit, a preloaded server query in SolidStart, a `routeLoader$` in Qwik City and a `beforeLoad` server function in TanStack Start.

  `@zitadel/sdk-core/middleware` exports `validateOpaqueSessionToken`, the backend session check these SDKs share, and `requiresProjectSecret`, the rule that only the `POST /sessions/exchange` handoff carries the project secret.

  `@zitadel/sdk-tanstack-start` also ships the widgets, so a TanStack Start app installs no other Zitadel package. Its `/react` entry exports `@zitadel/sdk-react`'s `ZitadelLogin`, `ZitadelLogout` and `ZitadelSession` components (every event callback, `children` slots and the signed-in session card), `businessLocales`, and every type `@zitadel/sdk-react` exports, such as `ZitadelFlowCompleteDetail` for typing a callback. Because TanStack Start server-renders every route, the components render nothing on the server and during hydration and mount right after with every prop in place, so a widget never starts a flow with its defaults. The `/client` entry exports `configureZitadel`, `getApi` and `getZitadelConfig`. The README's `src/start.ts` example registers `createCsrfMiddleware` ahead of auth, because adding that file turns off TanStack Start's automatic CSRF protection for server functions.

  sdk-sveltekit peers `@sveltejs/kit` `^2.0.0 || ^3.0.0` and `svelte` `^5.0.0`, the Svelte range `@zitadel/sdk-svelte` supports. sdk-solid-start peers `solid-js` `^1.8.0`, the range `@zitadel/sdk-solid` supports.

  sdk-qwik-city targets Qwik 2: it peers `@qwik.dev/core` and `@qwik.dev/router` (`^2.0.0-beta.45`), like `@zitadel/sdk-qwik`, whose widgets its pages render. A Qwik 1 City app (`@builder.io/qwik-city`) must migrate to `@qwik.dev/*` first. It reads `ZITADEL_URL` and `ZITADEL_PROJECT_SECRET` per request from Qwik City's `ev.env`, which carries `.env.local`, falling back to `process.env`.

  The CLI now detects, scaffolds, and integrates all four meta-frameworks end to end. New detectors recognise SvelteKit (`@sveltejs/kit`), SolidStart (`@solidjs/start`), Qwik City on Qwik 2 (`@qwik.dev/router`) and TanStack Start (`@tanstack/react-start`) and run before their base-SPA detectors so a meta-framework app is no longer mistaken for a bare SPA (the React detector now also excludes TanStack Start). Each gains a scaffolder and a patcher that wires the framework-native server entrypoint (`src/hooks.server.ts`; `src/middleware.ts` registered via the `solidStart()` plugin in `vite.config.ts`; `src/routes/plugin@nextgen.ts`; and a `src/start.ts` request middleware respectively), the landing/login/register/profile routes rendering the widgets from the framework component SDK (from `@zitadel/sdk-tanstack-start/react` for TanStack Start), the public project-id env var, and the matching `@zitadel/sdk-*` dependency. SvelteKit pages read the project id from `VITE_ZITADEL_PROJECT_ID`, which setup seeds in `.env.local`. The generated `/profile` page renders the "signed in as" session card with sign-out, and `setup --use-case business` wires the `businessLocales` work-email copy into the login and register pages. Setup pins the app's `dev` script to the port it registers as the project's origin, with `--strictPort`, and refuses a SolidStart 1 app up front with the reason. `doctor` treats the auth entrypoint, and SolidStart's `vite.config` middleware registration, as managed infrastructure and fails when either is missing.

- [#1698](https://github.com/zitadel/nextgen/pull/1698) [`c98df9c`](https://github.com/zitadel/nextgen/commit/c98df9c779cac941333ad7a6b361fcbde04cca7e) Thanks [@mridang](https://github.com/mridang)! - Add a custom OpenID Connect provider to the CLI. `zitadel sso enable --provider custom` takes a connection name (`--slug`), a sign-in button name (`--display-name`), an `--issuer` and optional `--scopes` (`openid` required, defaulting to `openid profile email`), and writes `.zitadel/idps/<slug>.json`, enables it on the user schema and adds it to every login flow, as it does for Google. The connection is identified by its slug rather than its issuer, so a Project can hold several connections to one issuer; a name already used for a connection to a different issuer is refused. `zitadel setup` offers the same as "another OpenID Connect provider", with `--sso custom` and `--sso-slug`, `--sso-display-name`, `--sso-issuer` and `--sso-scopes` for scripted runs. The connection maps the standard OpenID Connect claims the schema defines and trusts `email` only when the provider reports `email_verified`; other mappings are made by editing the file. Adding a second provider after `apply` no longer reports the conflict and registration steps as hand-edited because the platform filled in their empty `gates` and `sso_providers`. `@zitadel/config/idp` no longer exports `ISSUER_REQUIREMENT` or `isSupportedIssuer`; use `parseIssuer`, which returns the issuer or why it is refused. `idpProvider` and `IDP_PROVIDERS` now cover only the catalog's own providers, `IdpProvider.template` is `string | undefined` because a custom connection names no template, and `selectionSlug` is gone in favour of `providerOf(selection).slug`.

- [#1865](https://github.com/zitadel/nextgen/pull/1865) [`330c823`](https://github.com/zitadel/nextgen/commit/330c823f2a4a73a7356f5698b170e5ccf42503d4) Thanks [@fforootd](https://github.com/fforootd)! - The resource commands now take every field of a body as a flag, nested ones included: a nested field's flag is its path joined with `-`. `zitadel idps create` takes `--slug`, `--display-name`, `--oidc-issuer`, `--oidc-client-id`, `--oidc-client-secret` and `--oidc-scopes` instead of only a JSON document. `zitadel grants create` names its principal with `--user-identifier` or `--team-name`, and `zitadel projects update` sets the password hashing method with `--password-hash-algorithm` and `--password-hash-params-*`. A boolean takes `--no-<flag>` for `false`, and a list is a repeated flag. `--set <path>=<value>` (or `<path>:=<json>`) sets any field by its dot path, and `=` reads the value as the type the field has, so `--set oidc.pkce_enabled=false` is a boolean. `zitadel idps create --file` and `--data` take the connection document itself, the same shape as `.zitadel/idps/<slug>.json`; a body still wrapped in `idp` is accepted too.

  - A field flag over `--file` or `--data` now changes only the key it names: `--attributes givenName=Ada` on top of a file no longer drops the file's other attributes.
  - A `${{ NAME }}` variable reference is no longer refused as a credential, so `zitadel idps create --data` works. Booleans, enum values, declared numbers and endpoint URLs such as `token_endpoint` are no longer refused or redacted either. Free-form text in a field named like a credential is still refused, now also from the field flags and `--set`; write references in single quotes so the shell leaves `${{` alone.
  - `--dry-run` shows those values instead of `«redacted»`, so the `body` it prints can be saved and sent later with `--file`.
  - `zitadel resources --json` lists every nested field with its dot path, flag, kind and whether it is required.

- [#2009](https://github.com/zitadel/nextgen/pull/2009) [`78f51e4`](https://github.com/zitadel/nextgen/commit/78f51e4a8ca3637af590f141ae2f9fdc17225f98) Thanks [@mridang](https://github.com/mridang)! - `setup` now pins every framework's Zitadel SDK at the CLI's own version through one rule, as it already did for Next.js, instead of the floating `alpha` tag. The app stays on the SDK that matches the files the CLI wrote, and `doctor` warns when the CLI and the pinned SDK drift apart.

- [#1703](https://github.com/zitadel/nextgen/pull/1703) [`3f55e42`](https://github.com/zitadel/nextgen/commit/3f55e42ec5a86f2a335b39639414faa2864e292c) Thanks [@mridang](https://github.com/mridang)! - `zitadel plan` and `zitadel apply` now check the SSO configuration across files before anything is sent, and stop with one error that names the file, the steps and the name at fault, and what to change. It reports what the plan touches and the files those reference, so an older mistake in an unrelated file does not stop an edit. It catches a step that offers a provider its user schema does not list, or when SSO is off; a schema that lists a provider with no connection file; a step that offers providers but does not route every outcome (a `user_already_exists` route that carries an action does not count); a claim mapping that fills nothing the schema defines; a mapping or `verified_claims` key that names a property no schema has (a top-level name, not a dotted path); and a `verified_claims` key with no `claim_mapping` row. Two connection files with the same slug or the same project variable stop `plan` and `apply` too, as part of that check. A connection that cannot create users needs only `sso_authenticated` routed and no claim mapping. `@zitadel/config/validate` is now one validation library: `validateFlowDefinition` for a single flow and its schema, and the new `validateProject` for the whole working tree, with every rule named once in a typed registry. `FlowValidationRuleId` is now `FlowRuleId`; the old name stays as a deprecated alias.

  Connection files are held to the platform too, and these checks are not turned off by `ZITADEL_SKIP_FLOW_VALIDATION`, which switches off flow validation and the cross-file check above. A `client_id` or `client_secret` that names a project variable must find it: a missing one fails with `E_CREDENTIAL_MISSING`, a client secret that is not a secret variable, a client id that is a secret one, or one variable for both is refused. Editing the `slug`, `protocol`, `oidc.issuer`, the OAuth2 endpoints or `subject_claim` of a connection that was already applied (an absent OIDC `subject_claim` reads as `sub`) is refused with the field and file named. `plan` stops when the project's variables or an edited connection's stored copy cannot be read, instead of skipping the checks.

  A removed connection file is reported apart from the changes, because the platform cannot delete it yet: `plan --json` and `apply --json` carry `unsupported_deletions` (a count, with the files in `unsupported_deletion_files` on `apply`), the headline no longer says "no changes", and `apply` no longer says everything is in sync. A renamed connection file is planned and reported as a move (`move` in `changes`, with `moved_from`), shown as a diff against the stored connection.

- [#1677](https://github.com/zitadel/nextgen/pull/1677) [`44abdb8`](https://github.com/zitadel/nextgen/commit/44abdb8e827ce34d7aae8d620d43904b3142baf9) Thanks [@adlerhurst](https://github.com/adlerhurst)! - Project create/get/query now return typed `origins` (`pattern` + `kind`) instead of `preview_origins`. Nested `POST /projects/{id}/origins` and `.../origins/remove` are available (server returns 501 until the origins service ships).

- [#1643](https://github.com/zitadel/nextgen/pull/1643) [`3dfdfeb`](https://github.com/zitadel/nextgen/commit/3dfdfebba5d0ba022a3b4c5621f3a02a9ff8b9ba) Thanks [@vitorbari](https://github.com/vitorbari)! - Environments are gone. `GET /environments`, `GET /environments/{name}` and the `environment.created` event are removed, the CLI drops `zitadel environments list` and `zitadel environments get`, and projects are created without the default `dev`, `staging` and `prod` environments. Variables belong to the project alone: `environment_name` on the variable operations answers `env.not_found`. The deployment operations answer 501 until deployments target origins.

- [#1687](https://github.com/zitadel/nextgen/pull/1687) [`aacf8d2`](https://github.com/zitadel/nextgen/commit/aacf8d26dba2ef94f18692d4cbe9d2c5009b511e) Thanks [@mridang](https://github.com/mridang)! - Show a one-time banner, at the top of `zitadel` and `zitadel setup`, when AI coding agents (Claude Code, Cursor, Gemini CLI, and others) are detected, telling the developer to run `npx skills add zitadel/nextgen --full-depth` to give them the Zitadel skills. The CLI installs nothing itself. The banner is skipped in CI, with `--json` or `--non-interactive`, and when `NO_SKILLS_PROMPT` is set.

### Patch Changes

- [#1730](https://github.com/zitadel/nextgen/pull/1730) [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57) Thanks [@fforootd](https://github.com/fforootd)! - The `zitadel-cli` agent skill now points agents at the sign-out button that apps generated by `zitadel setup` actually render, `zitadel-session-logout` inside `<zitadel-session>`, instead of `<zitadel-logout>`'s `.signout-btn`, which those apps don't render, and describes `typography.font_url`, which it said could not be set yet. It also says where `next_commands` sits in the JSON envelope, and tells agents to always pass `@alpha`, because bare `npx @zitadel/cli` runs an early `0.0.0` build. The `@zitadel/components` README now lists the sign-out hooks of `<zitadel-session>` and says how to reach the sign-out button of `<zitadel-logout>`, which has none.

- [#1927](https://github.com/zitadel/nextgen/pull/1927) [`234272a`](https://github.com/zitadel/nextgen/commit/234272af0566f77e6e595ae5e71b258ec0214a9f) Thanks [@mridang](https://github.com/mridang)! - `setup` now checks the running Node against the `engines.node` of the framework CLI before it creates a new app, for every framework, with one shared check that each scaffolder configures. The range is asked of npm for the exact CLI that setup runs, gives up after 5 seconds and then uses a built-in range, so an unreachable registry no longer holds `setup` up. For Angular it refuses a Node the Angular CLI would refuse, with a message that names the Node versions Angular needs (for Angular 22, `^22.22.3 || ^24.15.0 || >=26.0.0`, which the Angular CLI applies one major at a time, so only 22.x, 24.x and 26.x at or above those versions are accepted and Node 27 is refused), and only warns on Node 23 and 25, which the Angular CLI runs on with a warning; previously the refusal surfaced only as a generic "exited with status 3" error. Next.js, Nuxt, React, Vue, Solid, Svelte and Qwik never refuse, because their CLIs carry on or only warn on an unsupported Node, but `setup` now adds a warning to the envelope's `warnings` when the Node is outside the range.

- [#1917](https://github.com/zitadel/nextgen/pull/1917) [`d0ba5da`](https://github.com/zitadel/nextgen/commit/d0ba5dad6f1acee3ccfe8f2d9a08793961dca166) Thanks [@mridang](https://github.com/mridang)! - `setup` moves a dependency from `devDependencies` into `dependencies` instead of listing it in both. A package the app already had in `devDependencies` was added a second time, and some toolchains refuse a package listed twice. A runtime dependency is never demoted: when the app already lists a package in `dependencies` and a dev add arrives, it stays where it is, and `peerDependencies` and `optionalDependencies` entries are left alone.

- [#1954](https://github.com/zitadel/nextgen/pull/1954) [`0a0bf20`](https://github.com/zitadel/nextgen/commit/0a0bf20b8920dd31b29d4ece89da0dcbb6e271d6) Thanks [@mridang](https://github.com/mridang)! - Every framework detector now declares its minimum version and one shared check enforces it, so `setup` and `doctor` refuse Nuxt below 4, Vue below 3, Angular below 17, Solid below 1.6 and Qwik below 2.0.0-beta.45 (the first release the SDK accepts) up front, as they already did for Next.js, React and Svelte. The SDK peer ranges already refused these at install time; the CLI now says so at setup with an upgrade hint. Angular below 17 now fails with `E_UNSUPPORTED_PROJECT_SHAPE` instead of `E_VALIDATION`, and every framework is also judged by its installed version, not only Next.js.

- [#373](https://github.com/zitadel/nextgen/pull/373) [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7) Thanks [@mridang](https://github.com/mridang)! - - A Svelte app on Svelte 4 is refused up front with the reason, instead of failing later on an uninstallable Svelte 5 component library.
  - The setup summary names every framework with its version ("Angular 20.1.0 · TypeScript · npm") instead of the raw id; Angular, Solid and Qwik apps showed no version at all.

- [#1759](https://github.com/zitadel/nextgen/pull/1759) [`30cec27`](https://github.com/zitadel/nextgen/commit/30cec278dd443a3a2139807e9ce7d9b196a1f521) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` no longer writes the server URL and the project id into a Nuxt app's `nuxt.config.ts` as fixed fallbacks, so the app follows `ZITADEL_URL` and `NUXT_PUBLIC_ZITADEL_PROJECT_ID` in `.env.local`, as Next.js and Vite apps do. It also stops writing the unused `runtimeConfig.zitadelUrl` and `runtimeConfig.public.nextgenProxyPath`. An app set up earlier keeps its config: remove `nextgen.url` and `runtimeConfig.public.zitadelProjectId` from its `nuxt.config.ts` to follow `.env.local` too.

- [#2020](https://github.com/zitadel/nextgen/pull/2020) [`fdf59ee`](https://github.com/zitadel/nextgen/commit/fdf59ee803bc0423b5b95d824f84ce8ed9b9cbcc) Thanks [@mridang](https://github.com/mridang)! - The Nuxt scaffold no longer adds `@zitadel/api`, `@zitadel/components` and `@zitadel/design-tokens` to `build.transpile` in `nuxt.config.ts`. The app depends only on `@zitadel/sdk-nuxt`, which owns those packages, and builds and renders the login page without the entries. Apps scaffolded earlier keep their entries, which are harmless, and `doctor` and `eject` still recognise their config as wired.

- [#2015](https://github.com/zitadel/nextgen/pull/2015) [`b7646e9`](https://github.com/zitadel/nextgen/commit/b7646e9f115dcecfc11ad932a053d7a20a8106e2) Thanks [@mridang](https://github.com/mridang)! - The Nuxt scaffold now depends only on `@zitadel/sdk-nuxt`, never on `@zitadel/components`. Its pages import nothing from `@zitadel/*`, and the business copy overlay comes from `useNuxtApp().$zitadelBusinessLocales`, which the SDK module provides. Setup no longer writes `plugins/zitadel-components.client.ts` or `plugins/auth.server.ts`, because the module loads the widgets and seeds the auth state itself. `eject` still removes both from apps an older setup wrote, and `doctor --fix` drops their records from the scaffold manifest once they are deleted. This needs the SDK release that makes the module load the elements.

- [#1633](https://github.com/zitadel/nextgen/pull/1633) [`290dfe6`](https://github.com/zitadel/nextgen/commit/290dfe6f1c9b45d592e42703573a6acd5b16fa2a) Thanks [@wim07101993](https://github.com/wim07101993)! - `zitadel setup` and `zitadel sso enable` show each connection's own redirect URI, `{issuer}/__nextgen/idp/{slug}/callback`, for example `http://localhost:3000/__nextgen/idp/google/callback`. The shared `/__nextgen/idp/callback` the previous release printed no longer works: rerun `zitadel sso enable --provider google` to see the new URI, which it now prints for an existing connection too, and register it with the provider. `setup --json` reports it as `callback_uri` on each `sso` entry, as `sso enable --json` already did.

- [#1954](https://github.com/zitadel/nextgen/pull/1954) [`0a0bf20`](https://github.com/zitadel/nextgen/commit/0a0bf20b8920dd31b29d4ece89da0dcbb6e271d6) Thanks [@mridang](https://github.com/mridang)! - `zitadel setup` and `zitadel doctor` now require Next.js 15.2.3 or later. Next.js 15.0.0 to 15.2.2 skip middleware for a request that sends an `x-middleware-subrequest` header (CVE-2025-29927), so on those versions anyone could reach a page that `protectedRoutes` guards. A version that can only resolve below 15.2.3, such as `15.2.2` or `~15.1.0`, is refused with `E_UNSUPPORTED_PROJECT_SHAPE`, and so is an app whose installed Next.js is older than 15.2.3 even when its range, such as `^15.0.0`, allows a fixed release. Upgrade Next.js and reinstall, then rerun the command.

- [#1913](https://github.com/zitadel/nextgen/pull/1913) [`09c36b2`](https://github.com/zitadel/nextgen/commit/09c36b2bb5677fdda19d674a18e53e909935c575) Thanks [@mridang](https://github.com/mridang)! - `setup` and `doctor` refuse a Svelte 4 app up front, saying it needs Svelte 5 or newer, instead of failing later on a Svelte 5 component library that cannot be installed.

- [#1866](https://github.com/zitadel/nextgen/pull/1866) [`2790af4`](https://github.com/zitadel/nextgen/commit/2790af40d2f03e04bb4ea60dc124eea5e07f01c2) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel idps create --help` now suggests `--file ./identity-provider-connection.json`,
  an example you can run as written: the file name it showed before had spaces in
  it, so a shell split it into three arguments. The help for `zitadel users create`,
  `users update` and `users delete` now says "a user" instead of "an user".

- [#1910](https://github.com/zitadel/nextgen/pull/1910) [`88112ee`](https://github.com/zitadel/nextgen/commit/88112eeece7c1f3594ef33cb939127fbd899350f) Thanks [@mridang](https://github.com/mridang)! - The setup summary names every framework with its version, such as "Angular 20.1.0 · TypeScript · npm". Angular, Solid and Qwik apps showed the raw framework id and no version.

- [#1766](https://github.com/zitadel/nextgen/pull/1766) [`80042ba`](https://github.com/zitadel/nextgen/commit/80042ba5495a71fb41d8a5c6664a9e62cf9add00) Thanks [@mridang](https://github.com/mridang)! - Every question the CLI asks now goes through one input function, so a missing value, a missing `--force` and a cancelled prompt read the same in every command. A command that cannot ask now says "No <value> supplied" with a hint naming the flag to pass or the stdin to pipe, a destructive command without `--force` says it cannot proceed without it, and Ctrl-C at any prompt reports "Cancelled by user" instead of naming the command. Cancelling the confirmation of `variables delete` or a resource `delete` now stops with that error instead of reporting a skipped delete, and `eject` now asks for confirmation in a terminal when `--force` is not given.

- [#1701](https://github.com/zitadel/nextgen/pull/1701) [`097bf62`](https://github.com/zitadel/nextgen/commit/097bf62815fb524d5f37478911f0da4a7a9773e3) Thanks [@mridang](https://github.com/mridang)! - Offer the sign-in provider on the password step. Someone who signed up with a provider has no password, and typing their email instead of clicking the button sent them to a password step with only a password field and no way out. `zitadel sso enable` and `zitadel setup` now add the enabled providers to that step too, and rerunning `sso enable` adds them to an existing project's unedited password step. A password step edited by hand is left alone and reported, like the other generated steps.

- [#1948](https://github.com/zitadel/nextgen/pull/1948) [`eef798c`](https://github.com/zitadel/nextgen/commit/eef798c54db423216548f076f71249c505086166) Thanks [@mridang](https://github.com/mridang)! - `setup` and `doctor` now refuse a Vue app below 3.2, matching the Vue SDK's peer range, so a project on Vue 3.0 or 3.1 gets the upgrade hint instead of an SDK that fails at runtime.

- [#1756](https://github.com/zitadel/nextgen/pull/1756) [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d) Thanks [@fforootd](https://github.com/fforootd)! - The `zitadel plan` warning about a flow definition becoming the project default for `<zitadel-login>` now gives advice that keeps the current default: give a new flow definition an `audience` before its first apply and select it by `flowName`, or pin `flow-name` on the pages that should keep the current project default. It used to suggest setting `flow-name` on the pages that should use the new one, which leaves it the project default on every other page.

- [#1914](https://github.com/zitadel/nextgen/pull/1914) [`8d4df8d`](https://github.com/zitadel/nextgen/commit/8d4df8d00bc0408af7d0917dfac1abafe73ebca3) Thanks [@mridang](https://github.com/mridang)! - `doctor` run in an app inside the directory `zitadel start` ran in now checks that local server — the one setup attached the app to — instead of the default port 8080. It read local runtime state from the current directory only, so it reported "No existing runtime metadata", counted the app's own server as another runtime, and failed with `E_PORT_IN_USE` whenever anything else held port 8080. It now finds the nearest started server on the way up, like setup and `console`, and `--port` defaults to that server's port. When that server is unhealthy, or its record is malformed, the suggested `start` and `reset --force` now carry `--cwd` for the directory that holds it, instead of acting on the app directory. When that directory needs shell quoting, as a Windows path with a space does, the commands are left out and the exact arguments are in `details.suggested_args`.

- [#2010](https://github.com/zitadel/nextgen/pull/2010) [`ac0b6cc`](https://github.com/zitadel/nextgen/commit/ac0b6cc6f4b24802fc12ca0c2836859bd3843aa6) Thanks [@mridang](https://github.com/mridang)! - `doctor` now checks that `package.json` declares the SDK packages the app actually imports, such as `@zitadel/sdk-next`, or `@zitadel/sdk-sveltekit` plus `@zitadel/sdk-svelte`. Before, any `@zitadel/*` package passed, so an app that kept only the CLI as a dev dependency was reported healthy. The check names the missing package and `doctor --fix` re-adds it. The setup docs and the CLI reference now list all twelve `--framework` ids and the framework versions setup supports.

- [#1683](https://github.com/zitadel/nextgen/pull/1683) [`28f70b1`](https://github.com/zitadel/nextgen/commit/28f70b141709d1fb398a50b91c63ffa7e35e3553) Thanks [@vitorbari](https://github.com/vitorbari)! - A flow definition names its user schema by `objectType` and runs against the project's newest revision of it. `POST /flow_definitions` still accepts a schema id and stores the `objectType` it names, so reading a definition back returns the `objectType`.

  The default login flows name `human-user`, and `getDefaultLoginFlow` no longer takes `userSchemaUrl`. `zitadel sso enable` finds a flow that names its schema by `objectType`, and the console links a flow to the revision it runs against.

- [#1864](https://github.com/zitadel/nextgen/pull/1864) [`c9fd392`](https://github.com/zitadel/nextgen/commit/c9fd392b132d5fd54e4a6e909ffd82ac711f9ae8) Thanks [@mridang](https://github.com/mridang)! - Give each directory its own local server and port, for the binary and the Docker runtime alike. `zitadel start` now keeps the port a directory already had, and otherwise takes the first free port from 8080, so two projects no longer compete for 8080. It checks that a port is free by trying to use it, not by parsing `lsof`, and it refuses an explicit `--port` that is taken instead of reporting another folder's server as its own. `zitadel console`, `zitadel setup` and the other commands only use the server named in the directory's own `.zitadel/local/runtime.json`, and no longer fall back to whatever answers on port 8080; when a directory has none, the error says to run `zitadel start` or to name a server with `--server`. `zitadel start` runs the server binary directly instead of through a wrapper, and `zitadel stop` now also stops a server whose recorded process has already died, and says plainly when a directory has no server to stop. `@zitadel/server` now exports `@zitadel/server/binary`, which finds the server binary for a platform, so the CLI and the wrapper share one list of platforms.

- [#1756](https://github.com/zitadel/nextgen/pull/1756) [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel grants create --json` for a user named by `user.identifier` now includes `data`, an empty object, in its JSON envelope. The server accepts that request with `202 Accepted` and no body, and the envelope used to leave `data` out. Run `zitadel grants list` to see whether a grant was written.

- [#1809](https://github.com/zitadel/nextgen/pull/1809) [`4a4132f`](https://github.com/zitadel/nextgen/commit/4a4132fd2dc13f3a833a7aa0ab1dd35ef9b8fd6b) Thanks [@wim07101993](https://github.com/wim07101993)! - Identity provider connections are OIDC only. The `oauth2` protocol is removed
  from the connection schema and the API, together with the `supplementary_fetch`
  strategy and the `"$supplementary_fetch"` value in `verified_claims`. The
  engine never served either, so such a connection showed a sign-in button that
  could not work.

  Breaking for stored data: the server's next start deletes every `oauth2`
  connection stored by an earlier release, with its revisions and identity links.

  `POST /idps` now refuses, at create and at revise, an OIDC connection the engine
  could not start a sign-in with: an `oidc` block that sets an endpoint without
  the others fails with `400 idp.endpoints_partial`, and the error details list
  the missing endpoints. Set no endpoint and let discovery fill them, or set
  `authorization_endpoint`, `token_endpoint`, `jwks_uri`, and `userinfo_endpoint`
  (`userinfo_endpoint` may be left out when `id_token_mapping` is on). Nothing is
  stored, and a revise leaves the current revision unchanged. `zitadel plan`
  reports the same problem before anything is applied, and `zitadel apply` names
  the missing endpoints when the server refuses one.

- [#2029](https://github.com/zitadel/nextgen/pull/2029) [`e607c71`](https://github.com/zitadel/nextgen/commit/e607c71acdf41b10d1bcb46fa1cc74549aff0a08) Thanks [@mridang](https://github.com/mridang)! - A Nuxt app set up by the CLI no longer logs two warnings in dev. The SDK plugin stops reading its private runtime config in the browser, which Nuxt reported as NUXT_E1003, and the scaffolded home page now has a template, so Vue stops warning that it has nothing to render.

- [#1845](https://github.com/zitadel/nextgen/pull/1845) [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596) Thanks [@fforootd](https://github.com/fforootd)! - Update dependencies that have published security advisories. The server picks
  up the HTTP/2 and gRPC denial-of-service fixes, the OpenTelemetry exporter fixes
  (the log exporter's TLS settings, endpoint URLs in logs) and the
  `golang.org/x/crypto` SSH fixes. `@zitadel/cli` now requires `undici` 7.29.1 or
  later and `@zitadel/components` DOMPurify 3.4.16 or later, and the optional
  `@faker-js/faker` peer of `@zitadel/api` moves to `^10.5.0`.

- [#1741](https://github.com/zitadel/nextgen/pull/1741) [`a90d598`](https://github.com/zitadel/nextgen/commit/a90d598c4a047f077638f7dc002677eb576e10d3) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now scaffolds a new app into the directory `zitadel start` just
  ran in. The local runtime and the `.gitignore` line that `start` writes no
  longer make the directory count as non-empty, so `start` and then
  `setup --server local` work in a new directory without `--force`.

- [#1730](https://github.com/zitadel/nextgen/pull/1730) [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now checks whether patching your app would overwrite one of your files, such as an existing app's `src/App.tsx`, before it creates a project. It stops with `E_CONFLICT` without creating a project or writing `zitadel.json`, so you can move the file aside and rerun, or rerun with `--force` to let setup replace it. Before, setup created the project and wrote `zitadel.json` first, and every rerun then reported the directory as already set up.

- [#1757](https://github.com/zitadel/nextgen/pull/1757) [`a5e22a9`](https://github.com/zitadel/nextgen/commit/a5e22a99d91417a11dc3bf018aa06c4eab4dbdb0) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now stops with `E_CONFLICT`, before it creates a project, in existing apps it used to leave broken while reporting success: an app that mounts its root component from a file other than the one setup writes, such as `src/App.jsx` or Angular 17–19's `src/app/app.component.ts`; a Next.js app whose own `middleware.ts` would sit beside the `proxy.ts` setup writes for Next 16, which Next refuses to run; and a `--framework` other than the app's, where `--force` used to scaffold a new app over it. The error's hint says what to change, since `--force` can't fix these. Setup also checks the schema, flow and connection files it writes to `.zitadel/` before it creates the project, so a conflict there no longer leaves a project behind whose id and secret a rerun kept in `.env.local`.

- [#1761](https://github.com/zitadel/nextgen/pull/1761) [`9e1318b`](https://github.com/zitadel/nextgen/commit/9e1318b8eb004534f52593b09bfd5a11a3671eb6) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now puts `.env.local` back the way it was before the run when it fails after creating the project, for example because the default user schema or login flow did not upload. Before, the file kept the failed run's project id and secret, and since setup only adds the keys `.env.local` is missing, even with `--force`, the app set up by a rerun still talked to that abandoned project, which has no user schema or login flow.

- [#1730](https://github.com/zitadel/nextgen/pull/1730) [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57) Thanks [@fforootd](https://github.com/fforootd)! - The sign-in picker in `zitadel setup` no longer says the `password-first` preset offers a passkey during registration. Its login flow has no passkey step: users sign up and sign in with email and password.

- [#1721](https://github.com/zitadel/nextgen/pull/1721) [`6fcc94c`](https://github.com/zitadel/nextgen/commit/6fcc94cab3fbf1f49d2bf559492cc6622afa8558) Thanks [@fforootd](https://github.com/fforootd)! - React, Vue, Solid, Svelte, Qwik and Angular apps set up with `zitadel setup --server https://…` can now sign in through their dev proxy. The generated `/__nextgen` proxy sent the app's own `localhost` host name on to the server, and a remote https server refuses that connection; the proxy now addresses the server by its own name and passes the app's origin on in `X-Forwarded-Host` and `X-Forwarded-Proto`. In an app set up with an earlier version, `zitadel doctor` flags the dev proxy and `zitadel doctor --fix` updates it in place.

- [#1843](https://github.com/zitadel/nextgen/pull/1843) [`5dbfb0a`](https://github.com/zitadel/nextgen/commit/5dbfb0ac190248326008531f1cdd67cc4527063a) Thanks [@mridang](https://github.com/mridang)! - `zitadel auth-method sso enable` no longer reports the `sso-conflict` step as edited by hand when it is what an earlier run wrote for different sign-in methods. Enabling a method such as passkey after the step was first generated now brings the step up to date with the methods enabled today; a step that was genuinely edited is still left alone and reported.

- [#1763](https://github.com/zitadel/nextgen/pull/1763) [`d794e13`](https://github.com/zitadel/nextgen/commit/d794e1337bf2d4bf03b022874c5661642fc45d71) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel start` now restarts a local server that an earlier CLI release left
  running, instead of reusing it, and keeps its data. `zitadel setup --server
local` stops before it creates anything when the local server is another
  release's and says to run `start`; before, it created the project and then
  failed on the default schema and flow. Without a terminal, `setup` now names
  every framework it can scaffold and the command to rerun. It no longer asks to
  confirm a framework the developer just picked, and its summary no longer calls
  a `--force` scaffold a project without existing files.

- [#1739](https://github.com/zitadel/nextgen/pull/1739) [`fa6d231`](https://github.com/zitadel/nextgen/commit/fa6d231def73a8c6a0f622ba27078feeeeb2abfe) Thanks [@vitorbari](https://github.com/vitorbari)! - Variables take a `kind` query parameter, `primary` or `preview`, in place of `environment_name`, and reads return each name's value per kind. A write without `kind` stores a plain value for both kinds, and a secret for `primary` only, removing the name's `preview` value. `GET /deployments/{deployment_id}/variables` returns the values a deployment froze. Until the server stores kinds, `kind=preview` and the deployment read answer `501`.

- [#1756](https://github.com/zitadel/nextgen/pull/1756) [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel variables set --help` no longer says that a reference to a whole field keeps a number variable a number. The server resolves `${{ NAME }}` references only in an OIDC identity provider connection's `client_id` and `client_secret` today, and both take a string.

- Updated dependencies [[`9d41590`](https://github.com/zitadel/nextgen/commit/9d41590a70cd2282eb8bda8b76cbb78638ee535a), [`17f56de`](https://github.com/zitadel/nextgen/commit/17f56de60ea40128898b6142d93a22c6fc6f2acd), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`9502e4c`](https://github.com/zitadel/nextgen/commit/9502e4cbe961654d3365ba58ffcdb263ba26a6d1), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`c98df9c`](https://github.com/zitadel/nextgen/commit/c98df9c779cac941333ad7a6b361fcbde04cca7e), [`3f55e42`](https://github.com/zitadel/nextgen/commit/3f55e42ec5a86f2a335b39639414faa2864e292c), [`980b3d0`](https://github.com/zitadel/nextgen/commit/980b3d073d661d89c8fe1749bd6cf5f28e29e589), [`1a46ed4`](https://github.com/zitadel/nextgen/commit/1a46ed42c668c172b6ffa7be6ce25ae683f7065d), [`b3b0b28`](https://github.com/zitadel/nextgen/commit/b3b0b2888f0e64a4805f373a9835d8dc853add84), [`1326cab`](https://github.com/zitadel/nextgen/commit/1326cab83c03b60edc7a7a26eeb98cbb4164d9c6), [`4239401`](https://github.com/zitadel/nextgen/commit/42394013668e08343570e46017e51845c30f84da), [`0a47892`](https://github.com/zitadel/nextgen/commit/0a478925616d82135943c81c21e593d6503e7d2d), [`8fb871a`](https://github.com/zitadel/nextgen/commit/8fb871ad9c53282e4167e7f3ced1bbef023cb0f4), [`79164ad`](https://github.com/zitadel/nextgen/commit/79164ad5deac32bf30eb5848205f98c2d29eacb5), [`2aa2a8c`](https://github.com/zitadel/nextgen/commit/2aa2a8cb16046bfd1f58e6a35681d3485cead799), [`0415413`](https://github.com/zitadel/nextgen/commit/0415413a42e73622dddbab84e78f657c74b8599d), [`b4886f9`](https://github.com/zitadel/nextgen/commit/b4886f98de362ef6e80cb5e49a38e97daa2288b0), [`2dc8586`](https://github.com/zitadel/nextgen/commit/2dc85864ead160b2fd2284bb7b870ed961cb7667), [`fdd28f6`](https://github.com/zitadel/nextgen/commit/fdd28f6b189624d5f6dca04ed20caf4b068343ed), [`28f70b1`](https://github.com/zitadel/nextgen/commit/28f70b141709d1fb398a50b91c63ffa7e35e3553), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`c9fd392`](https://github.com/zitadel/nextgen/commit/c9fd392b132d5fd54e4a6e909ffd82ac711f9ae8), [`290dfe6`](https://github.com/zitadel/nextgen/commit/290dfe6f1c9b45d592e42703573a6acd5b16fa2a), [`4a4132f`](https://github.com/zitadel/nextgen/commit/4a4132fd2dc13f3a833a7aa0ab1dd35ef9b8fd6b), [`cba30e6`](https://github.com/zitadel/nextgen/commit/cba30e6df9d61cf399c9d3f7288d21e97c63dd88), [`3949dab`](https://github.com/zitadel/nextgen/commit/3949daba71747aa6590ef6d454df482329f3322b), [`7fbd942`](https://github.com/zitadel/nextgen/commit/7fbd942580560ccab74d3fdd19b3e1eb6d922ee7), [`9d17bdf`](https://github.com/zitadel/nextgen/commit/9d17bdfeafa334e0d0bff17f50f7590310ebaf01), [`5f0e4cf`](https://github.com/zitadel/nextgen/commit/5f0e4cff968f4061fe479d7674957d733a030a2a), [`e3bdd66`](https://github.com/zitadel/nextgen/commit/e3bdd665bcc83b97ce6bfa36bb3bf9432cbd9b68), [`44abdb8`](https://github.com/zitadel/nextgen/commit/44abdb8e827ce34d7aae8d620d43904b3142baf9), [`609be5d`](https://github.com/zitadel/nextgen/commit/609be5dea570fcfc25e4b290895204866e3a0360), [`e49233f`](https://github.com/zitadel/nextgen/commit/e49233fd536fd1504242ff458a19af55d4d2a09e), [`35effc4`](https://github.com/zitadel/nextgen/commit/35effc49f32dcdf735edd184f7742c692626794b), [`81a9a44`](https://github.com/zitadel/nextgen/commit/81a9a4491949456845575708b65c6dafff4f863d), [`af30e44`](https://github.com/zitadel/nextgen/commit/af30e44b2d4414725ab43c12798689d6dee1a2a0), [`14e0195`](https://github.com/zitadel/nextgen/commit/14e01952d5a4fd02af90778bf2adfa422f954bad), [`3dfdfeb`](https://github.com/zitadel/nextgen/commit/3dfdfebba5d0ba022a3b4c5621f3a02a9ff8b9ba), [`70dae57`](https://github.com/zitadel/nextgen/commit/70dae57fd8b4256a6be18f69deb633676f25b923), [`c6455d6`](https://github.com/zitadel/nextgen/commit/c6455d611d72b2604a252e9aa9d2920b0c76a5bd), [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596), [`1d51ac1`](https://github.com/zitadel/nextgen/commit/1d51ac103c20660c1d8497049d5f87085affed36), [`2b64f55`](https://github.com/zitadel/nextgen/commit/2b64f552496bee0872acb1990176f981ca4a6e46), [`c205f49`](https://github.com/zitadel/nextgen/commit/c205f49fa0c6c0ea44407da6776cdb6e5dcfdfc9), [`13042d8`](https://github.com/zitadel/nextgen/commit/13042d8957738091ac428f28c7191f9b2e912697), [`c095aa3`](https://github.com/zitadel/nextgen/commit/c095aa334f77b5b59b6f72baae22703cd7c5369d), [`8182584`](https://github.com/zitadel/nextgen/commit/8182584001fe2115851022e8f92e696db52ee8be), [`21f2136`](https://github.com/zitadel/nextgen/commit/21f21366b4980e4d019d48150b6f0ebcf84763b9), [`d9e88da`](https://github.com/zitadel/nextgen/commit/d9e88da6ce1806cc457ef8b96e65e7d8b22d10c5), [`af7fb91`](https://github.com/zitadel/nextgen/commit/af7fb9183b39c6b80e40cb0f48ee48f3c1b5effe), [`134bde6`](https://github.com/zitadel/nextgen/commit/134bde69875e8d3179cb765f2097edbafc4aced3), [`ea60f0c`](https://github.com/zitadel/nextgen/commit/ea60f0ceecca9726833ab2f1c43f898e265f0f11), [`fa6d231`](https://github.com/zitadel/nextgen/commit/fa6d231def73a8c6a0f622ba27078feeeeb2abfe), [`aa5271d`](https://github.com/zitadel/nextgen/commit/aa5271dacc01bc5402ea175689048f6080761020), [`de4b98f`](https://github.com/zitadel/nextgen/commit/de4b98fad66214157ce20cd0d92de46b254fb792)]:
  - @zitadel/server@1.0.0-alpha.26
  - @zitadel/api@1.0.0-alpha.26
  - @zitadel/config@1.0.0-alpha.26

## 1.0.0-alpha.25

### Minor Changes

- [#1406](https://github.com/zitadel/nextgen/pull/1406) [`46a366f`](https://github.com/zitadel/nextgen/commit/46a366fabf688964b3a62158e6922902f0f0045b) Thanks [@mridang](https://github.com/mridang)! - Distribute the CLI's agent guidance as an installable Agent Skill. Any skills-compatible coding agent — Claude Code, Cursor, Copilot, Codex, and more — can now add it with `npx skills add zitadel/nextgen --full-depth`, giving the agent guided, always-current instructions for scaffolding and managing Zitadel auth with the `zitadel` CLI. The skill also ships inside the `@zitadel/cli` package.

- [#1366](https://github.com/zitadel/nextgen/pull/1366) [`025acc6`](https://github.com/zitadel/nextgen/commit/025acc68028216d982d88771e372ef99aacf1d54) Thanks [@mridang](https://github.com/mridang)! - `zitadel setup` no longer limits onboarding to one social provider. The onboarding question is a multi-select rather than one choice, and declining is an empty selection rather than a "not now" option beside the providers. Each chosen provider is asked for its own client id and secret, gets its own connection file, and has its slug added to the schema and the login flow — which already carried `sso_providers` as a list. The summary and the `--json` payload report one entry per provider, so a publish that did not land names the provider it belongs to. `--sso` still takes a single provider: a scripted run pipes one secret on stdin, and `sso enable` adds the rest. The catalog ships one provider today, so this changes what the CLI supports rather than what a developer can pick right now — a second catalog entry is what makes the multi-select visible.

- [#1281](https://github.com/zitadel/nextgen/pull/1281) [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d) Thanks [@mridang](https://github.com/mridang)! - Add social sign-in to the CLI. `zitadel sso enable --provider google` configures an identity provider on an existing Project: it says what to register with the vendor and at which redirect URI, takes the client id and secret, writes `.zitadel/idps/<slug>.json`, enables `sso` on the user schema, and adds the provider button plus the steps and routes a provider round trip needs to every login flow that runs against that schema. The client secret is never a flag — it is prompted for, or piped in on stdin for a scripted run — and never written to disk: only its `${{ NAME }}` reference reaches the connection file, and the value is published to the Project as an encrypted variable, which is where the engine resolves it from. `zitadel setup` asks the same question during onboarding, so a Project can start with Google rather than adding it afterwards, with `--sso` and `--sso-client-id` for scripted runs. Everything so far is local: publishing the connection needs identity provider support on the server, which is not in this release, so `apply` cannot upload a connection file yet and deleting one is not supported either. Enable the provider once that support ships.

- [#1358](https://github.com/zitadel/nextgen/pull/1358) [`67461ef`](https://github.com/zitadel/nextgen/commit/67461efbc0db36d4771af85f09cdc5219e49a5a5) Thanks [@mridang](https://github.com/mridang)! - `@zitadel/sdk-qwik` now targets Qwik 2: it declares a peer dependency on `@qwik.dev/core` (`^2.0.0-beta.45`) in place of `@builder.io/qwik`, so your app must be on Qwik 2 to use it. Qwik 2 runs on Vite 8. The widgets stay reactive to their props, mirroring the other framework SDKs.

  The CLI's Qwik support follows suit. `zitadel setup` now scaffolds and detects Qwik 2 apps: a new app is created on `@qwik.dev/core` and Vite 8 (no Vite 7 pin), and a Qwik 1 project is no longer auto-detected, since it cannot use the Qwik 2 SDK.

- [#1406](https://github.com/zitadel/nextgen/pull/1406) [`46a366f`](https://github.com/zitadel/nextgen/commit/46a366fabf688964b3a62158e6922902f0f0045b) Thanks [@mridang](https://github.com/mridang)! - `setup` now decides where to scaffold with a plain rule instead of a maintained allowlist. A directory with a detected framework is integrated in place; an empty directory gets a fresh app; a non-empty directory with no framework stops and asks for `--force`. `setup --force` scaffolds a fresh app into a non-empty directory, moving the existing files aside and restoring everything the scaffold does not create. This removes the treadmill of allowlisting each tool's metadata (`.gitignore`, `.zitadel`, `.claude`, …) and lets you install the agent skill into a project directory and then scaffold there with an explicit `--force`.

- [#1371](https://github.com/zitadel/nextgen/pull/1371) [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `zitadel setup` and `zitadel sso enable` write the renamed SSO outcomes into the login flow: `sso_authenticated` and `sso_user_not_found`. `user_already_exists` keeps its name and is shared with the typed collision. On a flow an earlier version wrote, `zitadel sso enable` renames `callback` and `identity_unknown` to the new keys, so enabling another provider keeps the flow valid. If one of those old keys declares `purpose` or `action`, which the new keys refuse, the command stops with a validation error naming the step and the key, so you can remove them first. If a step the command edits already has an action named like an outcome it writes there (`sso_authenticated`, `sso_user_not_found` or `user_already_exists`), whether or not the flow still uses the old keys, the command stops with a validation error naming the step and the action, so you can rename that action first.

### Patch Changes

- [#1383](https://github.com/zitadel/nextgen/pull/1383) [`4c07937`](https://github.com/zitadel/nextgen/commit/4c0793767753c765a1c84ffb2f93a7504f7522ef) Thanks [@mridang](https://github.com/mridang)! - Human output can now be turned colourless with `--no-color`, and the `NO_COLOR` and `FORCE_COLOR` environment variables are honoured. This covers both the step logging and the highlighted commands, paths and ids, so piped and CI runs read cleanly; `--color` forces colour on.

- [#1456](https://github.com/zitadel/nextgen/pull/1456) [`3937a77`](https://github.com/zitadel/nextgen/commit/3937a7724380c0e59ff039e946053945a8e6475d) Thanks [@mridang](https://github.com/mridang)! - A platform request that gets no response is now reported reliably and can be cancelled.
  - `@zitadel/api`: the client throws a typed `NetworkError` (reason `unreachable` or `timeout`) when
    a request gets no response, alongside `ApiError` for a failing status. `createZitadelClient`
    takes an optional `signal` and `timeoutMs`; an aborted request rejects with the signal's reason.
  - `@zitadel/cli`: a refused, unresolvable or silent server reports `E_NETWORK` (exit 4) on every
    command, the same as a server answering 5xx; before, a failure worded differently by the fetch
    runtime fell through to `E_VALIDATION` (exit 3). Each request has a 30-second deadline, and
    Ctrl-C while one is waiting cancels it with the new `E_CANCELLED` (exit 130) instead of leaving
    the command hung behind a spinner.

- [#1383](https://github.com/zitadel/nextgen/pull/1383) [`4c07937`](https://github.com/zitadel/nextgen/commit/4c0793767753c765a1c84ffb2f93a7504f7522ef) Thanks [@mridang](https://github.com/mridang)! - Every product command now accepts `-v` as the short form of `--verbose`, matching the convention agents already expect from curl, ssh, and wget. The long `--verbose` is unchanged, and the root `--version` keeps no short form, so nothing collides.

- [#1495](https://github.com/zitadel/nextgen/pull/1495) [`8c08f48`](https://github.com/zitadel/nextgen/commit/8c08f4873fe468b0dabfb1b668f85a31c3f142f7) Thanks [@mridang](https://github.com/mridang)! - Show CLI warnings in both terminal and JSON output. `--json` results from `claim`, `start`, `sso enable`, `setup`, `plan` and `apply` now include warnings that were only printed to the terminal before.

- [#1429](https://github.com/zitadel/nextgen/pull/1429) [`7f95a7b`](https://github.com/zitadel/nextgen/commit/7f95a7b8edb55d7f15c1192f4567a74ee0be7195) Thanks [@bastionstack](https://github.com/bastionstack)! - Make the local journey work when the app lives inside the directory `zitadel start` ran in, and say how to continue after setup.

  `zitadel setup` and `zitadel console` now find the local admin in the working directory or the nearest parent that has one. When a local server has no local admin on that path, setup warns that the project is not attached to a team and that the local console will not list it, and says which directory to run from. The closing box from setup says to open a second terminal for further commands, and lists `zitadel console` once the project is owned by the local admin. The scaffolded README says the same about the second terminal.

  In the console, the project's Admins section tells an owner that they have admin access as a member of the project's owning team, and an empty list reads "No additional admins have been added."

- [#1309](https://github.com/zitadel/nextgen/pull/1309) [`790ce8e`](https://github.com/zitadel/nextgen/commit/790ce8eb90ba043574f5822216e88de89b5767c9) Thanks [@livio-a](https://github.com/livio-a)! - State-changing requests authenticated by the Console session cookie are now protected against cross-site request forgery. A cross-site browser request is refused with `403 auth.csrf_invalid`, and every such write except sign-out and the `POST …/query` reads must also send the session's token (from the new `GET /sessions/me/csrf`) in the `X-Zitadel-CSRF` header; the code is listed in each affected operation's default error responses. Requests made with a project secret are unaffected. The generated client adds the header automatically once `setApiCsrfToken` is set, and only to requests for the origin the token was issued for (the page's own by default). On a refusal it asks `setApiCsrfRejectionHandler` for a fresh token and retries once with it, so a write survives the session being renewed in another tab; an app returns no token when someone else is signed in now, and the write is then not retried. `zitadel setup` sends it when it claims a project for the local admin.

- Updated dependencies [[`3937a77`](https://github.com/zitadel/nextgen/commit/3937a7724380c0e59ff039e946053945a8e6475d), [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d), [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b), [`d821e91`](https://github.com/zitadel/nextgen/commit/d821e91a4f778b29a524c8a67129951795a16f8d), [`e37bdec`](https://github.com/zitadel/nextgen/commit/e37bdec037ef579a3069b566bf9aae96dd55351d), [`8a90d87`](https://github.com/zitadel/nextgen/commit/8a90d879890dc83b136d528e60465c969a22ff74), [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d), [`6aca9bb`](https://github.com/zitadel/nextgen/commit/6aca9bb9afcb6e2b33f9e5e5cf5af6c1319d4fe1), [`6821cc6`](https://github.com/zitadel/nextgen/commit/6821cc62356ef75cce936907d203470f35cd1a9a), [`214d8b2`](https://github.com/zitadel/nextgen/commit/214d8b299480e4eaa311ae241e39827740eb8104), [`69dee53`](https://github.com/zitadel/nextgen/commit/69dee53995312c9c09714967e71a3cd37632750b), [`7f95a7b`](https://github.com/zitadel/nextgen/commit/7f95a7b8edb55d7f15c1192f4567a74ee0be7195), [`77369ca`](https://github.com/zitadel/nextgen/commit/77369ca215600478d8f56740406ce9f52cf09d00), [`7897a77`](https://github.com/zitadel/nextgen/commit/7897a77cd7963591827bf1427574f0bb0b2df827), [`dc201e9`](https://github.com/zitadel/nextgen/commit/dc201e9e43fc7f4a969c592fc849a05692795675), [`faccf02`](https://github.com/zitadel/nextgen/commit/faccf02136ff713718e103b18d4128e5a665d02e), [`c8f5f70`](https://github.com/zitadel/nextgen/commit/c8f5f7041e4e231d016f60dc0cce9823765903d3), [`c363d18`](https://github.com/zitadel/nextgen/commit/c363d1809bf2b8032178ea04e031d50cc365f71b), [`790ce8e`](https://github.com/zitadel/nextgen/commit/790ce8eb90ba043574f5822216e88de89b5767c9), [`82ea394`](https://github.com/zitadel/nextgen/commit/82ea394d969cedff0cfe5f9902f24f1b34042910), [`fba561b`](https://github.com/zitadel/nextgen/commit/fba561b67cfb771c0f72c4e293793e4ab86db284), [`b208b0c`](https://github.com/zitadel/nextgen/commit/b208b0c7635b7c146c0fa7294ead08c92eba6cd2), [`9b7b4b2`](https://github.com/zitadel/nextgen/commit/9b7b4b2268b968b03752393850c28d047eca13cc), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010), [`faccf02`](https://github.com/zitadel/nextgen/commit/faccf02136ff713718e103b18d4128e5a665d02e), [`b44b907`](https://github.com/zitadel/nextgen/commit/b44b907bd50fd244440999b8386a79d132b58f1c), [`392ee8a`](https://github.com/zitadel/nextgen/commit/392ee8affea25752ab4cd8b7335b4f7ba83c76ce)]:
  - @zitadel/api@1.0.0-alpha.25
  - @zitadel/config@1.0.0-alpha.25
  - @zitadel/server@1.0.0-alpha.25

## 1.0.0-alpha.24

### Minor Changes

- [#1286](https://github.com/zitadel/nextgen/pull/1286) [`b633a22`](https://github.com/zitadel/nextgen/commit/b633a22c5d2ee8957255dff6b836caab36c676ce) Thanks [@mridang](https://github.com/mridang)! - **Breaking:** remove `--environment` (`-e`) from `plan`, `apply` and the resource commands (`users`, `teams`, `sessions`, `events`, `grants`, `idps`, `projects`, `schemas`, `environments`, `releases`, `flow-definitions`, `branding`). It accepted only `development`, `preview` or `production` — none of them a name the platform uses — and never reached the platform: its one effect was to read a server URL from `environments.<name>.server` in `zitadel.json`, a key nothing writes. Passing it now fails as an unknown flag; drop it from scripts. `--server`, `ZITADEL_API_BASE` and the top-level `server` in `zitadel.json` still choose the server, and `environments list` / `environments get` still read the platform's environments.

  The CLI therefore has no per-environment flag at all until the platform's environments settle, which is also why the new `variables` commands address the project level only. Their own `--environment` / `--env` never shipped.

- [#1297](https://github.com/zitadel/nextgen/pull/1297) [`7165d73`](https://github.com/zitadel/nextgen/commit/7165d73f8d13f8f4aac94858ee5e918b5700c773) Thanks [@peintnermax](https://github.com/peintnermax)! - Setup no longer applies a login template, and the template catalog keeps
  only widget structure.
  - `zitadel setup` drops the "How should the login look?" question and the
    `--design` flag; passing `--design` now fails with `E_VALIDATION` and a
    hint pointing at app-side theming and `branding eject`. It embeds the
    maintained login component (a starting page for a new app, a drop-in for an
    existing one), writes nothing under `.zitadel/branding/`, and publishes no
    branding revision. The JSON envelope
    drops `data.design`, the summary drops the "Login design" row, and the next
    actions point at theming the component from your app, with
    `branding eject` as the opt-in for owning its template.
  - `zitadel branding eject --design` now offers `centered` (the default card)
    and `minimal` (the same form without card chrome). `split`, `split-right`
    and `hero` are removed: they were page layout around the same card, which
    belongs in your application, and asking for one fails with `E_VALIDATION`
    and a hint saying so. `BRANDING_DESIGNS` in `@zitadel/config`
    shrinks accordingly.
  - Revisions already published from `split`, `split-right` or `hero` keep
    rendering; the login still ships their chrome. The API reference for
    `Branding.layout` no longer lists the retired designs.

### Patch Changes

- [#1296](https://github.com/zitadel/nextgen/pull/1296) [`1a05521`](https://github.com/zitadel/nextgen/commit/1a0552186fe99b0af17a5dc4ffed02ddf2b4c222) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The CLI documentation now explains the local admin `admin@zitadel.localhost`
  that `zitadel start` creates by default, the one-time console sign-in link it
  prints, the `zitadel console` command that prints a fresh link, and that on the
  default local runtime `zitadel setup` attaches the project to that admin's
  team, so `zitadel claim` reports it as already owned.

- [#1288](https://github.com/zitadel/nextgen/pull/1288) [`4bea70a`](https://github.com/zitadel/nextgen/commit/4bea70a7244b44e62476e6dd2dc6b8e4a7bd1a45) Thanks [@mridang](https://github.com/mridang)! - Encode path parameters in the generated API client, so any id the API accepts can be fetched. Schema ids are the case that hit today: a schema's id is its `$id`, usually a URL such as `https://nextgen.com/api/schemas/default-human-user.json`. Sent raw, the `//` collapsed on a redirect and the request 404'd, so `zitadel schemas get <id>` failed for every URL id and the console's user list silently dropped its schema columns. `zitadel schemas get` also stops guessing what an id looks like: it used to read anything without `sch_` or `://` as an object type, which sent ids like `urn:example:human` down the wrong path. It now asks the server, and falls back to the object-type lookup only on a 404. Setup reconciliation and `apply`/`plan` schema fetches used to encode the id themselves to work around the same bug; that is gone, so the client encodes exactly once rather than sending `%25` for every delimiter.

- [#1292](https://github.com/zitadel/nextgen/pull/1292) [`0a82bb1`](https://github.com/zitadel/nextgen/commit/0a82bb1e66f5d66b7d256389fb503939563b8eaa) Thanks [@mridang](https://github.com/mridang)! - Correct the `grants` command reference. The README still documented `--principal-type` and `--principal-id` on `grants create`, and `principal_type` / `principal_id` as filter fields on `grants list`, which the user and team locators replaced: `grants create` takes `--relation` as its only required field flag and names the principal through `--data` / `--file`, and `grants list` filters on `user_id` and `team_id`.

  `grants create --help` also no longer suggests `grants create --relation viewer`. A grant needs exactly one of `user` or `team`, which are nested objects no flag can carry, so that run was never a complete body. Any write command whose body needs a nested object or an array now offers only its `--data` and `--file` examples.

- Updated dependencies [[`5bac207`](https://github.com/zitadel/nextgen/commit/5bac20773092ea9a9d807c13bd423c70ecea56e6), [`6524178`](https://github.com/zitadel/nextgen/commit/6524178cc74251da3d454451fdef45063fabce86), [`565427b`](https://github.com/zitadel/nextgen/commit/565427b39ba7ab8d1006778944d1e20aef99e93c), [`2056c37`](https://github.com/zitadel/nextgen/commit/2056c37515fbad31b5100e0f84d7b94cfc68f191), [`d05fa4c`](https://github.com/zitadel/nextgen/commit/d05fa4cc2ae9063b84e1967c3e4e91e0145c6400), [`5bac207`](https://github.com/zitadel/nextgen/commit/5bac20773092ea9a9d807c13bd423c70ecea56e6), [`91b1eb6`](https://github.com/zitadel/nextgen/commit/91b1eb653fc00633cf64e9d93c9edf73e3687933), [`331b826`](https://github.com/zitadel/nextgen/commit/331b826ebe1f3354817edc2685a63ecbd63d4a56), [`4bea70a`](https://github.com/zitadel/nextgen/commit/4bea70a7244b44e62476e6dd2dc6b8e4a7bd1a45), [`5226076`](https://github.com/zitadel/nextgen/commit/5226076ce7bbb117d84c9ab15028eb1aa3dedbd6), [`db15426`](https://github.com/zitadel/nextgen/commit/db154268d9610833e15860b7358a626c8b2315d0), [`e61c854`](https://github.com/zitadel/nextgen/commit/e61c8545f06ce9ebe25e7f2e0d344cb6f8efb0d0), [`a0e642d`](https://github.com/zitadel/nextgen/commit/a0e642d6675f13724e9ee33aacc068ae61d2ff9b), [`f2e81dd`](https://github.com/zitadel/nextgen/commit/f2e81dd84af7e47c06c084365dea983ee59a305b), [`ed64c1d`](https://github.com/zitadel/nextgen/commit/ed64c1d4d66b53501516a1456e364fc99022f07f), [`7165d73`](https://github.com/zitadel/nextgen/commit/7165d73f8d13f8f4aac94858ee5e918b5700c773), [`d89916b`](https://github.com/zitadel/nextgen/commit/d89916b05a9e020963d105de614be440c44f99d1), [`2aafc3a`](https://github.com/zitadel/nextgen/commit/2aafc3ab9cb0e0498d4993689f52308b3448fbcf), [`2a625ba`](https://github.com/zitadel/nextgen/commit/2a625ba79b1dab543892c4a5f3a48aa9d3b2d219)]:
  - @zitadel/server@1.0.0-alpha.24
  - @zitadel/config@1.0.0-alpha.24
  - @zitadel/api@1.0.0-alpha.24

## 1.0.0-alpha.23

### Minor Changes

- [#1210](https://github.com/zitadel/nextgen/pull/1210) [`48351c4`](https://github.com/zitadel/nextgen/commit/48351c4fa3cc16429a3cfcee1bcd2ea290399ed6) Thanks [@mridang](https://github.com/mridang)! - Add resource commands to the CLI. `users`, `teams`, `sessions`, `events`, `grants`, and `projects` each gain the operations their API supports — users the full set, teams the same with `deactivate` in place of `delete`, sessions list, get and revoke, grants list, get, create and delete, projects list, get and update, and events list and get. `idps` gains `list`, `get` and `create`, and `schemas`, `environments`, `releases`, `flow-definitions` and `branding` gain `list` and `get` only: they are authored as files and shipped through a release, so the CLI reads them and never writes them. Every list shares one `--filter field=operation:value` grammar regardless of whether the endpoint takes a query body or query parameters, with each field declaring the operations it accepts so an unsupported one is refused locally rather than as a server error. Cursor pagination, `--fields` to choose columns, per-field flags on writes, local schema validation, `--dry-run`, and a `--force` guard on destructive verbs are the same everywhere. `schemas list` and `flow-definitions list` show the current revision of each rather than the full history, with `--filter revisions=all` for the history, and `schemas get` and `flow-definitions get` accept the object type or flow name as well as a revision id. `zitadel resources` reports the whole surface in one call.

  **Breaking:** `schemas list` is now generated from the same registry as every other list. Its `--json` envelope changes from `{ object_type, revisions, count }` to the standard `{ items, count, next_page_token }`; `--object-type` becomes an optional `--filter object_type=<value>` rather than a required flag; and the interactive revision picker is gone, since `schemas get <id>` reads one revision. A bare `schemas list` still returns the complete revision history.

- [#1224](https://github.com/zitadel/nextgen/pull/1224) [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9) Thanks [@mridang](https://github.com/mridang)! - A branding descriptor now points at its login template with `"liquid_template": { "$file": "./login.liquid" }` instead of a separate `liquid_template_file` key. The CLI replaces any `$file` reference with the file's content before publishing and writes the published value back into the file afterwards. `branding eject` and `setup --design` scaffold the new form, and a descriptor that still carries `liquid_template_file` fails `zitadel plan` with a hint showing the replacement.

- [#1187](https://github.com/zitadel/nextgen/pull/1187) [`a41c594`](https://github.com/zitadel/nextgen/commit/a41c5949c38baf6e501d9809ddd00f6be0838093) Thanks [@mridang](https://github.com/mridang)! - The project's env files now configure the local server.

  `zitadel start` reads `.env.local`, then `.env`, and hands every `NEXTGEN_*` variable to the server it launches: through the process environment on the binary backend and as bare `--env NAME` on Docker. No value ever reaches the command line, `.zitadel/local/runtime.json`, logs, or `--json` output; only the names are recorded, as `env.injected`, and `zitadel status` reports them. The address, data directory and public base the CLI sets itself always win. A running runtime is not updated in place, so after changing a value run `zitadel stop` and `zitadel start`.

  `setup` now writes a comment at the top of the scaffolded `.env.example` and `.env.local` saying so.

- [#1249](https://github.com/zitadel/nextgen/pull/1249) [`116e037`](https://github.com/zitadel/nextgen/commit/116e037eda29800c43ac18a00b20525c48878173) Thanks [@mridang](https://github.com/mridang)! - Group the root help by purpose. `zitadel`, `zitadel --help`, and `zitadel help` now list commands under "Project commands", "Local server commands", and "Configuration commands" in journey order, with oclif's own utilities under "Additional commands", followed by flags, examples, and where to learn more, in the layout of `gh --help`. Nested commands such as `schemas list` and `branding eject` are listed inline; the `uninstall` alias and `help` are not. Per-command help and `--json` output are unchanged.

- [#1274](https://github.com/zitadel/nextgen/pull/1274) [`1feea7d`](https://github.com/zitadel/nextgen/commit/1feea7d9fceb633a2011ddf706fc904e3a595b71) Thanks [@mridang](https://github.com/mridang)! - Identify the CLI in the `User-Agent` of its HTTP requests — Zitadel API calls, local-server health checks and branding asset probes — so server logs and session records can tell CLI traffic and CLI versions apart. Requests used to carry Node's bare `node`; they now send `zitadel-cli/<version> node/<version> <os>/<release> arch/<arch>`, followed by `ci/<provider>` when running in CI and `host/<name>` when running under a detected host such as Claude Code, Cursor or VS Code, e.g. `zitadel-cli/1.0.0 node/v24.12.0 darwin/24.6.0 arch/arm64 host/claude_code`. The `ci/` and `host/` tokens are left out when telemetry is opted out with `--no-telemetry`, `DO_NOT_TRACK` or `ZITADEL_TELEMETRY=0`.

- [#1259](https://github.com/zitadel/nextgen/pull/1259) [`a5a9046`](https://github.com/zitadel/nextgen/commit/a5a9046058e0cb92fc3d95e87de3458b5f77af96) Thanks [@mridang](https://github.com/mridang)! - Manage per-environment variables and secrets from the CLI with `zitadel variables list|get|set|delete`. Each command names its owner with `--environment` (alias `--env`) or `--project-level`, and a non-interactive run that names neither is refused rather than defaulted.

- [#1224](https://github.com/zitadel/nextgen/pull/1224) [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9) Thanks [@mridang](https://github.com/mridang)! - The branding and flow definition editor schemas now flag what the server rejects: asset URLs that carry `user:password@`, `typography.font_url` without `typography.font_family`, a terminal step that also collects or acts, a step that does nothing, `sso_providers` without a `callback` transition, and a transition that sets both `purpose` and `action`. The API client's Zod schemas reject credentials in branding asset URLs, and `zitadel plan` measures asset URL length in bytes, as the server does.

- [#1116](https://github.com/zitadel/nextgen/pull/1116) [`f118796`](https://github.com/zitadel/nextgen/commit/f118796f01af9e90be00f3313f1f9fc5ab407b4b) Thanks [@grvijayan](https://github.com/grvijayan)! - Flow definitions sync as revisions. An edited flow file plans as a `revise` and `apply` publishes a new immutable revision instead of updating in place. A schema revise re-publishes the flows pinned to it with the new `user_schema` in the same run. Removing a flow file no longer deletes the flow on the platform; `apply` fails with `E_NOT_IMPLEMENTED` instead.

- [#1156](https://github.com/zitadel/nextgen/pull/1156) [`84d1c4b`](https://github.com/zitadel/nextgen/commit/84d1c4b7dc636dc4439c0ee7a21eee8ecad44f36) Thanks [@grvijayan](https://github.com/grvijayan)! - Social login gets its configuration contracts. `zitadel setup` now copies two more dialect files into `.zitadel/meta/`: `idp-connection.json`, the schema for a provider connection file, and `sso-auth-method.json`, the shape of the `sso` slot in a user schema. A user schema with `sso.enabled: true` must now list the connection slugs its users may sign in with under `sso.providers`, and a disabled slot must not carry the list. In a flow definition, `identity_unknown` is a reserved transition outcome that switches a login flow to register when a provider returns an unknown user.

- [#1225](https://github.com/zitadel/nextgen/pull/1225) [`b0e0f02`](https://github.com/zitadel/nextgen/commit/b0e0f02ee5c3ad022695a04c8da36ef891289c0b) Thanks [@mridang](https://github.com/mridang)! - `zitadel start` now boots the local server with the platform project and a local admin, so you exist on your own server without signing up, and prints a one-time link that signs you in to the console. The new `zitadel console` command mints a fresh link whenever you need one; the console honours such a link only when it is served from loopback. A local `zitadel setup` attaches the new project to the admin's team, so `zitadel claim` reports it as already owned. Booting the platform project also makes it the server's default project, so the console and the hosted login now point at `proj_platform` rather than at the first project you create; users seeded into another project cannot sign in to them. A harness that wants a bare single-project server sets `NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=false` and gets neither the platform project nor the admin — including one built on `@zitadel/testing`, whose `withZitadel` boots the server by running `zitadel start` and so inherits the new default. Users imported with `--user-file` now register unique attributes from their user schema's `x-unique` annotations, so a user whose schema identifies users by email can sign in.

### Patch Changes

- [#1273](https://github.com/zitadel/nextgen/pull/1273) [`24cecf1`](https://github.com/zitadel/nextgen/commit/24cecf15ac26ff35a566622185a494dbec50440a) Thanks [@mridang](https://github.com/mridang)! - Escape terminal control characters in everything the server returns. A value anyone can write — a user's name, a branding field, a variable — could carry ESC or OSC sequences that cleared the screen, set the window title, wrote the clipboard or disguised a link when another person ran `list` or `get`. Every response body and server error message now has its C0 and C1 control characters, DEL, and format and bidi controls shown as `\xNN` or `\uNNNN`; newlines and tabs are kept. `--json` output carries the same escaped text.

- [#1194](https://github.com/zitadel/nextgen/pull/1194) [`c63a477`](https://github.com/zitadel/nextgen/commit/c63a4774039438c43385a2fb410ea914518d3f14) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Polish the claiming journey copy: the claim nudges in `setup`, `status`, and
  `doctor` now name the claim deadline and the data-loss stake, the `claim`
  command's help text, pre-browser message, and success output speak in
  claim/permanence terms, and the team id moved out of the human success output
  (it stays in the JSON envelope and `.zitadel/secret`). The setup
  summary's INSTALLED section now reports the SDK package the scaffold actually
  added and recognizes every supported framework's artifacts instead of always
  claiming `@zitadel/sdk-next` with Next.js file paths.
- Updated dependencies [[`df8870e`](https://github.com/zitadel/nextgen/commit/df8870e2b62b464ac917ad5ef277eeacb8399293), [`3a10eb6`](https://github.com/zitadel/nextgen/commit/3a10eb61dd7e597ccd5b62d8a39453fb7645673e), [`4b8f447`](https://github.com/zitadel/nextgen/commit/4b8f447e5feefbdecd30abcd910b5dabbd14c442), [`7878e5b`](https://github.com/zitadel/nextgen/commit/7878e5bd3e118c6ac2bc128ea4c99e990fdc3398), [`411363c`](https://github.com/zitadel/nextgen/commit/411363c918475bf64fe4064cc6e6118088d5f50c), [`f8c5a24`](https://github.com/zitadel/nextgen/commit/f8c5a24aa87015e722f2f6ecfb276b839d46f4de), [`40025fe`](https://github.com/zitadel/nextgen/commit/40025feb3d9a7154db7d1348043248dbd42f5d6c), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`fc1bb82`](https://github.com/zitadel/nextgen/commit/fc1bb8299cd1dddde0b5490d74385576b83e4ad4), [`453f311`](https://github.com/zitadel/nextgen/commit/453f311254d997231dbf94bd344adf3b09d8ef64), [`5659de3`](https://github.com/zitadel/nextgen/commit/5659de30836c39f4a5a15fc93af62d882905bc75), [`e719e85`](https://github.com/zitadel/nextgen/commit/e719e856e16f573ca74771195c3cf9da509e448a), [`05b09cd`](https://github.com/zitadel/nextgen/commit/05b09cde4d1be0b029ae9a4f0c337835525bc2c8), [`45b3cc0`](https://github.com/zitadel/nextgen/commit/45b3cc0d242d8ce8480d6e7f22271cb841e7838f), [`5e871b0`](https://github.com/zitadel/nextgen/commit/5e871b0194ac8882e61d2708cc32fcf3f773a7fb), [`099d660`](https://github.com/zitadel/nextgen/commit/099d66095c7ec8d0d4e21b7b96c4120b31ac5a80), [`426515d`](https://github.com/zitadel/nextgen/commit/426515d07fe78b889834c0c87b80e2d25acd312c), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9), [`85db700`](https://github.com/zitadel/nextgen/commit/85db70036625cdf6dc4560487c4f7cf6f6694a1d), [`583a8ed`](https://github.com/zitadel/nextgen/commit/583a8ed0c6142539539eb6e082de8dbfe11a3246), [`f118796`](https://github.com/zitadel/nextgen/commit/f118796f01af9e90be00f3313f1f9fc5ab407b4b), [`b2db632`](https://github.com/zitadel/nextgen/commit/b2db63253e44cdc71c481ee3f5993c23e7224fef), [`6c3f4a3`](https://github.com/zitadel/nextgen/commit/6c3f4a35e6466e9335ebb00b9943902faef8f2f8), [`816abec`](https://github.com/zitadel/nextgen/commit/816abec2d26e7db3a1a1c50ea7d8085b6b3e7af9), [`a9dabbc`](https://github.com/zitadel/nextgen/commit/a9dabbc269b6c9fc899f11dca944e8040be939be), [`4e61fd2`](https://github.com/zitadel/nextgen/commit/4e61fd2b0c4227276588f5c47c783e4ffb91b2fb), [`b97a8d1`](https://github.com/zitadel/nextgen/commit/b97a8d1240876e05aba8d34e87af6fd04695cc45), [`84d1c4b`](https://github.com/zitadel/nextgen/commit/84d1c4b7dc636dc4439c0ee7a21eee8ecad44f36), [`205cef5`](https://github.com/zitadel/nextgen/commit/205cef525ee26250b652ee40f0b35622dc05caea), [`5659de3`](https://github.com/zitadel/nextgen/commit/5659de30836c39f4a5a15fc93af62d882905bc75), [`85fb5ab`](https://github.com/zitadel/nextgen/commit/85fb5abc1edd8699b86898e57d31c4938a6228a5), [`b0e0f02`](https://github.com/zitadel/nextgen/commit/b0e0f02ee5c3ad022695a04c8da36ef891289c0b), [`58c25fd`](https://github.com/zitadel/nextgen/commit/58c25fd9dd9776ab3d92a86515c879d6f4888de4), [`ae8035f`](https://github.com/zitadel/nextgen/commit/ae8035f23c3eddb056122bb3262131c4ba9f7433), [`ffa4ace`](https://github.com/zitadel/nextgen/commit/ffa4ace5fcd3ba4613f536ad8e169fc8dd45dd46), [`8fc4472`](https://github.com/zitadel/nextgen/commit/8fc44720d0b93f6d5450bff85cb8ed984712156a), [`5659de3`](https://github.com/zitadel/nextgen/commit/5659de30836c39f4a5a15fc93af62d882905bc75), [`b70e520`](https://github.com/zitadel/nextgen/commit/b70e52035b433e7c3293c54be43352bb59e78dc2), [`ce3c67c`](https://github.com/zitadel/nextgen/commit/ce3c67c10b7ef7f20a30335fedb07325b6146cad), [`390c184`](https://github.com/zitadel/nextgen/commit/390c184755e78806fa96574347c7ca718abeb2d0), [`dc16c48`](https://github.com/zitadel/nextgen/commit/dc16c4889bd2349fe00cbd9393c83b87e1de4843), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9)]:
  - @zitadel/server@1.0.0-alpha.23
  - @zitadel/api@1.0.0-alpha.23
  - @zitadel/config@1.0.0-alpha.23

## 1.0.0-alpha.22

### Minor Changes

- [#1147](https://github.com/zitadel/nextgen/pull/1147) [`893364c`](https://github.com/zitadel/nextgen/commit/893364c538f8468114510bfbdaac5cc2966d6395) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Clearer claim journey output: commands now sit on their own styled line in the setup box, separated from the prose so they can be copied without surrounding words, the end-of-setup notice states the concrete deadline (date, time, and zone) until which the temporary project can be claimed, terminal boxes wrap to the window width instead of breaking their frame below 80 columns, and `zitadel claim` explains a closed 14-day claim window instead of suggesting a futile retry. `zitadel setup` now also nudges against a local server when that server hosts the platform plane (probed via its runtime document), where the claim can actually complete; the offline surfaces (`status`, `doctor`) keep their cloud-only nudges.

### Patch Changes

- Updated dependencies [[`c7c737a`](https://github.com/zitadel/nextgen/commit/c7c737a32dd62368161db2ab90d93af800c07198), [`c0bef04`](https://github.com/zitadel/nextgen/commit/c0bef048c305cd4fdac5d44bd1219a3fc08e550a), [`fce5a75`](https://github.com/zitadel/nextgen/commit/fce5a755fee3dab0d1e013b4ab198755d2dda4c5), [`1f5e7b9`](https://github.com/zitadel/nextgen/commit/1f5e7b9d8ccd1282a81f8541f359376ddd0947bc), [`4a637a3`](https://github.com/zitadel/nextgen/commit/4a637a3fed02f969cae61a427d293ca226bd6a4a), [`82186ce`](https://github.com/zitadel/nextgen/commit/82186ce7da8dd96cd0f178a3a7c9994d7ee00cea), [`c3fbdee`](https://github.com/zitadel/nextgen/commit/c3fbdee479ed94ab6cf511ec8441db68bd9821b5), [`af21963`](https://github.com/zitadel/nextgen/commit/af21963a99d6f827699249fa524fbc64f2e6baab), [`472a182`](https://github.com/zitadel/nextgen/commit/472a18216b472cdcd76620b1f11f37ce997fcdcb), [`e04e3ce`](https://github.com/zitadel/nextgen/commit/e04e3ceba65ac35329c2cde99f9fea1b1530ef32)]:
  - @zitadel/server@1.0.0-alpha.22
  - @zitadel/config@1.0.0-alpha.22
  - @zitadel/api@1.0.0-alpha.22

## 1.0.0-alpha.21

### Patch Changes

- [#1127](https://github.com/zitadel/nextgen/pull/1127) [`a24ec4d`](https://github.com/zitadel/nextgen/commit/a24ec4daac1c265a1263697ffbd3744873069d9a) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `zitadel claim` against a CLI-launched local server (`--server local`) now opens the claim page on the local server itself instead of a remote default: the CLI passes the server's public base when it starts the binary or docker runtime. When a manually started loopback server still advertises a remote claim page, `claim` warns and names the `NEXTGEN_SERVER_PUBLIC_BASE` setting to fix it.

- [#1085](https://github.com/zitadel/nextgen/pull/1085) [`a59b288`](https://github.com/zitadel/nextgen/commit/a59b288e4e52a3274c1ab4b5e4c241f1083aac6b) Thanks [@livio-a](https://github.com/livio-a)! - Session responses identify their user through a resolved **user ref** derived
  from the user schema's own `x-identifier`/`x-display` designations (ADR 058),
  replacing the convention-resolved flat `name`/`email` fields this supersedes
  (see the earlier `GET /sessions/me` identity changeset). Rendering follows one
  chain everywhere: `display`, falling back to `identifier`, then `user_id`.
  - `@zitadel/server`: `GET /sessions/me`, session get, and query sessions embed
    `user` (`{user_id, identifier, identifier_property, display}`), the list
    path hydrated with one batch resolution per page — listed sessions now carry
    user identity at all. The conventional attribute-name resolver
    (`name`/`givenName`+`familyName`/`email`) is removed.
  - `@zitadel/api`: the regenerated client types the new `user` ref component.
  - `@zitadel/components`: `<zitadel-session>`/`<zitadel-logout>` render from
    the ref; the `zitadel-signout` detail is now `{display, identifier}`;
    logout templates substitute `{{display}}`/`{{identifier}}` (the old
    `{{name}}`/`{{email}}` tokens keep filling as aliases).
  - `@zitadel/sdk-core` (and every SPA SDK via the shared contract):
    `NextgenSession`/`ClientSession` become `{userId, identifier,
identifierProperty, display}`; JWT-claim identities map `name` → `display`
    and `email` → `identifier`.
  - `@zitadel/sdk-next` / `@zitadel/sdk-nuxt`: server and client session reads
    return the new shape.
  - `@zitadel/cli`: scaffolded Nuxt auth plugins emit the new fields.

  **Breaking:** the flat `name`/`email` session fields and the old SDK session
  shape are gone. An unknown property is dropped rather than rejected, so a
  client left on the old fields reads silently empty values instead of failing
  loudly — update server, SDKs, and app chrome together.

- Updated dependencies [[`6b59d5a`](https://github.com/zitadel/nextgen/commit/6b59d5a37d731abad0ef05b2699da2a0d860ed89), [`21beee0`](https://github.com/zitadel/nextgen/commit/21beee0fe6d6b7df07a05f2bf9b8570bc72d4127), [`a59b288`](https://github.com/zitadel/nextgen/commit/a59b288e4e52a3274c1ab4b5e4c241f1083aac6b), [`7a06425`](https://github.com/zitadel/nextgen/commit/7a06425a1b30a448bf05da8d870bd4570d304060), [`941645e`](https://github.com/zitadel/nextgen/commit/941645e194c9d2b0d1f0aa484f0c0d518bddafc8)]:
  - @zitadel/server@1.0.0-alpha.21
  - @zitadel/api@1.0.0-alpha.21
  - @zitadel/config@1.0.0-alpha.21

## 1.0.0-alpha.20

### Patch Changes

- [#913](https://github.com/zitadel/nextgen/pull/913) [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b) Thanks [@bastionstack](https://github.com/bastionstack)! - Scaffolded Nuxt projects no longer list `@zitadel/ui-react` in `build.transpile`. The package is gone, so writing it into a user's `nuxt.config.ts` left them with a config entry pointing at a dependency they do not have.

- [#930](https://github.com/zitadel/nextgen/pull/930) [`1ef3c32`](https://github.com/zitadel/nextgen/commit/1ef3c32fd6fa7091f2300fa9e210f43040dbd143) Thanks [@IAM-marco](https://github.com/IAM-marco)! - `GET /schemas` and `GET /schemas/{id}` now return each schema as an `{id, schema, metadata}` envelope carrying the full customer-authored document, and `GET /schemas` wraps its rows in a `{schemas: [...]}` object. The two read endpoints share one representation; the resource `id` and `metadata.created_at` are server-owned and can no longer collide with keys in the document. Clients that read the bare document from `GET /schemas/{id}` or the bare `{id, created_at}` array from `GET /schemas` must unwrap the envelope.

- [#947](https://github.com/zitadel/nextgen/pull/947) [`19fc783`](https://github.com/zitadel/nextgen/commit/19fc7835e23d04da9c458bda2fda39c4aa9dbc00) Thanks [@IAM-marco](https://github.com/IAM-marco)! - The console's schema directory now pages through `GET /schemas` with a `Load more` button, and `zitadel schemas list` walks every page so the printed revision history stays complete.

- Updated dependencies [[`c8dfb1f`](https://github.com/zitadel/nextgen/commit/c8dfb1f3d64d10c9535184994a6221a5a159d103), [`67b3c5a`](https://github.com/zitadel/nextgen/commit/67b3c5a354c49fa066c96d1ce93421e6efadd9df), [`2f1b2f4`](https://github.com/zitadel/nextgen/commit/2f1b2f4dce2ca5c1c9582e9737ca143d1bc97177), [`67b3c5a`](https://github.com/zitadel/nextgen/commit/67b3c5a354c49fa066c96d1ce93421e6efadd9df), [`cb6894d`](https://github.com/zitadel/nextgen/commit/cb6894dc8763758a785c775d5fa7c6fa80d1181d), [`bb8b010`](https://github.com/zitadel/nextgen/commit/bb8b0102145ee9ed75fc3e334185478a656ed4f1), [`d997952`](https://github.com/zitadel/nextgen/commit/d997952eb28ebb1ea81b3291ef8b632a828f0eb4), [`c8288b5`](https://github.com/zitadel/nextgen/commit/c8288b58d8370fb1e60ad366e394e6c575d9ed49), [`309ae57`](https://github.com/zitadel/nextgen/commit/309ae57e20145b6417d77726624e7ceb6c1a288b), [`b1a4899`](https://github.com/zitadel/nextgen/commit/b1a489967af31962f4eba834f64f9825f4e525e3), [`b2a74e4`](https://github.com/zitadel/nextgen/commit/b2a74e49eb44448c4c2203ce5642698c45ef8863), [`25c1802`](https://github.com/zitadel/nextgen/commit/25c1802a9df257d7eca1a2469cb4caf389118a25), [`3f3dd43`](https://github.com/zitadel/nextgen/commit/3f3dd4312b52b90e3cb96d01826b488f55a1dcab), [`7910305`](https://github.com/zitadel/nextgen/commit/79103051d4fa05897fa63f4e4a87dcdfd0b0b37f), [`b1bcc37`](https://github.com/zitadel/nextgen/commit/b1bcc3740fe780297761baaf69f9df403927efcc), [`7d27c9c`](https://github.com/zitadel/nextgen/commit/7d27c9cdf26230f02e34b10169df98f958c4dae1), [`0a9a5af`](https://github.com/zitadel/nextgen/commit/0a9a5afd0336382ca8ebef9c646f09acde2d7ada), [`b94e797`](https://github.com/zitadel/nextgen/commit/b94e79767e84e1898f6ffe0f97e9c629a3788f86), [`3474d05`](https://github.com/zitadel/nextgen/commit/3474d05856a796cd1bb8b9b20ac1d49312b5c149), [`ad19e29`](https://github.com/zitadel/nextgen/commit/ad19e29957bd8d4caf146ae87d6e3775e582cd87), [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b), [`0fa2e45`](https://github.com/zitadel/nextgen/commit/0fa2e45fe265e0f90c68c664c3c460cbc85781ea), [`3017d95`](https://github.com/zitadel/nextgen/commit/3017d95238f8d7bf05b4f0426c57c83b33872e7a), [`79ea448`](https://github.com/zitadel/nextgen/commit/79ea4487b59f293f6306528c9199a6c57837f5cc), [`c1ee831`](https://github.com/zitadel/nextgen/commit/c1ee83117f22e50885bf551740ba5719832c0bc9), [`d7aefb3`](https://github.com/zitadel/nextgen/commit/d7aefb3020cf7fb32cfc89229fb379c320ad5898), [`4a8d546`](https://github.com/zitadel/nextgen/commit/4a8d546d8abd6902f2e19c50e8b980f91451bbfd), [`2bd640d`](https://github.com/zitadel/nextgen/commit/2bd640d920f4c30eb711a101640da9563e6cef6f), [`1ef3c32`](https://github.com/zitadel/nextgen/commit/1ef3c32fd6fa7091f2300fa9e210f43040dbd143), [`78915e0`](https://github.com/zitadel/nextgen/commit/78915e0595901fd134ec92f7074ca37cb6a7ddbe), [`14cc4df`](https://github.com/zitadel/nextgen/commit/14cc4dff9424e0ec8024f1821786b0967930505b), [`19fc783`](https://github.com/zitadel/nextgen/commit/19fc7835e23d04da9c458bda2fda39c4aa9dbc00), [`b8b5b97`](https://github.com/zitadel/nextgen/commit/b8b5b970c6cf99d2e60b55737fce860876b16577), [`2a0623b`](https://github.com/zitadel/nextgen/commit/2a0623bfc5f045905de8930fe45aeadf3de10f78), [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b), [`6098080`](https://github.com/zitadel/nextgen/commit/609808008e5be1159f7eadf3d904de52c9ea3b70)]:
  - @zitadel/server@1.0.0-alpha.20
  - @zitadel/config@1.0.0-alpha.20
  - @zitadel/api@1.0.0-alpha.20

## 0.1.0-alpha.19

### Patch Changes

- [#886](https://github.com/zitadel/nextgen/pull/886) [`61a0eee`](https://github.com/zitadel/nextgen/commit/61a0eee0abb310a834d94b72a74f351035021be8) Thanks [@fforootd](https://github.com/fforootd)! - A branding asset URL that is well-formed but unreachable no longer fails
  silently. `logo_url` / `hero_url` cleared every gate — the CLI's shape check
  and the server's save gate — published a revision, and then rendered as a 0×0
  `<img>`: no plan output, no apply output, no console error.

  Three changes close that hole:
  - `plan` and `apply` probe each asset URL (HEAD, 2.5s budget, in parallel) and
    emit a non-blocking warning when it is unreachable, returns a non-2xx
    status, or answers with something that is not an image. Advisory by design —
    the machine planning is not necessarily the machine rendering the login
    page — so it never fails a run. Set `ZITADEL_SKIP_ASSET_PROBE` to turn it
    off (offline, air-gapped CI, a CDN that only resolves from production) and
    `ZITADEL_ASSET_PROBE_TIMEOUT_MS` to retune the per-URL budget. Only public
    HTTPS destinations are contacted and redirects are re-validated;
    loopback/private/internal targets remain inconclusive rather than becoming
    network requests from the machine running the plan.
  - The login UI hides an asset that fails to load and restores either the split
    designs' decorative placeholder or the shipped design's authored no-logo
    content, so a broken asset degrades to the same result as no asset instead
    of a blank pane or missing compact brand. Templates could not do this
    themselves: they are DOMPurify-sanitised and inline `onerror` is stripped.
  - Branding revisions can now carry plan warnings at all; previously only
    create/update actions could, and branding is revisioned.

  Two readability fixes ride along. A branding `plan` no longer dumps the whole
  inlined Liquid template as one escaped line: an unchanged multi-line field
  renders as `(<n> lines, sha256:…)` and a changed one as a real line diff. And
  the branding dialect file scaffolded into `.zitadel/meta/` now spells its
  command mentions the way the generated app can run them
  (`npx @zitadel/cli@<version> apply`), matching the READMEs — the bare
  `zitadel apply` in the editor tooltip named a command that does not exist
  there.

- [#872](https://github.com/zitadel/nextgen/pull/872) [`79f5ce1`](https://github.com/zitadel/nextgen/commit/79f5ce1db6b36baab85944a667072f1936880704) Thanks [@fforootd](https://github.com/fforootd)! - Scaffolded `.zitadel/**` READMEs now show runnable `npx @zitadel/cli@<version> …` commands instead of the bare `zitadel` command, which does not exist inside a generated app. The branding dialect now explains that `layout` is the degrade preset (`centered`/`split`), not the design name — switch designs with `branding eject --design`. The branding README shows exactly where `logo_url`/`hero_url` go (and that custom fonts aren't configurable there yet), and the setup summary surfaces the `.zitadel/` customization entry points (user schema, login flow, login template) and pairs the chosen design's wizard label with its slug (e.g. "Split (reversed)" → `split-right`) so you can confirm the selection applied.

- [#889](https://github.com/zitadel/nextgen/pull/889) [`18ed11e`](https://github.com/zitadel/nextgen/commit/18ed11e03f33ef76c4bcf0f4814f9a5c7de6d640) Thanks [@fforootd](https://github.com/fforootd)! - Released Zitadel server binaries now report the published package version instead of a build timestamp, and no longer log a missing-metadata warning at startup. Source builds report the revision they were built from, and locally built Docker images identify themselves as source builds rather than claiming the published version.

- [#856](https://github.com/zitadel/nextgen/pull/856) [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344) Thanks [@fforootd](https://github.com/fforootd)! - The package documentation now matches what the packages actually do. The Next and Nuxt guides drop the removed `api-base` attribute in favor of `configureZitadel()` and the `project` property; the Nuxt guide documents the Nuxt module (what `zitadel setup` wires) with its real options and the `useAuth()` / `useZitadelProject()` composables, alongside the hand-rolled middleware path with its full option set. `@zitadel/sdk-core` and `@zitadel/api` gain real documentation of their entry points, `@zitadel/config` gains a package README, and the SPA guides document the `ZitadelSession` card and point local no-proxy experiments at the local runtime's actual default port (8080). The flow-editing guide copied into `.zitadel/flows/` no longer suggests cross-flow `switch`/`pivot` transitions, which the runtime does not execute yet, and API examples use the real prefixed ID format (`proj_…`, `team_…`) instead of a retired naming scheme.

- [#822](https://github.com/zitadel/nextgen/pull/822) [`41f6a0a`](https://github.com/zitadel/nextgen/commit/41f6a0a7c60e28a9adecfa9d72b964a305f7ba3d) Thanks [@vitorbari](https://github.com/vitorbari)! - Drop `position` from `x-auth-methods` entries; `enabled` is now the only key. The
  user schema declares which authentication methods a user type supports.
  Presentation concerns such as the order methods are offered in belong to the flow
  engine, which takes them from the order of a step's actions in the flow
  definition.

  An auth-method entry now sets `additionalProperties: false`, matching the
  enclosing `x-auth-methods` object, which already rejects unknown method keys. A
  schema that still carries `position` fails validation instead of being accepted
  with the field ignored.

- [#825](https://github.com/zitadel/nextgen/pull/825) [`ff6ab36`](https://github.com/zitadel/nextgen/commit/ff6ab36b69af5331dc3d10591789ba081757c68b) Thanks [@fforootd](https://github.com/fforootd)! - The `dependency-version` doctor warning now repairs with the project's own package manager and an exact-save flag (`npm install --save-exact` / `pnpm add --save-exact` / `yarn add --exact` / `bun add --exact`) instead of always suggesting a bare `npm install`, which would have switched managers on pnpm/yarn/bun projects and rewritten the exact pin as a caret range the check deliberately ignores. The repair command is also emitted as a structured `next_commands` entry, matching the agent contract's prefer-structured guidance. Widget-posture scaffolds now describe `theme="auto"` accurately: it follows the OS `prefers-color-scheme`, not the host app's own theme, and the generated comments and guidance say how to pin `theme="light"`/`"dark"` for apps that fix their scheme.

- [#908](https://github.com/zitadel/nextgen/pull/908) [`3818717`](https://github.com/zitadel/nextgen/commit/3818717d9fd079828b742adf6624955e80966308) Thanks [@fforootd](https://github.com/fforootd)! - The Zitadel server container now starts as the non-root user it ships with. It previously created a data directory next to its own entrypoint before reading configuration, which is not writable by that user, so the container exited before serving — and setting a data directory via environment or config file did not avoid it. This also fixes `zitadel start --runtime docker`, which failed the same way.

- [#863](https://github.com/zitadel/nextgen/pull/863) [`fb05da1`](https://github.com/zitadel/nextgen/commit/fb05da12e35ed586ccd65aa767b8bb06f1f16ad8) Thanks [@fforootd](https://github.com/fforootd)! - Clarify embedded login design guidance. The generated AGENTS.md gains a
  "theming the widgets from your app" section (the `--zl-*` token bridge
  through the shadow DOM, the `suppress-header` knob, and how starter designs
  collapse by container width), and the Next session-state paragraph explains
  extending the request-boundary `matcher` for server-rendered header chrome.
  The `--design` flag help and the wizard hints now state what split-family
  designs show at card width (compact brand mark: `logo_url`, else `hero_url`;
  `hero` falls back to editable text), setup emits a warning when a
  widget-posture app picks `split`/`split-right`, and the scaffolded
  widget-posture pages mention `suppress-header` next to the variant/theme
  comment.

- [#885](https://github.com/zitadel/nextgen/pull/885) [`f1049fd`](https://github.com/zitadel/nextgen/commit/f1049fd1b07086ffd070ecdd0b2d80958efd72f2) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now pins the dev-server port in the scaffolded `dev` script for Next and Nuxt, so the app serves the port setup registered as the project's allowed origin. Previously a bare `next dev` / `nuxt dev` ignored that port and defaulted to 3000 — and Next silently moved to 3001 when 3000 was busy — so login rendered but the first submit failed with `origin "http://localhost:3000" is not allowed for this project`. The other frameworks already pinned the port in their own dev-server config (Vite's `server.port` + `strictPort`, Angular's `serve.options.port`) and are unchanged. An explicit port also turns a busy port into a loud `EADDRINUSE` instead of a silent move to a rejected origin.

  `doctor` verifies that dev script against the port recorded as the development issuer, so a script moved to another port is reported as an unapplied config edit and `doctor --fix` restores the registered port. `eject` now lists `package.json` among the edits it cannot auto-revert.

  A login that cannot start — a rejected origin being the most common cause — now reports the failure inside the login card instead of leaving a bare line of text on an otherwise empty page.

- [#887](https://github.com/zitadel/nextgen/pull/887) [`46e3bd7`](https://github.com/zitadel/nextgen/commit/46e3bd74a2f4000d620997500e119f2b7b1941de) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` no longer claims a split design's brand pane is collapsed in
  your app. The pane follows the login's own container width, so the warning now
  describes when it actually collapses — a card-width embed, or any phone-width
  viewport — and why setting `logo_url` or `hero_url` in
  `.zitadel/branding/branding.json` matters there. Full-page setups get the
  warning too: without one of those assets, a `split` or `split-right` login
  loses its branding entirely at narrow widths.
- Updated dependencies [[`d1e967d`](https://github.com/zitadel/nextgen/commit/d1e967d74ee339f9695f73185dd3097b19f527a2), [`c0b5a68`](https://github.com/zitadel/nextgen/commit/c0b5a6867d457d3cea495293b43584ce47af7f7b), [`e146a1e`](https://github.com/zitadel/nextgen/commit/e146a1ee1da307d57285ec6c7ddafeda155e339f), [`7f44430`](https://github.com/zitadel/nextgen/commit/7f44430c35ffbb01a14666dd43c38f0a88647482), [`46ccc08`](https://github.com/zitadel/nextgen/commit/46ccc080befcd6f1401248f1a891e37c0d1d8626), [`982e885`](https://github.com/zitadel/nextgen/commit/982e8853b94a748c420ddf2614206225ae76eb94), [`051ed71`](https://github.com/zitadel/nextgen/commit/051ed7162e58a0ff9fc3c488f9c747925b376b6d), [`20ad1fe`](https://github.com/zitadel/nextgen/commit/20ad1fe1fd369688676d939d9eda9adf94ef7330), [`6904475`](https://github.com/zitadel/nextgen/commit/690447504a4a1a524074103c7d28c4332711c4bd), [`a0c8f7a`](https://github.com/zitadel/nextgen/commit/a0c8f7ab8b7646e10a2d1ecc73e2594eb64957cc), [`a869184`](https://github.com/zitadel/nextgen/commit/a86918457a25755974c24066307724f50dd77077), [`15fe470`](https://github.com/zitadel/nextgen/commit/15fe4707660fe2a8f62c64e5ee59e957bc3703c6), [`c2888bd`](https://github.com/zitadel/nextgen/commit/c2888bdfd3c2a21fefd76a9b7fa80507d97cd88b), [`61a0eee`](https://github.com/zitadel/nextgen/commit/61a0eee0abb310a834d94b72a74f351035021be8), [`79f5ce1`](https://github.com/zitadel/nextgen/commit/79f5ce1db6b36baab85944a667072f1936880704), [`18ed11e`](https://github.com/zitadel/nextgen/commit/18ed11e03f33ef76c4bcf0f4814f9a5c7de6d640), [`215ca5c`](https://github.com/zitadel/nextgen/commit/215ca5c7cb6d179424469308f5aac33d809af3c8), [`c4d9c76`](https://github.com/zitadel/nextgen/commit/c4d9c76e5ca0f15b41ffabb6383f4f77187abacd), [`aa86726`](https://github.com/zitadel/nextgen/commit/aa86726343946ea2adf10757bf47a0a9c2d71237), [`d5ba4d2`](https://github.com/zitadel/nextgen/commit/d5ba4d268a84c57ced65ef8cbb99735c108617de), [`659ad19`](https://github.com/zitadel/nextgen/commit/659ad192b4defde50ea326e46e63663b01ff29d1), [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344), [`41f6a0a`](https://github.com/zitadel/nextgen/commit/41f6a0a7c60e28a9adecfa9d72b964a305f7ba3d), [`72cfb92`](https://github.com/zitadel/nextgen/commit/72cfb928e78a96b7d47bac217f13ec8cb603851a), [`009fd77`](https://github.com/zitadel/nextgen/commit/009fd774f7f59bf3cf319b9753ac81b17ac7c873), [`91738b9`](https://github.com/zitadel/nextgen/commit/91738b93e445fc3dd3731a04f76fb3de24436cdb), [`a0c9fbe`](https://github.com/zitadel/nextgen/commit/a0c9fbe9b6ba36e973b219236b64741441262235), [`fc3d154`](https://github.com/zitadel/nextgen/commit/fc3d154f2fabb722c6f94633fd6c10bc60d0a657), [`af41826`](https://github.com/zitadel/nextgen/commit/af4182696e569afd78be406045108dd7f9c6675e), [`e26f376`](https://github.com/zitadel/nextgen/commit/e26f37617f5d3a3f92f00c07aad89a98ee9d754f), [`4e04e5f`](https://github.com/zitadel/nextgen/commit/4e04e5fb2a9585669b75d2b188b0966bfb23f4e7), [`9ef7096`](https://github.com/zitadel/nextgen/commit/9ef709667f1a6f7bd5126491bf4039a34a43a792), [`3818717`](https://github.com/zitadel/nextgen/commit/3818717d9fd079828b742adf6624955e80966308), [`be64eaa`](https://github.com/zitadel/nextgen/commit/be64eaaf3a7348d40e95874bb13c1b341cd816ed), [`a5efd98`](https://github.com/zitadel/nextgen/commit/a5efd985176dc67884c5eae2b80963e64ad05783), [`f1049fd`](https://github.com/zitadel/nextgen/commit/f1049fd1b07086ffd070ecdd0b2d80958efd72f2), [`37e9cb9`](https://github.com/zitadel/nextgen/commit/37e9cb903943d34eebadfb44457872892f296823), [`c470f07`](https://github.com/zitadel/nextgen/commit/c470f0741df9a767fda0930b8cb63a3ad607674b), [`0e8ac0c`](https://github.com/zitadel/nextgen/commit/0e8ac0c41c6e958fe3fc52eee8750381a8a16919), [`433f81c`](https://github.com/zitadel/nextgen/commit/433f81cffc3e3e8499c555aa45b2a45aa557916f), [`72cfb92`](https://github.com/zitadel/nextgen/commit/72cfb928e78a96b7d47bac217f13ec8cb603851a)]:
  - @zitadel/server@0.1.0-alpha.19
  - @zitadel/config@0.1.0-alpha.19
  - @zitadel/api@0.1.0-alpha.19

## 0.1.0-alpha.18

### Minor Changes

- [#711](https://github.com/zitadel/nextgen/pull/711) [`5208d86`](https://github.com/zitadel/nextgen/commit/5208d863015f78c9618317398ceda1e959c13296) Thanks [@fforootd](https://github.com/fforootd)! - The framework SDK packages (react, vue, angular, svelte, solid, qwik, nuxt) now re-export the `businessLocales` copy overlay from `@zitadel/components`, so an app that only declares its framework SDK as a direct dependency can wire the work-email wording without reaching into `@zitadel/components` (which strict package managers would not resolve). `zitadel setup --use-case business` uses this to wire the overlay into every framework's generated auth pages — previously only Next scaffolds got the business copy; the SPA scaffolds pass a plain `locales` prop to the wrapper components, and `doctor --fix` regenerates the same markup from the recorded use case.

- [#754](https://github.com/zitadel/nextgen/pull/754) [`a1d01cd`](https://github.com/zitadel/nextgen/commit/a1d01cd1f384515929216ae019658b30dae91504) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Add `zitadel claim`, which attaches a project to a team so it becomes permanent. The command mints a short-lived link with the project secret, opens it in a browser, and blocks until the developer finishes signing in there, then records `claimed_at` and `team_id` in `.zitadel/secret`.

  Nothing about the project changes: the issuer, users, passkeys, and applications keep working, and the project secret is not rotated. Running it again once the project belongs to a team is a clean `status: "skipped"` with `reason: "already-claimed"`, whether that is known locally or learned from the platform, so agents can retry safely. Links last 10 minutes; once one lapses the command exits `E_VALIDATION` and points at a fresh run.

  `--dry-run` stops before anything is minted and reports `status: "skipped"`, `reason: "dry-run"`. There is nothing to preview, because a claim is decided in a browser rather than by anything the CLI computes.

  The link is always printed before any browser opens, so headless machines, SSH sessions, and `--no-open` need no special handling. Where a browser can be launched, `BROWSER`, macOS, Windows, WSL, and the usual Linux openers (`xdg-open`, `gio open`, `x-www-browser`, `sensible-browser`, `gnome-open`, `kde-open`) are all handled. `--timeout <seconds>` stops waiting sooner than the link's own expiry.

- [#776](https://github.com/zitadel/nextgen/pull/776) [`48effc9`](https://github.com/zitadel/nextgen/commit/48effc9e728dbe11ce45efe6572fe5da48ee0465) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Report whether a project is attached to a team in `setup`, `status`, and `doctor`, so the temporary nature of a fresh project is visible without having to know `zitadel claim` exists.

  `setup` closes with an ownership line and points at `claim`, `status` carries `data.project.claim` (`detached`, or `attached` with the owning `team_id` and `claimed_at`), and `doctor` grows a `claim` check. All three read `claimed_at`/`team_id` from `.zitadel/secret`, which `zitadel claim` already writes, so nothing here costs a platform call and everything keeps working offline.

  A project with no team is a **warning**, never a failure: it works exactly like one with a team, so `doctor` still exits 0, and `--fix` deliberately does nothing because claiming needs a human in a browser. The messaging frames unattached projects as temporary without promising deletion, since nothing deletes them today.

  Nudges appear only for projects whose `server` in `zitadel.json` is the Zitadel cloud. Local and self-hosted projects have no team to attach to, so `zitadel setup --server local` stays quiet about it.

- [#685](https://github.com/zitadel/nextgen/pull/685) [`e80bfb3`](https://github.com/zitadel/nextgen/commit/e80bfb34d3e9d2332eb2424dc8537f42b48c3ad8) Thanks [@fforootd](https://github.com/fforootd)! - `doctor` now verifies the scaffolded app files. Setup records a scaffold manifest (per-file content hash and ownership class) in `.zitadel/state.json`; the new `managed-files` check fails when an infrastructure file (request boundary, `custom-elements.d.ts`) is missing, warns on a missing generated page, and classifies edited or user-adopted files without failing them. `doctor --fix` restores missing managed files and — across all checks, including the dependency repair — never replaces an existing scaffolded app file, edited or not; additive repairs (gitignore entries, env keys, the SDK dependency) stay idempotent. The check also verifies the managed config wirings (the Vite/Nuxt dev-proxy merges, Angular's `angular.json` proxy and auth routes) through the patchers' own idempotent transforms — a detached or missing wiring config fails, an unverifiable one warns, and `--fix` re-applies it. Boundary migrations converge safely: a pristine leftover `middleware.ts` from a Next 15→16 upgrade is swapped for `proxy.ts` by `--fix`, while an edited one becomes an explicit conflict instead of creating both. Apps scaffolded by older CLI versions are checked against template-derived expectations until `doctor --fix` materializes their manifest (`setup` skips initialized projects).

- [#713](https://github.com/zitadel/nextgen/pull/713) [`9eaa610`](https://github.com/zitadel/nextgen/commit/9eaa61022101b4af1fa8bac77864fee22486c2f7) Thanks [@fforootd](https://github.com/fforootd)! - The CLI now enforces its supported framework floors — Next.js 15 and newer, React 18 and newer. `setup` refuses a below-floor app before making any change, and `doctor` reports one the same way: both emit an explicit `E_UNSUPPORTED_PROJECT_SHAPE` error naming the floor together with an upgrade hint. Only version ranges that provably cannot resolve to a supported release are rejected — protocol specs (`file:`, `workspace:`), dist-tags (`latest`), and ranges that admit a supported version all pass. `@zitadel/sdk-next` now declares the matching peer range `next >=15`.

- [#686](https://github.com/zitadel/nextgen/pull/686) [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c) Thanks [@fforootd](https://github.com/fforootd)! - The framework SDK wrappers now expose the widgets' surface contract: `ZitadelLogin` and `ZitadelSession` accept `variant` (`widget` | `page`) and `theme` (`light` | `dark` | `auto`), and `ZitadelLogout` accepts `theme`, across the React, Vue, Angular, Svelte, Qwik, and Solid wrappers. The `locales` prop additionally accepts partial dictionaries, so presets like `businessLocales` are directly assignable. Apps scaffolded by `zitadel setup` pin `variant="page"` on the generated `/profile` page's `<zitadel-session>` (keeping it full-page under the new widget-first default) and reference the SDK-shipped React JSX declarations instead of carrying a hand-maintained copy.

- [#717](https://github.com/zitadel/nextgen/pull/717) [`cb42772`](https://github.com/zitadel/nextgen/commit/cb427725b28a650739c5c86e72187f3df1529570) Thanks [@fforootd](https://github.com/fforootd)! - Give the embedding app a supported way to read session state for its own chrome (header navigation, account menus) — previously the widgets read `GET /sessions/me` internally but the host page had no documented path to the same answer and kept rendering signed-out CTAs beside a live session.
  - `@zitadel/sdk-next` ships a new `@zitadel/sdk-next/session` entry with `getSession()`: a client-side read of the same-origin `{proxyPath}/sessions/me` (the exact read `<zitadel-session>` performs). Works on any page — unlike server-side `auth()` it does not require the route to be covered by the middleware `matcher` — and returns the client-safe `ClientAuthResult` (`userId`/`email`/`name`, no token). 401, the backend's JSON 404, and anonymous sessions map to signed-out; other failures — including a framework's HTML 404 from a misrouted proxy — throw instead of silently rendering signed-out.
  - The client-safe auth shapes (`ClientSession`, `ClientAuthState`, `ClientAuthResult`) move to `@zitadel/sdk-core` as the single source; `@zitadel/sdk-nuxt` re-exports them unchanged, so its `useAuth()` and sdk-next's `getSession()` now return the identical shape.
  - CLI scaffold guidance (`AGENTS.md` managed section) and the generated profile pages now name each framework's session read: `getSession()` on Next, the auto-imported `useAuth()` composable on Nuxt, and the raw `/__nextgen/sessions/me` read for the SPA frameworks.

- [#750](https://github.com/zitadel/nextgen/pull/750) [`560ebf0`](https://github.com/zitadel/nextgen/commit/560ebf0b8a50bf378a4e011343f43ff3688a3efe) Thanks [@fforootd](https://github.com/fforootd)! - The setup wizard now asks how the login should look: keep the preselected
  built-in template (writes nothing), or pick one of the five starter designs
  (centered, split, split-right, hero, minimal) to eject it into
  `.zitadel/branding/` and publish it as branding revision 1 during setup.
  `--design` answers the question non-interactively, as before. The chosen
  design is reported in the summary box, the JSON envelope (`data.design`,
  `null` for built-in), and the setup retry hint, and setup's next actions
  now point at the branding workflow — edit/plan/apply when a design was
  ejected, `branding eject` when not.

- [#563](https://github.com/zitadel/nextgen/pull/563) [`41a2de2`](https://github.com/zitadel/nextgen/commit/41a2de240cb446cd12b438a442a55e7b90287e80) Thanks [@fforootd](https://github.com/fforootd)! - Tenant-customizable login templates land end to end (ADR 040): eject a
  design, edit real Liquid, `plan`/`apply` publishes it, and the login
  renders it.
  - `@zitadel/server`: new Branding API (`POST /branding`,
    `GET /branding`, `GET /branding/{id}`) storing immutable per-project
    branding revisions with a lexical template gate (size, encoding,
    `<script>`/`<style>`, inline handlers, `javascript:` URLs, `| raw`).
    Flow responses now resolve the latest revision per project instead of
    the hardcoded default.
  - `@zitadel/api`: generated client and zod schemas for the Branding API.
  - `@zitadel/config`: the authoritative LiquidJS template validator
    (`@zitadel/config/template`), the `branding.json` config dialect
    meta-schema, and the ejectable design catalog (`centered`, `split`,
    `split-right`, `minimal`) with `getDefaultBrandingConfig`.
  - `@zitadel/components`: split/minimal layout chrome for the design
    catalog; the `{% mandatory_gates %}` tag name is now single-sourced
    from `@zitadel/config/template`.
  - `@zitadel/cli`: `.zitadel/branding/` becomes a synced resource — a
    `branding.json` descriptor plus a sibling `login.liquid` the CLI
    inlines on upload. `zitadel branding eject [--design <name>]`
    scaffolds it, `zitadel setup --design <name>` does so at setup and
    publishes revision 1, and `plan`/`apply` validate templates with the
    authoritative validator and publish edits as new revisions.

- [#707](https://github.com/zitadel/nextgen/pull/707) [`53d46fe`](https://github.com/zitadel/nextgen/commit/53d46fe3df8f93184e05582f934ecfc26d282564) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup --use-case business` now wires the SDK's `businessLocales` overlay into the generated Next login/register pages, restoring work-email wording on top of the widgets' neutral built-in copy (assigned via a ref so it holds on React 18, and `doctor --fix` regenerates the same markup from the recorded use case). The generated profile pages leave page chrome to the session card's `variant="page"` surface instead of hardcoding viewport height and background, every scaffolded page names the `variant="widget"` embedding alternative in a comment, and the scaffolded AGENTS.md guidance points at the widgets' variant/theme knobs and the SDK-shipped JSX types.

### Patch Changes

- [#719](https://github.com/zitadel/nextgen/pull/719) [`b37f23b`](https://github.com/zitadel/nextgen/commit/b37f23bc68cce7ba2ed0f0c2aac081de73f1c70d) Thanks [@fforootd](https://github.com/fforootd)! - Session-state reads now bypass caches and only canonical Zitadel 401/404 error
  responses are treated as signed out, including expired or superseded session
  cookies. The browser-only `getSession` helper and its options type now live on
  the dedicated `@zitadel/sdk-next/session` entry instead of the package root.
  Framework proxies attach the project secret only to the exact
  `POST /sessions/exchange` handoff operation, so browser-reachable public and
  management paths no longer receive an infrastructure-supplied operator
  credential. After upgrading the CLI, run `zitadel doctor --fix` to migrate the
  legacy managed Vite and Angular proxy hooks. Doctor warns when an unrecognized
  proxy may still over-forward the project secret; custom proxy implementations
  remain user-owned and must be reviewed manually.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Add the `hero` landing design, a mobile compact brand header for split-family designs, split layout knobs (`--zl-split-columns`, `--zl-split-align`, `--zl-split-brand-mobile`), and a warn-once console signal for missing text keys.

- [#547](https://github.com/zitadel/nextgen/pull/547) [`121e227`](https://github.com/zitadel/nextgen/commit/121e22776713f8972d2967f7b23c404c93f659c0) Thanks [@fforootd](https://github.com/fforootd)! - `stop` now reaps the local server's embedded Postgres, and `start` self-heals a
  Postgres orphaned by an earlier unclean exit. The server binary starts Postgres
  through `pg_ctl`, which daemonizes the postmaster into its own session — so the
  process-group signal `stop` sends never reached it, and a crash or SIGKILL could
  leave it running and holding the data-directory lock. The next `start` then
  failed with `E_NETWORK` ("exited before becoming healthy") and a `pg_ctl:
another server might be running` log. The CLI now terminates that postmaster by
  its `postmaster.pid` (SIGINT fast-shutdown, escalating to SIGKILL) on every stop
  and before every start, so `start → stop → start` is reliable again.

- [#681](https://github.com/zitadel/nextgen/pull/681) [`1348cca`](https://github.com/zitadel/nextgen/commit/1348ccacaf1ecee056c9a6c7b9b9543ad1e2fdc1) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup --renderer` now only advertises implemented renderers: `--help` lists `react` and calls out the planned `web-component` renderer as not yet available instead of offering it as an equal option. Passing `--renderer web-component` explicitly now fails at flag parsing — before any remote project is created — rather than mid-setup.

- [#824](https://github.com/zitadel/nextgen/pull/824) [`77220eb`](https://github.com/zitadel/nextgen/commit/77220ebca4c81e78a1b43e103d3405f2acb5a10a) Thanks [@fforootd](https://github.com/fforootd)! - Scaffolded auth pages now derive their embedding posture from how setup met the app (ADR 044). Fresh scaffolds keep the widgets' full-page chrome; a pre-existing Next or Nuxt app gets `variant="widget"` cards with `theme="auto"` in a layout-neutral wrapper, so the login no longer paints token-colored chrome underneath the host app's own header and theme. Nuxt setup also stops writing `app.vue`/`pages/index.vue` into pre-existing apps — the shell and homepage stay user-owned, mirroring Next. The chosen posture is recorded in the scaffold manifest and `doctor --fix` restores it; manifests without a record restore full-page. A new `dependency-version` doctor check warns (with the exact install command) when an exactly-pinned `@zitadel/*` dependency trails the CLI's own train, so a newer CLI's guidance can't silently reference SDK entry points the app's pinned SDK does not ship yet.

- [#688](https://github.com/zitadel/nextgen/pull/688) [`612c2e7`](https://github.com/zitadel/nextgen/commit/612c2e7e8343f6c12e6d7354374b3446c1b5c182) Thanks [@fforootd](https://github.com/fforootd)! - `setup` no longer reorders your `package.json`: the dependency splice preserves the file's key order, indentation, line endings, and trailing newline (only the touched dependency map is name-sorted, as package managers write it); the Angular `dev`-script merge behaves the same. Setup's file reporting is also cleaned up — `files_written` now lists deduplicated file paths only (directories and double-counted env merges are gone), and a new `data.files` carries one typed row per artifact (`{path, kind, action}`) so scripts can tell what setup created versus merged into.

- [#551](https://github.com/zitadel/nextgen/pull/551) [`2cf426e`](https://github.com/zitadel/nextgen/commit/2cf426e0bbe9d27059d748f16272bd1674408dc0) Thanks [@vitorbari](https://github.com/vitorbari)! - `zitadel setup` now asks "Who will sign in to your app?" and scaffolds the
  matching schema fields: `minimal` (email only), `consumer` (email, given and
  family name), or `business` (adds a `companyName` attribute). `minimal` is the
  default, so the no-flag scaffold now collects **email only** — a deliberate
  slim-down from today's output: given/family name move to `consumer`/`business`,
  and `dateOfBirth` is no longer scaffolded by any use case. The default schema
  and login-flow templates (embedded as the server-side fallback for projects
  created without the CLI) are slimmed to the same email-only baseline, so the
  no-CLI default and the `minimal` use case now agree; the per-field bodies for
  `givenName`/`familyName`/`companyName` move into the config field catalog the
  CLI composes from. This is a second axis alongside the sign-in
  preset ([#448](https://github.com/zitadel/nextgen/issues/448)): the use case owns
  the schema field set, the sign-in preset owns the flow, and the login flow's
  register step is derived from the chosen fields instead of a hard-coded list —
  so the two compose instead of multiplying into a bundle per pair. The
  question is asked before the sign-in preset; non-interactive and scripted
  runs use `--use-case` (defaults to `minimal`, never blocks); the choice is
  recorded in `zitadel.json` for guidance/status only, never behavior. `business`
  is a field set only for now — `companyName` is a plain user attribute with no
  org/team model behind it yet. Every (use case × sign-in preset) pair is
  hygiene-tested against the flow validator.
  The unused, divergent `buildUserSchema`/`fieldPreset` helpers are removed in
  favor of a single source of field defaults.

- [#603](https://github.com/zitadel/nextgen/pull/603) [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c) Thanks [@fforootd](https://github.com/fforootd)! - Flip `<zitadel-login>` to widget-first: the default `variant="widget"` is content-sized, transparent through every layer, injects no default font into the host document, and never steals focus on load — the embedding app owns the page. Dedicated login routes (hosted shell, scaffolded pages) opt into the previous full-page behavior with `variant="page"`. Split-family responsive chrome now keys off the widget's own width via container queries (baseline 2023 browsers), the hero design ships neutral placeholder copy instead of fabricated claims, and split tenants with only a `hero_url` keep a compact banner fallback on narrow widths.

- Updated dependencies [[`a964309`](https://github.com/zitadel/nextgen/commit/a9643097df1fbbf1ca339ed8b7271e4271616b0d), [`35d287f`](https://github.com/zitadel/nextgen/commit/35d287ff5bb092bcdee4861fd2ec268efbec6b2d), [`8dadbd8`](https://github.com/zitadel/nextgen/commit/8dadbd8cdeabc7c289c7bef8ccce3d779a43e7c4), [`7120ce3`](https://github.com/zitadel/nextgen/commit/7120ce328eb9c63bbc6ff0bad0465c7f1f49e602), [`04e77a7`](https://github.com/zitadel/nextgen/commit/04e77a712edac7f9b486a6014134ddfc7cb71190), [`ff66683`](https://github.com/zitadel/nextgen/commit/ff66683eeb0daa3a12e7d11fed01076ac8c2ba58), [`0142d94`](https://github.com/zitadel/nextgen/commit/0142d9406d0a641858d2731fcabe2561a57edf27), [`c704fea`](https://github.com/zitadel/nextgen/commit/c704fea9f7d5f9ac037190b9979f4a897d3cd770), [`2fdb22e`](https://github.com/zitadel/nextgen/commit/2fdb22e76f3ca512864321a729860668d2370b70), [`4fdaf16`](https://github.com/zitadel/nextgen/commit/4fdaf16c6d0ea354477665049b428f34b055ef8e), [`f7b2049`](https://github.com/zitadel/nextgen/commit/f7b2049eee601843e58dc96606690e6d49863fc4), [`b403dc4`](https://github.com/zitadel/nextgen/commit/b403dc48830d54c96f650a0e8584a13cd4abf6f3), [`7ea32f8`](https://github.com/zitadel/nextgen/commit/7ea32f82b582e37944535b537940f035bdda8cde), [`de02bfc`](https://github.com/zitadel/nextgen/commit/de02bfcce196d07aedd44388895c6e8bd98a87a5), [`2c63b47`](https://github.com/zitadel/nextgen/commit/2c63b47c025e1255683b0b8cd2c48a3e25f79b3a), [`2019602`](https://github.com/zitadel/nextgen/commit/20196023ec4ccd9cfe55c205537f85ddb487fe8f), [`6652e57`](https://github.com/zitadel/nextgen/commit/6652e57b6ede15d921de029fff6aea2a7315875d), [`1f66979`](https://github.com/zitadel/nextgen/commit/1f6697956ee81a5a28812905283ddb94f649250f), [`ca91e8f`](https://github.com/zitadel/nextgen/commit/ca91e8f0368a59f9b96df2f380ec708b3b678f6c), [`63490d7`](https://github.com/zitadel/nextgen/commit/63490d715f92a1a1726b8a6c12c6afe7de52c19c), [`f720dbb`](https://github.com/zitadel/nextgen/commit/f720dbb5b2a8ea974bad87263bd3e1e0fd377eca), [`b37f23b`](https://github.com/zitadel/nextgen/commit/b37f23bc68cce7ba2ed0f0c2aac081de73f1c70d), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`14aacb5`](https://github.com/zitadel/nextgen/commit/14aacb59c16a6a4c30ebf905e98c2d21acaa5ef2), [`def4e92`](https://github.com/zitadel/nextgen/commit/def4e92e92e54fbe8bb149c5eb9e72c0c2da1e9c), [`d2bca36`](https://github.com/zitadel/nextgen/commit/d2bca36bdaa09168363e8e581cc4f0ef5db7eeb8), [`e0b8d3d`](https://github.com/zitadel/nextgen/commit/e0b8d3d66356f80d658198edccca3d6d77077c29), [`97470b2`](https://github.com/zitadel/nextgen/commit/97470b2d51fdf815463336ffe7999f864e510f13), [`e58a4c1`](https://github.com/zitadel/nextgen/commit/e58a4c1161d11d519d04cb944ab2875270ddc8c2), [`c0336d4`](https://github.com/zitadel/nextgen/commit/c0336d4dfe539f62a9bbbad35095236d2ba5c2f1), [`1d32433`](https://github.com/zitadel/nextgen/commit/1d324331491e672473352f71c4e4cec59450a4cf), [`77ceae3`](https://github.com/zitadel/nextgen/commit/77ceae3368cd5c0bb3ad691d31544b0453782b17), [`39e5a20`](https://github.com/zitadel/nextgen/commit/39e5a20bce36555f0269febd04acf4e5c0acf9e3), [`d419841`](https://github.com/zitadel/nextgen/commit/d4198416f65fc5ac7182a5ccf9cb247bf07b4922), [`de68ead`](https://github.com/zitadel/nextgen/commit/de68ead4bf02de17069185c46a71d1d7a98b1345), [`8197eea`](https://github.com/zitadel/nextgen/commit/8197eea30f65ac668554cb2caced367f3627bc36), [`a87a614`](https://github.com/zitadel/nextgen/commit/a87a614433c19ead251de28d5ebd3435aff9dcba), [`4b984af`](https://github.com/zitadel/nextgen/commit/4b984afbbde622b6f86d90ff327f4b21f9526785), [`417a378`](https://github.com/zitadel/nextgen/commit/417a3786aaa1d77c041fe679ca1fcdafc8ef6ce8), [`734ed68`](https://github.com/zitadel/nextgen/commit/734ed68ef444c9b932f561fbda4feb371336d06d), [`40c8537`](https://github.com/zitadel/nextgen/commit/40c8537efc12203fce05855b9536500a4a78621a), [`0f94093`](https://github.com/zitadel/nextgen/commit/0f94093d6f1909ce314c9c45d95703cefff6efd4), [`418457f`](https://github.com/zitadel/nextgen/commit/418457f7407c712f3ff02b30df014fbf12e03d23), [`658ce78`](https://github.com/zitadel/nextgen/commit/658ce78926b96240bcae583fee2e042283991b30), [`4b984af`](https://github.com/zitadel/nextgen/commit/4b984afbbde622b6f86d90ff327f4b21f9526785), [`6394228`](https://github.com/zitadel/nextgen/commit/6394228f61426eed4bd28d0df781a98b42a9ac95), [`1395911`](https://github.com/zitadel/nextgen/commit/1395911519a40ceb4e06e8b68729376553d2768d), [`ff6fc16`](https://github.com/zitadel/nextgen/commit/ff6fc16df33a597ef68a6174f4ecd74a9cfcecca), [`fa907c2`](https://github.com/zitadel/nextgen/commit/fa907c2272b2b4d54974b0510240f6225b7fece6), [`b5b9b6e`](https://github.com/zitadel/nextgen/commit/b5b9b6eeaf3d09ccffc41812db4c339a1c1faf7b), [`034b966`](https://github.com/zitadel/nextgen/commit/034b9662fe3572a525fc0c2974512ec0cd906187), [`c39d501`](https://github.com/zitadel/nextgen/commit/c39d501ebb4ba36c8a6589985e9107a56fe6dce9), [`4f4a97e`](https://github.com/zitadel/nextgen/commit/4f4a97e568268ed3c9ba30dca97b3d31a2d2edb1), [`929d158`](https://github.com/zitadel/nextgen/commit/929d158371f9750410d255c631327ec042dfa9c0), [`ff0a47d`](https://github.com/zitadel/nextgen/commit/ff0a47d4cc676be93d563251468e43fad03e21b0), [`f61eeb0`](https://github.com/zitadel/nextgen/commit/f61eeb0705d9dc3f0bfc83c1fe365e34ac945a50), [`9cf915b`](https://github.com/zitadel/nextgen/commit/9cf915bb67579cdfbac4211df7634c59d38be738), [`d594f00`](https://github.com/zitadel/nextgen/commit/d594f00cd1b5acf8c002e9f034b3a7faca1d6555), [`1b80119`](https://github.com/zitadel/nextgen/commit/1b801198ab2a5355b6f6265a38799bb126764c39), [`929d158`](https://github.com/zitadel/nextgen/commit/929d158371f9750410d255c631327ec042dfa9c0), [`47bcb8f`](https://github.com/zitadel/nextgen/commit/47bcb8fa24473ad81bf56c9c890c7e0fd7f6b1f3), [`ef617c8`](https://github.com/zitadel/nextgen/commit/ef617c87f0cfbb9497afb385d3d573d2fa3d4fa2), [`ef617c8`](https://github.com/zitadel/nextgen/commit/ef617c87f0cfbb9497afb385d3d573d2fa3d4fa2), [`01361c3`](https://github.com/zitadel/nextgen/commit/01361c31d5cda5ab0e4d881c300da7567d22eb36), [`a40c7d1`](https://github.com/zitadel/nextgen/commit/a40c7d10f2a250ab044eb2de0967ec086c002e11), [`a40c7d1`](https://github.com/zitadel/nextgen/commit/a40c7d10f2a250ab044eb2de0967ec086c002e11), [`70ccb39`](https://github.com/zitadel/nextgen/commit/70ccb3921adcf2b7c58eccef894ddb0611fa59b8), [`0377731`](https://github.com/zitadel/nextgen/commit/0377731a788c42f99404fa73b5c2e5b710870da7), [`45ef2cc`](https://github.com/zitadel/nextgen/commit/45ef2ccd692cd592b01e8dad2bbbf95a67d9c8a0), [`85d9e67`](https://github.com/zitadel/nextgen/commit/85d9e6730bd749a685548e45fc3b1afe5a545dee), [`4c3a3ce`](https://github.com/zitadel/nextgen/commit/4c3a3ceccfbad8bebfb3c97fcf86de5dfa7d71e4), [`e313d92`](https://github.com/zitadel/nextgen/commit/e313d92ab8b289c1947273dbe1befc3551c6f8b3), [`3f86dcd`](https://github.com/zitadel/nextgen/commit/3f86dcdee48c5ed1a50529ccca93f97809549265), [`3f86dcd`](https://github.com/zitadel/nextgen/commit/3f86dcdee48c5ed1a50529ccca93f97809549265), [`09c753e`](https://github.com/zitadel/nextgen/commit/09c753eb59e0fa0cd70446a77202dc8207b1a1c1), [`fd31b20`](https://github.com/zitadel/nextgen/commit/fd31b20c79de2c1d14c42aa48fab6e856e848775), [`58696a0`](https://github.com/zitadel/nextgen/commit/58696a06cadcf118aaac866151bffed093016423), [`f2cec14`](https://github.com/zitadel/nextgen/commit/f2cec1417437c4f7d33dc4bd2281b802cfebe406), [`41a2de2`](https://github.com/zitadel/nextgen/commit/41a2de240cb446cd12b438a442a55e7b90287e80), [`286cf4a`](https://github.com/zitadel/nextgen/commit/286cf4a37746c6ac7ae70864e1106f18d5895991), [`2cf426e`](https://github.com/zitadel/nextgen/commit/2cf426e0bbe9d27059d748f16272bd1674408dc0), [`2975c4d`](https://github.com/zitadel/nextgen/commit/2975c4dabec68ac1a8569d6a34960de50dced1b8), [`5decdd7`](https://github.com/zitadel/nextgen/commit/5decdd7cfb05beca7994ed7202548dc4915e2a59), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c)]:
  - @zitadel/server@0.1.0-alpha.18
  - @zitadel/api@0.1.0-alpha.18
  - @zitadel/config@0.1.0-alpha.18

## 0.1.0-alpha.17

### Patch Changes

- [#544](https://github.com/zitadel/nextgen/pull/544) [`79d4179`](https://github.com/zitadel/nextgen/commit/79d417924518c9ea272136db1f46aaf237497999) Thanks [@fforootd](https://github.com/fforootd)! - Fixes from alpha.16 community feedback:
  - Custom schema fields now render a readable label. A property with no
    catalog entry (e.g. `department`, `dateOfBirth`) falls back to a
    humanised name ("Department", "Date of birth") on the form instead of
    leaking the raw `<step>.field.<name>` text key. A catalogued key still
    wins, so localised labels are unaffected.
  - The scaffolded `.zitadel/flows/README.md` no longer contains the
    "Presets" section twice.
  - The `warn/default-flow-swap` plan warning now leads with the impact in
    plain language: the new flow becomes the default for its purposes, and
    every page that does not explicitly set `flow-name` on
    `<zitadel-login>` will start rendering it — scope it via `audience`
    or pin `flow-name` to opt out.
  - The flip-table validation error (login/register entry step missing its
    `user_not_found`/`user_already_exists` transition) now explains who
    gets stuck where: someone without an account would be stuck at
    sign-in instead of being routed to registration, and vice versa. Plan,
    apply, and the server report the same wording.

- [#543](https://github.com/zitadel/nextgen/pull/543) [`a0b39a1`](https://github.com/zitadel/nextgen/commit/a0b39a119408a6fa02e8e1e45ebd5dd14b96c01b) Thanks [@fforootd](https://github.com/fforootd)! - `plan --json` and `apply --json` now enumerate what they touch: a
  `data.changes` array with one `{kind, action, file, id?, previous_id?}`
  row per resource (action ∈ create/update/revision/delete). Plan rows
  preview the pending sync; apply rows report what happened, carrying the
  resulting platform ids (created ids, newly published revision ids), so
  agents can verify an edit did what they intended without re-applying.
  `apply` also gains `next_actions`/`next_commands` ("changes are live" +
  a versioned `plan` follow-up), and `schemas list` emits `created_at` in
  snake_case like every other envelope field. Counters and
  `files_updated` (local write-backs only) are unchanged.

- [#546](https://github.com/zitadel/nextgen/pull/546) [`c7fffef`](https://github.com/zitadel/nextgen/commit/c7fffefe1ee966ba7d8e34a18bfffbdd1cef5b8a) Thanks [@fforootd](https://github.com/fforootd)! - The interactive `setup` wizard now detects a running local Zitadel server the
  same way `start` and `doctor` do — via the runtime metadata written by
  `zitadel start` plus a `/healthz` probe on the default port — and preselects
  it in the server choice. Previously it scanned localhost ports for an OIDC
  discovery document the server does not serve, so it always reported "No local
  OIDC servers found" even with a healthy server running.
- Updated dependencies [[`79d4179`](https://github.com/zitadel/nextgen/commit/79d417924518c9ea272136db1f46aaf237497999), [`363482e`](https://github.com/zitadel/nextgen/commit/363482e27c88ac96c9a2b48c880e5caa5a4dcf65)]:
  - @zitadel/config@0.1.0-alpha.17
  - @zitadel/server@0.1.0-alpha.17
  - @zitadel/api@0.1.0-alpha.17

## 0.1.0-alpha.16

### Patch Changes

- [#514](https://github.com/zitadel/nextgen/pull/514) [`1eec59e`](https://github.com/zitadel/nextgen/commit/1eec59ee924cc2b12df11f5541d6a2eef8caa6c2) Thanks [@fforootd](https://github.com/fforootd)! - Select a flow definition by name. `<zitadel-login>` gains a `flow-name`
  attribute (`flowName` prop on every framework wrapper) that sends
  `flow_definition_name` on flow start, so a project with several synced
  flows can run a specific one instead of the audience-resolved default.
  An unknown name or a purpose mismatch surfaces as a clear startup error
  naming the attribute. Audience selection itself is now honored and
  deterministic: hinted app beats hinted team beats the newest unscoped
  flow, and a flow scoped to an app/team no longer captures the project
  default. The flows README and plan/apply docs explain how to add and
  select a second flow.

  Because newest-unscoped-wins means a new flow can silently take over the
  default login, `plan` warns on any create of an active, unscoped flow in
  a project that already has flows (`warn/default-flow-swap`, a
  non-blocking `# warning:` line and a `--json` warnings entry) — scope
  the flow via `audience` or pin `flow-name` in the widget to opt out.
  The offline dialect gains the committed `auth-methods`/`auth-method`
  meta-schema copies that `user-schema.json` references, so editors
  resolve the full dialect without network access.

- [#515](https://github.com/zitadel/nextgen/pull/515) [`aeea830`](https://github.com/zitadel/nextgen/commit/aeea83071227816e2bf2d4ee6fb4597c70908459) Thanks [@fforootd](https://github.com/fforootd)! - Disabling passkey in the user schema (`x-auth-methods.passkey.enabled: false`)
  is now enforced for flows. A flow step declaring a `passkey` or
  `passkey_register` action against a schema that does not enable passkey fails
  validation at plan time (and on the server at apply time) with
  `step "…": action "…" offers passkey but "passkey" is not an enabled
authentication method` — the same treatment the `x-auth-methods#password`
  field already gets. Previously the schema toggle applied successfully but
  /login and /register kept offering and accepting passkeys.

  Definition time is the only enforcement point, matching every other flow
  rule: a flow pins its schema revision, and repinning re-validates, so a
  validated flow's verdict cannot change at runtime. Flows applied before this
  rule keep working as applied and surface the violation on their next
  plan/apply.

- [#497](https://github.com/zitadel/nextgen/pull/497) [`e9593cd`](https://github.com/zitadel/nextgen/commit/e9593cd4f74f5ebc010150a2ed8a3ae03b7d5d87) Thanks [@fforootd](https://github.com/fforootd)! - The passkey origin-allowlist rejection now names the allowed origins (e.g. `origin "http://127.0.0.1:3000" is not allowed for this project (allowed: http://localhost:3000)`), and `<zitadel-login>` surfaces the server's error message instead of a generic "returned 400". `@zitadel/api` exports the new `apiErrorMessage` helper for extracting the server error envelope from an `ApiError`.

- [#499](https://github.com/zitadel/nextgen/pull/499) [`1f2dcf6`](https://github.com/zitadel/nextgen/commit/1f2dcf647cc4d3b96275b4dbc17d0f5e2a060b9b) Thanks [@fforootd](https://github.com/fforootd)! - `plan` and `apply` now validate flow definitions against the same rules the
  server enforces — before any mutation. A flow missing an invariant (e.g. a
  login entry step without `user_not_found -> register` while `register` is a
  wired purpose) fails at plan time with the server's exact wording instead of
  half-applied after the schema already revised. Errors aggregate across flows
  (`--json` carries structured `details.issues`); product guidance surfaces as
  non-blocking `# warning:` lines in the plan. The validator ships as
  `@zitadel/config/validate`. Escape hatch: set `ZITADEL_SKIP_FLOW_VALIDATION`
  to skip the pre-flight if it ever disagrees with your server version.

- [#517](https://github.com/zitadel/nextgen/pull/517) [`8df6e7a`](https://github.com/zitadel/nextgen/commit/8df6e7a78bdb64c6d183728903904771038d8048) Thanks [@bastionstack](https://github.com/bastionstack)! - Remove the scaffold landing chooser ("Sign in, create an account, or open your profile") from every framework template. Fresh apps now redirect `/` to `/login`, setup next steps tell users to open `/login`, and Next.js auth pages no longer duplicate login/register links the widget already provides in-flow.

- [#502](https://github.com/zitadel/nextgen/pull/502) [`bdf2906`](https://github.com/zitadel/nextgen/commit/bdf29064ab783f1d14ea554f3512bf243e86d3b5) Thanks [@fforootd](https://github.com/fforootd)! - Scaffolded projects now explain their own next step. `zitadel setup` writes
  an `AGENTS.md` guidance section for AI agents and an "Authentication
  (Zitadel)" section into the app README (marker-fenced — existing content is
  never clobbered), copies the flow/schema dialect meta-schemas into
  `.zitadel/meta/`, and scaffolds flow files with
  `"$schema": "../meta/flow-definition.json"` so editors validate and
  autocomplete flow edits offline. The `$schema` pointer is local-only: sync
  ignores it and write-back preserves it. `ZitadelLogin` wrappers gain typed
  `locales`/`lang` props for labelling custom flow steps (see the new
  "Customize copy" docs page).

  `zitadel eject` removes what setup wrote: the marker-fenced guidance section
  is stripped from `README.md`/`AGENTS.md` (content outside the markers is
  untouched), and a file is deleted only when nothing but the scaffold-created
  header would remain — no stale golden path survives pointing at deleted
  `.zitadel/` files.

  Every SDK wrapper now forwards `locales`/`lang` to the widget (previously
  only React did; Solid/Qwik/Svelte accepted and discarded them, Vue/Angular
  did not expose them). The flow dialect meta-schema (`@zitadel/server`
  embeds it; `@zitadel/config` ships the committed copy) marks a transition's
  `action` as nullable, matching the OpenAPI contract — editors no longer
  flag `"action": null`.

- [#500](https://github.com/zitadel/nextgen/pull/500) [`69b6b6a`](https://github.com/zitadel/nextgen/commit/69b6b6a0fa934cbbd81deba46192b3b1346612a8) Thanks [@fforootd](https://github.com/fforootd)! - `zitadel setup` now asks "How should users sign in?" and scaffolds the
  matching schema+flow preset: `password-first` (today's default) or
  `passkey-first` (a one-tap passkey on the login entry step with an
  email → password fallback path, passkey-primary registration, and email
  kept required so the fallback always works). Non-interactive and scripted
  runs use `--preset`; the choice is recorded in `zitadel.json`. Presets are
  named bundles under `@zitadel/config` (the mechanism behind app-type
  selection, [#448](https://github.com/zitadel/nextgen/issues/448)) and are hygiene-tested: every bundle must pass the flow
  validator and resolve every text key in every builtin locale.

- [#524](https://github.com/zitadel/nextgen/pull/524) [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19) Thanks [@fforootd](https://github.com/fforootd)! - Setup failure guidance now reconstructs the full invocation: retry hints and
  `next_commands` carry `--preset`, `--renderer`, `--dev-port`, and
  `--non-interactive` alongside `--framework`, so following the printed command
  verbatim reproduces the requested scaffold instead of silently falling back to
  defaults. HTTP 404s map to the new `E_NOT_FOUND` error code with exit code 4
  (previously `E_VALIDATION`/exit 3 — update scripts that branch on it); a 404
  without the platform's error envelope also names the URL and asks whether the
  target is a Zitadel platform API. Passkey-first scaffolds add a note to
  AGENTS.md telling agents to verify the login loop via the email/password
  fallback or a CDP WebAuthn virtual authenticator, since automated browsers
  cannot complete passkey ceremonies.

- [#516](https://github.com/zitadel/nextgen/pull/516) [`85f5044`](https://github.com/zitadel/nextgen/commit/85f504491a10f0b41b99c123e91df1f41c2d5763) Thanks [@fforootd](https://github.com/fforootd)! - Setup and status guidance now tracks where you are in the journey. The
  `zitadel setup` terminal box ends on the verify mission (install, start,
  register → sign out → sign in) plus a single breadcrumb to `zitadel status`
  and the README's Zitadel section, instead of listing customize/publish steps
  before the first login. The `--json` envelope keeps the complete
  `next_actions`/`next_commands` for agents. `zitadel status` asks the platform
  whether the project has users yet: none → verify-login guidance, some → the
  customize (.zitadel/schemas/, .zitadel/flows/) and plan/apply publish steps;
  when the server is unreachable it keeps the lifecycle-only output.
  `next_commands` is staged in lockstep: before the first proven login it
  offers `plan` and withholds `apply`.

  The server implements `GET /users` (previously generated-but-unimplemented,
  returning 500): bearer-scoped to the token's project — the exact call shape
  of the status probe — returning attribute-hydrated users with a stable
  creation-ordered `offset`/`limit` window (spec defaults limit 20, max 100).
  The staged status therefore works against a real runtime, not only the
  api-mock.

- Updated dependencies [[`99395d1`](https://github.com/zitadel/nextgen/commit/99395d1ae038643bc664033281f4c9999e675975), [`9de949d`](https://github.com/zitadel/nextgen/commit/9de949d8e9376a63da5dccc23044cdf40264123f), [`e4d55d2`](https://github.com/zitadel/nextgen/commit/e4d55d22c64d28a19597718417af6447a66a5852), [`62a7982`](https://github.com/zitadel/nextgen/commit/62a79824e9574eaad1f478ef3b6d51badb4d1355), [`e4809a3`](https://github.com/zitadel/nextgen/commit/e4809a30d21ae9ca400e58d2ccbb7078c2d3efff), [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19), [`1eec59e`](https://github.com/zitadel/nextgen/commit/1eec59ee924cc2b12df11f5541d6a2eef8caa6c2), [`aeea830`](https://github.com/zitadel/nextgen/commit/aeea83071227816e2bf2d4ee6fb4597c70908459), [`e9593cd`](https://github.com/zitadel/nextgen/commit/e9593cd4f74f5ebc010150a2ed8a3ae03b7d5d87), [`1f2dcf6`](https://github.com/zitadel/nextgen/commit/1f2dcf647cc4d3b96275b4dbc17d0f5e2a060b9b), [`bdf2906`](https://github.com/zitadel/nextgen/commit/bdf29064ab783f1d14ea554f3512bf243e86d3b5), [`75b61e1`](https://github.com/zitadel/nextgen/commit/75b61e1f431bdd91f6e97dce4a87d51cd9d8a152), [`e73d55f`](https://github.com/zitadel/nextgen/commit/e73d55f57e86db53464ac112f8a362a3da327a19), [`69b6b6a`](https://github.com/zitadel/nextgen/commit/69b6b6a0fa934cbbd81deba46192b3b1346612a8), [`85f5044`](https://github.com/zitadel/nextgen/commit/85f504491a10f0b41b99c123e91df1f41c2d5763)]:
  - @zitadel/server@0.1.0-alpha.16
  - @zitadel/config@0.1.0-alpha.16
  - @zitadel/api@0.1.0-alpha.16

## 0.1.0-alpha.15

### Patch Changes

- [#485](https://github.com/zitadel/nextgen/pull/485) [`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e) Thanks [@fforootd](https://github.com/fforootd)! - `apply` now re-pins flows to a freshly published schema revision in the same
  run: the CLI rewrites `user_schema` in every local flow file pinned to the
  superseded revision (lockfile-style, announced by `plan` and reported in the
  output) and the flow update carries the new id — editing a schema and using
  the new field in a flow no longer fails validation or needs a second apply.
  Interrupted runs recover via a `previousId` marker in `.zitadel/state.json`.

- [#485](https://github.com/zitadel/nextgen/pull/485) [`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e) Thanks [@fforootd](https://github.com/fforootd)! - Make `plan` diffs trustworthy and keep local config in lockstep with live
  state. `@zitadel/config/normalize` is the shared canonical-form normalizer
  (drops the server's empty `audience` echo and spelled-out `x-*` meta-schema
  property defaults); the sync engine hashes and diffs in normalized form
  (with a legacy-hash fallback so existing state files don't read as edits),
  and setup/apply write the server's canonical body back to the local file —
  reported in human and `--json` output — so a one-field edit renders as a
  one-field diff and applying can no longer silently strip live settings.
  The api-mock now mirrors the server's unconditional `audience` echo.

- [#485](https://github.com/zitadel/nextgen/pull/485) [`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e) Thanks [@fforootd](https://github.com/fforootd)! - Surface the customize loop after setup: the "Zitadel is ready" next steps now
  point at the editable `.zitadel/schemas/` and `.zitadel/flows/` files and the
  `plan`/`apply` commands, and the scaffolded READMEs are restructured
  workflow-first (mental model → example → making changes → common changes).
- Updated dependencies [[`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e), [`f52841d`](https://github.com/zitadel/nextgen/commit/f52841df9c1d5da857c2ff48d50a894c66fbcb5b), [`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e), [`6e4a11a`](https://github.com/zitadel/nextgen/commit/6e4a11a7cd07587a51362d751fcc0320b00a4301), [`9e9ccb3`](https://github.com/zitadel/nextgen/commit/9e9ccb39997eda62a8eeb673fff4a46e9f2ddc0e)]:
  - @zitadel/config@0.1.0-alpha.15
  - @zitadel/server@0.1.0-alpha.15
  - @zitadel/api@0.1.0-alpha.15

## 0.1.0-alpha.14

### Minor Changes

- [#341](https://github.com/zitadel/nextgen/pull/341) [`605abe1`](https://github.com/zitadel/nextgen/commit/605abe1f04a011c05bd4be2179556052eae6c007) Thanks [@fforootd](https://github.com/fforootd)! - Scaffold editable schema and flow config from shared local defaults, add project default seeding control, and seed sync state so plan is idempotent immediately after setup.

- [#443](https://github.com/zitadel/nextgen/pull/443) [`ea193dc`](https://github.com/zitadel/nextgen/commit/ea193dc0fabdf3c49fa9c3e3bae4cf242001d630) Thanks [@bastionstack](https://github.com/bastionstack)! - Add a post-sign-in `<zitadel-session>` "signed in as" card: a dedicated element exposed through every SPA SDK and re-exported from sdk-next. CLI scaffolds now render it as the post-sign-in `/profile` page (with a Logout action) across all frameworks. Identity is read from `GET /sessions/me`, preferring `name` then `email` then `user_id`.

  `<zitadel-logout>` now sources its identity from the same `getMySession` operation instead of the `__nextgen_display` cookie, so both signed-in surfaces work against the real backend. Both components route their `getMySession`/`revokeMySession` calls through the shared `api-client` wrappers that enforce `credentials: "include"`.

### Patch Changes

- [#469](https://github.com/zitadel/nextgen/pull/469) [`f55a293`](https://github.com/zitadel/nextgen/commit/f55a2932610ba92315d7174704ca24b940d8d7a6) Thanks [@fforootd](https://github.com/fforootd)! - Route published CLI telemetry to the production Mixpanel project during npm publish.

- [#436](https://github.com/zitadel/nextgen/pull/436) [`13ef6b6`](https://github.com/zitadel/nextgen/commit/13ef6b6b59dde33358c72a93d81be4d0af9458ee) Thanks [@fforootd](https://github.com/fforootd)! - Map CLI telemetry events to Mixpanel's event country property so country appears correctly in analytics.

- [#474](https://github.com/zitadel/nextgen/pull/474) [`ec0a33c`](https://github.com/zitadel/nextgen/commit/ec0a33cfb1ace9e845d5aea6f60c46529fa06f7b) Thanks [@fforootd](https://github.com/fforootd)! - Verify public npm provenance after repository publication.

- Updated dependencies [[`eedc8fe`](https://github.com/zitadel/nextgen/commit/eedc8fe94a850fb2c7173c0b782bcae9d30817a1), [`ddc0c13`](https://github.com/zitadel/nextgen/commit/ddc0c1323ac7eac7332344931fe7c077857f70dc), [`54dcc87`](https://github.com/zitadel/nextgen/commit/54dcc87084dd2d2b8314d08221354683bae64c6b), [`605abe1`](https://github.com/zitadel/nextgen/commit/605abe1f04a011c05bd4be2179556052eae6c007)]:
  - @zitadel/server@0.1.0-alpha.14
  - @zitadel/api@0.1.0-alpha.14
  - @zitadel/config@0.1.0-alpha.14

## 0.1.0-alpha.13

### Patch Changes

- [#411](https://github.com/zitadel/nextgen/pull/411) [`720e526`](https://github.com/zitadel/nextgen/commit/720e526f0f29181b1ae5824dee18cf57b10bea3f) Thanks [@vitorbari](https://github.com/vitorbari)! - Drop the `x-password` user-property annotation. The flow engine sources the password challenge from the reserved `x-auth-methods#password` field name combined with `x-auth-methods.password.enabled` at the schema root (introduced in [#400](https://github.com/zitadel/nextgen/issues/400)); `x-password` is no longer read by any code path. Removed from the `user-property.json` meta-schema and the CLI's generated `password` preset; comments and docs updated to match.

- Updated dependencies [[`720e526`](https://github.com/zitadel/nextgen/commit/720e526f0f29181b1ae5824dee18cf57b10bea3f), [`b574f3a`](https://github.com/zitadel/nextgen/commit/b574f3a6e6122439fadd6f971b73a61b8554f293)]:
  - @zitadel/server@0.1.0-alpha.13
  - @zitadel/api@0.1.0-alpha.13

## 0.1.0-alpha.12

### Minor Changes

- [#392](https://github.com/zitadel/nextgen/pull/392) [`292bfc9`](https://github.com/zitadel/nextgen/commit/292bfc97006c85bc3926e345cae0e9021e715062) Thanks [@mridang](https://github.com/mridang)! - Add opt-out anonymous usage telemetry. Disable with `--no-telemetry`,
  `DO_NOT_TRACK=1`, or `ZITADEL_TELEMETRY=0`.

### Patch Changes

- [#337](https://github.com/zitadel/nextgen/pull/337) [`237c3c7`](https://github.com/zitadel/nextgen/commit/237c3c73a319e74c1411e3b04a1bb1a0e9d91051) Thanks [@bastionstack](https://github.com/bastionstack)! - Scaffolded app pages now enforce the dark surface the Zitadel widgets are designed for (`color-scheme: dark`, `#0f0f11`), instead of following the OS light/dark setting — across every framework template (`next`, `react`, `vue`, `angular`, `nuxt`, `solid`, `svelte`, `qwik`). This fixes the inconsistency where the `<zitadel-logout>` avatar (and other non-widget chrome, e.g. the `/profile` view) rendered on a white background while `<zitadel-login>` enforced its own dark surface.

  Removed misleading field hints from the login component locales (`en`, `de`, `it`): the password "include a symbol and number" hint (only `minLength` is enforced server-side) and the `YYYY-MM-DD` date-of-birth hint (native `<input type="date">` localizes its own format and submits ISO). A dynamic, validation-rule-driven hint is tracked in [#251](https://github.com/zitadel/nextgen/issues/251).

- [#372](https://github.com/zitadel/nextgen/pull/372) [`fb07553`](https://github.com/zitadel/nextgen/commit/fb075538cad22d9b9a67729e1fa02f394964e9e1) Thanks [@mridang](https://github.com/mridang)! - Set the now-required `kind` on the default flow's step actions: submit actions use `submit`, the register/login routing actions use `navigate`. Without it, the generated flow fails validation against the updated flow-definition schema.

- [#354](https://github.com/zitadel/nextgen/pull/354) [`4060d9d`](https://github.com/zitadel/nextgen/commit/4060d9da0a214b58913000173657ef75e8be0843) Thanks [@mridang](https://github.com/mridang)! - Align the CLI flow-definition sync update with the PUT contract: send the `{ flow_definition }` body envelope and the required `project_id` query parameter so updates to existing flow definitions are accepted by the generated server.

- Updated dependencies [[`a2f6526`](https://github.com/zitadel/nextgen/commit/a2f65266e00ee461e8e7fb1dee35e5add30b7199), [`f6279a0`](https://github.com/zitadel/nextgen/commit/f6279a0bac51447533a4a33eb33479b792558783), [`9b05b82`](https://github.com/zitadel/nextgen/commit/9b05b82c3e7546ad3c4ebd4a025a991da499abf8), [`2b2cfd5`](https://github.com/zitadel/nextgen/commit/2b2cfd58f63d564c96fdc582c07e874297a5229c), [`e5150f3`](https://github.com/zitadel/nextgen/commit/e5150f30dfc2b24230fa698bb99baeceb2841d00), [`5d18103`](https://github.com/zitadel/nextgen/commit/5d18103e677d31a5b9b7c93ea164bef53b3e6e96)]:
  - @zitadel/api@0.1.0-alpha.12
  - @zitadel/server@0.1.0-alpha.12

## 0.1.0-alpha.11

### Patch Changes

- [#310](https://github.com/zitadel/nextgen/pull/310) [`050f5d7`](https://github.com/zitadel/nextgen/commit/050f5d7a39a2a9160346276203e8da82db137478) Thanks [@mridang](https://github.com/mridang)! - CLI scaffolds now write the project service-key secret to `.env.local` as `ZITADEL_PROJECT_SECRET`, and the React/Vue/Angular dev proxies plus the Next.js and Nuxt server middlewares send it as the bearer on every proxied request instead of synthesising `sk_<project_id>` from the public project id. The secret stays server-side: `.env.local` is gitignored, Vite only exposes `VITE_`-prefixed vars to the client, Next.js auto-loads `.env.local` into `process.env` server-side, and the Nuxt module reads `process.env.ZITADEL_PROJECT_SECRET` in its `setup()` and pushes it into Nuxt's server-only `runtimeConfig.nextgen.projectSecret` (overridable at deploy time via `NUXT_NEXTGEN_PROJECT_SECRET`).

  Also drops the unused `onExchangeResponse` hook from `NextgenMiddlewareOptions` (no callers anywhere; alpha so no external usage to break).

- Updated dependencies []:
  - @zitadel/server@0.1.0-alpha.11
  - @zitadel/api@0.1.0-alpha.11

## 0.1.0-alpha.10

### Patch Changes

- [#328](https://github.com/zitadel/nextgen/pull/328) [`acb5b54`](https://github.com/zitadel/nextgen/commit/acb5b549386efcc5ede005871b145c1cd0f9ac5e) Thanks [@fforootd](https://github.com/fforootd)! - Improve fresh-app CLI recovery guidance and align agent automation hook docs with the rendered login controls.

- Updated dependencies []:
  - @zitadel/server@0.1.0-alpha.10
  - @zitadel/api@0.1.0-alpha.10

## 0.1.0-alpha.9

### Patch Changes

- [#325](https://github.com/zitadel/nextgen/pull/325) [`ae99992`](https://github.com/zitadel/nextgen/commit/ae999926df674eb7ca777e0273789b8f58f83a19) Thanks [@fforootd](https://github.com/fforootd)! - Report local port conflicts clearly, sweep managed local runtime orphans with `stop --all`, and explain non-empty setup targets.

- Updated dependencies [[`ae99992`](https://github.com/zitadel/nextgen/commit/ae999926df674eb7ca777e0273789b8f58f83a19)]:
  - @zitadel/server@0.1.0-alpha.9
  - @zitadel/api@0.1.0-alpha.9

## 0.1.0-alpha.8

### Patch Changes

- Updated dependencies [[`0547b8c`](https://github.com/zitadel/nextgen/commit/0547b8c397b1016e199fa16f0b208a7115720806)]:
  - @zitadel/server@0.1.0-alpha.8
  - @zitadel/api@0.1.0-alpha.8

## 0.1.0-alpha.7

### Patch Changes

- Updated dependencies [[`0bacdf2`](https://github.com/zitadel/nextgen/commit/0bacdf23226a1e90c37f09b3cac245e1cf917091)]:
  - @zitadel/server@0.1.0-alpha.7
  - @zitadel/api@0.1.0-alpha.7

## 0.1.0-alpha.6

### Patch Changes

- [#270](https://github.com/zitadel/nextgen/pull/270) [`30b4b41`](https://github.com/zitadel/nextgen/commit/30b4b411a9c99fc61d991f739636f93d7bee5b1d) Thanks [@vitorbari](https://github.com/vitorbari)! - Step `fields` and `actions` are now ordered `[{ name, ... }]` arrays on the wire (ADR 021). Templates iterate them in authorial order; the orchestrator builds `fields_by_name` / `actions_by_name` views for keyed lookups. The private `@zitadel/api-mock` workspace follows the same wire shape for tests. `gates` stays a name-keyed object for now.

- [#303](https://github.com/zitadel/nextgen/pull/303) [`69e41b2`](https://github.com/zitadel/nextgen/commit/69e41b24275a5337b04b977dd3582f3f5c5c1461) Thanks [@fforootd](https://github.com/fforootd)! - Improve local bootstrap guidance for Docker prerequisites, generated auth pages, and agent browser proof.

- Updated dependencies [[`2cf813e`](https://github.com/zitadel/nextgen/commit/2cf813e62d2d76346536911e3e4ccfe390fb3583)]:
  - @zitadel/server@0.1.0-alpha.6
  - @zitadel/api@0.1.0-alpha.6

## 0.1.0-alpha.5

### Minor Changes

- [#257](https://github.com/zitadel/nextgen/pull/257) [`6f8dd2d`](https://github.com/zitadel/nextgen/commit/6f8dd2d612b06d1ca546a7c16c6fb5c6430de2c1) Thanks [@mridang](https://github.com/mridang)! - Add `setup --framework react|vue|angular|nuxt` support to the CLI. Each framework scaffolds its auth entry/pages and wires `/__nextgen/*` calls to the backend with a `sk_<project_id>` bearer attached: React and Vue get a dev proxy magicast-merged into the Vite config (`vite.config.*`) that reads the project id from `ZITADEL_PROJECT_ID`; Angular gets a `proxy.conf.cjs` wired into `angular.json` that reads it from `zitadel.json`; and Nuxt registers the `@zitadel/sdk-nuxt` module in the Nuxt config (`nuxt.config.*`), which adds the proxy via server middleware. A `--dev-port` flag sets the scaffolded dev-server port.

- [#299](https://github.com/zitadel/nextgen/pull/299) [`f77ca44`](https://github.com/zitadel/nextgen/commit/f77ca44e85565976d26de0b6444b7fc5b1616e8c) Thanks [@fforootd](https://github.com/fforootd)! - Make the generated Next.js auth app easier for agents and developers to prove end-to-end registration, logout, and login in a visible browser.

### Patch Changes

- [#295](https://github.com/zitadel/nextgen/pull/295) [`f02718f`](https://github.com/zitadel/nextgen/commit/f02718f0499042569e13c1c67ae4135b6e943518) Thanks [@fforootd](https://github.com/fforootd)! - Allow fresh app scaffolding after `zitadel start` creates local runtime ignore files, and load Nuxt runtime config through the Nuxt virtual imports module.

- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.5

## 0.1.0-alpha.4

### Patch Changes

- [#279](https://github.com/zitadel/nextgen/pull/279) [`ce237ef`](https://github.com/zitadel/nextgen/commit/ce237ef355422c666769eef20df78bdc8ec0e0f9) Thanks [@fforootd](https://github.com/fforootd)! - Harden local setup guidance, Next 16 scaffolding, and login form automation.

- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.4

## 0.1.0-alpha.3

### Patch Changes

- [#272](https://github.com/zitadel/nextgen/pull/272) [`08b7ab4`](https://github.com/zitadel/nextgen/commit/08b7ab44f13e104545f17f6f94244eb825a4dcf5) Thanks [@fforootd](https://github.com/fforootd)! - Allow same-directory setup after starting the local Zitadel runtime.

- Updated dependencies []:
  - @zitadel/api@0.1.0-alpha.3

## 0.1.0-alpha.2

### Patch Changes

- [#265](https://github.com/zitadel/nextgen/pull/265) [`ceb74d5`](https://github.com/zitadel/nextgen/commit/ceb74d54c98fff07deb90c800a5aa08b2f46e30e) Thanks [@fforootd](https://github.com/fforootd)! - Derive alpha local runtime images from the installed CLI version, pin generated SDK dependencies to the same alpha train, and emit exact-version follow-up commands for reproducible tester reports.

- [#255](https://github.com/zitadel/nextgen/pull/255) [`ca53f61`](https://github.com/zitadel/nextgen/commit/ca53f61ae249f81fd301f71f33cd9be416271ad7) Thanks [@fforootd](https://github.com/fforootd)! - Make doctor local-runtime checks advisory for cloud setup, harden fresh Next.js scaffolding, auto-install setup dependencies, normalize public follow-up commands, and avoid assuming Next.js in local-runtime setup guidance.

- Updated dependencies [[`b0094f4`](https://github.com/zitadel/nextgen/commit/b0094f4255854c571664e746f70447c365c52af2)]:
  - @zitadel/api@0.1.0-alpha.2

## 0.1.0-alpha.1

### Minor Changes

- [#245](https://github.com/zitadel/nextgen/pull/245) [`85f90f2`](https://github.com/zitadel/nextgen/commit/85f90f29aa8976daa5267b42a3fed41b0c4bc57a) Thanks [@fforootd](https://github.com/fforootd)! - Add top-level `zitadel` commands for managing a Docker-backed local Zitadel runtime.

### Patch Changes

- [#228](https://github.com/zitadel/nextgen/pull/228) [`9e4c981`](https://github.com/zitadel/nextgen/commit/9e4c981fac960220643562a8c3c210b697269b48) Thanks [@fforootd](https://github.com/fforootd)! - Scaffold prerelease SDK dependencies on the same npm dist-tag as the CLI.

## 0.1.0-alpha.0

### Minor Changes

- [#158](https://github.com/zitadel/nextgen/pull/158) [`e86cf03`](https://github.com/zitadel/nextgen/commit/e86cf0392b93de1686cb829cf888a655139a60dc) Thanks [@mridang](https://github.com/mridang)! - Drop unused auth methods from the `zitadel setup` prompt and consolidate flow domain logic into `apps/cli/src/lib/flows/`. The setup prompt previously offered `passkey`, `password`, and `totp` as a multiselect, but `totp` is not a valid key under `x-auth-methods` per the OAS spec (only `password|passkey|magic_link|sso|otp` are allowed with `additionalProperties: false`), so any user schema written with `totp` selected failed validation. The Go flow engine only wires `password` and `identifier` challenges today; `passkey` has a defined JSON shape but no runtime handler yet.

  **Breaking change for non-interactive callers.** The `--auth-methods` flag (CSV) has been renamed to `--auth-method` (single value); allowed values are `passkey` (default) or `password`. Agents and scripts that previously passed `--auth-methods password` must update to `--auth-method password`.

  Internally, the flow_definition shape (Zod schema, types, build, read/write, text-key extraction) now lives behind a single `apps/cli/src/lib/flows/` module exported through one barrel. The sync layer remains shape-agnostic and treats flow payloads as opaque bytes. A follow-up PR will introduce `apps/cli/src/lib/user-schema/` mirroring the same layout.

- [#150](https://github.com/zitadel/nextgen/pull/150) [`5761ad2`](https://github.com/zitadel/nextgen/commit/5761ad2a2914d328203f5863b120e95300c60a22) Thanks [@mridang](https://github.com/mridang)! - Remove the pre-claim / claim lifecycle from the CLI and api-mock. The `zitadel claim` and `zitadel claim status` commands, the `ClaimClient` interface, the `InitClaim*` / `ClaimStatus*` schemas, the `claimed_at` / `team_id` fields on `.zitadel/secret`, the `E_CLAIM_REQUIRED` and `E_PLATFORM_HANDOFF` error codes, the production-claim gates in `apply` and `deploy connect`, and the api-mock's `claim/init` / `claim/status` handlers and `completeMockClaim()` export are all gone. The SDK's `resolveZitadelRuntime` production-issuer error message no longer references the removed `zitadel claim` command. `/projects/{id}/claim/init` and `/projects/{id}/claim/status` are not in the OpenAPI spec and have no backend; the surface only worked against the mock.

- [#157](https://github.com/zitadel/nextgen/pull/157) [`c2e8aa8`](https://github.com/zitadel/nextgen/commit/c2e8aa8a73c7c2a228adcf56b35256c4b7c8f9b3) Thanks [@mridang](https://github.com/mridang)! - `zitadel setup` now scaffolds a `middleware.ts` at the project root that wires up `nextgenMiddleware` from `@zitadel/sdk-next`. The middleware forwards `/__nextgen/*` same-origin to `NEXTGEN_ISSUER_URL` (the auth backend) and gates `/profile` behind a JWT check.

  The file uses the `middleware.ts` + `function middleware()` convention because Next 15 only recognises that form; Next 16 accepts it too (the `proxy.ts` rename is deprecated-but-backwards-compatible). Using the universal form means one template works on every supported Next major.

  Scaffolded pages now use `api-base="/__nextgen"` instead of pointing at the backend URL directly, so no CORS configuration is needed and the backend URL never reaches the browser bundle. `.env.local` no longer writes `NEXT_PUBLIC_ZITADEL_API_BASE`; it writes `NEXTGEN_ISSUER_URL` (the same value, server-side only). `doctor --fix` re-applies `middleware.ts` if missing.

- [#208](https://github.com/zitadel/nextgen/pull/208) [`e7ec7e9`](https://github.com/zitadel/nextgen/commit/e7ec7e9f2e9e9559ddc1b728a0c7a5e6fb0d08fb) Thanks [@mridang](https://github.com/mridang)! - `zitadel setup` no longer scaffolds or uploads the user schema and flow definition — the Zitadel server now provisions these defaults when a project is created. Setup no longer writes `.zitadel/schemas/user.json` or `.zitadel/flows/default.json`, runs no sync step at the end, and the `--no-apply` flag (which only gated that sync) has been removed. The sync engine and the hidden `apply`/`plan` commands remain in place for a future pull-based workflow.

  **Behavior change for non-interactive callers.** `zitadel setup --no-apply` is no longer a valid flag and will error; remove it from scripts and agents.

  Scaffolded Next.js login/register/profile pages now configure the SDK via `configureZitadel(...)` and pass the resulting project handle to the `<zitadel-login>` / `<zitadel-logout>` web components through the `project` prop, instead of the removed `api-base` / `project-id` attributes. To support an app that declares only `@zitadel/sdk-next` as a direct dependency, `@zitadel/sdk-next/client` now re-exports `configureZitadel` and `getApi`.

- [#209](https://github.com/zitadel/nextgen/pull/209) [`fdabcff`](https://github.com/zitadel/nextgen/commit/fdabcffb28a0058375d97f671152ebb3075f3703) Thanks [@bastionstack](https://github.com/bastionstack)! - Rename the public packages to the `@zitadel` scope and publish them to npm via changesets with GitHub OIDC trusted publishing. This is the first `@zitadel/*`-scoped release line, cut as an `alpha` prerelease.

### Patch Changes

- [#206](https://github.com/zitadel/nextgen/pull/206) [`3aa1d5f`](https://github.com/zitadel/nextgen/commit/3aa1d5f62af87fe4b6658dbed914bac515e3f0de) Thanks [@IAM-marco](https://github.com/IAM-marco)! - Document the default fresh-app credential journey and refine the component copy
  and password autocomplete behavior for registration flows.

- [#11](https://github.com/zitadel/nextgen/pull/11) [`98f9a6f`](https://github.com/zitadel/nextgen/commit/98f9a6f30c0419c6cb50eb53f2eea760380246d6) Thanks [@conblem](https://github.com/conblem)! - Adopt the CLI to the Nx lint and strict TypeScript CI checks.

- Updated dependencies [[`3aa1d5f`](https://github.com/zitadel/nextgen/commit/3aa1d5f62af87fe4b6658dbed914bac515e3f0de), [`fdabcff`](https://github.com/zitadel/nextgen/commit/fdabcffb28a0058375d97f671152ebb3075f3703)]:
  - @zitadel/api@0.1.0-alpha.0
