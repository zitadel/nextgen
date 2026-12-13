import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect } from "vitest";

import "../zitadel-my-deletion.js";

/**
 * Real-browser checks of the focus around the deletion question, which needs the atoms to delegate
 * the focus into their shadow roots.
 */
const PROJECT_ID = "proj_demo";

beforeEach(() => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  const element = document.createElement("zitadel-my-deletion");
  element.project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  document.body.appendChild(element);
});

afterEach(() => {
  document.querySelector("zitadel-my-deletion")?.remove();
});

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
