# Content Security Policy for the docs and website

The docs and website share the console's origin. A script on either site
can act with a signed-in user's session. Both sites enforce a
`Content-Security-Policy` (CSP) that allows inline scripts by **SHA-256 hash
per page**. Pages stay prerendered and the CDN serves them without a render
on each request.

## How the build enforces it

Keep the [docs](../../../apps/docs/csp-adapter.mjs) and
[website](../../../apps/website/csp-adapter.mjs) adapters in sync below
`pagePolicy`. Each wraps Vercel's adapter from `NEXT_ADAPTER_PATH`.

1. Hash the inline scripts in the final HTML. Next.js includes the build ID
   in the React Server Components payload, so identical commits can produce
   different hashes. Theme scripts and Suspense reveals need coverage too.
2. Append each page's header rule after the fallback in both Vercel routing
   and the `next start` routes manifest. A policy in `initialHeaders` or
   `.meta` adds a second header. Browsers enforce both, so the fallback
   would still block the page's scripts.
3. Replace the catch-all policy with the prerendered 404's hashes so the
   search, sidebar and theme work on unknown URLs. Keep unknown docs slugs
   on that static 404. If the build omits it, `script-src 'none'` stays
   in force and hydration checks fail.

Keep `https://vercel.live` for the toolbar script and frame. The
[docs worker](../../../apps/docs/next.config.mjs) needs its own base policy
because it forwards unmocked requests with `fetch()`. Both sites report
violations to `/csp-report`.

## Verification

Check a production build and a [Vercel deployment](../../runbooks/cloud.md#checking-a-deployment-by-hand).
`next dev` uses the base policy without prerender hashes.

- The [docs](../../../apps/docs/tests/pages.spec.ts) and
  [website](../../../e2e/console/src-deployment/routes.spec.ts) suites compare
  inline scripts with the **enforced** header on each page.
- Browser tests check [docs hydration and inline blocking](../../../apps/docs/tests/site.browser.spec.ts),
  [live examples](../../../apps/docs/tests/examples.browser.spec.ts) and the
  [website](../../../e2e/console/src-deployment/website.browser.spec.ts),
  including navigation and the 404s.

## Why hashes

In the [October 2026 evaluation](https://github.com/zitadel/nextgen/blob/b43246de7a1c7de522b8b1e94531623c9f020d4b/docs/design/cloud/csp-docs-and-website.md)
on Next.js 16.4.1, hashing 276 prerenders added 0.34 s to the docs build.
All 274 pages listed in `llms.txt` served the expected hashes.

| Page | CDN hit | Warm nonce render | Cold nonce render |
| --- | ---: | ---: | ---: |
| Docs API operation | 37 ms | 117 ms | 5.0 s |
| Docs API errors | 41 ms | 411 ms | — |
| Website home | 22 ms | 74 ms | 1.7 s |

Times exclude TLS. Warm figures are medians of 8–12 requests from San
Francisco to `sfo1`. Cold figures are single requests after 25 idle minutes.

Nonces required per-request rendering, an estimated 1.9 million extra
invocations and $17–21 per month, mostly for deployment checks. On Vercel
the enforced request header also hid the proxy's report-only nonce from
Next.js. Only the theme script received it. The changelog reads the
repository at build time, which also favors static HTML. Next.js
`experimental.sri` covered external scripts only.
