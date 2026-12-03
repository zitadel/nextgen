import { describe, expect, it } from "vitest";

import { robotsTxt, sitemapXml } from "./crawlers";

describe("robotsTxt", () => {
  it("keeps crawlers off a preview deployment", () => {
    expect(robotsTxt(false)).toBe("User-agent: *\nDisallow: /\n");
  });

  it("lets them into production, but for the API and the apps, and names the sitemap", () => {
    const robots = robotsTxt(true);
    expect(robots).not.toMatch(/^Disallow: \/$/m);
    expect(robots).toMatch(/^Disallow: \/api\/$/m);
    expect(robots).toMatch(/^Sitemap: https:\/\/preview\.zitadel\.com\/sitemap\.xml$/m);
  });
});

describe("sitemapXml", () => {
  const xml = sitemapXml([
    { slug: "newer", date: "2026-11-20T09:30Z" },
    { slug: "older", date: "2026-10-21" },
  ]);

  it("lists every page and entry with an absolute URL", () => {
    const locs = [...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => match[1]);
    expect(locs).toEqual([
      "https://preview.zitadel.com/",
      "https://preview.zitadel.com/platform/sign-in-methods",
      "https://preview.zitadel.com/platform/social-login",
      "https://preview.zitadel.com/platform/embedded-login",
      "https://preview.zitadel.com/platform/user-management",
      "https://preview.zitadel.com/platform/multi-tenancy",
      "https://preview.zitadel.com/platform/enterprise-sso",
      "https://preview.zitadel.com/platform/scim",
      "https://preview.zitadel.com/platform/saml",
      "https://preview.zitadel.com/platform/oauth-server",
      "https://preview.zitadel.com/platform/agent-identity",
      "https://preview.zitadel.com/platform/authorization",
      "https://preview.zitadel.com/platform/project-access",
      "https://preview.zitadel.com/platform/policies",
      "https://preview.zitadel.com/platform/releases",
      "https://preview.zitadel.com/platform/events",
      "https://preview.zitadel.com/platform/self-hosting",
      "https://preview.zitadel.com/changelog",
      "https://preview.zitadel.com/choose-version",
      "https://preview.zitadel.com/zitadel-v4",
      "https://preview.zitadel.com/pricing",
      "https://preview.zitadel.com/contact",
      "https://preview.zitadel.com/about",
      "https://preview.zitadel.com/blog",
      "https://preview.zitadel.com/legal",
      "https://preview.zitadel.com/legal/terms",
      "https://preview.zitadel.com/legal/data-processing-agreement",
      "https://preview.zitadel.com/legal/support-services-annex",
      "https://preview.zitadel.com/legal/privacy",
      "https://preview.zitadel.com/legal/subprocessors",
      "https://preview.zitadel.com/legal/cloud-service",
      "https://preview.zitadel.com/legal/service-levels",
      "https://preview.zitadel.com/legal/support-services",
      "https://preview.zitadel.com/legal/acceptable-use",
      "https://preview.zitadel.com/legal/account-lockout",
      "https://preview.zitadel.com/legal/brand-and-trademark",
      "https://preview.zitadel.com/legal/feature-development",
      "https://preview.zitadel.com/legal/rate-limits",
      "https://preview.zitadel.com/legal/refunds",
      "https://preview.zitadel.com/legal/vulnerability-disclosure",
      "https://preview.zitadel.com/changelog/newer",
      "https://preview.zitadel.com/changelog/older",
    ]);
  });

  it("dates the changelog by its newest entry and each entry by its day", () => {
    expect(xml).toContain(
      "<loc>https://preview.zitadel.com/changelog</loc>\n    <lastmod>2026-11-20</lastmod>",
    );
    expect(xml).toContain(
      "<loc>https://preview.zitadel.com/changelog/older</loc>\n    <lastmod>2026-10-21</lastmod>",
    );
  });
});
