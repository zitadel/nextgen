import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { HttpResponse, http } from "msw";
import { afterEach, beforeEach, describe, expect } from "vitest";
import { userEvent } from "vitest/browser";

import "../zitadel-my-password.js";

/**
 * Real-browser checks of the focus around the confirmation of a password change, which needs the
 * atoms to delegate the focus into their shadow roots.
 */
const PROJECT_ID = "proj_demo";

beforeEach(() => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  const element = document.createElement("zitadel-my-password");
  element.project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  document.body.appendChild(element);
});

afterEach(() => {
  document.querySelector("zitadel-my-password")?.remove();
});

/**
 * A node in the shadow root of the element under test.
 *
 * @param selector - The node to find.
 * @returns The node, or `null` while it is not drawn.
 */
function node(selector: string): HTMLElement | null {
  const element = document.querySelector("zitadel-my-password");
  return element?.shadowRoot?.querySelector<HTMLElement>(selector) ?? null;
}

/**
 * What holds the focus inside the element under test.
 *
 * @returns The focused node, or `null` when none is.
 */
function focused(): Element | null {
  return document.querySelector("zitadel-my-password")?.shadowRoot?.activeElement ?? null;
}

describe("the focus of a password change (chromium)", () => {
  it("returns to the submit button on cancel", async ({ worker }) => {
    worker.use(
      http.get("*/users/me/password", () => {
        return HttpResponse.json({
          enabled: true,
        });
      }),
    );
    await expect.poll(() => node('[name="repeat_password"]')).not.toBeNull();
    for (const name of ["new_password", "repeat_password"]) {
      node(`[name="${name}"]`)?.focus();
      await userEvent.keyboard("new secret");
    }

    node('zl-button[type="submit"]')?.click();
    await expect.poll(() => focused()?.hasAttribute("data-cancel")).toBe(true);

    node("[data-cancel]")?.click();
    await expect.poll(() => focused()?.getAttribute("type")).toBe("submit");
  });
});
