import { links } from "../links";
import { Card, Placeholder, SimplePage, simpleMetadata } from "../simple-page";

export const metadata = simpleMetadata(
  "Talk to us — Zitadel",
  "Talk to Zitadel's team about Enterprise, get support for Zitadel v4, ask the community, or report a vulnerability.",
);

// Where Talk to us and a Planned page's Tell us you need it lead. The form
// comes from HubSpot; a request from a Planned page carries ?feature=<slug>,
// which the form should take as a hidden field.
export default function ContactPage() {
  return (
    <SimplePage
      title="Talk to us"
      lead="Tell us what you're building, what you need, or what's missing. A person on the team reads every message."
      wide
    >
      <Placeholder className="mt-10 max-w-3xl">
        The contact form goes here (HubSpot): name, work email, company, and what it&apos;s about.
        From a Planned page it already names the feature.
      </Placeholder>
      <div className="mt-12 grid gap-4 md:grid-cols-2 lg:grid-cols-4">
        <Card title="Enterprise" links={[{ label: "See pricing", href: links.pricing }]}>
          An annual contract with an SLA, support and compliance, in our cloud or on your servers.
        </Card>
        <Card
          title="Zitadel v4 support"
          links={[
            { label: "Sign in to v4", href: links.v4SignIn },
            { label: "Help center", href: links.help },
          ]}
        >
          Already a v4 customer? Open a ticket from the customer portal, or search the help center.
        </Card>
        <Card title="Community" links={[{ label: "Join Discord", href: links.discord }]}>
          Questions, ideas and what others are building, with the team in the conversation.
        </Card>
        <Card
          title="Security"
          links={[{ label: "Disclosure policy", href: links.vulnerabilityPolicy }]}
        >
          Found a vulnerability? Write to security@zitadel.com, as the disclosure policy describes.
        </Card>
      </div>
    </SimplePage>
  );
}
