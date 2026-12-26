import { chromium, type FullConfig, type Page, type Request } from "@playwright/test";
import { loginField } from "@zitadel/testing/playwright";

/** How long `/login` must go with no request in flight and no navigation before the dev server counts as settled. */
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
 * reload lands before any test. The page closes only with no request in flight,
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
    const activity = watchActivity(page);
    await page.goto("/login");
    await loginField(page, "email", { label: /email/i }).waitFor({ timeout: BUDGET_MS });
    await activity.quiet(started);
    await page.close();
    console.log(
      `[conformance] warm-up: /login settled in ${Math.round((Date.now() - started) / 1000)}s after ${activity.navigations()} navigation(s)`,
    );
  } finally {
    await browser.close();
  }
}

interface Activity {
  /** Main-frame navigations after the first: Vite's reload, and any the app makes itself. */
  navigations: () => number;
  /**
   * Resolves once a full quiet window has passed with no request in flight and
   * no navigation; throws when the budget cannot fit one.
   */
  quiet: (started: number) => Promise<void>;
}

/** Tracks the page's requests and main-frame navigations from before its first load. */
function watchActivity(page: Page): Activity {
  const inFlight = new Set<Request>();
  let lastActivity = Date.now();
  let navigations = -1;
  const touch = (): void => {
    lastActivity = Date.now();
  };
  const settle = (request: Request): void => {
    inFlight.delete(request);
    touch();
  };
  page.on("request", (request) => {
    // An event stream (a dev tool's console pipe, say) stays open for the
    // page's life; closing it is a normal disconnect, not an aborted request.
    if (request.resourceType() !== "eventsource") {
      inFlight.add(request);
    }
    touch();
  });
  page.on("requestfinished", settle);
  page.on("requestfailed", settle);
  page.on("framenavigated", (frame) => {
    if (frame === page.mainFrame()) {
      navigations += 1;
      touch();
    }
  });
  return {
    navigations: () => navigations,
    quiet: async (started) => {
      for (;;) {
        const now = Date.now();
        if (inFlight.size === 0 && now - lastActivity >= QUIET_MS) {
          return;
        }
        if (now - started > BUDGET_MS) {
          throw new Error(
            `conformance warm-up: /login was never quiet for ${QUIET_MS / 1000}s within ${BUDGET_MS / 1000}s ` +
              `(in flight: ${[...inFlight].map((request) => request.url()).join(", ") || "none"}); ` +
              "the dev server did not settle",
          );
        }
        await page.waitForTimeout(250);
      }
    },
  };
}
