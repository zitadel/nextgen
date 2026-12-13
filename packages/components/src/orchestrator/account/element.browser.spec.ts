import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { HttpResponse, http } from "msw";
import type { SetupWorker } from "msw/browser";
import { afterEach, beforeEach, describe, expect } from "vitest";

import "bowser";

import "../zitadel-my-sessions.js";

/**
 * Real-browser checks of where the focus goes when an account section asks a question, and of the
 * hooks an app styles and fills a section with. They need a real browser because the atoms delegate
 * the focus into their shadow roots, and jsdom has neither `::part()` nor `:state()`.
 */
const PROJECT_ID = "proj_demo";

/**
 * One session of the list.
 *
 * @param id - The id of the session.
 * @returns The session as the API answers it.
 */
function session(id: string) {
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
}

/**
 * Serves two sessions, and drops the other one once it is revoked.
 *
 * @param worker - The mock the section talks to.
 */
function serveSessions(worker: SetupWorker): void {
  let sessions = [session("sess_here"), session("sess_there")];
  worker.use(
    http.get("*/users/me/sessions", () => {
      return HttpResponse.json({ sessions });
    }),
    http.get("*/sessions/me", () => {
      return HttpResponse.json({
        ...session("sess_here"),
        user_id: "user_test",
        user: {
          user_id: "user_test",
          identifier: "alice@acme.com",
        },
      });
    }),
    http.delete("*/sessions/sess_there", () => {
      sessions = [session("sess_here")];
      return new HttpResponse(null, { status: 204 });
    }),
  );
}

beforeEach(() => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  const element = document.createElement("zitadel-my-sessions");
  element.project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  document.body.appendChild(element);
});

afterEach(() => {
  document.querySelector("zitadel-my-sessions")?.remove();
  document.querySelector("style[data-test]")?.remove();
});

/**
 * Adds a stylesheet of the embedding page.
 *
 * @param css - The rules.
 */
function style(css: string): void {
  const sheet = document.createElement("style");
  sheet.dataset.test = "";
  sheet.textContent = css;
  document.head.appendChild(sheet);
}

/**
 * The computed value of a property of a node.
 *
 * @param target - The node.
 * @param property - The CSS property.
 * @returns The value, or an empty string while the node is not drawn.
 */
function computed(target: Element | null | undefined, property: string): string {
  return target ? getComputedStyle(target).getPropertyValue(property) : "";
}

/**
 * A node in the shadow root of the element under test.
 *
 * @param selector - The node to find.
 * @returns The node, or `null` while it is not drawn.
 */
function node(selector: string): HTMLElement | null {
  const element = document.querySelector("zitadel-my-sessions");
  return element?.shadowRoot?.querySelector<HTMLElement>(selector) ?? null;
}

/**
 * What holds the focus inside the element under test.
 *
 * @returns The focused node, or `null` when none is.
 */
function focused(): Element | null {
  return document.querySelector("zitadel-my-sessions")?.shadowRoot?.activeElement ?? null;
}

/**
 * Presses a button once it is drawn.
 *
 * @param selector - The button to press.
 */
async function press(selector: string): Promise<void> {
  await expect.poll(() => node(selector)).not.toBeNull();
  node(selector)?.click();
}

