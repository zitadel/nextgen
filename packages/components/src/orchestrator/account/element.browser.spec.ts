import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { HttpResponse, http } from "msw";
import type { SetupWorker } from "msw/browser";
import { afterEach, beforeEach, describe, expect } from "vitest";

import "bowser";

import "../zitadel-my-sessions.js";

/**
 * Real-browser checks of where the focus goes when an account section asks a question. They need a
 * real browser because the atoms delegate the focus into their shadow roots.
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
});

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
});
