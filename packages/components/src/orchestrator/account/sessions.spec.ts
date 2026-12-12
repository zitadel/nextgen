import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import { accountTest, found, shows } from "../__tests__/account-fixture.js";

/** One session of the list. */
function session(id: string, userAgent: string) {
  return {
    session_id: id,
    project_id: "test",
    state: "active",
    factors: [],
    user_agent: { user_agent: userAgent, ip: "203.0.113.7" },
    created_at: "2026-12-01T09:30:00Z",
    expires_at: "2027-01-01T09:30:00Z",
  };
}

/** The reads of the sessions section: the list, and which session is the browser's own. */
function sessionReads(sessions: () => readonly ReturnType<typeof session>[]) {
  return [
    http.get("*/users/me/sessions", () => {
      return HttpResponse.json({ sessions: sessions() });
    }),
    http.get("*/sessions/me", () => {
      return HttpResponse.json({
        ...session("sess_here", "Firefox"),
        user_id: "user_test",
        user: { user_id: "user_test", identifier: "alice@acme.com" },
      });
    }),
  ];
}

const BOTH = [session("sess_here", "Firefox"), session("sess_there", "Safari")];

/** Clicks the button of one session's row. */
async function signOut(element: Element, sessionId: string): Promise<void> {
  (await found(element, `[data-session="${sessionId}"] zl-button`)).click();
}

describe("the sessions section", () => {
  accountTest("lists the sessions and marks this one", async ({ api, mount }) => {
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
    );

    const element = mount("zitadel-my-sessions");

    await shows(element, '[data-session="sess_here"] zl-pill', "This device");
    const other = await found(element, '[data-session="sess_there"]');
    expect(other.querySelector("zl-pill")).toBeNull();
    expect(other.textContent).toContain("Safari");
  });

  accountTest("signs another session out and reads the list again", async ({ api, mount }) => {
    let sessions = BOTH;
    api.use(
      ...sessionReads(() => {
        return sessions;
      }),
      http.delete("*/sessions/sess_there", () => {
        sessions = [BOTH[0] as (typeof BOTH)[number]];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-sessions");

    await signOut(element, "sess_there");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector('[data-session="sess_there"]')).toBeNull();
    });
    await found(element, '[data-session="sess_here"]');
  });

  accountTest(
    "stays signed in when the other session had already ended",
    async ({ api, mount }) => {
      let sessions = BOTH;
      api.use(
        ...sessionReads(() => {
          return sessions;
        }),
        http.delete("*/sessions/sess_there", () => {
          sessions = [BOTH[0] as (typeof BOTH)[number]];
          return HttpResponse.json({ code: "sess.not_found", message: "gone" }, { status: 404 });
        }),
      );
      const element = mount("zitadel-my-sessions");

      await signOut(element, "sess_there");

      await vi.waitFor(() => {
        expect(element.shadowRoot?.querySelector('[data-session="sess_there"]')).toBeNull();
      });
      await found(element, '[data-session="sess_here"]');
    },
  );

  accountTest("signs this browser out and announces it", async ({ api, mount }) => {
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
      http.delete("*/sessions/me", () => {
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-sessions");
    const announced = new Promise((resolve) => {
      element.addEventListener("zitadel-signout", resolve, { once: true });
    });

    await signOut(element, "sess_here");

    await announced;
    await shows(element, ".state", "You are not signed in.");
  });

  accountTest("says when signing this browser out fails", async ({ api, mount }) => {
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
      http.delete("*/sessions/me", () => {
        return new HttpResponse(null, { status: 500 });
      }),
    );
    const element = mount("zitadel-my-sessions");

    await signOut(element, "sess_here");

    await shows(element, 'section [role="alert"]', "Sign-out failed. Please try again.");
    await found(element, '[data-session="sess_here"]');
  });
});
