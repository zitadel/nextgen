import { chromium, type FullConfig } from "@playwright/test";

/** The routes a cold dev server has to pre-bundle before the lane's tests use them. */
const warmRoutes = ["/login", "/profile"];

/** Clean rounds in a row required before the dev server counts as settled. */
const cleanRoundsNeeded = 2;

/** Rounds tried before the warm-up gives up and fails the run with a clear message. */
const maxRounds = 6;

/**
 * Playwright's global setup for every fixture. The dev server pre-bundles a
 * fixture's dependencies on the first browser visit, and when it finds new
 * ones it answers `504 (Outdated Optimize Dep)` and makes the page reload.
 * Visiting the routes here, until two rounds in a row load with no 504 and no
 * failed dynamic import, moves that work out of the tests, so a test never
 * meets the reload and the overlay it causes.
 */
export default async function warmUp(config: FullConfig): Promise<void> {
  const baseURL = config.projects[0]?.use.baseURL;
  if (!baseURL) {
    throw new Error("conformance warm-up needs a baseURL on the chromium project");
  }
  const browser = await chromium.launch();
  try {
    let clean = 0;
    let lastProblems: string[] = [];
    for (let round = 1; round <= maxRounds; round++) {
      const problems = await visitOnce(browser, baseURL);
      lastProblems = problems;
      if (problems.length === 0) {
        clean += 1;
        if (clean === cleanRoundsNeeded) {
          return;
        }
      } else {
        clean = 0;
        console.warn(`conformance warm-up round ${round}: ${problems.join("; ")}`);
      }
    }
    throw new Error(
      `the dev server at ${baseURL} did not settle after ${maxRounds} warm-up rounds; ` +
        `the last round reported: ${lastProblems.join("; ") || "nothing"}. ` +
        "Check the app's dev log for a dependency that keeps changing.",
    );
  } finally {
    await browser.close();
  }
}

/** Loads every warm route in a fresh context and returns what went wrong. */
async function visitOnce(
  browser: Awaited<ReturnType<typeof chromium.launch>>,
  baseURL: string,
): Promise<string[]> {
  const context = await browser.newContext({ baseURL });
  const page = await context.newPage();
  const problems: string[] = [];
  page.on("response", (response) => {
    if (response.status() === 504) {
      problems.push(`504 for ${response.url()}`);
    }
  });
  page.on("console", (message) => {
    if (
      message.type() === "error" &&
      /Failed to fetch dynamically imported module/.test(message.text())
    ) {
      problems.push(message.text());
    }
  });
  page.on("pageerror", (error) => {
    problems.push(error.message);
  });
  try {
    for (const route of warmRoutes) {
      await page.goto(route);
      await page.waitForLoadState("networkidle", { timeout: 30_000 });
    }
  } catch (error) {
    problems.push(error instanceof Error ? error.message : String(error));
  } finally {
    await context.close();
  }
  return problems;
}
