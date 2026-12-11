// What is free and what is paid, from the founder's positioning paper
// ("Zitadel: narrative and moat", December 2026) in the website's words:
// the paper's Rules are Guardrails here and its Proof is Receipts (the
// founder, 2026-12-11). The front page's Pricing section and /pricing.md
// read it, so a person and their agent read the same. Prices are not
// published yet; the paper's "no price per user and none per connection" is
// the founder's word. Parts the MVP leaves for later are `planned`.

export type PricePoint = { term?: string; line: string; planned?: boolean };

export const PRICING_TITLE = "Sign-in is free. Guardrails and receipts are what you pay for.";

export const PRICING_LINE =
  "The server is open source, and what is free stays free, in our cloud or on your own servers. You pay as you hand agents more to do.";

export const FREE: readonly PricePoint[] = [
  { line: "Sign-in for your users: passkeys, passwords, social login and your own login screens." },
  {
    line: "Enterprise SSO for every business customer. No price per user, and none per connection.",
  },
  {
    line: "Consent, delegation and decisions for your APIs and MCP servers, with one approver and revocation.",
  },
  { line: "Every event, sent to your webhook, with a limited history to look back on." },
];

export const PAID: readonly PricePoint[] = [
  {
    term: "Guardrails",
    line: "How far an agent goes alone and up to which limit, such as refunds up to $500, and more than one approver.",
  },
  {
    term: "Receipts",
    line: "Who could do what at any point in time, what was decided and why, ready for an audit.",
    planned: true,
  },
  {
    term: "Event handling",
    line: "Retention, routing, filters and redaction for your events.",
    planned: true,
  },
  {
    term: "Support",
    line: "Support plans, certifications and guarantees from the people who build Zitadel.",
  },
];

// The same line holds for self-hosting (the paper): the paid parts need a
// license on your own servers too.
export const PRICING_NOTE =
  "Paid parts work the same in Zitadel Cloud and on your own servers. Prices are not published yet: talk to us.";
