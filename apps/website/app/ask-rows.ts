import { SESSION } from "./session";

// The front page's five asks (section 01, drawn in asks.tsx): the founder's beats in
// his order, each with its name, one sentence, the keywords of the parts it
// uses (zitadel-does.ts) and what its still shows. The asks' words are the
// hero session's (session.ts), so the hero and the rows never drift apart.

/** Which still an ask ends in (asks.tsx). */
export type AskId = "sign-in" | "consent" | "who-allowed" | "customer-sso" | "portal";

type Ask = {
  id: AskId;
  title: string;
  line: string;
  /** Keywords of the parts the ask uses (zitadel-does.ts' KEYWORDS). */
  keywords: readonly string[];
  /** What the still shows, for a reader who can't see it. */
  label: string;
};

const ROWS: readonly Ask[] = [
  {
    id: "sign-in",
    title: "Add sign-in",
    line: "It drops a login into your app that looks like yours, with passkeys first.",
    keywords: [
      "Embedded login",
      "Passkeys",
      "Passwords",
      "One-time codes",
      "Social login",
      "User schemas",
      "Branding",
      "Flows",
      "Policies",
      "Sessions",
      "User import",
    ],
    label: "Shop's login with a passkey and Google; Dana saved a passkey and is signed in.",
  },
  {
    id: "consent",
    title: "Let your users' agents in",
    line: "Your users plug Claude or ChatGPT into your API and MCP server, and each of them decides what it may do.",
    keywords: [
      "MCP authorization",
      "OAuth 2.1",
      "PKCE",
      "API scopes",
      "Consent",
      "Agent identity",
      "Delegation",
    ],
    label:
      "Dana allowed Claude to see and refund her Shop orders; Claude has Shop's list_orders and refund_order tools.",
  },
  {
    id: "who-allowed",
    title: "Find out who allowed what",
    line: "Something looks off? Ask in your chat, and a card shows every person and rule that let it happen.",
    keywords: ["Events", "MCP Apps", "Decisions", "FGA", "AuthZ checks"],
    label:
      "A chat: who allowed the support agent's $900 refund for Dana. Dana allowed refunds, the $500 limit asked a person, Priya approved it with a passkey.",
  },
  {
    id: "customer-sso",
    title: "Connect a customer's SSO",
    line: "Acme wants Okta. Their people sign in with it, and their agents get into Shop without another login.",
    keywords: [
      "Enterprise SSO",
      "OIDC",
      "Cross App Access",
      "ID-JAG",
      "Teams",
      "Invitations",
      "Roles",
      "Grants",
    ],
    label: "Shop's login with Acme's button; Sam from Acme is signed in to team Acme.",
  },
  {
    id: "portal",
    title: "Add your other apps and agents",
    line: "One account for all your apps. The support agent only acts for people who said yes.",
    keywords: ["OAuth server", "OAuth 2.1", "PKCE", "Agent identity", "Delegation"],
    label:
      "The partner portal, signed in with Shop as Dana; the support agent acts for Dana, for refunds only.",
  },
];

/** Every ask with its words from the session, in the session's order. */
export const ASKS = ROWS.map((row, index) => ({ ...row, ask: SESSION[index]?.ask ?? "" }));
