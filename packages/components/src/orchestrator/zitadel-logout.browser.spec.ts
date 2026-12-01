import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-logout.js";
import type { ZitadelLogout } from "./zitadel-logout.js";

/**
 * Real-browser checks for `<zitadel-logout>`. Outside-click + Escape close
 * behaviour and focus restoration depend on a real platform; the unit spec
 * covers identity fetching, template-slot mode, the sign-out requests and aria
 * attributes.
 *
 * The api-mock answers `GET /sessions/me` through `msw/browser` with a seeded
 * signed-in session, since the element renders only for a signed-in visitor.
 */
const PROJECT_ID = "proj_demo";

serveMockFlowApi();
let logout: ZitadelLogout;

beforeEach(() => {
  _resetConfigForTesting();
  applySession({ project_id: PROJECT_ID, user_id: "user_test" });
  logout = document.createElement("zitadel-logout");
  logout.project = configureZitadel({ proxyPath: "/__nextgen", projectId: PROJECT_ID });
  document.body.appendChild(logout);
});

afterEach(() => {
  logout.remove();
});

/**
 * Resolves the avatar trigger once the session read has named a user.
 *
 * @returns The trigger button in the element's shadow root.
 */
async function trigger(): Promise<HTMLButtonElement> {
  return vi.waitFor(() => {
    const found = logout.shadowRoot?.querySelector(".trigger");
    if (!(found instanceof HTMLButtonElement)) {
      throw new Error("the avatar trigger has not rendered");
    }
    return found;
  });
}

describe("<zitadel-logout> open/close (chromium)", () => {
  it("closes when a click lands outside the element", async () => {
    (await trigger()).click();
    await logout.updateComplete;
    expect(logout.shadowRoot?.querySelector(".dropdown")).not.toBeNull();

    document.body.click();
    await logout.updateComplete;
    expect(logout.shadowRoot?.querySelector(".dropdown")).toBeNull();
  });

  it("closes on Escape and returns focus to the trigger", async () => {
    const button = await trigger();
    button.click();
    await logout.updateComplete;

    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await logout.updateComplete;
    expect(logout.shadowRoot?.querySelector(".dropdown")).toBeNull();
    expect(logout.shadowRoot?.activeElement).toBe(button);
  });
});
