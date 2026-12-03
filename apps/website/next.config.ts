import { fileURLToPath } from "node:url";

import type { NextConfig } from "next";

// The share of page loads that send Speed Insights (app/layout.tsx), from 0
// (none) to 1 (every one, the default when unset); set per environment on
// Vercel. A value outside 0–1 fails the build rather than reaching the
// browser unnoticed.
const sampleRate = process.env.WEBSITE_SPEED_INSIGHTS_SAMPLE_RATE;
if (sampleRate && !(Number(sampleRate) >= 0 && Number(sampleRate) <= 1)) {
  throw new Error(
    `WEBSITE_SPEED_INSIGHTS_SAMPLE_RATE must be a number from 0 to 1, got "${sampleRate}".`,
  );
}

const policy = (directives: string[]) => directives.join("; ");
const enforcedPolicy = [
  // csp-adapter.mjs replaces this fallback with the prerendered 404's policy,
  // and gives each prerendered page's URL its own, both with script hashes.
  // Scriptless stays if the build prerendered no 404.
  // next dev has no prerender adapter and needs its development runtime.
  ...(process.env.NODE_ENV === "development"
    ? []
    : [
        "default-src 'self'",
        "script-src 'none'",
        "style-src 'self' 'unsafe-inline'",
        "img-src 'self' data:",
        "connect-src 'self'",
        "frame-src 'none'",
        "form-action 'self'",
      ]),
  "object-src 'none'",
  "base-uri 'self'",
  "frame-ancestors 'none'",
  "report-uri /csp-report",
];

// The cloud routes /, /_next/* and the favicons (/favicon.ico, /favicons/*)
// to this app (repo-root vercel.json), so it needs no base path or asset
// prefix: its other assets already load from /_next/.
const config: NextConfig = {
  reactStrictMode: true,
  // The commit the cloud deploys, which every analytics event reports as
  // website_version (app/analytics.ts); empty outside Vercel.
  env: { WEBSITE_VERSION: process.env.VERCEL_GIT_COMMIT_SHA ?? "" },
  // Keeps `next dev` from writing Next's agent rules into AGENTS.md when an
  // AI coding agent runs it (apps/AGENTS.md).
  agentRules: false,
  // Adds each prerendered page's enforced policy, with its inline
  // scripts' hashes, once the build has written the page.
  adapterPath: fileURLToPath(new URL("./csp-adapter.mjs", import.meta.url)),
  // How to report a vulnerability (RFC 9116): zitadel.com's file, which the
  // repo-root SECURITY.md names the definitive source, so this host keeps no
  // copy of its own to fall out of date or past its Expires.
  async redirects() {
    return [
      // The short addresses zitadel.com has always had, for the community,
      // the trust center, open roles and the disclosure policy: at launch this
      // site answers zitadel.com, so it keeps them.
      { source: "/chat", destination: "https://discord.gg/zitadel", permanent: false },
      { source: "/discord", destination: "https://discord.gg/zitadel", permanent: false },
      { source: "/trust", destination: "https://trust.zitadel.com", permanent: true },
      { source: "/careers", destination: "https://jobs.zitadel.com", permanent: false },
      { source: "/jobs", destination: "https://jobs.zitadel.com", permanent: false },
      {
        source: "/vulnerability",
        destination:
          "https://trust.zitadel.com/resources?s=aw085mxrel3icmbmkphns3&name=zitadel-vulnerability-disclosure-policy",
        permanent: true,
      },
      // The phase pages the site had before its feature pages took them
      // over: the quickstart moved to the docs, the rest to the feature
      // that tells it now (app/platform.ts).
      { source: "/get-started", destination: "/docs/get-started/quickstart", permanent: true },
      { source: "/operate", destination: "/platform/releases", permanent: true },
      { source: "/investigate", destination: "/platform/events", permanent: true },
      { source: "/govern", destination: "/platform/agent-identity", permanent: true },
      // The overview of every feature went: the front page's section 02 lists
      // them.
      { source: "/platform", destination: "/#what-you-get", permanent: true },
      // The page's first name, before it was about every way to sign in.
      {
        source: "/platform/passkeys-and-passwords",
        destination: "/platform/sign-in-methods",
        permanent: true,
      },
      // Teams became Multi-tenancy's page, and the Solutions menu went: B2B
      // is the Multi-tenancy page now, and B2C's story leads Sign-in methods.
      { source: "/platform/teams", destination: "/platform/multi-tenancy", permanent: true },
      { source: "/solutions/b2b", destination: "/platform/multi-tenancy", permanent: true },
      { source: "/solutions/b2c", destination: "/platform/sign-in-methods", permanent: true },
      // Two pages took clearer names: a customer's own provider is Enterprise
      // SSO, and who may change the project is Project access.
      {
        source: "/platform/single-sign-on",
        destination: "/platform/enterprise-sso",
        permanent: true,
      },
      {
        source: "/platform/permissions",
        destination: "/platform/project-access",
        permanent: true,
      },
    ];
  },
  async headers() {
    // Every response, the pages' and the other routes'. On the cloud's host
    // the website shares an origin with the API and the console, so a script
    // that runs here acts with a signed-in user's session.
    return [
      {
        source: "/:path*",
        headers: [
          // The prerendered 404's hash policy once csp-adapter.mjs has run;
          // a prerendered page's URL gets its own (enforcedPolicy).
          { key: "Content-Security-Policy", value: policy(enforcedPolicy) },
        ],
      },
    ];
  },
};

export default config;
