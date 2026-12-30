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
  // A container image of the app (deploy/cloud/web): `next build` with
  // NEXT_OUTPUT=standalone writes a server that needs no node_modules of the
  // workspace beside it, traced from the repository's root.
  ...(process.env.NEXT_OUTPUT === "standalone" && {
    output: "standalone",
    outputFileTracingRoot: fileURLToPath(new URL("../..", import.meta.url)),
    // The build's commit, so a tab open across a deploy reloads instead of
    // asking the new revision for chunks it lacks (version skew). Vercel sets
    // its own. Turbo passes it through unhashed: a cache hit keeps the ID of
    // the unchanged build it restores.
    deploymentId: process.env.CLOUD_DEPLOYMENT_ID || undefined,
  }),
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
      {
        source: "/.well-known/security.txt",
        destination: "https://zitadel.com/.well-known/security.txt",
        permanent: false,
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