describe("the focus of a confirmed action (chromium)", () => {
  it("moves into the question and back to the button on cancel", async ({ worker }) => {
    serveSessions(worker);

    await press('[data-session="sess_there"] [data-ask]');
    await expect.poll(focused).toBe(node("[data-cancel]"));

    await press("[data-cancel]");
    await expect.poll(focused).toBe(node('[data-session="sess_there"] [data-ask]'));
  });

  it("moves to the section once the confirmed row is gone", async ({ worker }) => {
    serveSessions(worker);
    await press('[data-session="sess_there"] [data-ask]');

    await press("[data-confirm]");

    await expect.poll(() => node('[data-session="sess_there"]')).toBeNull();
    await expect.poll(focused).toBe(node("section"));
  });

  it("leaves the focus where the visitor moved it while the request ran", async ({ worker }) => {
    serveSessions(worker);
    const gate = new Promise((resolve) => {
      window.addEventListener("release", resolve, { once: true });
    });
    worker.use(
      http.delete("*/sessions/sess_there", async () => {
        await gate;
        return HttpResponse.json(
          {
            code: "internal",
            message: "no",
          },
          { status: 500 },
        );
      }),
    );
    const elsewhere = document.createElement("input");
    document.body.appendChild(elsewhere);
    await press('[data-session="sess_there"] [data-ask]');
    await press("[data-confirm]");

    elsewhere.focus();
    window.dispatchEvent(new Event("release"));
    await expect.poll(() => node('[role="alert"]:not(.live)')).not.toBeNull();

    expect(document.activeElement).toBe(elsewhere);
    elsewhere.remove();
  });

  it("keeps the focus ring of the section clear of its text", async ({ worker }) => {
    serveSessions(worker);
    await press('[data-session="sess_there"] [data-ask]');
    await press("[data-confirm]");
    await expect.poll(focused).toBe(node("section"));

    await expect.poll(() => computed(node("section"), "outline-offset")).toBe("8px");
  });
});

describe("the styling hooks of a section (chromium)", () => {
  it("styles a structural part and an atom part from the page", async ({ worker }) => {
    serveSessions(worker);
    style(`
      zitadel-my-sessions::part(item) { letter-spacing: 3px; }
      zitadel-my-sessions::part(button-root) { text-transform: uppercase; }
    `);

    await expect
      .poll(() => computed(node('[data-session="sess_there"]'), "letter-spacing"))
      .toBe("3px");
    await expect
      .poll(() => {
        const button = node('[data-session="sess_there"] zl-button');
        return computed(button?.shadowRoot?.querySelector('[part="root"]'), "text-transform");
      })
      .toBe("uppercase");
  });

  it("matches the confirming state while a question is open", async ({ worker }) => {
    serveSessions(worker);
    const element = document.querySelector("zitadel-my-sessions");

    await press('[data-session="sess_there"] [data-ask]');

    await expect.poll(() => element?.matches(":state(confirming)")).toBe(true);
    await press("[data-cancel]");
    await expect.poll(() => element?.matches(":state(confirming)")).toBe(false);
    expect(element?.matches(":state(loading)")).toBe(false);
  });

  it("matches the error state when the sessions cannot be read", async ({ worker }) => {
    serveSessions(worker);
    worker.use(
      http.get("*/users/me/sessions", () => {
        return new HttpResponse(null, { status: 500 });
      }),
    );
    const element = document.querySelector("zitadel-my-sessions");

    await expect.poll(() => element?.matches(":state(error)")).toBe(true);
  });

  it("matches the empty state and shows the slotted content", async ({ worker }) => {
    serveSessions(worker);
    worker.use(
      http.get("*/users/me/sessions", () => {
        return HttpResponse.json({ sessions: [] });
      }),
    );
    const element = document.querySelector("zitadel-my-sessions");
    element?.insertAdjacentHTML(
      "beforeend",
      `<p slot="empty">No devices yet</p><a slot="actions" href="/help">Help</a>`,
    );

    await expect.poll(() => element?.matches(":state(empty)")).toBe(true);
    const slot = node('slot[name="empty"]') as HTMLSlotElement;
    expect(slot.assignedElements()).toHaveLength(1);
    expect((node('slot[name="actions"]') as HTMLSlotElement).assignedElements()).toHaveLength(1);
  });

  it("replaces the heading text through the slot", async ({ worker }) => {
    serveSessions(worker);
    const element = document.querySelector("zitadel-my-sessions");

    element?.insertAdjacentHTML("beforeend", `<span slot="heading">Your devices</span>`);

    await expect
      .poll(() => (node('slot[name="heading"]') as HTMLSlotElement).assignedElements().length)
      .toBe(1);
  });

  it("draws no divider under the last row when nothing follows the list", async ({ worker }) => {
    serveSessions(worker);
    const rows = () => [
      ...(document
        .querySelector("zitadel-my-sessions")
        ?.shadowRoot?.querySelectorAll<HTMLElement>(".account-item") ?? []),
    ];

    await expect.poll(() => rows().length).toBe(2);

    expect(rows().map((row) => getComputedStyle(row).borderBottomWidth)).toEqual(["1px", "0px"]);
  });
});
