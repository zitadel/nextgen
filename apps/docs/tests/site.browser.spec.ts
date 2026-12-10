import { expect, test } from "@playwright/test";

import { recordPolicyViolations } from "./support";

/**
 * The browser checks: the built site hydrates and navigates, and it wears the
 * console's look. Everything else the suite proves over HTTP.
 */
test("a page renders, navigates client-side and logs no errors", async ({ page }) => {
  const violations = await recordPolicyViolations(page);
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("console", (message) => {
    // The local build cannot serve Vercel's analytics scripts (/_vercel/).
    if (message.type() === "error" && !message.location().url.includes("/_vercel/")) {
      errors.push(message.text());
    }
  });

  await page.goto("/docs/get-started/quickstart");
  await expect(page.getByRole("heading", { level: 1, name: "Quickstart" })).toBeVisible();

  // The sidebar is the page tree; following it is a client-side navigation.
  await page.getByRole("link", { name: "Run Zitadel yourself" }).first().click();
  await expect(page).toHaveURL(/\/docs\/get-started\/self-host$/);
  await expect(page.getByRole("heading", { level: 1, name: "Run Zitadel yourself" })).toBeVisible();

  expect(errors).toEqual([]);
  expect(violations, "policy violations").toEqual([]);
});

test("a page blocks an inline script absent from its CSP hashes", async ({ page }) => {
  const violations = await recordPolicyViolations(page);
  // This suite also runs against deployments; keep the deliberate violation
  // out of the server's production logs.
  await page.route("**/csp-report", (route) => route.fulfill({ status: 204 }));
  await page.goto("/docs/get-started/quickstart");
  await expect(page.getByRole("heading", { level: 1, name: "Quickstart" })).toBeVisible();

  await page.evaluate(() => {
    const script = document.createElement("script");
    script.textContent = 'document.documentElement.dataset.untrustedScript = "ran"';
    document.head.append(script);
  });
  await expect
    .poll(() =>
      violations.some((violation) => violation.startsWith("enforce script-src-elem inline")),
    )
    .toBe(true);
  await expect(page.locator("html")).not.toHaveAttribute("data-untrusted-script", "ran");
});

test("an unknown docs URL hydrates under the 404's hash policy", async ({ page }) => {
  const violations = await recordPolicyViolations(page);
  const response = await page.goto("/docs/no-such-page");
  expect(response?.status()).toBe(404);
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  // The theme's inline script ran, and the search opens: the page hydrated.
  await expect(page.locator("html")).toHaveAttribute("data-theme", /light|dark/);
  await page.getByRole("button", { name: "Search the docs", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  expect(violations, "policy violations").toEqual([]);
});

test("a link to a file the docs serve opens it, without fetching it as a page", async ({
  page,
}) => {
  // A plain <a> (components/mdx.tsx): next/link would fetch the document for
  // its React Server Components payload first, which it is not.
  const asPage: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/docs/openapi.json" && request.headers().rsc) {
      asPage.push(request.url());
    }
  });

  await page.goto("/docs/reference/api");
  await page.getByRole("link", { name: "/docs/openapi.json" }).click();
  await expect(page).toHaveURL(/\/docs\/openapi\.json$/);
  expect(asPage).toEqual([]);
});

/**
 * A section is one row of the sidebar's top level; inside it the sidebar lists
 * only the section, under a row that steps back up without leaving the page
 * (components/sidebar.tsx).
 */
test("the sidebar steps down into a section and back up", async ({ page }) => {
  const sidebar = page.locator("#nd-sidebar");
  await page.goto("/docs/get-started/quickstart");

  await sidebar.getByRole("link", { name: "API reference" }).click();
  await expect(page).toHaveURL(/\/docs\/reference\/api$/);
  await expect(sidebar.getByRole("link", { name: "Overview" })).toHaveAttribute(
    "data-active",
    "true",
  );
  await expect(sidebar.getByRole("link", { name: "Quickstart" })).toHaveCount(0);

  // The row back up lines up with the rows under it.
  const back = sidebar.getByRole("button", { name: "Back to all sections from API reference" });
  const left = async (row: typeof back) => (await row.boundingBox())?.x;
  expect(await left(back)).toBe(await left(sidebar.getByRole("link", { name: "Overview" })));

  await back.click();
  await expect(sidebar.getByRole("link", { name: "Concepts" })).toBeVisible();
  await expect(page).toHaveURL(/\/docs\/reference\/api$/);

  await sidebar.getByRole("button", { name: "API reference", exact: true }).click();
  await expect(sidebar.getByRole("link", { name: "Errors" })).toBeVisible();
});

/**
 * app/global.css reaches into Fumadocs' layout by its element ids (the
 * Spacious frame, the page panel, the page's title), so a Fumadocs upgrade
 * that renames one would quietly drop part of the look. Each value is compared
 * with the design token it should resolve to, never with a hex value.
 */
