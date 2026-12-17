import type { Metadata } from "next";
import { Capabilities } from "../capabilities";
import { skillsCommand } from "../commands";
import { StartButtons } from "../cta";
import { links } from "../links";
import { CLASSIC, PRODUCT } from "../message";
import { pageMetadata } from "../page-metadata";
import { Part, TitleBlock } from "../sections";
import { SiteFooter } from "../site-footer";
import { SiteHeader } from "../site-header";
import { CARD } from "../stills";
import { ClassicDoor, LINK } from "../two-products";

const title = `${PRODUCT}: the product`;
const description = `${PRODUCT}'s features at a glance, everything your agent needs to work with it, and how it compares with ${CLASSIC}.`;

export const metadata: Metadata = pageMetadata(title, description);

// What your agent can be handed, or finds on its own: each a name, what it
// is for, and the way to it.
const FOR_AGENTS: readonly { name: string; line: string; code?: string; href: string }[] = [
  {
    name: "Skills",
    line: "Teach your coding agent how to add sign-in, SSO and more.",
    code: skillsCommand,
    href: links.quickstart,
  },
  {
    name: "MCP server",
    line: "Connect your agent to a running project to look up users, sign-ins and changes.",
    href: links.connectAgent,
  },
  {
    name: "llms.txt",
    line: "An index of the site and the docs, written for agents.",
    code: "/llms.txt",
    href: links.llms,
  },
  {
    name: "Every docs page as Markdown",
    line: "The docs' index lists each page's Markdown address.",
    code: "/docs/llms.txt",
    href: "/docs/llms.txt",
  },
];

// The product's own page, the first entry of its menu: its features at a
// glance (the front page's boxes), what an agent is handed, and the one way
// to the comparison with Classic.
export default function ProductPage() {
  return (
    <>
      <SiteHeader current="product" />
      <main>
        <TitleBlock
          name={PRODUCT}
          title="Everything your app needs for sign-in. Set up by your agent, checked before it ships."
        />
        <section className="px-6 pt-6">
          <div className="mx-auto flex max-w-6xl flex-col gap-4">
            <StartButtons placement="feature" />
          </div>
        </section>

        <Part
          id="features"
          title={"Auth for your\u00a0users, your\u00a0customers and your\u00a0apps."}
          wide
        >
          <Capabilities />
        </Part>

        <Part
          id="agents"
          title="Everything your agent needs."
          line="Hand your agent one of these, or let it find them on its own."
          wide
        >
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {FOR_AGENTS.map(({ name, line, code, href }) => (
              <a
                key={name}
                href={href}
                className={`${CARD} flex flex-col gap-3 p-5 transition-colors hover:bg-tint/[0.04]`}
              >
                <span className="font-medium text-text-primary leading-6">{name}</span>
                <span className="text-pretty text-sm text-text-secondary leading-6">{line}</span>
                {code && (
                  <code className="mt-auto rounded-lg border border-window-border px-3 py-2 font-mono text-text-primary text-xs leading-5">
                    {code}
                  </code>
                )}
              </a>
            ))}
          </div>
        </Part>

        <Part
          id="compare"
          title="Need SAML, SCIM or an SLA today?"
          line={`${CLASSIC} has them. See what each product has today, row by row.`}
          wide
        >
          <div className="flex flex-col gap-4">
            <a
              href={links.chooseVersion}
              className="inline-flex h-11 items-center self-start rounded-lg bg-text-primary px-5 font-semibold text-background text-sm transition-colors hover:opacity-85"
            >
              Compare {PRODUCT} and {CLASSIC}
            </a>
            <ClassicDoor>
              On {CLASSIC} already?{" "}
              <a href={links.classic} className={LINK}>
                Go to the {CLASSIC} overview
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
