import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import type { ZlButton } from "../../atoms/zl-button.js";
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

const CHROME_MAC =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36";

/** Asks to sign one session's row out, then confirms it. */
async function signOut(element: Element, sessionId: string): Promise<void> {
  (await found(element, `[data-session="${sessionId}"] [data-ask]`)).click();
  (await found(element, `[data-session="${sessionId}"] [data-confirm]`)).click();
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

  accountTest("writes the dates in the element's language", async ({ api, mount }) => {
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
    );
    const element = mount("zitadel-my-sessions");

    element.lang = "de";

    const row = await found(element, '[data-session="sess_there"]');
    await vi.waitFor(() => {
      expect(row.textContent).toContain("01.12.2026");
    });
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

  accountTest("asks to sign out this device by name", async ({ api, mount }) => {
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
    );
    const element = mount("zitadel-my-sessions");

    (await found(element, '[data-session="sess_here"] [data-ask]')).click();

    await shows(
      element,
      '[data-session="sess_here"] [part="confirm-question"]',
      "Sign out this device?",
    );
  });

  accountTest("announces the session that was signed out", async ({ api, mount }) => {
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

    await shows(element, "section .state", "Session signed out.");
  });

  accountTest("announces the other sessions that were signed out", async ({ api, mount }) => {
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

    (await found(element, '[data-ask="others"]')).click();
    (await found(element, "[data-confirm]")).click();

    await shows(element, "section .state", "Other sessions signed out.");
  });

  accountTest("puts signing the other sessions out below the list", async ({ api, mount }) => {
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
    );
    const element = mount("zitadel-my-sessions");

    const list = await found(element, '[part="list"]');
    const others = await found(element, '[data-ask="others"]');

    expect(list.compareDocumentPosition(others) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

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

  accountTest("words Cancel in the element's language", async ({ api, mount }) => {
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
    );
    const element = mount("zitadel-my-sessions");
    element.lang = "de";

    (await found(element, '[data-session="sess_there"] [data-ask]')).click();

    const cancel = await found(element, "[data-cancel]");
    await vi.waitFor(() => {
      expect(cancel.getAttribute("label")).toBe("Abbrechen");
    });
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

  accountTest("keeps a session when the visitor cancels its sign-out", async ({ api, mount }) => {
    let deletes = 0;
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
      http.delete("*/sessions/sess_there", () => {
        deletes += 1;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-sessions");
    (await found(element, '[data-session="sess_there"] [data-ask]')).click();

    (await found(element, '[data-session="sess_there"] [data-cancel]')).click();

    await found(element, '[data-session="sess_there"] [data-ask]');
    expect(deletes).toBe(0);
  });

  accountTest("names each sign-out button after its session", async ({ api, mount }) => {
    api.use(
      ...sessionReads(() => {
        return BOTH;
      }),
    );
    const element = mount("zitadel-my-sessions");

    const button = await found<ZlButton>(element, '[data-session="sess_there"] [data-ask]');

    await expect
      .poll(() => {
        return button.shadowRoot?.querySelector("button")?.getAttribute("aria-label");
      })
      .toMatch(/^Sign out: \S/);
  });

  accountTest(
    "offers no sign-out of all other devices without another session",
    async ({ api, mount }) => {
      api.use(
        ...sessionReads(() => {
          return [session("sess_here", "Firefox")];
        }),
      );
      const element = mount("zitadel-my-sessions");

      await found(element, '[data-session="sess_here"]');
      expect(element.shadowRoot?.querySelector('[data-ask="others"]')).toBeNull();
    },
  );

  accountTest(
    "signs every other session out at once and reads the list once",
    async ({ api, mount }) => {
      let sessions = [
        session("sess_here", "Firefox"),
        session("sess_there", "Safari"),
        session("sess_third", "Edge"),
      ];
      let reads = 0;
      let deletes = 0;
      api.use(
        ...sessionReads(() => {
          reads += 1;
          return sessions;
        }),
        http.delete("*/sessions/sess_there", () => {
          deletes += 1;
          sessions = sessions.filter((item) => {
            return item.session_id !== "sess_there";
          });
          return new HttpResponse(null, { status: 204 });
        }),
        http.delete("*/sessions/sess_third", () => {
          deletes += 1;
          sessions = sessions.filter((item) => {
            return item.session_id !== "sess_third";
          });
          return new HttpResponse(null, { status: 204 });
        }),
      );
      const element = mount("zitadel-my-sessions");
      await found(element, '[data-session="sess_third"]');
      const reported: unknown[] = [];
      element.addEventListener("zitadel-profile-update", (event) => {
        reported.push((event as CustomEvent).detail);
      });

      (await found(element, '[data-ask="others"]')).click();
      (await found(element, "[data-confirm]")).click();

      await vi.waitFor(() => {
        expect(element.shadowRoot?.querySelector('[data-session="sess_third"]')).toBeNull();
      });
      expect(deletes).toBe(2);
      expect(reads).toBe(2);
      expect(reported).toEqual([{ section: "sessions", action: "revoke" }]);
      await found(element, '[data-session="sess_here"]');
    },
  );

  accountTest(
    "says when some other sessions could not be signed out and reads the list again",
    async ({ api, mount }) => {
      let sessions = [
        session("sess_here", "Firefox"),
        session("sess_there", "Safari"),
        session("sess_third", "Edge"),
      ];
      api.use(
        ...sessionReads(() => {
          return sessions;
        }),
        http.delete("*/sessions/sess_there", () => {
          sessions = sessions.filter((item) => {
            return item.session_id !== "sess_there";
          });
          return new HttpResponse(null, { status: 204 });
        }),
        http.delete("*/sessions/sess_third", () => {
          return new HttpResponse(null, { status: 500 });
        }),
      );
      const element = mount("zitadel-my-sessions");
      await found(element, '[data-session="sess_third"]');

      (await found(element, '[data-ask="others"]')).click();
      (await found(element, "[data-confirm]")).click();

      await shows(
        element,
        'section [role="alert"]',
        "Some devices could not be signed out. Please try again.",
      );
      await vi.waitFor(() => {
        expect(element.shadowRoot?.querySelector('[data-session="sess_there"]')).toBeNull();
      });
      await found(element, '[data-session="sess_third"]');
    },
  );

  accountTest(
    "names the browser and system of a session and keeps the agent as a tooltip",
    async ({ api, mount }) => {
      api.use(
        ...sessionReads(() => {
          return [session("sess_here", "Firefox"), session("sess_there", CHROME_MAC)];
        }),
      );
      const element = mount("zitadel-my-sessions");

      await shows(element, '[data-session="sess_there"] [title]', "Chrome on macOS");
      const device = await found(element, '[data-session="sess_there"] [title]');
      expect(device.getAttribute("title")).toBe(CHROME_MAC);
    },
  );

  accountTest(
    "names a session with an empty agent as an unknown device",
    async ({ api, mount }) => {
      api.use(
        ...sessionReads(() => {
          return [session("sess_here", "Firefox"), session("sess_there", "")];
        }),
      );
      const element = mount("zitadel-my-sessions");

      await shows(element, '[data-session="sess_there"] [title]', "Unknown device");
    },
  );
});
