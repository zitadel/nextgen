import { type APIRequestContext, expect, test } from "@playwright/test";

import {
  descriptionProblem,
  escapeHtml,
  failures,
  type IndexedPage,
  indexStrays,
  mapLimit,
  markdownUrl,
  metaContent,
  parseIndex,
  policyProblem,
  rootRelativeDocsLink,
  siteLinks,
} from "./support";

/**
 * Every page, through the index agents read first: /docs/llms.txt lists each
 * page with its site-relative Markdown URL (skills/zitadel/SKILL.md tells
 * agents to prefix it with the docs' origin). The suite keeps no list of its
 * own, so a page is covered the moment it is written.
 */

// Requests in flight at once over the page list.
const concurrency = 8;

// An operation page is /docs/reference/api/<tag>/<operation>; the tag's own
// page, one level up, is content like any other.
const operationPage = /^\/docs\/reference\/api\/[^/]+\/[^/]+$/;

async function indexedPages(request: APIRequestContext): Promise<IndexedPage[]> {
  const response = await request.get("/docs/llms.txt");
  expect(response.status()).toBe(200);
  const pages = parseIndex(await response.text());
  expect(pages.length).toBeGreaterThan(0);
  return pages;
}

test("the index lists every section, each page once, under /docs", async ({ request }) => {
  const response = await request.get("/docs/llms.txt");
  expect(response.status()).toBe(200);
  expect(response.headers()["content-type"]).toContain("text/plain");
  const index = await response.text();

  // The sections skills/zitadel/SKILL.md describes to agents.
  for (const section of ["Get started", "Guides", "Concepts", "SDKs", "API reference"]) {
    expect(index, `section ${section}`).toMatch(new RegExp(`^- ${section}$`, "m"));
  }

  const pages = parseIndex(index);
  // Each entry is the page's Markdown URL, which answers as listed.
  expect(
    pages.filter((page) => page.markdown !== markdownUrl(page.url)).map((page) => page.markdown),
    "index entries that are not a page's Markdown URL",
  ).toEqual([]);
  const urls = pages.map((page) => page.url);
  expect(urls).toEqual(
    expect.arrayContaining(["/docs", "/docs/get-started/quickstart", "/docs/reference/api"]),
  );
  expect(
    urls.filter((url) => url !== "/docs" && !url.startsWith("/docs/")),
    "index entries outside /docs",
  ).toEqual([]);
  expect(new Set(urls).size).toBe(urls.length);

  // An entry is one line: an API page's OpenAPI description, of several
  // paragraphs, is not its description (lib/description.ts).
  expect(indexStrays(index), "lines of the index where the page tree puts none").toEqual([]);
});

test("every page answers as HTML, titled, described, in its size and under its policies", async ({
  request,
}) => {
  test.setTimeout(120_000);
  const pages = await indexedPages(request);

  // One request a page, for all the checks a page's HTML answers. A
  // description the index has, the page has, as one line of plain text
  // (lib/description.ts); every operation and webhook has one (redocly.yaml).
  // Fumadocs hands each API page the whole OpenAPI document, which put every
  // operation and schema of the API, about 900 KB of HTML, on every one of
  // them; lib/source.ts passes the page its operations and what they
  // reference, and the largest page is now about 300 KB.
  const budget = 500_000;
  const results = await mapLimit(pages, concurrency, async ({ title, url, description }) => {
    const response = await request.get(url);
    const type = response.headers()["content-type"] ?? "";
    if (response.status() !== 200) return `${url}: ${response.status()}`;
    if (!type.startsWith("text/html")) return `${url}: ${type}`;
    const body = await response.body();
    if (operationPage.test(url) && body.length > budget) return `${url}: ${body.length} bytes`;
    const html = body.toString("utf8");
    const expected = `<title>${escapeHtml(title)}</title>`;
    if (!html.includes(expected)) return `${url}: no ${expected}`;
    const policy = policyProblem(response.headers(), html);
    if (policy) return `${url}: ${policy}`;
    const meta = metaContent(html, "description");
    if (meta === undefined) {
      return description || operationPage.test(url) ? `${url}: no description` : null;
    }
    const problem = descriptionProblem(meta);
    if (problem) return `${url}: description "${meta}" has ${problem}`;
    return null;
  });
  expect(failures(results), "pages whose HTML is wrong").toEqual([]);
});

