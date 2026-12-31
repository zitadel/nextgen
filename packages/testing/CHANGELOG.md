# @zitadel/testing

## 0.12.0

### Minor Changes

- [#4251](https://github.com/zitadel/nextgen/pull/4251) [`9da0fe6`](https://github.com/zitadel/nextgen/commit/9da0fe6f608e7bb9fa56e5d4f0e8fcad6c50a4d8) - `zitadel check` (preview) can check a login your app draws itself. Name the app under `"app"` in `.zitadel/checks.json`, and the checks start it, walk its own sign-in and sign-up pages in Chromium, and explain what kept somebody out. It takes `playwright` in the project. See [Check a login your app draws](https://preview.zitadel.com/docs/guides/check-login-changes#check-a-login-your-app-draws). `runChecks()` of `@zitadel/testing/checks` does the same.

- [#4251](https://github.com/zitadel/nextgen/pull/4251) [`9da0fe6`](https://github.com/zitadel/nextgen/commit/9da0fe6f608e7bb9fa56e5d4f0e8fcad6c50a4d8) - `zitadel check` (preview) checks a project that stores no login flow. It makes the sign-in calls your app's server makes, `createSignIn`, `verifySignIn` and `createSignUp`, as each of the people your settings have to let in, and names the setting that keeps somebody out. `data.login` is `calls` then. To have your app's own pages checked too, name the app under `"app"` in `.zitadel/checks.json`. `runChecks()` and `listChecks()` of `@zitadel/testing/checks` do the same, and take `login: "flow"` or `login: "calls"` to pick one. See [Check a login change](https://preview.zitadel.com/docs/guides/check-login-changes).

- [#4251](https://github.com/zitadel/nextgen/pull/4251) [`9da0fe6`](https://github.com/zitadel/nextgen/commit/9da0fe6f608e7bb9fa56e5d4f0e8fcad6c50a4d8) - `zitadel check` (preview) checks a change to `.zitadel/` before you deploy it: it signs people up and signs them in on a throwaway local server, returning users included, and explains each failure with a suggested fix. See [Check a login change](https://preview.zitadel.com/docs/guides/check-login-changes). `zitadel check --list` prints every check a run would make and what each one asserts, from the files alone, without running any. `@zitadel/testing/checks` runs the same checks from a test, and lists them with `listChecks()`.

### Patch Changes

- [#4080](https://github.com/zitadel/nextgen/pull/4080) [`f64a04c`](https://github.com/zitadel/nextgen/commit/f64a04c4385eb527d12e45aea786a40708d9a426) - The docs, the READMEs and the `zitadel-cli` skill name every operation by the path the server serves since the project moved into the path: `/projects/{project_id}/…` for a project's operations and `/platform/…` for the platform's own, such as personal access tokens. The quickstart's and the API reference's `curl` examples, the personal access token guide and the SDK proxy page called paths that now answer `404`.
  
  `zitadel api --help` shows a path that exists (`/projects/proj_…/users/user_…/teams`) and says a path names its project. A `404` with `req.not_found` from `@zitadel/api` now says the client and the server are likely different versions, in either direction: an app on an SDK released before this change calls paths the server has moved.
- Updated dependencies [[`c54f478`](https://github.com/zitadel/nextgen/commit/c54f478d5461fc7788ad07acef745f64b7cbc8c8), [`afca56a`](https://github.com/zitadel/nextgen/commit/afca56a49b3f7f30925bb518091bf1888d69e3c5), [`e36e817`](https://github.com/zitadel/nextgen/commit/e36e817581ce49b6bcb7d9ab6ff13554a15267e7), [`4d6a8d3`](https://github.com/zitadel/nextgen/commit/4d6a8d3ba588d743bc8b6d049fa836ea15f5c62e), [`3436717`](https://github.com/zitadel/nextgen/commit/34367179e4b3ed64da9959ef485e9ea8f544bd19), [`bb668c6`](https://github.com/zitadel/nextgen/commit/bb668c6e147a2267d01557012565cdb0905a8755), [`336688f`](https://github.com/zitadel/nextgen/commit/336688f0f678a88907aac93cb510625744ed5042), [`899dba6`](https://github.com/zitadel/nextgen/commit/899dba6165dc89c44914dd6aa1d2c6bd5c407e62), [`9da0fe6`](https://github.com/zitadel/nextgen/commit/9da0fe6f608e7bb9fa56e5d4f0e8fcad6c50a4d8), [`49f2805`](https://github.com/zitadel/nextgen/commit/49f28051866f1bd09659ac91077d0fa687ad23da), [`9da0fe6`](https://github.com/zitadel/nextgen/commit/9da0fe6f608e7bb9fa56e5d4f0e8fcad6c50a4d8), [`9da0fe6`](https://github.com/zitadel/nextgen/commit/9da0fe6f608e7bb9fa56e5d4f0e8fcad6c50a4d8), [`577f049`](https://github.com/zitadel/nextgen/commit/577f049b80ef62fd42797cfce3c144ea9a267217), [`b9ac9c2`](https://github.com/zitadel/nextgen/commit/b9ac9c24416b7eb5d553709099693ec4ffd9d05c), [`ee2b11b`](https://github.com/zitadel/nextgen/commit/ee2b11bac28e5f50f4d2900f6f2b4f96aedf3acd), [`94c8dae`](https://github.com/zitadel/nextgen/commit/94c8dae07baf4072540799942b6ccab278c8f3ed), [`df685c5`](https://github.com/zitadel/nextgen/commit/df685c59fc5b5bdb88987c313396021fcf6a2b21), [`fae3559`](https://github.com/zitadel/nextgen/commit/fae3559242eb57540b0bf31dc1fb1f8c181f5436), [`83fd848`](https://github.com/zitadel/nextgen/commit/83fd8483451df190c04d3846620878d5292e1245), [`0846062`](https://github.com/zitadel/nextgen/commit/0846062e7a930bab4861eaa8c5ca75bd22b30521), [`f54bf36`](https://github.com/zitadel/nextgen/commit/f54bf36850d5c521fa9c808d470dded5a35ea08d), [`e7208a1`](https://github.com/zitadel/nextgen/commit/e7208a102924a95579a6c84138997c9e337cce24), [`765d0be`](https://github.com/zitadel/nextgen/commit/765d0be2258bac8f4209d1fb42f65560dfe5cf35), [`3317a4f`](https://github.com/zitadel/nextgen/commit/3317a4fe07da46df6504fbdcdd5771766c8f678d), [`d5c5fd4`](https://github.com/zitadel/nextgen/commit/d5c5fd477c3474a87fe6399ecaae0d1fb457c4fc), [`5d495eb`](https://github.com/zitadel/nextgen/commit/5d495eb78feb464cf8f88844bf40b64ac9d86cd7), [`577db54`](https://github.com/zitadel/nextgen/commit/577db54d7385b3ee6c31265b852a78c91753f815), [`fae3559`](https://github.com/zitadel/nextgen/commit/fae3559242eb57540b0bf31dc1fb1f8c181f5436), [`71ae919`](https://github.com/zitadel/nextgen/commit/71ae9191be9955dc02f50f00ef10ac0bd6c5f7d5), [`ee34c99`](https://github.com/zitadel/nextgen/commit/ee34c991de9621aa6e237ad91136ff1ce88c08ef), [`d9218f2`](https://github.com/zitadel/nextgen/commit/d9218f2d0ecd7ac7f79d4157a53e22d803864ca7), [`93a9e60`](https://github.com/zitadel/nextgen/commit/93a9e606cfc33d264a8aa1a67d4df628f040cae3), [`5827104`](https://github.com/zitadel/nextgen/commit/5827104f907d2b4b46dfb0940507b820a3da7744), [`100800e`](https://github.com/zitadel/nextgen/commit/100800e02e7d9021dff1376f8a79a8cf196b82cc), [`e780be6`](https://github.com/zitadel/nextgen/commit/e780be6dcd24c6b00463c024a64918dc0fe55e84), [`8963496`](https://github.com/zitadel/nextgen/commit/8963496998cc826c45d6f4100eca04f5c794ea2e), [`f64a04c`](https://github.com/zitadel/nextgen/commit/f64a04c4385eb527d12e45aea786a40708d9a426), [`01ddde7`](https://github.com/zitadel/nextgen/commit/01ddde7448154bbbb596dd01c9d8402d32f18d12), [`df0ca02`](https://github.com/zitadel/nextgen/commit/df0ca02bde1e3566a1b194742592fc55e93b4317), [`0a2b045`](https://github.com/zitadel/nextgen/commit/0a2b045bf807f04e46183acbe248d3b7367a88a0), [`687c2ff`](https://github.com/zitadel/nextgen/commit/687c2ff5fbf95be74fa5a53dc452891a9b59c783), [`5c0775b`](https://github.com/zitadel/nextgen/commit/5c0775bbeb813323d2f397e6b098eded1c1e0a27), [`2a41d17`](https://github.com/zitadel/nextgen/commit/2a41d1779104d93e411901ff957f06762bab99ca), [`e8d1e0b`](https://github.com/zitadel/nextgen/commit/e8d1e0b02758f92b0b5256b0859311484de430f8), [`e7a6f9f`](https://github.com/zitadel/nextgen/commit/e7a6f9f9b7fe9e3421806e28bcfafec65c8a9d81), [`8338315`](https://github.com/zitadel/nextgen/commit/8338315944fd44ed6ec43e5f88179186485565a4), [`70994db`](https://github.com/zitadel/nextgen/commit/70994dbeedfb8d7088abb8e557c32ddae89a7a67), [`f4979c3`](https://github.com/zitadel/nextgen/commit/f4979c35cfa38082b2359e91c20aa4134904553b), [`0a3db24`](https://github.com/zitadel/nextgen/commit/0a3db245cd69e417992c9f6a88fe7de79380932a), [`7ab6a51`](https://github.com/zitadel/nextgen/commit/7ab6a516e965a41b53e8c9bda45c82bc9330f3c9), [`d1e37fa`](https://github.com/zitadel/nextgen/commit/d1e37fa15fe46fa295a186a37475d3d65f4d7e63), [`4a8e2b8`](https://github.com/zitadel/nextgen/commit/4a8e2b880cab487a5cce5902029ef3b55eabfb65), [`687c2ff`](https://github.com/zitadel/nextgen/commit/687c2ff5fbf95be74fa5a53dc452891a9b59c783), [`0b9ffc5`](https://github.com/zitadel/nextgen/commit/0b9ffc5afffb3673ea771a87fd7e662bcd1134b6), [`5bada8f`](https://github.com/zitadel/nextgen/commit/5bada8fe9886bc4a70e6bd49f9c0380b2439c137), [`bc66e4d`](https://github.com/zitadel/nextgen/commit/bc66e4d81d6db23845516a3986475e429301890c), [`aa5bbd9`](https://github.com/zitadel/nextgen/commit/aa5bbd9119fe58d3d05168fe4f3cdbe8252dc447), [`4efcc3c`](https://github.com/zitadel/nextgen/commit/4efcc3cbde7084354b49175ed676bcb7f2312e3d), [`ff6bc2c`](https://github.com/zitadel/nextgen/commit/ff6bc2ca039753480755b50ea19edfd2af0ebd68), [`70994db`](https://github.com/zitadel/nextgen/commit/70994dbeedfb8d7088abb8e557c32ddae89a7a67), [`7ed0d5f`](https://github.com/zitadel/nextgen/commit/7ed0d5f5c1d6762c34814a049a486afa08eddb06), [`03b40ae`](https://github.com/zitadel/nextgen/commit/03b40ae22d783d15f26a149eefa471472bbed675), [`b00aa26`](https://github.com/zitadel/nextgen/commit/b00aa26907494ce0a61df3f13f52fc353703ff67), [`738293d`](https://github.com/zitadel/nextgen/commit/738293d1db20e634b8355edff4a7416fe8049b21), [`04817e8`](https://github.com/zitadel/nextgen/commit/04817e8b96c4c87eb4042205f863e2c58954a5f3), [`e47c2cc`](https://github.com/zitadel/nextgen/commit/e47c2cc117ff814875b9091d0ade1d53bd3b24be)]:
  - @zitadel/api@0.12.0
  - @zitadel/cli@0.12.0
  - @zitadel/config@0.12.0

## 0.11.0

### Patch Changes

- [#3568](https://github.com/zitadel/nextgen/pull/3568) [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff) - Each login flow keeps its state in a cookie of its own, `_zflow_{flow_id}`, in place of the one `_zflow` per host, so two sign-ins in one browser no longer end each other. A response whose flow `id` changed, after a pivot or a pop, moves the cookie to the new `id` and deletes the old one. A browser keeps the cookies of at most three flows: `POST /flows` deletes the oldest flow cookies the request carried beyond that, which ends those flows. `GET /flows/{flow_id}` and `POST /flows/{flow_id}/submit` no longer declare a `_zflow` cookie parameter, so the generated clients lose it: a client that is not a browser sends back the `_zflow_{flow_id}` cookie the last response set. Without it, `GET /flows/{flow_id}` answers `404` with `flow.not_found` and a submit answers `401` with `flow.cookie_invalid`. The operations name the cookie in a new spec extension, `x-zitadel-cookie`, which the `operations` export of `@zitadel/api` carries as `cookie`, and from which the CLI still refuses to call them. `<zitadel-login>` starts a new flow when the one in the URL answers `404` or `410`, and `@zitadel/testing`'s `seedSession` carries the per-flow cookie.
- Updated dependencies [[`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`9b03d39`](https://github.com/zitadel/nextgen/commit/9b03d391f890352856f212c58372a208a7348c83), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`93f4381`](https://github.com/zitadel/nextgen/commit/93f43817c7ee734915b93a67a66aef0c87c2a488), [`52189e1`](https://github.com/zitadel/nextgen/commit/52189e147890145381a5301b770054e484dc146c), [`66b8350`](https://github.com/zitadel/nextgen/commit/66b8350ff746d795c90c858ada71ed51a0b30487), [`0de6b56`](https://github.com/zitadel/nextgen/commit/0de6b56555bc38a7333dd6094a978db4ba3102c8), [`eaced99`](https://github.com/zitadel/nextgen/commit/eaced99a1edbadd9fb2d7b912a726bd6cc230f47), [`def6ebd`](https://github.com/zitadel/nextgen/commit/def6ebde91e5fe1a246c03b944369b02a69a3edc), [`45a5697`](https://github.com/zitadel/nextgen/commit/45a569764f6a84af6d8579f088e5187c9e7bd10e), [`0d2f2c6`](https://github.com/zitadel/nextgen/commit/0d2f2c6b21a768c2694f66ed27ec1658b864d737), [`c7a1464`](https://github.com/zitadel/nextgen/commit/c7a14645bda95407cde681a05495dd6f06b66c46), [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`c2ccc73`](https://github.com/zitadel/nextgen/commit/c2ccc73c95609a796c5258f08fb53eba7fa1afff), [`019709f`](https://github.com/zitadel/nextgen/commit/019709fd90e1cfe8d51ebde3573985c8c57afa27), [`52469a2`](https://github.com/zitadel/nextgen/commit/52469a2bb2fa6c2e86972df6bc321e99c6b52b49), [`8282f3e`](https://github.com/zitadel/nextgen/commit/8282f3ed6a213beb5ddc2194fe3b81fc6ab61a0a), [`b47562a`](https://github.com/zitadel/nextgen/commit/b47562a5113a79f59b432a40163a9c9d46553765), [`2f905c6`](https://github.com/zitadel/nextgen/commit/2f905c672b21e6750f42678628fe46de54424f77), [`37e512b`](https://github.com/zitadel/nextgen/commit/37e512b7fd5756fedd031a6be316663814b2cade), [`98496e9`](https://github.com/zitadel/nextgen/commit/98496e9b0b5f90a10ef0319ccbb3e0dbee728805), [`b53ae42`](https://github.com/zitadel/nextgen/commit/b53ae42692160c55de0206b39dfe3f4dde4242de), [`5cafab4`](https://github.com/zitadel/nextgen/commit/5cafab47d8728667f9e3077d16bf133a0022f802), [`c9b724e`](https://github.com/zitadel/nextgen/commit/c9b724ef7756584c492207d1706e401cf5eac0ab), [`a969077`](https://github.com/zitadel/nextgen/commit/a969077fb9a5551c32f14e2fb028d422717604ec), [`348f144`](https://github.com/zitadel/nextgen/commit/348f1445634d18785ee025ee801fc326dcd8aece), [`ef1f566`](https://github.com/zitadel/nextgen/commit/ef1f566e081e699e4b5d3318796c3d5cf0fa3394), [`589027c`](https://github.com/zitadel/nextgen/commit/589027c170cdc277b18a9f9acb72d6176570b4a1), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`120f4fa`](https://github.com/zitadel/nextgen/commit/120f4fa45c128e5150abb5c30df1a1a2cceb08a3), [`dbc1f76`](https://github.com/zitadel/nextgen/commit/dbc1f76a845ca77d9918cbd5dd8906e7516bd80b), [`3030506`](https://github.com/zitadel/nextgen/commit/3030506615dc0b0e8e98c0ba1b49284cbb817fc1), [`049483a`](https://github.com/zitadel/nextgen/commit/049483ad5ca1f3a658e9775e12af7ae856cfe660), [`633442e`](https://github.com/zitadel/nextgen/commit/633442e194edfc5dfe3bdf67b16aa2bdbd85c4fc)]:
  - @zitadel/api@0.11.0
  - @zitadel/cli@0.11.0
  - @zitadel/config@0.11.0

## 0.10.0

### Minor Changes

- [#3392](https://github.com/zitadel/nextgen/pull/3392) [`e96a106`](https://github.com/zitadel/nextgen/commit/e96a1064af04ce779f288a806ede9aca19937c3b) - Every `@zitadel/api` request now takes its settings from one immutable `ZitadelClient`, so two clients on a page, such as an app's own and the sign-in widget's, can no longer leak a timeout, abort signal or token into each other's requests.
  
  **Breaking:** every generated operation takes its client as the first argument (`getProject(client, projectId)`), and calling one without it does not compile. `createZitadelClient(options)` is replaced by `createZitadelApi(new ZitadelClient({ baseUrl, token }))`, which binds every operation to one client. `pagedFunctions[name].withToken` takes and returns the generated function's full arguments, its client first. `getApi(project)` still binds every operation to the project's client, and `getClient(project)` returns that client. `setProxyPath`, `getProxyPath`, `getApiBaseUrl`, `setRequestPolicy`, `createApi` and the `@zitadel/api/runtime/auth` entry (`setApiAuthToken`, `setApiCsrfToken`, `setApiCsrfRejectionHandler` and their getters) are removed, and so is `CSRF_HEADER` from `@zitadel/api/runtime/fetch`: the client knows nothing of CSRF, and an app that needs the header passes its own `fetch` to the client. A client's `onRequest` runs before every request with a `ZitadelRequest` (the operation's name, URL and request), and stops the request by throwing. The generated `get…Url` builders are no longer exported; call the operation, which builds its own URL. `getApi(project)`, in `@zitadel/api/config` and re-exported by `@zitadel/sdk-core`, therefore no longer carries them, and it gains a `client` property holding the `ZitadelClient` every operation runs against. In `@zitadel/testing`, `ConnectedZitadel.api` and the seeding helpers take the bound `ZitadelApi` type, which `@zitadel/api/client` no longer calls `ZitadelClient`.

### Patch Changes

- Updated dependencies [[`e96a106`](https://github.com/zitadel/nextgen/commit/e96a1064af04ce779f288a806ede9aca19937c3b), [`b07fbe5`](https://github.com/zitadel/nextgen/commit/b07fbe54c36479ff585006c4ff512bcd5983861d), [`53b5bc6`](https://github.com/zitadel/nextgen/commit/53b5bc6000b45984906002bdc2a77934e915d840), [`2383162`](https://github.com/zitadel/nextgen/commit/2383162fef0f009e47b2fd59849b76a700d2617c), [`229660e`](https://github.com/zitadel/nextgen/commit/229660e3c0865c97e5eee46eb2fd7af624dc5844), [`53b5bc6`](https://github.com/zitadel/nextgen/commit/53b5bc6000b45984906002bdc2a77934e915d840), [`074a400`](https://github.com/zitadel/nextgen/commit/074a400c74c8929a5b3359fab0fb827c7ed2a8b6), [`c7da794`](https://github.com/zitadel/nextgen/commit/c7da79472009113cfdfe0de49cd51cbcdf71834e), [`1bae790`](https://github.com/zitadel/nextgen/commit/1bae7903716aa288e1985239190d870753a5b2e8), [`9765b76`](https://github.com/zitadel/nextgen/commit/9765b76066bc46b9100bf87671d7e427a47f4d50), [`7c699e1`](https://github.com/zitadel/nextgen/commit/7c699e18cef5a6806a2aea0b690573bcace19d89), [`938e678`](https://github.com/zitadel/nextgen/commit/938e6787b788e8a61dae7b88ffde01f6e7a57cc1), [`bb0bb9a`](https://github.com/zitadel/nextgen/commit/bb0bb9a14729e7026d476f9564560c54ab0ca742), [`ac5e295`](https://github.com/zitadel/nextgen/commit/ac5e2955e230bc45339b3d8293f43ad6832ef1eb), [`8328cfa`](https://github.com/zitadel/nextgen/commit/8328cfa0bab9b539bad5371575051b91bf6ab2c7), [`5b51643`](https://github.com/zitadel/nextgen/commit/5b51643162a614f5cde798bd7a138f607624f78f)]:
  - @zitadel/api@0.10.0
  - @zitadel/cli@0.10.0
  - @zitadel/config@0.10.0

## 0.9.0

### Patch Changes

- Updated dependencies [[`e15e31c`](https://github.com/zitadel/nextgen/commit/e15e31cb1c830242249d72dbe3671d2877d89a48)]:
  - @zitadel/cli@0.9.0
  - @zitadel/api@0.9.0
  - @zitadel/config@0.9.0

## 0.8.0

### Patch Changes

- [#3211](https://github.com/zitadel/nextgen/pull/3211) [`627149b`](https://github.com/zitadel/nextgen/commit/627149bdb38849b89e05c9952592ca5f4bc9b09f) - `bootLocalServer` retries on a fresh port, up to five times, when another process takes the port it picked before the server binds it, so booting many servers at once no longer fails with `E_PORT_IN_USE`. A port passed explicitly is still taken as asked or refused.
- Updated dependencies [[`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`8adf043`](https://github.com/zitadel/nextgen/commit/8adf04326b745d92f37b8de7c0dd07630525a4d5), [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`0d82cf5`](https://github.com/zitadel/nextgen/commit/0d82cf5f8cde4697b8a53e6d456eb34a6533e605), [`8884826`](https://github.com/zitadel/nextgen/commit/888482697cb5539700206d9c037a25d2be7a6a3c), [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`7f682da`](https://github.com/zitadel/nextgen/commit/7f682da73d3f38f8fd5f9268b7fafe3e6d13abdb), [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`ac397d4`](https://github.com/zitadel/nextgen/commit/ac397d4e1c059b0f77bda6b9edc79a73e05cdffc), [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`5901843`](https://github.com/zitadel/nextgen/commit/590184327aaa72270f71d0096b8d525ed6f1b77c), [`f3c80dc`](https://github.com/zitadel/nextgen/commit/f3c80dca6f51507ddcb9dcd884231ce8c2ff811d), [`224b845`](https://github.com/zitadel/nextgen/commit/224b8451c3ebd7ffa9c37eccf25e0d47cb9453d8), [`a242dac`](https://github.com/zitadel/nextgen/commit/a242dacc9badeac3a451b89d2c6ef1e81031ccbf), [`2cd806d`](https://github.com/zitadel/nextgen/commit/2cd806d52f52252ab9de9b4736a1259eed33fb4a), [`179776f`](https://github.com/zitadel/nextgen/commit/179776fcc6efff5b5b7d128f726e6a372fd03b26), [`727e952`](https://github.com/zitadel/nextgen/commit/727e952a78b789189552b2cb77a683711790737c), [`51050fc`](https://github.com/zitadel/nextgen/commit/51050fc1b8d164c0a532db5ced883c887780326d), [`44bd34c`](https://github.com/zitadel/nextgen/commit/44bd34c0a460b658974566bc771af0ae15d041a1), [`055c0d5`](https://github.com/zitadel/nextgen/commit/055c0d5d1222ab7294dad865d3c5a3e273bc9c74), [`caf1506`](https://github.com/zitadel/nextgen/commit/caf1506f461ffa52996f3811e4aeb3bf25778afe), [`ac397d4`](https://github.com/zitadel/nextgen/commit/ac397d4e1c059b0f77bda6b9edc79a73e05cdffc), [`1ed5058`](https://github.com/zitadel/nextgen/commit/1ed50580301384f552a1ffdd7083f422883667c5)]:
  - @zitadel/cli@0.8.0
  - @zitadel/config@0.8.0
  - @zitadel/api@0.8.0

## 0.7.0

### Minor Changes

- [#3107](https://github.com/zitadel/nextgen/pull/3107) [`adf0112`](https://github.com/zitadel/nextgen/commit/adf0112b58fab5c5fb6eba233680a74f9a566d32) - The flow operations now live under `/flows`, plural as every other collection:
  `POST /flows`, `GET /flows/{flow_id}` and `POST /flows/{flow_id}/submit`
  ([API reference](https://preview.zitadel.com/docs/reference/api/flows)).
  `/flow` keeps answering until 1.0.0, with a `Deprecation` header and a `Link`
  to that page.
  
  **Breaking:** `@zitadel/api`, the Go client, `<zitadel-login>`, the SDKs, the
  CLI and `@zitadel/testing` of this version call `/flows`, which an earlier
  server answers with `404`: upgrade a self-hosted server before the apps that
  use them. If you call the HTTP API yourself, change `/flow` to `/flows` in the
  three paths; nothing else in a request or a response changes. From 1.0.0 the
  old paths answer `404` with `req.not_found`.

- [#3082](https://github.com/zitadel/nextgen/pull/3082) [`a958163`](https://github.com/zitadel/nextgen/commit/a958163f9b7939bed707bc6f211f3a2468ce99ca) - Add `viteAppEnv`, the env template for a React, Vue, Solid, Svelte or Qwik app `zitadel setup` wired, from `@zitadel/testing` and `@zitadel/testing/playwright`: https://preview.zitadel.com/docs/guides/test-your-app#other-frameworks

- [#3053](https://github.com/zitadel/nextgen/pull/3053) [`080c937`](https://github.com/zitadel/nextgen/commit/080c937d824d36c31fa8c7a33e43dd0cea1eb679) - `@zitadel/testing/vitest` runs backend tests against a real local instance without Playwright: `zitadelGlobalSetup()` boots an instance for the Vitest project that lists it and stops it when the run ends or is interrupted, and `injectZitadel()` gives each test the same seeding surface as `connectZitadel()`, including `seedSession()` for calling your API with a real session. See the [package README](https://github.com/zitadel/nextgen/tree/main/packages/testing#readme).

### Patch Changes

- [#2881](https://github.com/zitadel/nextgen/pull/2881) [`8ff8273`](https://github.com/zitadel/nextgen/commit/8ff8273110523e15480118027b97b68ae3bbe3f6) - The package READMEs, the test kit's hints for running inside this repository, and the CLI skill's login-UI reference name the repository's Turborepo commands instead of moon's.
- Updated dependencies [[`eedebf1`](https://github.com/zitadel/nextgen/commit/eedebf10695859770992487f65bdd73a1acb8ac4), [`4e35e73`](https://github.com/zitadel/nextgen/commit/4e35e73b7de0d186634833ca6b36b32c347db857), [`92df356`](https://github.com/zitadel/nextgen/commit/92df35690cce6e742689556a1b9cce8f02bf9259), [`0c5c523`](https://github.com/zitadel/nextgen/commit/0c5c523d267b61b631f047ec4e29d8c0278ef462), [`bce4a0a`](https://github.com/zitadel/nextgen/commit/bce4a0a90da02219ec834783ab2c1e67f0d1a3fa), [`720e1f2`](https://github.com/zitadel/nextgen/commit/720e1f211f4b6aa1532e7113a40402bfe76dfc26), [`8646178`](https://github.com/zitadel/nextgen/commit/86461786e472cfd9de4db5bea9480e1475ebd6be), [`8646178`](https://github.com/zitadel/nextgen/commit/86461786e472cfd9de4db5bea9480e1475ebd6be), [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd), [`d5fc33d`](https://github.com/zitadel/nextgen/commit/d5fc33d02ac7123ccdd983f695d877103c543c8d), [`1cfbd95`](https://github.com/zitadel/nextgen/commit/1cfbd95008140268ca62a239df4ef929bf64d7e1), [`5294e9b`](https://github.com/zitadel/nextgen/commit/5294e9bf7ba5281115f7b70373dc6da7067ed170), [`26bc885`](https://github.com/zitadel/nextgen/commit/26bc885e727b02cd4c339e4af6bea01084d85b0d), [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd), [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd), [`86f90e4`](https://github.com/zitadel/nextgen/commit/86f90e43d0fbc06ba61956c4bc3ae42aa7ea89cd), [`ebf146d`](https://github.com/zitadel/nextgen/commit/ebf146d0459409c837c35cac4d8b702119999e54), [`c21a99e`](https://github.com/zitadel/nextgen/commit/c21a99e07aa58eeb9c14d7cf3ed5b09cdd669f69), [`3d773d7`](https://github.com/zitadel/nextgen/commit/3d773d7467bb5c498720a7968216e70752228cca), [`02c5ece`](https://github.com/zitadel/nextgen/commit/02c5ecec3885e958838b509ad7068a0d1509cea7), [`999040c`](https://github.com/zitadel/nextgen/commit/999040c0fbfd5b1998f3d768f22c7f507b86d064), [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0), [`80fc7e8`](https://github.com/zitadel/nextgen/commit/80fc7e8855d10e0127875c67bea19754864b4b79), [`b4250a0`](https://github.com/zitadel/nextgen/commit/b4250a0f3e6df4cdcc00ae28fe40157267c6355d), [`d3f1cc3`](https://github.com/zitadel/nextgen/commit/d3f1cc312f6595875e87f326bf34cb35cce53903), [`edfbdf6`](https://github.com/zitadel/nextgen/commit/edfbdf67ff1d5ecfb3925bcad4069f755cd6d524), [`dba0293`](https://github.com/zitadel/nextgen/commit/dba029359521c837befd220ca33b7460399745d4), [`a958163`](https://github.com/zitadel/nextgen/commit/a958163f9b7939bed707bc6f211f3a2468ce99ca), [`8646178`](https://github.com/zitadel/nextgen/commit/86461786e472cfd9de4db5bea9480e1475ebd6be), [`abe0207`](https://github.com/zitadel/nextgen/commit/abe02078fe2d7679a0bf76f7121ee74059e076fb), [`b816f9d`](https://github.com/zitadel/nextgen/commit/b816f9d19de143c9765d1fe375469731d7847dc0), [`c7efb90`](https://github.com/zitadel/nextgen/commit/c7efb9008b11b8bf3c9985a97db4ed91f7303d37), [`050f361`](https://github.com/zitadel/nextgen/commit/050f361d28a0e6f900bc00e47a461b0938cd54e1), [`0860713`](https://github.com/zitadel/nextgen/commit/086071351ac81424f2b53e810d1173dd8389cd9e), [`4e35e73`](https://github.com/zitadel/nextgen/commit/4e35e73b7de0d186634833ca6b36b32c347db857), [`3d6fba7`](https://github.com/zitadel/nextgen/commit/3d6fba7485989700f730319527f494899df6ab1a), [`f666929`](https://github.com/zitadel/nextgen/commit/f66692920e7d324dd74c33b7272de86b6424e4b7), [`6ec4c8b`](https://github.com/zitadel/nextgen/commit/6ec4c8b55bdc3a1a1f599eefa38fbb9708d0e3bd), [`adf0112`](https://github.com/zitadel/nextgen/commit/adf0112b58fab5c5fb6eba233680a74f9a566d32), [`9ffa302`](https://github.com/zitadel/nextgen/commit/9ffa302ac7c5b063fe1abe061ebd0ffba1c72728), [`15afc63`](https://github.com/zitadel/nextgen/commit/15afc6395b3f0f07a0578a2235c32c371fdfd5ab), [`b66b18f`](https://github.com/zitadel/nextgen/commit/b66b18f08de82f858fa5e3a8d4f703e4476e51e4), [`06d55b4`](https://github.com/zitadel/nextgen/commit/06d55b49e70b3193da5cc2bb668134772707488e), [`9379df0`](https://github.com/zitadel/nextgen/commit/9379df0c077481ac9eecaa24d292239241422355), [`7d1dfa6`](https://github.com/zitadel/nextgen/commit/7d1dfa61b17b31c576eeb114eadd9bcb1662e696), [`8bac5fd`](https://github.com/zitadel/nextgen/commit/8bac5fde36160591dbff98e8d79be4d030484469), [`7adc978`](https://github.com/zitadel/nextgen/commit/7adc9786b1361b5dad97c7fea9900dee162761e5), [`95e3594`](https://github.com/zitadel/nextgen/commit/95e359410545820646d25649a79faeaa2ea2f86f), [`8ff8273`](https://github.com/zitadel/nextgen/commit/8ff8273110523e15480118027b97b68ae3bbe3f6), [`6b7fd1e`](https://github.com/zitadel/nextgen/commit/6b7fd1e437a28654bfd92207ba3bd731852e8bce)]:
  - @zitadel/api@0.7.0
  - @zitadel/cli@0.7.0
  - @zitadel/config@0.7.0

## 0.6.0

### Patch Changes

- Updated dependencies [[`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`8f2033e`](https://github.com/zitadel/nextgen/commit/8f2033e8404f2eddbf77fd4438fdb8a5421ca950), [`e8b083b`](https://github.com/zitadel/nextgen/commit/e8b083b0c1f3ff832100daa1138cfb682cf3804e), [`a886e61`](https://github.com/zitadel/nextgen/commit/a886e611089d469bae832a6cc8186c31749ba8bc), [`8229cdb`](https://github.com/zitadel/nextgen/commit/8229cdb9fb46bc093d2af785026785f37685c1ec), [`4860117`](https://github.com/zitadel/nextgen/commit/486011736d8891f7527ae684b15b6b295fa8ad38), [`c2350c9`](https://github.com/zitadel/nextgen/commit/c2350c9a0c60482326c0c57ccee3296222e7d923), [`40f0426`](https://github.com/zitadel/nextgen/commit/40f042651e5845b5257805b41ae169810fd9a4b4), [`180ff09`](https://github.com/zitadel/nextgen/commit/180ff090bda4c96ae14b867371082faf8843dda0), [`94691fb`](https://github.com/zitadel/nextgen/commit/94691fb75101efb5c2ee48130c216631aa3d20be), [`c52126e`](https://github.com/zitadel/nextgen/commit/c52126ed0bad6656dc97d582628479075a476bb1), [`b665fe5`](https://github.com/zitadel/nextgen/commit/b665fe5229180cbc604b6e57085b73236160df94), [`81df24d`](https://github.com/zitadel/nextgen/commit/81df24d34accdf7a135d2930103a7812899b3401), [`d2409a3`](https://github.com/zitadel/nextgen/commit/d2409a323308123f9881b752ffc292d7a475bad6), [`d081c01`](https://github.com/zitadel/nextgen/commit/d081c011122b13c46446a4f81c0ec7addf59093d), [`75139be`](https://github.com/zitadel/nextgen/commit/75139be2963e6d0fa2f9c6d786dca7fa50150e31), [`71a0eea`](https://github.com/zitadel/nextgen/commit/71a0eeaaa47a72a6ef3f35e78cb3fcf2a688124b), [`d4e7203`](https://github.com/zitadel/nextgen/commit/d4e720361e3428eb0454aafff9c0d37e89ad2824), [`e741248`](https://github.com/zitadel/nextgen/commit/e741248d1f4447ecda85c05395d209a011946bed), [`fbb6680`](https://github.com/zitadel/nextgen/commit/fbb66804cec65e2ee87ae43ae7693b9a57570f93), [`6a8b0df`](https://github.com/zitadel/nextgen/commit/6a8b0df30ec2a9ba18222f4e2e7d4fb8d0b1eb50)]:
  - @zitadel/api@0.6.0
  - @zitadel/config@0.6.0
  - @zitadel/cli@0.6.0

## 0.5.0

### Minor Changes

- [#2553](https://github.com/zitadel/nextgen/pull/2553) [`e7799e9`](https://github.com/zitadel/nextgen/commit/e7799e933cd71dfea188724944d3f8369d952121) - A sign-in runs only what is deployed. `zitadel origin rm` warns that a project with no origins admits no origin except a loopback origin, and the test kit deploys the bootstrapped release to its primary origins, which default to a loopback origin. `zitadel setup --dev-port` deploys the release the old port ran to the new one, and `zitadel doctor --fix` does the same for the issuer it makes primary, or says to deploy. `<zitadel-login>` says to deploy when it cannot start a flow because nothing is deployed.
  
  **Breaking:** a project with no origins no longer serves a flow to an arbitrary host. A flow with no `Origin`, or from a console origin the project does not list, needs a primary deployment and otherwise answers `rel.no_default`. A listed origin or a live preview with nothing deployed answers `rel.not_deployed`, and so does a primary origin added since the last deploy. A loopback origin the project does not list is no longer served the newest primary deployment: it answers `rel.not_deployed` until it is added as a primary origin and deployed to. The test kit registers `appOrigins` as primary origins, so each must be an exact URL; a wildcard pattern is refused.

### Patch Changes

- [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a) - **Breaking:** `targets` on `POST /deployments` is `"primary"` or a list of preview URLs. `["primary"]`, which CLIs and test kits released before this send, still deploys to every primary origin until 1.0.0, and its answer carries a `Deprecation` header.
  
  **Breaking:** a `--dry-run --json` from `zitadel deploy` and `zitadel deployment create` prints `data.targets` as the request sends it: `"primary"`, not `["primary"]`.

- [#2554](https://github.com/zitadel/nextgen/pull/2554) [`6b49566`](https://github.com/zitadel/nextgen/commit/6b4956600d7a3fe03ae3bbf27082eccd15985f47) - A request is served only what its release pins: a flow, user schema, identity provider, branding, or policy the release leaves out is not served, and a request with no release answers `rel.not_deployed`. `setUserPassword` applies the password policy of the release that serves the caller's `Origin`, so a frontend on a preview URL gets that preview's policy; the console's own origin and a caller with no `Origin` get the project's newest primary deployment. `createAuthAttempt` always follows the newest primary deployment. With no primary deployment both answer `409` with `rel.no_default`. A release that pins no flow answers `flowdef.not_found` saying so, `zitadel deploy` warns that such a release strands every existing user, and the console's project page shows the password policy the primary origins' release pins rather than the newest published one.
  
  **Breaking:** publishing a flow, schema, identity provider, branding, or policy no longer changes sign-in or `setUserPassword` until a release that pins it is deployed. That includes a project the test kit starts: what a test publishes after `startZitadel` applies once a release that pins it is deployed.
- Updated dependencies [[`1332c85`](https://github.com/zitadel/nextgen/commit/1332c85f4211617f19e1d49e02fa5f7c02e7223c), [`7f2568d`](https://github.com/zitadel/nextgen/commit/7f2568d166800273f7aaa42a3e5a2c6fcb5d5cf0), [`1746222`](https://github.com/zitadel/nextgen/commit/174622246ec30e7291ef86610599b865976fe87b), [`6777ed8`](https://github.com/zitadel/nextgen/commit/6777ed8c876124123732efc9f7887c2e5a056c63), [`43cb628`](https://github.com/zitadel/nextgen/commit/43cb6282838aeb80fd63b26d0e1be497c0114d6a), [`96dab2d`](https://github.com/zitadel/nextgen/commit/96dab2d608bb7d332477e5ebffdfcf70bc4f4bd2), [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6), [`6a7cd64`](https://github.com/zitadel/nextgen/commit/6a7cd6426be6584a1bf9a6f1e371280c3a987e87), [`cbab822`](https://github.com/zitadel/nextgen/commit/cbab822b77f9c9dc5d53cf985a983df95cabfa99), [`6a7cd64`](https://github.com/zitadel/nextgen/commit/6a7cd6426be6584a1bf9a6f1e371280c3a987e87), [`5a26a18`](https://github.com/zitadel/nextgen/commit/5a26a18ff616f8056fb198411a8d95f1b4845b56), [`ddc2e1c`](https://github.com/zitadel/nextgen/commit/ddc2e1cbd3f7340660fa9dda24805d2621a1852f), [`0474c78`](https://github.com/zitadel/nextgen/commit/0474c788c80bf8f808e31c60830e7165b0e9ec66), [`a4a5349`](https://github.com/zitadel/nextgen/commit/a4a53498b29c5e21191d965b705222cfebbce0c7), [`bd2611e`](https://github.com/zitadel/nextgen/commit/bd2611eca8e6396084771a377d1b65e17b6dbbb1), [`00501d1`](https://github.com/zitadel/nextgen/commit/00501d1eced03df108e2cd4c6bb62e36345b3756), [`2cb9cec`](https://github.com/zitadel/nextgen/commit/2cb9cec114e6b4a6d52945d05deed25b8b6bb677), [`841266e`](https://github.com/zitadel/nextgen/commit/841266e3e6eae3ed11ed3e7698a4fd10d08f19aa), [`b83f129`](https://github.com/zitadel/nextgen/commit/b83f129cd79386a2521e253bf61ff72bcc5368c3), [`26f8264`](https://github.com/zitadel/nextgen/commit/26f826422dbd569e68147d0c4c2e6ade9534a60f), [`6f4e241`](https://github.com/zitadel/nextgen/commit/6f4e241705f13ee6c074d96aae063a0f76d0b63c), [`4a1bc20`](https://github.com/zitadel/nextgen/commit/4a1bc209896227eecc009262ce5d49bf724b667e), [`1b39fe1`](https://github.com/zitadel/nextgen/commit/1b39fe17997ace2071e67da6014a95c1d512cdb0), [`f818392`](https://github.com/zitadel/nextgen/commit/f81839289a21eb653f4dbabd361d97ad769efdf6), [`cdf3c92`](https://github.com/zitadel/nextgen/commit/cdf3c92cfba15f8c07835a41a41fcd40fc6a0b07), [`913dcb9`](https://github.com/zitadel/nextgen/commit/913dcb99c237dc4af0b48e19192e0b07b622bbdd), [`5a39e2b`](https://github.com/zitadel/nextgen/commit/5a39e2bcc04b158d2062241c863bbb059ef86a09), [`4dc2b22`](https://github.com/zitadel/nextgen/commit/4dc2b220df386da7aeebdd7c4a4fe9887966c2fd), [`2e14564`](https://github.com/zitadel/nextgen/commit/2e145640554b0a4ec4de20a7a02f47c01c1d1d90), [`0453aca`](https://github.com/zitadel/nextgen/commit/0453aca3f38c22dca6ca770bbc7b528e8fd37f75), [`415f995`](https://github.com/zitadel/nextgen/commit/415f9955ded5d21c1060c4177a16ea0045ec0028), [`69df981`](https://github.com/zitadel/nextgen/commit/69df981d45891196b2146156d80d598b1b350560), [`9b687fe`](https://github.com/zitadel/nextgen/commit/9b687fe88342b80349bea5fecfdce94044fa1799), [`9128bf1`](https://github.com/zitadel/nextgen/commit/9128bf1451f8fcbd5bbbd46c196ce6b4f34d4b62), [`503e27b`](https://github.com/zitadel/nextgen/commit/503e27b9017ac0bbf93e785f94b36c32ba361bfd), [`3b7660e`](https://github.com/zitadel/nextgen/commit/3b7660e807ad5c97604b39ac8df3f0425705901a), [`14d27d8`](https://github.com/zitadel/nextgen/commit/14d27d8ede0f092b9a7f2c09b374637cbcbb33e7), [`450cb58`](https://github.com/zitadel/nextgen/commit/450cb5884aee6ca7694c76ad0b0b605fb1a114db), [`183b009`](https://github.com/zitadel/nextgen/commit/183b0095d860482367e2e0c5273ae17addb007bc), [`6b49566`](https://github.com/zitadel/nextgen/commit/6b4956600d7a3fe03ae3bbf27082eccd15985f47), [`db8ecc2`](https://github.com/zitadel/nextgen/commit/db8ecc2e5192d43e5042590462eeb7bbde544e31), [`a79bc7e`](https://github.com/zitadel/nextgen/commit/a79bc7eed1b624e90fc865a833380ab9398d8ff0), [`e7799e9`](https://github.com/zitadel/nextgen/commit/e7799e933cd71dfea188724944d3f8369d952121), [`8f490a4`](https://github.com/zitadel/nextgen/commit/8f490a426b96120cb0aafd38b9995bb47332eede), [`9b8b6fe`](https://github.com/zitadel/nextgen/commit/9b8b6fe4f166414cc2d26684c89780baf99b7c70), [`930eb66`](https://github.com/zitadel/nextgen/commit/930eb6699809eb22aa3db588e82aa20638e1e476), [`bbc6bc5`](https://github.com/zitadel/nextgen/commit/bbc6bc54255991e59d949553c95fe8ded17a7bd4), [`aa65acf`](https://github.com/zitadel/nextgen/commit/aa65acf7a7f7e8ab7f5d319592d20479e1adb0e7), [`6885a0e`](https://github.com/zitadel/nextgen/commit/6885a0eea2a4296f9d957c519a5feecbc9622a69)]:
  - @zitadel/api@0.5.0
  - @zitadel/cli@0.5.0
  - @zitadel/config@0.5.0

## 0.4.0

### Minor Changes

- [#2359](https://github.com/zitadel/nextgen/pull/2359) [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a) - The SDKs, the login components, the console and the `zitadel` CLI now call the API under `/api/v1`, where the server serves it. `@zitadel/api`'s client puts `/api/v1` after the proxy path or server origin it is given, and keeps a single prefix when the origin already ends in it. `zitadel api` takes a path with or without the prefix and shows the full URL with it. A call the server knows no operation for now says the server may be older than the client.
  
  **Breaking:** clients from this release need a server that serves `/api/v1`, so upgrade a self-hosted server before the apps that call it. In a single-page app set up by an earlier `zitadel setup`, run `zitadel doctor --fix`: the dev proxy it wrote adds the project secret only to the old path of the session exchange, so sign-in fails until it is updated, and `zitadel doctor` now fails on it. A production proxy you wrote for a single-page app must add the project secret to `POST /api/v1/sessions/exchange`. Until 1.0.0 the server also answers every operation at its old path, with a `Deprecation` header.

- [#2488](https://github.com/zitadel/nextgen/pull/2488) [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da) - The session cookie is now `__Host-zitadel_session`, which a browser accepts only from Zitadel's own host over https, so another site under the same domain can no longer plant a session. On `http://localhost` it is `zitadel_session`, so sign-in keeps working in Safari. An app's own, behind a server SDK or dev proxy, adds `_<project id>`.
  
  **Breaking:** every browser signs in again: cookies named `__nextgen_session` are no longer read. Update the server, the server SDKs, the CLI and `@zitadel/testing` together; an SDK from before this release keeps no session with this server, nor the other way round. In `@zitadel/testing`, `SESSION_COOKIE_NAME` is `__Host-zitadel_session`, and `sessionCookieName(projectId, url)` and the new `browserSessionCookieName(url)` name the cookies for the app's URL. `zitadel doctor` fails on the dev proxy of a single-page app set up before this release until `zitadel doctor --fix` updates it.

### Patch Changes

- [#2527](https://github.com/zitadel/nextgen/pull/2527) [`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924) - Every paged list method of the [`@zitadel/api` client](https://preview.zitadel.com/docs/sdks/api-client) now has `items()`, `pages()` and `all()`, which follow the cursor for you, and `createZitadelClient` takes `onResponse` and `onError` hooks; `@zitadel/api/client` exports `pagedFunctions`, each paged function's typed readers of a page's items and cursor and the arguments of its next page. The CLI no longer stops `--all`, the resource list commands or `zitadel api --paginate` when a server sends the same page cursor twice: that is a server bug, and the client trusts the paging contract. `deploy`, `preview`, `release create` and `setup`'s first deploy check the release body against the API's own schema before sending it, and name each field it refuses. `@zitadel/testing` no longer re-checks the ids the server answers its bootstrap and seeding with, and types `BootstrappedProject.previewSecret` as always present, as the server always issues one. `@zitadel/config`'s `getDefaultHumanUserSchema` is typed as the user schema document it returns, `$id` included, and exports that type as `UserSchemaDocument`; `getDefaultHumanUserSchemaBody` returns it without `$id`, as an inline schema in a release bundle must be.
- Updated dependencies [[`0a00b60`](https://github.com/zitadel/nextgen/commit/0a00b60ad40068b39ecb1a4eb9b988f7276d2924), [`79d8dd0`](https://github.com/zitadel/nextgen/commit/79d8dd01660b5bb7a2d936aa330c3d591a8d3954), [`9b1ef1e`](https://github.com/zitadel/nextgen/commit/9b1ef1ed0b0d1b8565a7da1e4e2e8d358482e877), [`f34a0a5`](https://github.com/zitadel/nextgen/commit/f34a0a58fa0694f34d0b0ad09a2593d405a112bd), [`3481a07`](https://github.com/zitadel/nextgen/commit/3481a07fcfc471fb326eeca87d17f638ea67fa73), [`1894af6`](https://github.com/zitadel/nextgen/commit/1894af64decaf46a8dd3c0d9fe6b4eba725b566e), [`d277b8f`](https://github.com/zitadel/nextgen/commit/d277b8f8eef7e24a64b40db3eb6f60d327cc3950), [`bf6ce2e`](https://github.com/zitadel/nextgen/commit/bf6ce2eb657078c261b7f9a3481073b10f85698c), [`eb363f0`](https://github.com/zitadel/nextgen/commit/eb363f04586c594ae893253a6089b21e6e2e390a), [`26097dd`](https://github.com/zitadel/nextgen/commit/26097dd104c9b6fd6b9e8183921464b54f851a10), [`eaa07c3`](https://github.com/zitadel/nextgen/commit/eaa07c36f3c76a963214faa8a230f3befa2cff9b), [`665ea7d`](https://github.com/zitadel/nextgen/commit/665ea7db04c57c3abe2b9d60030fcd68f6339e15), [`db05fbb`](https://github.com/zitadel/nextgen/commit/db05fbb18b1bf33251694382787be8445da608da), [`b2d9cb9`](https://github.com/zitadel/nextgen/commit/b2d9cb9033e6d91641af451886d04652b34ed721)]:
  - @zitadel/api@0.4.0
  - @zitadel/cli@0.4.0
  - @zitadel/config@0.4.0

## 0.3.0

### Patch Changes

- Updated dependencies [[`77d5de8`](https://github.com/zitadel/nextgen/commit/77d5de85a98b7edc1e1b5f55c3315276820cb55a), [`1f44571`](https://github.com/zitadel/nextgen/commit/1f445718ef34b78571a5b970665d7556eea79894), [`2d32dbc`](https://github.com/zitadel/nextgen/commit/2d32dbceca29d5d3541bbf51aa8507c63f3aae8c), [`1cab16f`](https://github.com/zitadel/nextgen/commit/1cab16f7a5dd1a4e586cb341daa11c303d3c6fb3), [`6e0234f`](https://github.com/zitadel/nextgen/commit/6e0234f337e6eae38b7fefe7af9554f739aff1e4), [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3), [`bc22739`](https://github.com/zitadel/nextgen/commit/bc22739b93d9575f7a278098569df5cecbdf8f15), [`ae0f5eb`](https://github.com/zitadel/nextgen/commit/ae0f5ebf8de64dde144b4748307df315b09607f3), [`77d5de8`](https://github.com/zitadel/nextgen/commit/77d5de85a98b7edc1e1b5f55c3315276820cb55a), [`7722728`](https://github.com/zitadel/nextgen/commit/7722728d7af7d507b41d28ba613dfe82b1dc363b)]:
  - @zitadel/cli@0.3.0
  - @zitadel/config@0.3.0
  - @zitadel/api@0.3.0

## 0.2.0

### Patch Changes

- [#2328](https://github.com/zitadel/nextgen/pull/2328) [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1) - The packages no longer ship `.d.ts.map` files. They pointed at `src` files the packages do not publish, so an editor's go-to-definition already landed on the `.d.ts`; it still does.

- [#2308](https://github.com/zitadel/nextgen/pull/2308) [`bfdf226`](https://github.com/zitadel/nextgen/commit/bfdf22640561bf5fb7be2e6b3f91f659fa41b01d) - `withZitadel` now waits for the instance's `/readyz`, which answers once its database does, instead of `/healthz`, so a suite starts against an instance that can serve requests.
- Updated dependencies [[`5d164ad`](https://github.com/zitadel/nextgen/commit/5d164adc0c0bc6d03b66583e41416c5677842905), [`6392fe2`](https://github.com/zitadel/nextgen/commit/6392fe2ce79e9d0c1534a832af3dc356e65b1765), [`a7f9216`](https://github.com/zitadel/nextgen/commit/a7f9216f5602bdbbb0a1d78c0a897786adc242c0), [`2fcf14c`](https://github.com/zitadel/nextgen/commit/2fcf14c45610a664186ba6be87128432b16f2ac0), [`89bcfca`](https://github.com/zitadel/nextgen/commit/89bcfca7d347b96173fe370cc3433a64aeaad8bd), [`e7b7d61`](https://github.com/zitadel/nextgen/commit/e7b7d61c4b5fa3dc0f8d00f9d920009fe2cd81c5), [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9), [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9), [`5f49e7d`](https://github.com/zitadel/nextgen/commit/5f49e7dfbc98df76beb9b6a83299e162b307509e), [`2d78353`](https://github.com/zitadel/nextgen/commit/2d78353e4191d576d8d163d312ae78be0e6c4341), [`3c324b5`](https://github.com/zitadel/nextgen/commit/3c324b5ac1a228b5bc2051057f99de64f3acba89), [`08a369b`](https://github.com/zitadel/nextgen/commit/08a369b1b6e2218f284df5950bf65e5249091ea0), [`3494326`](https://github.com/zitadel/nextgen/commit/349432696841ece1e5186f912f66d317ef4480aa), [`5ab100f`](https://github.com/zitadel/nextgen/commit/5ab100fb56da55ece35f43ac442ade1ad2117219), [`f2660b2`](https://github.com/zitadel/nextgen/commit/f2660b2d0f5008bd11da45d85866cf5fb21d2e90), [`4d4e814`](https://github.com/zitadel/nextgen/commit/4d4e81400bb37674a4c7a765d1924ba09e3d41c2), [`44029c8`](https://github.com/zitadel/nextgen/commit/44029c80ce5267791f3f25014c4d9cf48b0654e0), [`bd0905d`](https://github.com/zitadel/nextgen/commit/bd0905d582fedab65979b193d2d8e49c55413054), [`0529137`](https://github.com/zitadel/nextgen/commit/05291373c78982cf31f8ee303101298db8ca1893), [`bfdf226`](https://github.com/zitadel/nextgen/commit/bfdf22640561bf5fb7be2e6b3f91f659fa41b01d), [`76dc3be`](https://github.com/zitadel/nextgen/commit/76dc3be0e6475dc0efa37e7b4b4d47fad16fc9a9), [`b8fb271`](https://github.com/zitadel/nextgen/commit/b8fb271bacc623010daedf8d2b019fba5b374171), [`53386a7`](https://github.com/zitadel/nextgen/commit/53386a7de897e2e0605495246231d42558b27e87), [`fedce7e`](https://github.com/zitadel/nextgen/commit/fedce7e399b15ebe9e1068e072f864f89ffb7bc8), [`db036a5`](https://github.com/zitadel/nextgen/commit/db036a50ad5ae80f7d7d5159ceaeecca4fb5992d), [`8e651ad`](https://github.com/zitadel/nextgen/commit/8e651adb02a98b392159801bc9e935d99e5e4148), [`c0e9b41`](https://github.com/zitadel/nextgen/commit/c0e9b417cc1814294ef337b1f9e0713553a54bd5), [`d41d1a6`](https://github.com/zitadel/nextgen/commit/d41d1a6a29b50dd77ee48e84d4eba5fe862c7f19), [`ad626b9`](https://github.com/zitadel/nextgen/commit/ad626b94fc28df60d412b610e694d9dcd768a4b3), [`bbe402b`](https://github.com/zitadel/nextgen/commit/bbe402bd62421f3e7f37dd5e8cfac9760e799b06), [`2ecde76`](https://github.com/zitadel/nextgen/commit/2ecde76e573c125fd86b7cf7b918619426b624bd), [`89a3471`](https://github.com/zitadel/nextgen/commit/89a34712236d2edc2deb6f482b56a636726956e3), [`33918fa`](https://github.com/zitadel/nextgen/commit/33918faa4ac9300e53d43bf99b55191ba2daa07f), [`5ea7fe4`](https://github.com/zitadel/nextgen/commit/5ea7fe4f9bcaa323c67d2cd347e53e9ba9048d02), [`c21caeb`](https://github.com/zitadel/nextgen/commit/c21caeb5e6c797d092a970129eb2238884d9c9f3), [`bd0905d`](https://github.com/zitadel/nextgen/commit/bd0905d582fedab65979b193d2d8e49c55413054), [`492ddf0`](https://github.com/zitadel/nextgen/commit/492ddf008f6786aa291c3d07c7fad8374bd4dea7), [`65e1b78`](https://github.com/zitadel/nextgen/commit/65e1b7834326cfdd82e366df33df026769bf07af), [`31ef6c1`](https://github.com/zitadel/nextgen/commit/31ef6c1ec87540b0ac5f7b54e6087c67aded32e1), [`d9803f3`](https://github.com/zitadel/nextgen/commit/d9803f30c548df68cb07b9571b33ce025969cee6)]:
  - @zitadel/cli@0.2.0
  - @zitadel/api@0.2.0
  - @zitadel/config@0.2.0

## 0.1.0

### Patch Changes

- Updated dependencies [[`114c32c`](https://github.com/zitadel/nextgen/commit/114c32c4a86f7b05794528b889faad159d59bf3f), [`43b20ea`](https://github.com/zitadel/nextgen/commit/43b20ea687081da0b074b8dfa95deb82ce921d98), [`17523dc`](https://github.com/zitadel/nextgen/commit/17523dcf8e55d9d8a07f27a05c6597749f81ef9b), [`8ef9c49`](https://github.com/zitadel/nextgen/commit/8ef9c495c97188893fd8b879c524ce8e097fa52b), [`dedd93b`](https://github.com/zitadel/nextgen/commit/dedd93ba07e58108771019e70466e858b504c374), [`1653960`](https://github.com/zitadel/nextgen/commit/16539605bbdeadbcf4d8ac2bbfa7e3e16b1af557), [`9194819`](https://github.com/zitadel/nextgen/commit/919481901283c4dddc6ce32276439b47b53961e8), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`b44d6f9`](https://github.com/zitadel/nextgen/commit/b44d6f9aaf0e7b6c4fdf4579d28b1c69ea0456a1), [`ab19e1e`](https://github.com/zitadel/nextgen/commit/ab19e1eb2b2cfcfe15000d8d97861d465a2d0c4b), [`831cb81`](https://github.com/zitadel/nextgen/commit/831cb81978e65f1b5d41b41330c31e9c43fd2030)]:
  - @zitadel/cli@0.1.0
  - @zitadel/api@0.1.0
  - @zitadel/config@0.1.0

## 1.0.0-alpha.28

### Minor Changes

- [#2071](https://github.com/zitadel/nextgen/pull/2071) [`fa301b9`](https://github.com/zitadel/nextgen/commit/fa301b96daf57512cef6ffb4eb60fdd49cff33e4) Thanks [@fforootd](https://github.com/fforootd)! - The server SDKs now keep each app's session in a cookie named after its
  project, `__nextgen_session_<project id>`, instead of the `__nextgen_session`
  cookie every project on a host shared. On `localhost`, signing in to an app no
  longer signs you out of the Console of `zitadel start` or of another app, and
  signing in to the Console no longer signs you out of your apps.

  The `/__nextgen` proxy renames the cookie Zitadel sets on its way to the
  browser, sends the app's cookie to Zitadel under Zitadel's name, and passes no
  other project's session cookie on. Users who signed in before the upgrade stay
  signed in: the first time the middleware, or the widgets' session check, finds
  that the old cookie holds a session of the app's project, the session is copied
  to the new cookie. The old cookie stays until the user next signs in or out
  through the app, since the Console may share the app's project; then the proxy
  clears it, and on sign-out ends its session too, so it cannot sign the user
  back in. A response that sets a session cookie is never stored by a shared
  cache (`Cache-Control: private, no-store`). With no project configured, the
  proxy passes cookies through unchanged.

  If your server-SDK app reads the session cookie itself, or its tests set it,
  use `sessionCookieName(projectId)` (from `@zitadel/sdk-core`, or from
  `@zitadel/testing` in tests) instead of `__nextgen_session` or
  `SESSION_COOKIE_NAME`: the app's session is no longer kept there.

  `@zitadel/testing` adds `sessionCookieName(projectId)`, the cookie a server-SDK
  app keeps its session in, and `authenticatedPage` now signs its browser context
  in under both names, so it works for SPAs and server-SDK apps alike.
  `SESSION_COOKIE_NAME` stays Zitadel's own name. `@zitadel/sdk-core` adds
  `sessionCookieName`, `proxySessionCookies`, `serializeSessionCookie` and
  `SESSION_COOKIE_CACHE_CONTROL`.

### Patch Changes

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

- Updated dependencies [[`0f4b901`](https://github.com/zitadel/nextgen/commit/0f4b901f60f2ed20bff71e321564d3b1fc187eab), [`d04f94b`](https://github.com/zitadel/nextgen/commit/d04f94b50061418b1dba90f3f8b8ddfa0dee9adf), [`d04f94b`](https://github.com/zitadel/nextgen/commit/d04f94b50061418b1dba90f3f8b8ddfa0dee9adf), [`122864a`](https://github.com/zitadel/nextgen/commit/122864a9a65bd637a42258da9aaadc65cf462548), [`21ac783`](https://github.com/zitadel/nextgen/commit/21ac783d40f0480d93aaea550eb938e8f98a96dd), [`4d63c44`](https://github.com/zitadel/nextgen/commit/4d63c44b4f60dd02382d28fbc2fcf5fd1046f065), [`3d80fcb`](https://github.com/zitadel/nextgen/commit/3d80fcba9cf55a6c19c31912451e67e6cfc5d980), [`b53ef49`](https://github.com/zitadel/nextgen/commit/b53ef494bce234fc3f1e54c6cb4bd0cf288423c5), [`7c3d3dc`](https://github.com/zitadel/nextgen/commit/7c3d3dc557c3be1626c732e61221e33a180e4718), [`628e101`](https://github.com/zitadel/nextgen/commit/628e101e5c254ab8bdaca830fc6e4acbd084b41e), [`12b3226`](https://github.com/zitadel/nextgen/commit/12b3226ca941e51534d834c23eea01a872153d9f), [`adf6453`](https://github.com/zitadel/nextgen/commit/adf64530b8a647465ae80888fb52232d05107809), [`fa301b9`](https://github.com/zitadel/nextgen/commit/fa301b96daf57512cef6ffb4eb60fdd49cff33e4), [`f65cebe`](https://github.com/zitadel/nextgen/commit/f65cebe8142daaab33882a8ae22822a75bd94e6f), [`e90dade`](https://github.com/zitadel/nextgen/commit/e90dade940d52ce4827ed63d0171d0de68cf2959)]:
  - @zitadel/api@1.0.0-alpha.28
  - @zitadel/config@1.0.0-alpha.28
  - @zitadel/cli@1.0.0-alpha.28

## 1.0.0-alpha.27

### Patch Changes

- Updated dependencies [[`de6f94b`](https://github.com/zitadel/nextgen/commit/de6f94b608e6831b57a46555eaa9cac282b9a47d), [`67dac68`](https://github.com/zitadel/nextgen/commit/67dac68bff6059f8efe208870ecbbbf3fd786534), [`3f81a75`](https://github.com/zitadel/nextgen/commit/3f81a75352439fcccdeada4eac9173e42ca75ae2)]:
  - @zitadel/cli@1.0.0-alpha.27
  - @zitadel/api@1.0.0-alpha.27
  - @zitadel/config@1.0.0-alpha.27

## 1.0.0-alpha.26

### Minor Changes

- [#1630](https://github.com/zitadel/nextgen/pull/1630) [`3949dab`](https://github.com/zitadel/nextgen/commit/3949daba71747aa6590ef6d454df482329f3322b) Thanks [@peintnermax](https://github.com/peintnermax)! - feat: password fields in `<zitadel-login>` now have a show/hide button, as
  NIST SP 800-63B recommends. It is on by default; set `suppress-password-toggle`
  on the element (a `suppressPasswordToggle` prop on every framework wrapper) to
  hide it. The setting belongs to the embedding page and is not stored with the
  branding.

  The button replaces the clear button on password fields, so the field shows
  one icon. It sits in the tab order right after the input, so keyboard users
  can reach it, while a pointer click keeps focus in the field. A revealed
  field opts out of spellcheck and autocorrect, and it is hidden again on
  submit, form reset and step change. The widget applies the setting to its
  fields directly, so it also holds for ejected templates; it is not a
  `<zl-field>` attribute.

  `@zitadel/testing`: the flow helpers' label fallback (`flowField` with a
  `label`, used by `loginWithPassword` and `registerWithPassword`) now matches
  the field by its textbox role, so the toggle's "Show password" name never
  competes with the password field.

- [#1779](https://github.com/zitadel/nextgen/pull/1779) [`1740fad`](https://github.com/zitadel/nextgen/commit/1740fad3e2023c2e797c944c266c6fcc77858994) Thanks [@fforootd](https://github.com/fforootd)! - `identity()` is now its own export of `@zitadel/testing` and
  `@zitadel/testing/playwright`: an unused email and password for registration
  tests, also in suites that run without `withZitadel()` and so have no `seed`
  fixture. `SESSION_COOKIE_NAME` is now exported from
  `@zitadel/testing/playwright` too, so a Playwright spec takes everything from
  that one entry point.

### Patch Changes

- [#1683](https://github.com/zitadel/nextgen/pull/1683) [`28f70b1`](https://github.com/zitadel/nextgen/commit/28f70b141709d1fb398a50b91c63ffa7e35e3553) Thanks [@vitorbari](https://github.com/vitorbari)! - A flow definition names its user schema by `objectType` and runs against the project's newest revision of it. `POST /flow_definitions` still accepts a schema id and stores the `objectType` it names, so reading a definition back returns the `objectType`.

  The default login flows name `human-user`, and `getDefaultLoginFlow` no longer takes `userSchemaUrl`. `zitadel sso enable` finds a flow that names its schema by `objectType`, and the console links a flow to the revision it runs against.

- Updated dependencies [[`9d41590`](https://github.com/zitadel/nextgen/commit/9d41590a70cd2282eb8bda8b76cbb78638ee535a), [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7), [`17f56de`](https://github.com/zitadel/nextgen/commit/17f56de60ea40128898b6142d93a22c6fc6f2acd), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`234272a`](https://github.com/zitadel/nextgen/commit/234272af0566f77e6e595ae5e71b258ec0214a9f), [`c98df9c`](https://github.com/zitadel/nextgen/commit/c98df9c779cac941333ad7a6b361fcbde04cca7e), [`d0ba5da`](https://github.com/zitadel/nextgen/commit/d0ba5dad6f1acee3ccfe8f2d9a08793961dca166), [`0a0bf20`](https://github.com/zitadel/nextgen/commit/0a0bf20b8920dd31b29d4ece89da0dcbb6e271d6), [`7f82bfc`](https://github.com/zitadel/nextgen/commit/7f82bfc46930d2b8ca4132e569dfa4db4abfd5c7), [`330c823`](https://github.com/zitadel/nextgen/commit/330c823f2a4a73a7356f5698b170e5ccf42503d4), [`30cec27`](https://github.com/zitadel/nextgen/commit/30cec278dd443a3a2139807e9ce7d9b196a1f521), [`fdf59ee`](https://github.com/zitadel/nextgen/commit/fdf59ee803bc0423b5b95d824f84ce8ed9b9cbcc), [`b7646e9`](https://github.com/zitadel/nextgen/commit/b7646e9f115dcecfc11ad932a053d7a20a8106e2), [`290dfe6`](https://github.com/zitadel/nextgen/commit/290dfe6f1c9b45d592e42703573a6acd5b16fa2a), [`78f51e4`](https://github.com/zitadel/nextgen/commit/78f51e4a8ca3637af590f141ae2f9fdc17225f98), [`0a0bf20`](https://github.com/zitadel/nextgen/commit/0a0bf20b8920dd31b29d4ece89da0dcbb6e271d6), [`09c36b2`](https://github.com/zitadel/nextgen/commit/09c36b2bb5677fdda19d674a18e53e909935c575), [`2790af4`](https://github.com/zitadel/nextgen/commit/2790af40d2f03e04bb4ea60dc124eea5e07f01c2), [`88112ee`](https://github.com/zitadel/nextgen/commit/88112eeece7c1f3594ef33cb939127fbd899350f), [`80042ba`](https://github.com/zitadel/nextgen/commit/80042ba5495a71fb41d8a5c6664a9e62cf9add00), [`3f55e42`](https://github.com/zitadel/nextgen/commit/3f55e42ec5a86f2a335b39639414faa2864e292c), [`097bf62`](https://github.com/zitadel/nextgen/commit/097bf62815fb524d5f37478911f0da4a7a9773e3), [`eef798c`](https://github.com/zitadel/nextgen/commit/eef798c54db423216548f076f71249c505086166), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`8d4df8d`](https://github.com/zitadel/nextgen/commit/8d4df8d00bc0408af7d0917dfac1abafe73ebca3), [`ac0b6cc`](https://github.com/zitadel/nextgen/commit/ac0b6cc6f4b24802fc12ca0c2836859bd3843aa6), [`b4886f9`](https://github.com/zitadel/nextgen/commit/b4886f98de362ef6e80cb5e49a38e97daa2288b0), [`28f70b1`](https://github.com/zitadel/nextgen/commit/28f70b141709d1fb398a50b91c63ffa7e35e3553), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`c9fd392`](https://github.com/zitadel/nextgen/commit/c9fd392b132d5fd54e4a6e909ffd82ac711f9ae8), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d), [`4a4132f`](https://github.com/zitadel/nextgen/commit/4a4132fd2dc13f3a833a7aa0ab1dd35ef9b8fd6b), [`44abdb8`](https://github.com/zitadel/nextgen/commit/44abdb8e827ce34d7aae8d620d43904b3142baf9), [`e607c71`](https://github.com/zitadel/nextgen/commit/e607c71acdf41b10d1bcb46fa1cc74549aff0a08), [`e49233f`](https://github.com/zitadel/nextgen/commit/e49233fd536fd1504242ff458a19af55d4d2a09e), [`3dfdfeb`](https://github.com/zitadel/nextgen/commit/3dfdfebba5d0ba022a3b4c5621f3a02a9ff8b9ba), [`70dae57`](https://github.com/zitadel/nextgen/commit/70dae57fd8b4256a6be18f69deb633676f25b923), [`36fbcb4`](https://github.com/zitadel/nextgen/commit/36fbcb4e5383a0d6764efc44e9ac6da4e5c8d596), [`a90d598`](https://github.com/zitadel/nextgen/commit/a90d598c4a047f077638f7dc002677eb576e10d3), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`a5e22a9`](https://github.com/zitadel/nextgen/commit/a5e22a99d91417a11dc3bf018aa06c4eab4dbdb0), [`9e1318b`](https://github.com/zitadel/nextgen/commit/9e1318b8eb004534f52593b09bfd5a11a3671eb6), [`717ae39`](https://github.com/zitadel/nextgen/commit/717ae39f47a1f27383e0f4e09d2d32125d5d8f57), [`aacf8d2`](https://github.com/zitadel/nextgen/commit/aacf8d26dba2ef94f18692d4cbe9d2c5009b511e), [`6fcc94c`](https://github.com/zitadel/nextgen/commit/6fcc94cab3fbf1f49d2bf559492cc6622afa8558), [`c205f49`](https://github.com/zitadel/nextgen/commit/c205f49fa0c6c0ea44407da6776cdb6e5dcfdfc9), [`5dbfb0a`](https://github.com/zitadel/nextgen/commit/5dbfb0ac190248326008531f1cdd67cc4527063a), [`8182584`](https://github.com/zitadel/nextgen/commit/8182584001fe2115851022e8f92e696db52ee8be), [`d794e13`](https://github.com/zitadel/nextgen/commit/d794e1337bf2d4bf03b022874c5661642fc45d71), [`fa6d231`](https://github.com/zitadel/nextgen/commit/fa6d231def73a8c6a0f622ba27078feeeeb2abfe), [`c3e8fa4`](https://github.com/zitadel/nextgen/commit/c3e8fa47306d9f286d07303fea977e3f6d910d7d)]:
  - @zitadel/cli@1.0.0-alpha.26
  - @zitadel/api@1.0.0-alpha.26
  - @zitadel/config@1.0.0-alpha.26

## 1.0.0-alpha.25

### Patch Changes

- Updated dependencies [[`46a366f`](https://github.com/zitadel/nextgen/commit/46a366fabf688964b3a62158e6922902f0f0045b), [`4c07937`](https://github.com/zitadel/nextgen/commit/4c0793767753c765a1c84ffb2f93a7504f7522ef), [`3937a77`](https://github.com/zitadel/nextgen/commit/3937a7724380c0e59ff039e946053945a8e6475d), [`025acc6`](https://github.com/zitadel/nextgen/commit/025acc68028216d982d88771e372ef99aacf1d54), [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d), [`4c07937`](https://github.com/zitadel/nextgen/commit/4c0793767753c765a1c84ffb2f93a7504f7522ef), [`8c08f48`](https://github.com/zitadel/nextgen/commit/8c08f4873fe468b0dabfb1b668f85a31c3f142f7), [`0ca8019`](https://github.com/zitadel/nextgen/commit/0ca80197fedb2755964617d9fe5f17e08b1cb95b), [`79527ed`](https://github.com/zitadel/nextgen/commit/79527edba346d39fd43502eb4357d3d19a77ad2d), [`6aca9bb`](https://github.com/zitadel/nextgen/commit/6aca9bb9afcb6e2b33f9e5e5cf5af6c1319d4fe1), [`6821cc6`](https://github.com/zitadel/nextgen/commit/6821cc62356ef75cce936907d203470f35cd1a9a), [`7f95a7b`](https://github.com/zitadel/nextgen/commit/7f95a7b8edb55d7f15c1192f4567a74ee0be7195), [`77369ca`](https://github.com/zitadel/nextgen/commit/77369ca215600478d8f56740406ce9f52cf09d00), [`7897a77`](https://github.com/zitadel/nextgen/commit/7897a77cd7963591827bf1427574f0bb0b2df827), [`faccf02`](https://github.com/zitadel/nextgen/commit/faccf02136ff713718e103b18d4128e5a665d02e), [`c363d18`](https://github.com/zitadel/nextgen/commit/c363d1809bf2b8032178ea04e031d50cc365f71b), [`67461ef`](https://github.com/zitadel/nextgen/commit/67461efbc0db36d4771af85f09cdc5219e49a5a5), [`790ce8e`](https://github.com/zitadel/nextgen/commit/790ce8eb90ba043574f5822216e88de89b5767c9), [`46a366f`](https://github.com/zitadel/nextgen/commit/46a366fabf688964b3a62158e6922902f0f0045b), [`b208b0c`](https://github.com/zitadel/nextgen/commit/b208b0c7635b7c146c0fa7294ead08c92eba6cd2), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010), [`0269f56`](https://github.com/zitadel/nextgen/commit/0269f56e8299584b20e5815cf9b8d3c84ae65010), [`b44b907`](https://github.com/zitadel/nextgen/commit/b44b907bd50fd244440999b8386a79d132b58f1c)]:
  - @zitadel/cli@1.0.0-alpha.25
  - @zitadel/api@1.0.0-alpha.25
  - @zitadel/config@1.0.0-alpha.25

## 1.0.0-alpha.24

### Patch Changes

- Updated dependencies [[`6524178`](https://github.com/zitadel/nextgen/commit/6524178cc74251da3d454451fdef45063fabce86), [`91b1eb6`](https://github.com/zitadel/nextgen/commit/91b1eb653fc00633cf64e9d93c9edf73e3687933), [`1a05521`](https://github.com/zitadel/nextgen/commit/1a0552186fe99b0af17a5dc4ffed02ddf2b4c222), [`b633a22`](https://github.com/zitadel/nextgen/commit/b633a22c5d2ee8957255dff6b836caab36c676ce), [`4bea70a`](https://github.com/zitadel/nextgen/commit/4bea70a7244b44e62476e6dd2dc6b8e4a7bd1a45), [`0a82bb1`](https://github.com/zitadel/nextgen/commit/0a82bb1e66f5d66b7d256389fb503939563b8eaa), [`e61c854`](https://github.com/zitadel/nextgen/commit/e61c8545f06ce9ebe25e7f2e0d344cb6f8efb0d0), [`f2e81dd`](https://github.com/zitadel/nextgen/commit/f2e81dd84af7e47c06c084365dea983ee59a305b), [`7165d73`](https://github.com/zitadel/nextgen/commit/7165d73f8d13f8f4aac94858ee5e918b5700c773)]:
  - @zitadel/config@1.0.0-alpha.24
  - @zitadel/api@1.0.0-alpha.24
  - @zitadel/cli@1.0.0-alpha.24

## 1.0.0-alpha.23

### Patch Changes

- Updated dependencies [[`48351c4`](https://github.com/zitadel/nextgen/commit/48351c4fa3cc16429a3cfcee1bcd2ea290399ed6), [`3a10eb6`](https://github.com/zitadel/nextgen/commit/3a10eb61dd7e597ccd5b62d8a39453fb7645673e), [`f8c5a24`](https://github.com/zitadel/nextgen/commit/f8c5a24aa87015e722f2f6ecfb276b839d46f4de), [`40025fe`](https://github.com/zitadel/nextgen/commit/40025feb3d9a7154db7d1348043248dbd42f5d6c), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`93cac33`](https://github.com/zitadel/nextgen/commit/93cac336402cae09a3e6dfb8622556d13794ab71), [`a41c594`](https://github.com/zitadel/nextgen/commit/a41c5949c38baf6e501d9809ddd00f6be0838093), [`116e037`](https://github.com/zitadel/nextgen/commit/116e037eda29800c43ac18a00b20525c48878173), [`24cecf1`](https://github.com/zitadel/nextgen/commit/24cecf15ac26ff35a566622185a494dbec50440a), [`1feea7d`](https://github.com/zitadel/nextgen/commit/1feea7d9fceb633a2011ddf706fc904e3a595b71), [`a5a9046`](https://github.com/zitadel/nextgen/commit/a5a9046058e0cb92fc3d95e87de3458b5f77af96), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9), [`583a8ed`](https://github.com/zitadel/nextgen/commit/583a8ed0c6142539539eb6e082de8dbfe11a3246), [`f118796`](https://github.com/zitadel/nextgen/commit/f118796f01af9e90be00f3313f1f9fc5ab407b4b), [`6c3f4a3`](https://github.com/zitadel/nextgen/commit/6c3f4a35e6466e9335ebb00b9943902faef8f2f8), [`84d1c4b`](https://github.com/zitadel/nextgen/commit/84d1c4b7dc636dc4439c0ee7a21eee8ecad44f36), [`205cef5`](https://github.com/zitadel/nextgen/commit/205cef525ee26250b652ee40f0b35622dc05caea), [`85fb5ab`](https://github.com/zitadel/nextgen/commit/85fb5abc1edd8699b86898e57d31c4938a6228a5), [`b0e0f02`](https://github.com/zitadel/nextgen/commit/b0e0f02ee5c3ad022695a04c8da36ef891289c0b), [`8fc4472`](https://github.com/zitadel/nextgen/commit/8fc44720d0b93f6d5450bff85cb8ed984712156a), [`c63a477`](https://github.com/zitadel/nextgen/commit/c63a4774039438c43385a2fb410ea914518d3f14), [`b70e520`](https://github.com/zitadel/nextgen/commit/b70e52035b433e7c3293c54be43352bb59e78dc2), [`ce3c67c`](https://github.com/zitadel/nextgen/commit/ce3c67c10b7ef7f20a30335fedb07325b6146cad), [`1162dc9`](https://github.com/zitadel/nextgen/commit/1162dc91c274fcd96bf3dada5b474356242cc1b9)]:
  - @zitadel/cli@1.0.0-alpha.23
  - @zitadel/api@1.0.0-alpha.23
  - @zitadel/config@1.0.0-alpha.23

## 1.0.0-alpha.22

### Patch Changes

- Updated dependencies [[`893364c`](https://github.com/zitadel/nextgen/commit/893364c538f8468114510bfbdaac5cc2966d6395), [`c7c737a`](https://github.com/zitadel/nextgen/commit/c7c737a32dd62368161db2ab90d93af800c07198), [`82186ce`](https://github.com/zitadel/nextgen/commit/82186ce7da8dd96cd0f178a3a7c9994d7ee00cea), [`af21963`](https://github.com/zitadel/nextgen/commit/af21963a99d6f827699249fa524fbc64f2e6baab)]:
  - @zitadel/cli@1.0.0-alpha.22
  - @zitadel/config@1.0.0-alpha.22
  - @zitadel/api@1.0.0-alpha.22

## 1.0.0-alpha.21

### Patch Changes

- Updated dependencies [[`a24ec4d`](https://github.com/zitadel/nextgen/commit/a24ec4daac1c265a1263697ffbd3744873069d9a), [`a59b288`](https://github.com/zitadel/nextgen/commit/a59b288e4e52a3274c1ab4b5e4c241f1083aac6b), [`7a06425`](https://github.com/zitadel/nextgen/commit/7a06425a1b30a448bf05da8d870bd4570d304060)]:
  - @zitadel/cli@1.0.0-alpha.21
  - @zitadel/api@1.0.0-alpha.21
  - @zitadel/config@1.0.0-alpha.21

## 1.0.0-alpha.20

### Minor Changes

- [#905](https://github.com/zitadel/nextgen/pull/905) [`401655b`](https://github.com/zitadel/nextgen/commit/401655b74305ef7ef7178549395378ddfb7c77fc) Thanks [@fforootd](https://github.com/fforootd)! - Boot-captured credentials are now a documented contract on the instance
  handle. `handle.projectSecret` and `handle.previewSecret` are captured the
  one time the server mints them at provisioning, and a new `handle.platform`
  slot reserves the upcoming platform-plane credentials (platform project id
  and publishable key) — fixtures written against it today won't churn when
  platform provisioning ships; until then the slot stays unset, and further
  platform credentials will join it as optional fields once their design
  lands. `AppEnvTemplate` now accepts only the handle's string fields, so
  mapping a structured field into an env var fails at compile time instead of
  at app boot, and handshake files reject malformed `platform` blocks on read
  with the offending field named.

### Patch Changes

- Updated dependencies [[`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b), [`0a9a5af`](https://github.com/zitadel/nextgen/commit/0a9a5afd0336382ca8ebef9c646f09acde2d7ada), [`4a8d546`](https://github.com/zitadel/nextgen/commit/4a8d546d8abd6902f2e19c50e8b980f91451bbfd), [`1ef3c32`](https://github.com/zitadel/nextgen/commit/1ef3c32fd6fa7091f2300fa9e210f43040dbd143), [`19fc783`](https://github.com/zitadel/nextgen/commit/19fc7835e23d04da9c458bda2fda39c4aa9dbc00), [`de7534a`](https://github.com/zitadel/nextgen/commit/de7534aa6a140e9ea32173a59694c71e61214e7b)]:
  - @zitadel/cli@1.0.0-alpha.20
  - @zitadel/config@1.0.0-alpha.20
  - @zitadel/api@1.0.0-alpha.20

## 0.1.0-alpha.19

### Minor Changes

- [#857](https://github.com/zitadel/nextgen/pull/857) [`009fd77`](https://github.com/zitadel/nextgen/commit/009fd774f7f59bf3cf319b9753ac81b17ac7c873) Thanks [@fforootd](https://github.com/fforootd)! - `withZitadel()` now accepts suites with no app server of their own: omit `app`
  and it generates only the instance entry, for tests that drive the surfaces
  the Zitadel binary serves itself (`/ui/console/`, `/ui/login/`). `appOrigin`
  must then be the instance's own local origin. Existing configs are unaffected.

  The `zitadel` worker fixture now waits for the handshake file instead of
  reading it once, and runs automatically for every worker: the instance's
  health endpoint answers before bootstrap finishes writing the handshake, a
  gap that app-less suites could hit — with `auto`, even tests that use no
  fixture start against the fully bootstrapped instance.

### Patch Changes

- [#856](https://github.com/zitadel/nextgen/pull/856) [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344) Thanks [@fforootd](https://github.com/fforootd)! - The package documentation now matches what the packages actually do. The Next and Nuxt guides drop the removed `api-base` attribute in favor of `configureZitadel()` and the `project` property; the Nuxt guide documents the Nuxt module (what `zitadel setup` wires) with its real options and the `useAuth()` / `useZitadelProject()` composables, alongside the hand-rolled middleware path with its full option set. `@zitadel/sdk-core` and `@zitadel/api` gain real documentation of their entry points, `@zitadel/config` gains a package README, and the SPA guides document the `ZitadelSession` card and point local no-proxy experiments at the local runtime's actual default port (8080). The flow-editing guide copied into `.zitadel/flows/` no longer suggests cross-flow `switch`/`pivot` transitions, which the runtime does not execute yet, and API examples use the real prefixed ID format (`proj_…`, `team_…`) instead of a retired naming scheme.

- [#858](https://github.com/zitadel/nextgen/pull/858) [`91738b9`](https://github.com/zitadel/nextgen/commit/91738b93e445fc3dd3731a04f76fb3de24436cdb) Thanks [@fforootd](https://github.com/fforootd)! - The embedded console and the test kit's `seedUser` follow the flat-by-id management contract: path-id operations (get/delete user, list passkeys, set password, get schema, get flow definition, get/update team) no longer send a `project_id` query parameter — the server resolves the scope from the resource id itself.

- Updated dependencies [[`c2888bd`](https://github.com/zitadel/nextgen/commit/c2888bdfd3c2a21fefd76a9b7fa80507d97cd88b), [`61a0eee`](https://github.com/zitadel/nextgen/commit/61a0eee0abb310a834d94b72a74f351035021be8), [`79f5ce1`](https://github.com/zitadel/nextgen/commit/79f5ce1db6b36baab85944a667072f1936880704), [`18ed11e`](https://github.com/zitadel/nextgen/commit/18ed11e03f33ef76c4bcf0f4814f9a5c7de6d640), [`b17b2c9`](https://github.com/zitadel/nextgen/commit/b17b2c9fb3fae00f99a1864d37f3b51142ea4344), [`41f6a0a`](https://github.com/zitadel/nextgen/commit/41f6a0a7c60e28a9adecfa9d72b964a305f7ba3d), [`ff6ab36`](https://github.com/zitadel/nextgen/commit/ff6ab36b69af5331dc3d10591789ba081757c68b), [`fc3d154`](https://github.com/zitadel/nextgen/commit/fc3d154f2fabb722c6f94633fd6c10bc60d0a657), [`e26f376`](https://github.com/zitadel/nextgen/commit/e26f37617f5d3a3f92f00c07aad89a98ee9d754f), [`4e04e5f`](https://github.com/zitadel/nextgen/commit/4e04e5fb2a9585669b75d2b188b0966bfb23f4e7), [`9ef7096`](https://github.com/zitadel/nextgen/commit/9ef709667f1a6f7bd5126491bf4039a34a43a792), [`3818717`](https://github.com/zitadel/nextgen/commit/3818717d9fd079828b742adf6624955e80966308), [`fb05da1`](https://github.com/zitadel/nextgen/commit/fb05da12e35ed586ccd65aa767b8bb06f1f16ad8), [`f1049fd`](https://github.com/zitadel/nextgen/commit/f1049fd1b07086ffd070ecdd0b2d80958efd72f2), [`46e3bd7`](https://github.com/zitadel/nextgen/commit/46e3bd74a2f4000d620997500e119f2b7b1941de), [`37e9cb9`](https://github.com/zitadel/nextgen/commit/37e9cb903943d34eebadfb44457872892f296823), [`433f81c`](https://github.com/zitadel/nextgen/commit/433f81cffc3e3e8499c555aa45b2a45aa557916f)]:
  - @zitadel/config@0.1.0-alpha.19
  - @zitadel/cli@0.1.0-alpha.19
  - @zitadel/api@0.1.0-alpha.19

## 0.1.0-alpha.18

### Minor Changes

- [#692](https://github.com/zitadel/nextgen/pull/692) [`dba98cc`](https://github.com/zitadel/nextgen/commit/dba98cce811830e9d59a0279b39b233341e5e464) Thanks [@fforootd](https://github.com/fforootd)! - Publish `@zitadel/testing`, the test-kit for seeded ephemeral local Zitadel
  instances. `startLocalZitadel()` boots the real server (binary runtime +
  embedded Postgres, no Docker) from test code and bootstraps a project with the
  default login flow; `withZitadel()` generates the Playwright `webServer`
  entries that boot the instance and your app without wrapper scripts; the seed
  API mints password users per test (`seed.user()`), unused identities for
  registration specs (`seed.identity()`), and headless sessions so tests start
  past login (`seed.session()`, `authenticatedPage`). macOS/Linux; alpha, like
  the rest of the train.

- [#704](https://github.com/zitadel/nextgen/pull/704) [`f0bc6b4`](https://github.com/zitadel/nextgen/commit/f0bc6b4c12bb5ba9cf83df5ccbce9521ca5d0e45) Thanks [@fforootd](https://github.com/fforootd)! - Add login-flow ceremony helpers to the Playwright entry: `loginWithPassword`,
  `registerWithPassword`, `registerWithPasskey`, and `loginWithPasskey` drive
  the `<zitadel-login>` widget through complete auth journeys on its documented
  automation hooks (locale-independent testids, not translated texts), with
  `flowAction`/`flowField` and `clickFlowAction`/`fillFlowField` as
  locator-level escape hatches for custom flows. The ceremonies branch only on
  what the flow renders — extra registration fields via `profile` entries — and
  leave app-state assertions to the caller.

- [#697](https://github.com/zitadel/nextgen/pull/697) [`312baab`](https://github.com/zitadel/nextgen/commit/312baab883390f5c5063400363cf2e0bbd1e4f17) Thanks [@fforootd](https://github.com/fforootd)! - Add `enableVirtualPasskey(page)` and the on-demand `passkey` Playwright
  fixture to the test-kit: a CDP virtual authenticator (platform authenticator,
  discoverable credentials, automatic user presence) that lets tests complete
  real passkey registration and login ceremonies headlessly, plus
  `credentialCount()` for asserting credential reuse. Chromium projects only,
  and the app under test needs an origin WebAuthn accepts as a relying-party
  ID: HTTPS, or `http://localhost` for local tests — raw IP origins are
  invalid.

### Patch Changes

- [#715](https://github.com/zitadel/nextgen/pull/715) [`cd99b80`](https://github.com/zitadel/nextgen/commit/cd99b80e865679a26b5541d0f142508b8fa87eaa) Thanks [@fforootd](https://github.com/fforootd)! - Escape control characters in flow action names before CSS attribute-selector
  interpolation, following the CSSOM string-serialization rules. Previously only
  quotes and backslashes were escaped, so an action name containing a newline or
  other control character could invalidate `flowAction`'s whole selector union.
- Updated dependencies [[`5208d86`](https://github.com/zitadel/nextgen/commit/5208d863015f78c9618317398ceda1e959c13296), [`7120ce3`](https://github.com/zitadel/nextgen/commit/7120ce328eb9c63bbc6ff0bad0465c7f1f49e602), [`a1d01cd`](https://github.com/zitadel/nextgen/commit/a1d01cd1f384515929216ae019658b30dae91504), [`48effc9`](https://github.com/zitadel/nextgen/commit/48effc9e728dbe11ce45efe6572fe5da48ee0465), [`ff66683`](https://github.com/zitadel/nextgen/commit/ff66683eeb0daa3a12e7d11fed01076ac8c2ba58), [`7ea32f8`](https://github.com/zitadel/nextgen/commit/7ea32f82b582e37944535b537940f035bdda8cde), [`e80bfb3`](https://github.com/zitadel/nextgen/commit/e80bfb34d3e9d2332eb2424dc8537f42b48c3ad8), [`2c63b47`](https://github.com/zitadel/nextgen/commit/2c63b47c025e1255683b0b8cd2c48a3e25f79b3a), [`1f66979`](https://github.com/zitadel/nextgen/commit/1f6697956ee81a5a28812905283ddb94f649250f), [`9eaa610`](https://github.com/zitadel/nextgen/commit/9eaa61022101b4af1fa8bac77864fee22486c2f7), [`b37f23b`](https://github.com/zitadel/nextgen/commit/b37f23bc68cce7ba2ed0f0c2aac081de73f1c70d), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c), [`d2bca36`](https://github.com/zitadel/nextgen/commit/d2bca36bdaa09168363e8e581cc4f0ef5db7eeb8), [`e0b8d3d`](https://github.com/zitadel/nextgen/commit/e0b8d3d66356f80d658198edccca3d6d77077c29), [`97470b2`](https://github.com/zitadel/nextgen/commit/97470b2d51fdf815463336ffe7999f864e510f13), [`e58a4c1`](https://github.com/zitadel/nextgen/commit/e58a4c1161d11d519d04cb944ab2875270ddc8c2), [`4b984af`](https://github.com/zitadel/nextgen/commit/4b984afbbde622b6f86d90ff327f4b21f9526785), [`40c8537`](https://github.com/zitadel/nextgen/commit/40c8537efc12203fce05855b9536500a4a78621a), [`121e227`](https://github.com/zitadel/nextgen/commit/121e22776713f8972d2967f7b23c404c93f659c0), [`418457f`](https://github.com/zitadel/nextgen/commit/418457f7407c712f3ff02b30df014fbf12e03d23), [`1348cca`](https://github.com/zitadel/nextgen/commit/1348ccacaf1ecee056c9a6c7b9b9543ad1e2fdc1), [`77220eb`](https://github.com/zitadel/nextgen/commit/77220ebca4c81e78a1b43e103d3405f2acb5a10a), [`e375e18`](https://github.com/zitadel/nextgen/commit/e375e1811b9d03ceae8b517cf2230f52957e8a5c), [`1395911`](https://github.com/zitadel/nextgen/commit/1395911519a40ceb4e06e8b68729376553d2768d), [`cb42772`](https://github.com/zitadel/nextgen/commit/cb427725b28a650739c5c86e72187f3df1529570), [`560ebf0`](https://github.com/zitadel/nextgen/commit/560ebf0b8a50bf378a4e011343f43ff3688a3efe), [`612c2e7`](https://github.com/zitadel/nextgen/commit/612c2e7e8343f6c12e6d7354374b3446c1b5c182), [`f2cec14`](https://github.com/zitadel/nextgen/commit/f2cec1417437c4f7d33dc4bd2281b802cfebe406), [`41a2de2`](https://github.com/zitadel/nextgen/commit/41a2de240cb446cd12b438a442a55e7b90287e80), [`53d46fe`](https://github.com/zitadel/nextgen/commit/53d46fe3df8f93184e05582f934ecfc26d282564), [`2cf426e`](https://github.com/zitadel/nextgen/commit/2cf426e0bbe9d27059d748f16272bd1674408dc0), [`2975c4d`](https://github.com/zitadel/nextgen/commit/2975c4dabec68ac1a8569d6a34960de50dced1b8), [`2ece0b1`](https://github.com/zitadel/nextgen/commit/2ece0b1242b07b7e369668bd4d313b44d56e553c)]:
  - @zitadel/cli@0.1.0-alpha.18
  - @zitadel/api@0.1.0-alpha.18
  - @zitadel/config@0.1.0-alpha.18
