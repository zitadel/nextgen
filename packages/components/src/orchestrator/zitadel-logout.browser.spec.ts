import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect } from "vitest";
import { page, userEvent } from "vitest/browser";

import { SessionStore } from "../session/session-store.js";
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

beforeEach(async () => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  const project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  await SessionStore.of(project).refresh();
  const logout = document.createElement("zitadel-logout");
  logout.project = project;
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

describe("<zitadel-logout> on the page session (chromium)", () => {
  it("does not mark the session as refreshing when it mounts", async () => {
    await expect.element(trigger()).toBeVisible();
    const project = logout().project;
    if (!project) {
      throw new Error("the element has a project");
    }
    const session = SessionStore.of(project);
    await session.refresh();
    const refreshing: boolean[] = [];
    const stop = session.subscribe((state) => {
      refreshing.push(state.isRefreshing);
    });

    logout().remove();
    const again = document.createElement("zitadel-logout");
    again.project = project;
    document.body.appendChild(again);
    await again.updateComplete;
    await session.settled();
    stop();

    expect(refreshing).not.toContain(true);
  });

  it("fires zitadel-signout and follows post-sign-out-url when signing out removes it", async () => {
    await expect.element(trigger()).toBeVisible();
    const element = logout();
    const project = element.project;
    if (!project) {
      throw new Error("the element has a project");
    }
    element.postSignOutUrl = "#signed-out";
    const stop = SessionStore.of(project).subscribe((state) => {
      if (state.status === "unauthenticated") {
        element.remove();
      }
    });
    let heard = 0;
    const listener = (): void => {
      heard += 1;
    };
    document.addEventListener("zitadel-signout", listener);
    const before = location.href;

    try {
      await trigger().click();
      await signOut().click();

      await expect.poll(() => [heard, location.hash]).toEqual([1, "#signed-out"]);
    } finally {
      stop();
      document.removeEventListener("zitadel-signout", listener);
      history.replaceState(null, "", before);
    }
  });
});
