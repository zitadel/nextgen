import type { Metadata } from "next";
import { StartButtons } from "../cta";
import { links } from "../links";
import { CLASSIC, PRODUCT } from "../message";
import { pageMetadata } from "../page-metadata";
import { Part, TitleBlock } from "../sections";
import { SiteFooter } from "../site-footer";
import { SiteHeader } from "../site-header";
import { CARD } from "../stills";
import { ClassicDoor, LINK } from "../two-products";

const title = `${PRODUCT} pricing`;
const description = `What ${PRODUCT} costs in Zitadel Cloud. Self-hosting is free and open source.`;

export const metadata: Metadata = pageMetadata(title, description);

// The plans. TODO: the prices are not decided yet; each placeholder says so.
const PLANS: readonly { name: string; price: string; line: string }[] = [
  {
    name: "Developer preview",
    price: "[price to decide]",
    line: "Build and try it in our cloud.",
  },
  { name: "Team", price: "[price to decide]", line: "For an app in production." },
  { name: "Enterprise", price: "Talk to us", line: "For larger customers and custom terms." },
  { name: "Self-hosted", price: "Free", line: "Open source, on your own servers." },
];

// This product's plans first, the way to Classic's pricing under them.
export default function PricingPage() {
  return (
    <>
      <SiteHeader current="pricing" />
      <main>
        <TitleBlock name="Pricing" title="Start free. Pay when your app grows." />
        <Part id="plans" title={`${PRODUCT} plans`} wide>
          <div className="flex flex-col gap-6">
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              {PLANS.map(({ name, price, line }) => (
                <div key={name} className={`${CARD} flex flex-col gap-3 p-6`}>
                  <span className="font-medium text-text-primary leading-6">{name}</span>
                  <span className="font-heading text-2xl text-text-primary leading-8">{price}</span>
                  <span className="text-sm text-text-secondary leading-6">{line}</span>
                </div>
              ))}
            </div>
            <StartButtons placement="feature" />
            <ClassicDoor>
              On {CLASSIC}? Its Free, Pro and Enterprise plans stay as they are.{" "}
              <a href={links.classicPricing} className={LINK}>
                See {CLASSIC} pricing
              </a>
              .
            </ClassicDoor>
          </div>
        </Part>
      </main>
      <SiteFooter />
    </>
  );
}
