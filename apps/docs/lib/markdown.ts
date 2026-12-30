import { getTableOfContents } from "fumadocs-core/content/toc";
import { remarkGfm, type StructuredData, structure } from "fumadocs-core/mdx-plugins";
import type { TOCItemType } from "fumadocs-core/toc";

// The reference pages written as Markdown, the CLI's (lib/cli-reference.ts)
// and the API's Errors page (lib/error-reference.ts): the same text for the
// page (components/markdown-page.tsx), its Markdown twin and search.

/** Outside a code span, what `pattern` matches is escaped. */
export function escapeOutsideCode(value: string, pattern: RegExp) {
  return value
    .split(/(`[^`]*`)/)
    .map((part, i) => (i % 2 === 1 ? part : part.replace(pattern, "\\$&")))
    .join("");
}

/**
 * Plain text with code in backticks, as Markdown. Outside a code span, a `*`
 * and a `<` that would open an HTML tag stay what they are.
 */
export function text(value: string) {
  return escapeOutsideCode(value, /\*|<(?=[A-Za-z/!?])/g);
}

export type MarkdownPageData = {
  title: string;
  description: string;
  /** The page as Markdown, for the page itself, its Markdown twin and the MCP server. */
  markdown: string;
  /** The page in llms-full.txt, which leaves the operations out and so links none. */
  llmsFullMarkdown: string;
  toc: TOCItemType[];
  structuredData: StructuredData;
};

/**
 * A page's data. Its table of contents and search data are parsed when first
 * read: every function that imports lib/source.ts builds each of these pages
 * as it starts, and a page's Markdown needs neither.
 */
export function markdownPageData(
  title: string,
  description: string,
  markdown: string,
  llmsFullMarkdown = markdown,
  /** The deepest heading the table of contents lists. */
  tocDepth = 6,
): MarkdownPageData {
  let toc: TOCItemType[] | undefined;
  let structuredData: StructuredData | undefined;
  return {
    title,
    description,
    markdown,
    llmsFullMarkdown,
    get toc() {
      toc ??= getTableOfContents(markdown).filter((item) => item.depth <= tocDepth);
      return toc;
    },
    // Search indexes the tables' cells, which the parser finds with GFM only.
    get structuredData() {
      structuredData ??= structure(markdown, [remarkGfm]);
      return structuredData;
    },
  };
}
