// Zitadel's legal documents, which live in Zitadel v4's docs today
// (zitadel.com/docs/legal). At launch the new docs take /docs over, so each
// moves here, at /legal/<slug>; until its text does, its page is a
// placeholder that links the current one.

const V4_LEGAL = "https://zitadel.com/docs/legal";

export type LegalDocument = { slug: string; title: string; group: string; current: string };

export const LEGAL_GROUPS = ["Agreements", "Privacy", "Service", "Policies"] as const;

export const LEGAL: readonly LegalDocument[] = [
  {
    slug: "terms",
    title: "Terms of service",
    group: "Agreements",
    current: `${V4_LEGAL}/terms-of-service`,
  },
  {
    slug: "data-processing-agreement",
    title: "Data processing agreement",
    group: "Agreements",
    current: `${V4_LEGAL}/data-processing-agreement`,
  },
  {
    slug: "support-services-annex",
    title: "Annex: support services",
    group: "Agreements",
    current: `${V4_LEGAL}/annex-support-services`,
  },
  {
    slug: "privacy",
    title: "Privacy policy",
    group: "Privacy",
    current: `${V4_LEGAL}/policies/privacy-policy`,
  },
  {
    slug: "subprocessors",
    title: "Sub-processors",
    group: "Privacy",
    current: `${V4_LEGAL}/subprocessors`,
  },
  {
    slug: "cloud-service",
    title: "Cloud service description",
    group: "Service",
    current: `${V4_LEGAL}/service-description/cloud-service-description`,
  },
  {
    slug: "service-levels",
    title: "Service levels",
    group: "Service",
    current: `${V4_LEGAL}/service-description/service-level-description`,
  },
  {
    slug: "support-services",
    title: "Support services",
    group: "Service",
    current: `${V4_LEGAL}/service-description/support-services`,
  },
  {
    slug: "acceptable-use",
    title: "Acceptable use policy",
    group: "Policies",
    current: `${V4_LEGAL}/policies/acceptable-use-policy`,
  },
  {
    slug: "account-lockout",
    title: "Account lockout policy",
    group: "Policies",
    current: `${V4_LEGAL}/policies/account-lockout-policy`,
  },
  {
    slug: "brand-and-trademark",
    title: "Brand and trademark policy",
    group: "Policies",
    current: `${V4_LEGAL}/policies/brand-trademark-policy`,
  },
  {
    slug: "feature-development",
    title: "Feature development policy",
    group: "Policies",
    current: `${V4_LEGAL}/policies/feature-development-policy`,
  },
  {
    slug: "rate-limits",
    title: "Rate limit policy",
    group: "Policies",
    current: `${V4_LEGAL}/policies/rate-limit-policy`,
  },
  {
    slug: "refunds",
    title: "Refund policy",
    group: "Policies",
    current: `${V4_LEGAL}/policies/refund-policy`,
  },
  {
    slug: "vulnerability-disclosure",
    title: "Vulnerability disclosure policy",
    group: "Policies",
    current: `${V4_LEGAL}/policies/vulnerability-disclosure-policy`,
  },
];

export function legalPath(slug: string) {
  return `/legal/${slug}`;
}
