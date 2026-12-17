// What the product is, word for word from the message house: the summary of
// /llms.txt, the share image (scripts/og.html) and the front page's closing
// band say it as `SENTENCE`, and the first of the questions answers with it
// (`ANSWER`). Say "your agent" or "the agent you already use", never
// "agents" alone: Zitadel ships no agent of its own.
const WHAT =
  "open-source auth platform you and your agent run: the agent you already use sets up and changes every part, from the login screens to every policy.";

// The product's name and its maker's, as the sentence and the front page's
// structured data name them (structured-data.tsx). "Arx" is a working name
// only: the final name is still open, so every page reads it from here.
export const PRODUCT = "Zitadel Arx";
export const COMPANY = "Zitadel";

// Zitadel's other product, formerly Zitadel v4, served on zitadel.com.
export const CLASSIC = "Zitadel Classic";

// How the two products relate, word for word on the site, in /llms.txt and
// the READMEs: a separate product, never the next version of the other.
export const TWO_PRODUCTS = `Zitadel has two products: ${PRODUCT}, built for teams that work with coding agents, and ${CLASSIC}, formerly Zitadel v4. ${PRODUCT} is a separate product, not Zitadel v5 and not an upgrade of v4.`;

export const SENTENCE = `${PRODUCT} is the ${WHAT}`;

export const ANSWER = `The ${WHAT}`;

// The front page's description for search engines and shares (layout.tsx):
// what it does and for which stacks, in the words people search with.
export const DESCRIPTION =
  "Open-source auth that you and your agent set up and run: passkeys, SSO, teams and OAuth for Next.js, Nuxt, SvelteKit and more. Self-host it or use our cloud.";

// The questions about the product as a whole, word for word from the message
// house, which /llms.txt answers. The feature pages keep their own.
export const QUESTIONS: readonly { question: string; answer: string }[] = [
  { question: `What is ${PRODUCT}?`, answer: ANSWER },
  {
    question: `Is ${PRODUCT} Zitadel v5?`,
    answer: `No. ${TWO_PRODUCTS}`,
  },
  {
    question: "Does Zitadel have its own AI agent?",
    answer:
      "No. It opens every part of auth to the agent you already use, and that agent acts with your permissions. You can review configuration changes as a diff before deploying them.",
  },
  {
    question: "Can a coding agent set up sign-in with it?",
    answer:
      "Yes. Your agent can scaffold the login, configure its methods and show you the configuration diff before deployment.",
  },
  {
    question: "How do the agents in my product get identity?",
    answer:
      "That is planned: each will sign in as itself and act for a user only with that user's consent.",
  },
  {
    question: "Is it open source?",
    answer:
      "Yes. The server is AGPL-3.0, and the SDKs and client libraries are MIT. It runs in Zitadel Cloud or on your servers.",
  },
  {
    question: "How is it different from Auth0?",
    answer:
      "It is open source and self-hostable, multi-tenant, and the agent you already use can run every part of it.",
  },
];