test("every page has a Markdown twin whose links resolve", async ({ request }) => {
  test.setTimeout(120_000);
  const pages = await indexedPages(request);
  const listed = new Set(pages.map((page) => page.url));
  const links = new Set<string>();

  const results = await mapLimit(pages, concurrency, async ({ title, url }) => {
    const twin = markdownUrl(url);
    const response = await request.get(twin);
    const type = response.headers()["content-type"] ?? "";
    if (response.status() !== 200) return `${twin}: ${response.status()}`;
    if (!type.startsWith("text/markdown")) return `${twin}: ${type}`;
    const markdown = await response.text();
    // Its links name the deployment that served it, which an agent's copy
    // keeps (lib/absolute-links.ts).
    const { origin } = new URL(response.url());
    const relative = rootRelativeDocsLink(markdown);
    if (relative) return `${twin}: a root-relative link, ${relative}`;
    for (const link of siteLinks(markdown, origin)) links.add(link);
    const heading = `# ${title} (${origin}${url})`;
    if (!markdown.startsWith(heading)) return `${twin}: does not open with "${heading}"`;
    return null;
  });
  expect(failures(results), "pages whose Markdown twin is wrong").toEqual([]);

  // A link to a page the index does not list is a page that moved, or a typo.
  const unlisted = [...links].filter((link) => !listed.has(link));
  const dead = await mapLimit(unlisted, concurrency, async (link) =>
    (await request.get(link)).status() === 200 ? null : link,
  );
  expect(failures(dead), "links to pages that do not answer").toEqual([]);
});

test("every page negotiates Markdown through Accept", async ({ request }) => {
  test.setTimeout(120_000);
  const pages = await indexedPages(request);

  // The same URL as the HTML; proxy.ts rewrites it to the Markdown twin. (On
  // the cloud the response carries no `Vary: Accept`: Vercel caches each
  // representation under the path the rewrite chose and strips the header.)
  const results = await mapLimit(pages, concurrency, async ({ title, url }) => {
    const response = await request.get(url, { headers: { Accept: "text/markdown" } });
    const type = response.headers()["content-type"] ?? "";
    if (response.status() !== 200) return `${url}: ${response.status()}`;
    if (!type.startsWith("text/markdown")) return `${url}: ${type}`;
    const heading = `# ${title} (${new URL(response.url()).origin}${url})`;
    if (!(await response.text()).startsWith(heading))
      return `${url}: does not open with "${heading}"`;
    return null;
  });
  expect(failures(results), "pages that do not negotiate Markdown").toEqual([]);
});

test("every API operation shows its call through @zitadel/api and cURL", async ({ request }) => {
  test.setTimeout(120_000);
  const pages = (await indexedPages(request)).filter((page) => operationPage.test(page.url));

  // The TypeScript sample comes first (components/api-page.tsx), so the page
  // renders it; the Markdown has it in a code block (lib/source.ts). A
  // webhook's page, under the same paths, shows its payload instead: the
  // Markdown says which of the two a page is.
  const call =
    /```ts\nimport \{ [^}]+ \} from "@zitadel\/api\/(?:client|config)";\n[\s\S]*?await api\.\w+\(/;
  let operations = 0;
  const results = await mapLimit(pages, concurrency, async ({ url }) => {
    const markdown = await (await request.get(markdownUrl(url))).text();
    if (!markdown.includes("The operation and every component it references")) return null;
    operations++;
    if (!call.test(markdown)) return `${markdownUrl(url)}: no call through @zitadel/api`;
    // And with cURL, as the page's last sample (lib/source.ts).
    if (!/```bash\ncurl -X [A-Z]+ 'http:\/\/localhost:8080\/api\/v1\//.test(markdown)) {
      return `${markdownUrl(url)}: no cURL command`;
    }
    const html = await (await request.get(url)).text();
    if (!html.includes("@zitadel/api/")) return `${url}: no @zitadel/api sample`;
    return null;
  });
  expect(operations).toBeGreaterThan(0);
  expect(failures(results), "operations without their @zitadel/api call").toEqual([]);
});

test("every API tag's page links each of its operations, as HTML and as Markdown", async ({
  request,
}) => {
  test.setTimeout(120_000);
  const tags = new Map<string, string[]>();
  for (const { url } of await indexedPages(request)) {
    if (!operationPage.test(url)) continue;
    const tag = url.slice(0, url.lastIndexOf("/"));
    tags.set(tag, [...(tags.get(tag) ?? []), url]);
  }

  // The tables lib/source.ts generates from the pages under the tag's.
  const results = await mapLimit([...tags], concurrency, async ([tag, operations]) => {
    const html = await (await request.get(tag)).text();
    const response = await request.get(markdownUrl(tag));
    const markdown = await response.text();
    const { origin } = new URL(response.url());
    const missing = operations.filter(
      (url) => !html.includes(`href="${url}"`) || !markdown.includes(`](${origin}${url})`),
    );
    return missing.length > 0 ? `${tag}: no link to ${missing.join(", ")}` : null;
  });
  expect(tags.size).toBeGreaterThan(0);
  expect(failures(results), "API tag pages that leave out an operation").toEqual([]);
});
