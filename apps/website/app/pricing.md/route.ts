import { links } from "../links";
import { FREE, PAID, PRICING_LINE, PRICING_NOTE, PRICING_TITLE } from "../pricing";

// What is free and what is paid, for an agent to read and quote: the front
// page's Pricing section (pricing.ts) as Markdown, so a person and their
// agent never read two prices. /llms.txt links it.
const point = ({ term, line, planned }: { term?: string; line: string; planned?: boolean }) =>
  `- ${term ? `**${term}**${planned ? " (planned)" : ""}: ` : ""}${line}`;

const body = `# Zitadel pricing

> ${PRICING_TITLE}

${PRICING_LINE}

## Free

${FREE.map(point).join("\n")}

## Paid

${PAID.map(point).join("\n")}

${PRICING_NOTE}

- [Talk to us](${links.contact})
- [What Zitadel does](${links.llms})
`;

export const revalidate = false;

export function GET() {
  return new Response(body, { headers: { "Content-Type": "text/markdown; charset=utf-8" } });
}
