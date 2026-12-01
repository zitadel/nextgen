import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { page } from "vitest/browser";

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
 * The avatar trigger, found by its accessible name, which reads "Open" or
 * "Close user menu" with the menu state.
 *
 * @returns A locator for the trigger button.
 */
const trigger = () => page.getByRole("button", { name: /user menu/i });

/**
 * The menu the trigger opens, found by its accessible name.
 *
 * @returns A locator for the menu dialog.
 */
const menu = () => page.getByRole("dialog", { name: "User menu" });

describe("<zitadel-logout> open/close (chromium)", () => {
  it("closes when a click lands outside the element", async () => {
    await expect.element(trigger()).toBeVisible();
    await trigger().click();
    await expect.element(menu()).toBeVisible();

    document.body.click();
    await expect.element(menu()).not.toBeInTheDocument();
  });

  it("closes on Escape and returns focus to the trigger", async () => {
    await expect.element(trigger()).toBeVisible();
    await trigger().click();
    await expect.element(menu()).toBeVisible();

    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await expect.element(menu()).not.toBeInTheDocument();
    expect(logout.shadowRoot?.activeElement).toBe(trigger().element());
  });
});
