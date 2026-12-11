// What is free and what is paid, from the founder's positioning paper
// ("Zitadel: narrative and moat", December 2026) in the website's words:
// the paper's Rules are Guardrails here and its Proof is Receipts (the
// founder, 2026-12-11). The front page's Pricing section and /pricing.md
// read it, so a person and their agent read the same. Prices are not
// published yet; the paper's "no price per user and none per connection" is
// the founder's word (an SSO connection here, which is what it prices), and
// so is "basic safety has to be free". Parts the MVP leaves for later are
// `planned`.

export type PricePoint = { term: string; line: string; planned?: boolean };

export const PRICING_TITLE =
  "Sign-in and enterprise SSO are on us. You pay for guardrails and receipts.";

export const PRICING_LINE =
  "It's open source, in our cloud or on your own servers. Basic safety is free too, because nobody should ship an unsafe integration to save money. You pay as you hand agents more to do.";

/** The free plan's promise, on a line of its own under the free parts. */
export const PRICING_PROMISE = "No per-user pricing. No SSO tax.";

export const FREE: readonly PricePoint[] = [
  {
    term: "Sign-in",
    line: "Passkeys, passwords, social login and your own login screens for your users.",
  },
  {
    term: "Enterprise SSO",
    line: "A connection to every business customer's Okta, Entra ID or Google Workspace.",
  },
  {
    term: "Agent access",
    line: "Consent and delegation for your APIs and MCP servers, and revoking them.",
  },
  {
    term: "Decisions",
    line: "Yes, no or ask a person first, with one approver.",
  },
  {
    term: "Events",
    line: "Every event sent to your webhook, with a limited history to look back on.",
  },
];

export const PAID: readonly PricePoint[] = [
  {
    term: "Guardrails",
    line: "Limits on what an agent may do alone, like asking first before any refund over $500, and more than one approver.",
  },
  {
    term: "Receipts",
    line: "Who could do what, when, and why it was allowed. When your auditor asks what an agent could do three months ago, you'll have the answer.",
    planned: true,
  },
  {
    term: "Event handling",
    line: "Retention, routing, filters and redaction for your events.",
    planned: true,
  },
  {
    term: "Support",
    line: "Help from the people who build Zitadel.",
    planned: true,
  },
];

// The same line holds for self-hosting (the paper): the paid parts need a
// license on your own servers too.
export const PRICING_NOTE =
  "Paid parts need a license on your own servers too. We haven't published prices yet, so talk to us.";

// When the parts above were last checked against the plan, for pricing.md.
export const PRICING_AS_OF = "December 2026";
