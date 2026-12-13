import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { HttpResponse, http } from "msw";
import { afterEach, beforeEach, describe, expect } from "vitest";

import "./zitadel-session.js";

/**
 * Real-browser checks of the hooks an app styles `<zitadel-session>` with: jsdom has neither
 * `::part()` nor `:state()`.
 */
const PROJECT_ID = "proj_demo";

beforeEach(() => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  const element = document.createElement("zitadel-session");
  element.project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  document.body.appendChild(element);
});

afterEach(() => {
  document.querySelector("zitadel-session")?.remove();
  document.querySelector("style[data-test]")?.remove();
});

describe("the styling hooks of the session card (chromium)", () => {
  it("styles the parts of the card and of its button from the page", async () => {
    const sheet = document.createElement("style");
    sheet.dataset.test = "";
    sheet.textContent = `
      zitadel-session::part(heading) { letter-spacing: 3px; }
      zitadel-session::part(button-root) { text-transform: uppercase; }
    `;
    document.head.appendChild(sheet);
    const root = document.querySelector("zitadel-session")?.shadowRoot;

    await expect
      .poll(() => {
        const heading = root?.querySelector('[part="heading"]');
        return heading ? getComputedStyle(heading).letterSpacing : "";
      })
      .toBe("3px");
    await expect
      .poll(() => {
        const button = root?.querySelector("zl-button")?.shadowRoot?.querySelector("button");
        return button ? getComputedStyle(button).textTransform : "";
      })
      .toBe("uppercase");
  });

  it("matches the signed-out state when the session cannot name anybody", async ({ worker }) => {
    worker.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "Missing or invalid session token." },
          { status: 401 },
        );
      }),
    );
    const element = document.querySelector("zitadel-session");

    await expect.poll(() => element?.matches(":state(signed-out)")).toBe(true);
    expect(element?.matches(":state(loading)")).toBe(false);
  });

  it("matches the signed-out state after Sign out", async () => {
    const element = document.querySelector("zitadel-session");
    await expect.poll(() => element?.shadowRoot?.querySelector('[part="identity"]')).toBeTruthy();

    element?.shadowRoot?.querySelector("zl-button")?.shadowRoot?.querySelector("button")?.click();

    await expect.poll(() => element?.matches(":state(signed-out)")).toBe(true);
    expect(element?.shadowRoot?.querySelector("zl-button")).toBeNull();
  });

  it("keeps content for the signed-out slot inside the status region", async () => {
    const element = document.querySelector("zitadel-session");
    const message = document.createElement("span");
    message.slot = "signed-out";
    message.textContent = "See you soon.";
    element?.appendChild(message);
    await expect.poll(() => element?.shadowRoot?.querySelector('[part="identity"]')).toBeTruthy();
    const status = element?.shadowRoot?.querySelector('[role="status"]');

    element?.shadowRoot?.querySelector("zl-button")?.shadowRoot?.querySelector("button")?.click();

    await expect.poll(() => message.assignedSlot).toBeTruthy();
    expect(status?.contains(message.assignedSlot)).toBe(true);
  });
});