test("a page wears the console's colours, faces and code colours in both themes", async ({
  page,
}) => {
  const looks: Record<string, string> = {};

  for (const scheme of ["dark", "light"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto("/docs/get-started/quickstart");
    await expect(page.locator("html")).toHaveAttribute("data-theme", scheme);
    await expect(page.locator("html")).toHaveClass(new RegExp(`\\b${scheme}\\b`));
    await expect(page.getByRole("img", { name: "Zitadel" })).toBeVisible();

    const look = await page.evaluate(async () => {
      await document.fonts.ready;
      // What a CSS value resolves to on this page, e.g. var(--zl-background).
      const resolve = (property: "color" | "fontFamily", value: string) => {
        const probe = document.createElement("span");
        probe.style[property] = value;
        document.body.append(probe);
        const resolved = getComputedStyle(probe)[property];
        probe.remove();
        return resolved;
      };
      const style = (selector: string) => {
        const element = document.querySelector(selector);
        if (!element) throw new Error(`nothing matches ${selector}`);
        return getComputedStyle(element);
      };
      const firstFace = (family: string) => (family.split(",")[0] ?? "").trim();
      const title = style("#nd-page > h1");
      const section = style(".prose h2");

      return {
        panel: [style("#nd-page-panel").backgroundColor, resolve("color", "var(--zl-background)")],
        frame: [
          style("#fd-spacious-layout").backgroundColor,
          resolve("color", "var(--zl-sidebar)"),
        ],
        sidebar: [style("#nd-sidebar").backgroundColor, resolve("color", "var(--zl-sidebar)")],
        text: [
          firstFace(style("body").fontFamily),
          firstFace(resolve("fontFamily", "var(--font-arimo)")),
        ],
        title: [
          firstFace(title.fontFamily),
          firstFace(resolve("fontFamily", "var(--font-apk-futural)")),
        ],
        section: [firstFace(section.fontFamily), firstFace(title.fontFamily)],
        weight: [title.fontWeight, "400"],
        code: [
          style('pre span[style*="--zl-shiki-token-string"]').color,
          resolve("color", "var(--zl-syntax-string)"),
        ],
      } as const;
    });

    for (const [part, [actual, expected]] of Object.entries(look)) {
      expect(actual, `${scheme}: ${part}`).toBe(expected);
    }
    looks[scheme] = look.panel[0];
  }

  // The tokens switched with the theme, not only the attribute.
  expect(looks.dark).not.toBe(looks.light);
});

/**
 * A page ends in Fumadocs' feedback, which posts a rating to the docs' own
 * feedback route (components/feedback.tsx); the route's side is in
 * agents.spec.ts. The suite also runs against deployments, so the post is
 * answered here and never becomes an event.
 */
test("a reader rates a page and the rating goes to the feedback route", async ({ page }) => {
  const sent: unknown[] = [];
  await page.route("**/docs/api/feedback", async (route) => {
    sent.push(route.request().postDataJSON());
    await route.fulfill({ status: 204 });
  });
  await page.goto("/docs/get-started/quickstart");

  await page.getByRole("button", { name: "Not very helpful" }).click();
  await page.getByRole("textbox", { name: "Your feedback" }).fill("The steps skip the login.");
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByText("Thank you for your feedback!")).toBeVisible();
  await expect
    .poll(() => sent)
    .toEqual([
      {
        opinion: "bad",
        page: "/docs/get-started/quickstart",
        message: "The steps skip the login.",
      },
    ]);

  // This browser remembers the rating, so a reload thanks rather than asks.
  await page.reload();
  await expect(page.getByText("Thank you for your feedback!")).toBeVisible();
});

test("an unsent rating stays on its page when the reader moves on", async ({ page }) => {
  await page.goto("/docs/get-started/quickstart");
  await page.getByRole("button", { name: "Very helpful", exact: true }).click();
  await page.getByRole("textbox", { name: "Your feedback" }).fill("Meant for the quickstart.");

  // A sidebar link is a client-side navigation: the card must start over.
  await page.getByRole("link", { name: "Run Zitadel yourself" }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Run Zitadel yourself" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Very helpful", exact: true })).toHaveAttribute(
    "aria-pressed",
    "false",
  );
  await expect(page.getByRole("textbox", { name: "Your feedback" })).toHaveCount(0);
});

/**
 * The Spacious layout centres a page together with its table of contents, and
 * only a page with headings renders one. `app/global.css` keeps the column's
 * width on a page without, so every page's title starts at one place; a
 * `full` page (an API operation) has no such column and stays wider where
 * the table of contents shows.
 */
test.describe("a page's title starts where every page's does", () => {
  const withHeadings = "/docs/get-started/quickstart";
  const withoutHeadings = ["/docs/concepts/flows-and-schemas", "/docs/reference/api/flows"];
  const operation = "/docs/reference/api/flows/createFlow";

  const box = async (page: import("@playwright/test").Page, path: string) => {
    await page.goto(path);
    const title = page.getByRole("heading", { level: 1 });
    await expect(title).toBeVisible();
    const titleBox = await title.boundingBox();
    const articleBox = await page.locator("article").first().boundingBox();
    return {
      left: titleBox?.x ?? Number.NaN,
      right: articleBox ? articleBox.x + articleBox.width : 0,
    };
  };

  for (const width of [1440, 1100, 375]) {
    test(`at ${width} wide`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      const expected = await box(page, withHeadings);
      for (const path of withoutHeadings) {
        expect((await box(page, path)).left, path).toBeCloseTo(expected.left, 0);
      }
      if (width === 1440) {
        expect((await box(page, operation)).right, operation).toBeGreaterThan(expected.right);
      }
    });
  }
});
