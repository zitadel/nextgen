import { describe, expect } from "vitest";

import "../zitadel-my-deletion.js";

import { accountBrowserTest } from "../__tests__/account-browser-fixture.js";

const it = accountBrowserTest("zitadel-my-deletion");

/**
 * Real-browser checks of the focus around the deletion question, which needs the atoms to delegate
 * the focus into their shadow roots.
 */

/**
 * A node in the shadow root of the element under test.
 *
 * @param selector - The node to find.
 * @returns The node, or `null` while it is not drawn.
 */
function node(selector: string): HTMLElement | null {
  const element = document.querySelector("zitadel-my-deletion");
  return element?.shadowRoot?.querySelector<HTMLElement>(selector) ?? null;
}

describe("the focus of the deletion question (chromium)", () => {
  it("starts on the field the phrase is typed into", async () => {
    await expect.poll(() => node('[data-ask="deletion"]')).not.toBeNull();

    node('[data-ask="deletion"]')?.click();

    await expect
      .poll(() => {
        const element = document.querySelector("zitadel-my-deletion");
        return element?.shadowRoot?.activeElement?.getAttribute("name");
      })
      .toBe("phrase");
  });
});
