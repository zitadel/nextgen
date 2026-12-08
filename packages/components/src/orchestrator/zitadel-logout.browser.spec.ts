import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it as base } from "@zitadel/api-mock/vitest-browser";
import { SESSION_CHANNEL_NAME } from "../session/broadcast.js";
import { afterEach, beforeEach, describe, expect } from "vitest";
import { page, userEvent } from "vitest/browser";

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
/**
 * The project the element is configured with and the seeded session belongs to.
 */
const PROJECT_ID = "proj_demo";

/**
 * Another tab of the site, open on the session channel.
 */
interface OtherTab {
  /**
   * Every message this tab has heard on the channel so far, in order.
   */
  readonly heard: readonly unknown[];

  /**
   * Posts a message on the channel, as another tab does.
   *
   * @param message - The message to post.
   */
  post(message: unknown): void;
}

/**
 * The fixtures every test of this spec can use.
 */
interface OtherTabFixtures {
  /**
   * Another tab of the site, open on the session channel for the length of the test, and closed
   * once the test is done.
   */
  otherTab: OtherTab;
}

const it = base.extend<OtherTabFixtures>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  otherTab: async ({}, use) => {
    const channel = new BroadcastChannel(SESSION_CHANNEL_NAME);
    const heard: unknown[] = [];
    channel.addEventListener("message", (message) => {
      heard.push(message.data);
    });
    await use({
      heard,
      post: (message) => {
        channel.postMessage(message);
      },
    });
    channel.close();
  },
});

beforeEach(() => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  const logout = document.createElement("zitadel-logout");
  logout.project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  document.body.appendChild(logout);
});

afterEach(() => {
  document.querySelector("zitadel-logout")?.remove();
});

/**
 * The element under test.
 *
 * @returns The mounted `<zitadel-logout>`.
 */
const logout = (): ZitadelLogout => document.querySelector("zitadel-logout") as ZitadelLogout;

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

/**
 * The menu's Sign out button, found by its accessible name.
 *
 * @returns A locator for the Sign out button.
 */
const signOut = () => page.getByRole("button", { name: "Sign out" });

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
    await userEvent.tab();
    expect(logout().shadowRoot?.activeElement).toBe(signOut().element());

    await userEvent.keyboard("{Escape}");
    await expect.element(menu()).not.toBeInTheDocument();
    expect(logout().shadowRoot?.activeElement).toBe(trigger().element());
  });
});

describe("<zitadel-logout> announces a sign-out to other tabs (chromium)", () => {
  it("posts signed-out on the site's channel once the server has ended the session", async ({
    otherTab,
  }) => {
    await expect.element(trigger()).toBeVisible();
    await trigger().click();
    await signOut().click();

    await expect.poll(() => otherTab.heard).toEqual([{ change: "signed-out" }]);
  });
});

describe("<zitadel-logout> follows a session change in another tab (chromium)", () => {
  it("appears once another tab signs the visitor in", async ({ otherTab }) => {
    const element = logout();
    applySession(null);
    element.remove();
    document.body.appendChild(element);
    await expect.element(trigger()).not.toBeInTheDocument();

    applySession({ project_id: PROJECT_ID, user_id: "user_test" });
    otherTab.post({ change: "signed-in" });

    await expect.element(trigger()).toBeVisible();
  });
});
