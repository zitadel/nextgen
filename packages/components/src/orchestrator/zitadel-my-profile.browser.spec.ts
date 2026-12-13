import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { HttpResponse, http } from "msw";
import type { SetupWorker } from "msw/browser";
import { afterEach, beforeEach, describe, expect } from "vitest";
import { page } from "vitest/browser";

import "bowser";

import "./zitadel-my-profile.js";

/**
 * Real-browser checks of the hooks an app styles and fills `<zitadel-my-profile>` with: jsdom has
 * neither `::part()` nor `:state()`.
 */
const PROJECT_ID = "proj_demo";

/**
 * Serves one other session, or none.
 *
 * @param worker - The mock the page talks to.
 * @param ids - The ids of the sessions to list.
 */
function serveSessions(worker: SetupWorker, ids: readonly string[]): void {
  worker.use(
    http.get("*/users/me/sessions", () => {
      return HttpResponse.json({
        sessions: ids.map((id) => {
          return {
            session_id: id,
            project_id: PROJECT_ID,
            state: "active",
            factors: [],
            user_agent: {
              user_agent: "Firefox",
            },
            created_at: "2026-12-01T09:30:00Z",
            expires_at: "2027-01-01T09:30:00Z",
          };
        }),
      });
    }),
  );
}

/**
 * Mounts the page on its sessions tab.
 *
 * @param children - The markup between the tags of the page.
 * @returns The page.
 */
function mount(children: string): HTMLElement {
  const profile = document.createElement("zitadel-my-profile");
  profile.innerHTML = children;
  profile.project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  document.body.appendChild(profile);
  return profile;
}

beforeEach(() => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  window.history.replaceState(null, "", "#sessions");
});

afterEach(() => {
  document.querySelector("zitadel-my-profile")?.remove();
  document.querySelector("style[data-test]")?.remove();
  window.history.replaceState(null, "", window.location.pathname);
});

describe("the styling hooks of the account page (chromium)", () => {
  it("re-exports the parts and the state of a tab through the page", async ({ worker }) => {
    serveSessions(worker, ["sess_there"]);
    const sheet = document.createElement("style");
    sheet.dataset.test = "";
    sheet.textContent = `
      zitadel-my-profile::part(item) { letter-spacing: 3px; }
      zitadel-my-profile::part(tab-content):state(confirming) { word-spacing: 5px; }
    `;
    document.head.appendChild(sheet);
    const profile = mount("");
    const tab = () => profile.shadowRoot?.querySelector("zitadel-my-sessions") ?? null;
    const row = () => tab()?.shadowRoot?.querySelector('[data-session="sess_there"]');
    const computed = (target: Element | null | undefined, property: string) => {
      return target ? getComputedStyle(target).getPropertyValue(property) : "";
    };

    await expect.poll(() => computed(row(), "letter-spacing")).toBe("3px");

    row()?.querySelector<HTMLElement>("[data-ask]")?.click();

    await expect.poll(() => computed(tab(), "word-spacing")).toBe("5px");
  });

  it("fills the slots of the page and of a nested section", async ({ worker }) => {
    serveSessions(worker, []);

    const profile = mount(`
      <span slot="heading">Your Acme account</span>
      <zitadel-my-sessions>
        <p slot="empty">No other devices.</p>
        <a slot="actions" href="/help/devices">Help with devices</a>
      </zitadel-my-sessions>
    `);

    const section = profile.querySelector("zitadel-my-sessions");
    const assigned = (root: ShadowRoot | null | undefined, name: string) => {
      const slot = root?.querySelector<HTMLSlotElement>(`slot[name="${name}"]`);
      return slot?.assignedElements().length ?? 0;
    };
    await expect.poll(() => assigned(profile.shadowRoot, "heading")).toBe(1);
    await expect.poll(() => assigned(section?.shadowRoot, "empty")).toBe(1);
    await expect.poll(() => assigned(section?.shadowRoot, "actions")).toBe(1);
  });

  it("shows every tab on a wide screen, without a sideways scroll", async ({ worker }) => {
    serveSessions(worker, []);
    await page.viewport(1024, 768);

    const profile = mount("");
    profile.style.width = "20rem";
    const strip = () => profile.shadowRoot?.querySelector('[role="tablist"]');

    await expect
      .poll(() => (strip() ? strip()!.scrollWidth <= strip()!.clientWidth : false))
      .toBe(true);
    await page.viewport(414, 896);
  });

  it("keeps the page card at the top, so the navigation stays put", async ({ worker }) => {
    serveSessions(worker, []);
    await page.viewport(1024, 1000);

    const profile = mount("");
    profile.setAttribute("variant", "page");
    const card = () => profile.shadowRoot?.querySelector("zl-card");

    const shell = () => profile.shadowRoot?.querySelector("zl-page-shell");
    await expect.poll(() => shell()?.getBoundingClientRect().height ?? 0).toBeGreaterThan(900);
    await expect.poll(() => card()?.getBoundingClientRect().height ?? 0).toBeGreaterThan(100);

    expect(card()?.getBoundingClientRect().top).toBeLessThan(100);
    await page.viewport(414, 896);
  });
});
