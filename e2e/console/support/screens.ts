import { expect, type Page } from "@playwright/test";

import { ERROR_STATE_TITLE } from "./copy";

/**
 * Asserts no error boundary rendered.
 *
 * Worth its own check because a boundary replaces the screen entirely: without
 * it, an assertion that some element is *absent* passes just as happily when the
 * whole route failed to load.
 */
export async function expectNoErrorBoundary(page: Page): Promise<void> {
  await expect(page.getByText(ERROR_STATE_TITLE)).toHaveCount(0);
}
