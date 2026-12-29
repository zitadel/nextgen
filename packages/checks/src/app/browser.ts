import { createRequire } from "node:module";
import { resolve } from "node:path";

import type { Browser, BrowserType } from "@playwright/test";

import { AppError } from "./server";

/** The packages that bring Playwright's library, most direct first. */
const PACKAGES = ["playwright", "playwright-core", "@playwright/test"];

const INSTALL = "npm install --save-dev playwright && npx playwright install chromium";

/**
 * Start a Chromium. Playwright is not a dependency of the checks, since only
 * an app's own pages need a browser: it comes from the project that is
 * checked, or from beside the tool that runs the checks.
 *
 * @param projectDir - The folder the project's packages are looked up from.
 * @throws {AppError} When Playwright or its Chromium is not installed.
 */
export async function launchBrowser(projectDir: string): Promise<Browser> {
  const chromium = findChromium([resolve(projectDir, "package.json"), import.meta.url]);
  if (!chromium) {
    throw new AppError(
      "browser",
      `walking an app's own login takes Playwright, which is not installed here. Install it with: ${INSTALL}`,
    );
  }
  try {
    return await chromium.launch();
  } catch (error) {
    const said = error instanceof Error ? error.message : String(error);
    throw new AppError(
      "browser",
      /executable doesn't exist/i.test(said)
        ? "Playwright has no Chromium here. Install it with: npx playwright install chromium"
        : `Playwright could not start Chromium: ${said.split("\n")[0]}`,
    );
  }
}

function findChromium(from: readonly string[]): BrowserType | undefined {
  for (const base of from) {
    const require = createRequire(base);
    for (const name of PACKAGES) {
      try {
        return (require(name) as { chromium: BrowserType }).chromium;
      } catch {
        // Not there; the next place may have it.
      }
    }
  }
  return undefined;
}
