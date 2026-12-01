import { chromium, type FullConfig, type Page } from "@playwright/test";
import { flowField } from "@zitadel/testing/playwright";

/** How long `/login` must keep one document, idle, before the dev server counts as settled. */
const QUIET_MS = 10_000;
/** The whole warm-up's budget: a cold dev server compiles and pre-bundles in it. */
const BUDGET_MS = 180_000;

/**
 * Loads `/login` in a browser before the first test and waits until the page
 * stops reloading.
 *
 * A fixture runs the SDKs linked from the workspace, so a Vite dev server only
 * discovers the widget's dependencies (lit, liquidjs, lucide…) when a browser
 * first imports them; it then pre-bundles them and reloads the page. Here that
 * reload lands before any test. The page closes only once the network is idle,
 * because a request aborted while no page is connected comes back as Vite's
 * error overlay on the next page that connects.
 */
export default async function warmUp(config: FullConfig): Promise<void> {
  const baseURL = config.projects[0]?.use.baseURL;
  if (!baseURL) {
    return;
  }
  const started = Date.now();
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ baseURL });
    // Main-frame navigations after the first: Vite's reload, and any the app makes itself.
    let reloads = -1;
    page.on("framenavigated", (frame) => {
      if (frame === page.mainFrame()) {
        reloads += 1;
      }
    });
    await page.goto("/login");
    while (await reloadsWithin(page, started)) {
      // Reloaded in the quiet window: wait for the form again.
    }
    await page.close();
    console.log(
      `[conformance] warm-up: /login settled in ${Math.round((Date.now() - started) / 1000)}s after ${reloads} navigation(s)`,
    );
  } finally {
    await browser.close();
  }
}

/**
 * Waits for the login form and an idle network, then for a reload in the quiet
 * window. Returns whether the page reloaded.
 */
async function reloadsWithin(page: Page, started: number): Promise<boolean> {
  const left = (): number => Math.max(1, BUDGET_MS - (Date.now() - started));
  await flowField(page, "email", { label: /email/i }).waitFor({ timeout: left() });
  await page.waitForLoadState("networkidle", { timeout: left() });
  try {
    await page.waitForEvent("framenavigated", {
      predicate: (frame) => frame === page.mainFrame(),
      timeout: Math.min(QUIET_MS, left()),
    });
  } catch {
    return false;
  }
  return true;
}
