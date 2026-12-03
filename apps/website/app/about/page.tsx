import { links } from "../links";
import { Card, Placeholder, SimplePage, simpleMetadata } from "../simple-page";

export const metadata = simpleMetadata(
  "About — Zitadel",
  "The team behind Zitadel, the open-source auth platform: who we are, where to work with us, and how we keep it secure.",
);

export default function AboutPage() {
  return (
    <SimplePage
      title="About Zitadel"
      lead="We build the open-source auth platform you and your agent run."
      wide
    >
      <Placeholder className="mt-10 max-w-3xl">
        Who we are, where we&apos;re based, and why we build Zitadel the way we do: a few paragraphs
        and the team, from company-os&apos; positioning.
      </Placeholder>
      <div className="mt-12 grid gap-4 md:grid-cols-3">
        <Card title="Work with us" links={[{ label: "Open roles", href: links.careers }]}>
          We hire people who care about security and good developer tools.
        </Card>
        <Card title="Trust center" links={[{ label: "Audits and reports", href: links.trust }]}>
          Our audits, certifications, reports and policies.
        </Card>
        <Card
          title="Talk to us"
          links={[
            { label: "Contact", href: links.contact },
            { label: "Legal", href: links.legal },
          ]}
        >
          Enterprise, partnerships, press, or anything else.
        </Card>
      </div>
    </SimplePage>
  );
}
