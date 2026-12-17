import type { Metadata } from "next";
import { links } from "../links";
import { CLASSIC, PRODUCT, TWO_PRODUCTS } from "../message";
import { pageMetadata } from "../page-metadata";
import { Part, TitleBlock } from "../sections";
import { SiteFooter } from "../site-footer";
import { SiteHeader } from "../site-header";
import { CARD } from "../stills";
import { FILLED, LINK, OUTLINED } from "../two-products";

const title = `${CLASSIC}: proven identity infrastructure`;
const description = `${CLASSIC}, formerly Zitadel v4: enterprise SSO, SAML, SCIM and multi-tenant organizations, in Zitadel Cloud or on your servers. Fully supported.`;

export const metadata: Metadata = pageMetadata(title, description);

// Everything a Classic customer already uses, in one row. Each lives on
// zitadel.com or GitHub, where their links and bookmarks already point.
const YOURS: readonly { name: string; line: string; href: string }[] = [
  { name: "Sign in", line: "Zitadel Cloud portal", href: links.classicSignIn },
  { name: "Docs", line: "zitadel.com/docs", href: links.classicDocs },
  { name: "Pricing", line: "Free, Pro and Enterprise", href: links.classicPricing },
  { name: "Status", line: "Cloud availability", href: links.classicStatus },
  { name: "Releases", line: "What each version changes", href: links.classicReleases },
  { name: "Support", line: "Talk to our team", href: links.contact },
];

// Classic's features by area, as zitadel.com describes them.
// TODO: confirm the list with the product team.
const FEATURES: readonly { area: string; items: readonly [string, string][] }[] = [
  {
    area: "Sign-in",
    items: [
      ["Passkeys and MFA", "Strong sign-in out of the box"],
      ["Identity providers", "Google, Microsoft, LDAP and more"],
      ["Hosted login", "Brandable and ready to use"],
    ],
  },
  {
    area: "B2B and enterprise",
    items: [
      ["Organizations", "Multi-tenancy for your customers"],
      ["SAML, OpenID Connect and OAuth 2.0", "The standards large customers ask for"],
      ["SCIM", "Provisioning from your customers' directories"],
    ],
  },
  {
    area: "Operations",
    items: [
      ["Console and APIs", "Manage everything by hand or in code"],
      ["Actions", "Your own logic in the sign-in flow"],
      ["Audit trail", "Every change recorded"],
      ["Cloud with SLA, or self-hosted", "Your choice of where it runs"],
    ],
  },
];

// Classic's overview: who it is for, its customers' links first, its
// features, our commitment, and one gentle pointer to the other product.
export default function ClassicPage() {
  return (
    <>
      <SiteHeader current="classic" />
      <main>
        <TitleBlock name={CLASSIC} title="Proven identity infrastructure. Fully supported." />
        <section className="px-6 pt-4">
          <div className="mx-auto flex max-w-6xl flex-col gap-6">
            <p className="max-w-2xl text-pretty text-lg text-text-secondary leading-8">
              The Zitadel you know, formerly Zitadel v4. Enterprise SSO, SAML, SCIM and multi-tenant
              organizations, configured through the console and APIs, in Zitadel Cloud or on your
              own servers.
            </p>
            <div className="flex flex-wrap gap-3">
              <a href={links.classicSite} className={FILLED}>
                Start with Zitadel Cloud
              </a>
              <a href={links.contact} className={OUTLINED}>
                Talk to us
              </a>
            </div>
          </div>
        </section>

        <Part id="yours" title="Already a customer? Everything you use, in one place." wide>
          <div className="grid gap-3 sm:grid-cols-3 lg:grid-cols-6">
            {YOURS.map(({ name, line, href }) => (
              <a
                key={name}
                href={href}
                className={`${CARD} flex flex-col gap-1 p-4 transition-colors hover:bg-tint/[0.04]`}
              >
                <span className="font-medium text-text-primary leading-6">{name}</span>
                <span className="text-sm text-text-secondary leading-6">{line}</span>
              </a>
            ))}
          </div>
        </Part>

        <Part id="features" title="Identity for teams that need it in production today." wide>
          <div className="grid gap-4 md:grid-cols-3">
            {FEATURES.map(({ area, items }) => (
              <section key={area} className={`${CARD} flex flex-col gap-4 p-6`}>
                <h3 className="font-heading text-lg text-text-primary leading-7">{area}</h3>
                <ul className="flex flex-col gap-3">
                  {items.map(([name, line]) => (
                    <li key={name}>
                      <span className="block font-medium text-text-primary leading-6">{name}</span>
                      <span className="block text-sm text-text-secondary leading-6">{line}</span>
                    </li>
                  ))}
                </ul>
              </section>
            ))}
          </div>
        </Part>

        <Part id="commitment" title="We keep supporting it." wide>
          <div className="grid gap-4 md:grid-cols-2">
            {/* From the public roadmap (zitadel.com/docs/product/roadmap). */}
            <div className={`${CARD} flex flex-col gap-3 p-6 md:p-8`}>
              <p className="text-pretty text-lg text-text-primary leading-8">
                {CLASSIC} gets security updates, fixes for critical customer issues and targeted
                improvements for at least 12 months.
              </p>
              <p className="text-sm text-text-secondary leading-6">{TWO_PRODUCTS}</p>
            </div>
            <div className={`${CARD} flex flex-col gap-3 p-6 md:p-8`}>
              <p className="text-pretty text-lg text-text-primary leading-8">
                Starting something new with coding agents? Take a look at {PRODUCT}.
              </p>
              <p className="text-sm text-text-secondary leading-6">
                <a href={links.chooseVersion} className={LINK}>
                  Compare the two products
                </a>
              </p>
            </div>
          </div>
        </Part>
      </main>
      <SiteFooter />
    </>
  );
}
