import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import type { ZlButton } from "../../atoms/zl-button.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";
import type { ZitadelMyApps } from "../zitadel-my-apps.js";

/** One consent of the list. */
function consent(id: string, clientId: string) {
  return {
    id,
    client_id: clientId,
    scopes: ["openid", "profile"],
    declined_scopes: [],
    created_at: "2026-11-20T10:00:00Z",
    updated_at: "2026-11-20T10:00:00Z",
    expires_at: "2027-02-18T10:00:00Z",
  };
}

const NOTES = consent("consent_notes", "notes-app");
const MAIL = consent("consent_mail", "mail-app");

/** The list of consents. */
function consents(list: () => readonly ReturnType<typeof consent>[]) {
  return http.get("*/users/me/consents", () => {
    return HttpResponse.json({ consents: list() });
  });
}

/** Presses a button once it is on screen. */
async function press(element: Element, selector: string): Promise<void> {
  (await found(element, selector)).click();
}

describe("the connected apps section", () => {
  accountTest("lists each app and what it was granted", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [NOTES, MAIL];
      }),
    );

    const element = mount("zitadel-my-apps");

    const row = await found(element, '[data-consent="consent_notes"]');
    expect(row.textContent).toContain("notes-app");
    expect(row.querySelectorAll(".account-scopes li")).toHaveLength(2);
    expect(row.querySelector(".account-scopes")?.textContent).toContain("openid");
  });

  accountTest(
    "names an app by its client name and shows its client ID as the title",
    async ({ api, mount }) => {
      api.use(
        consents(() => {
          return [{ ...NOTES, client_name: "Notes" }];
        }),
      );

      const element = mount("zitadel-my-apps");

      const title = await found(element, '[data-consent="consent_notes"] [title]');
      expect(title.textContent).toContain("Notes");
      expect(title.getAttribute("title")).toBe("notes-app");
    },
  );

  accountTest("names a URL client by its host", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [{ ...NOTES, client_id: "https://notes.example.com/client.json" }];
      }),
    );

    const element = mount("zitadel-my-apps");

    const row = await found(element, '[data-consent="consent_notes"]');
    expect(row.textContent).toContain("notes.example.com");
    expect(row.textContent).not.toContain("client.json");
  });

  accountTest(
    "names an app whose client ID is not a web address by that ID",
    async ({ api, mount }) => {
      api.use(
        consents(() => {
          return [{ ...NOTES, client_id: "shop:web" }];
        }),
      );

      const element = mount("zitadel-my-apps");

      const title = await found(element, '[data-consent="consent_notes"] [title]');
      expect(title.textContent).toContain("shop:web");
    },
  );

  accountTest(
    "words each granted scope from the locales of the element",
    async ({ api, mount }) => {
      api.use(
        consents(() => {
          return [{ ...NOTES, scopes: ["user.read"] }];
        }),
      );

      const element = mount("zitadel-my-apps") as ZitadelMyApps;
      element.locales = { en: { "consent.scope.user.read": "View users" } };

      await vi.waitFor(() => {
        const row = element.shadowRoot?.querySelector('[data-consent="consent_notes"]');
        expect(row?.textContent).toContain("View users");
      });
    },
  );

  accountTest("words a scope of the API from the component's defaults", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [{ ...NOTES, scopes: ["user.read"] }];
      }),
    );

    const element = mount("zitadel-my-apps");

    const row = await found(element, '[data-consent="consent_notes"]');
    expect(row.querySelector(".account-scopes")?.textContent).toContain("View users");
  });

  accountTest("prefers the app's wording of a scope over the default", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [{ ...NOTES, scopes: ["user.read"] }];
      }),
    );

    const element = mount("zitadel-my-apps") as ZitadelMyApps;
    element.locales = { en: { "consent.scope.user.read": "Read users" } };

    await vi.waitFor(() => {
      const row = element.shadowRoot?.querySelector('[data-consent="consent_notes"]');
      expect(row?.textContent).toContain("Read users");
    });
  });

  accountTest("keeps the code of a scope that has no wording", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [{ ...NOTES, scopes: ["custom.scope"] }];
      }),
    );

    const element = mount("zitadel-my-apps");

    const row = await found(element, '[data-consent="consent_notes"]');
    expect(row.querySelector(".account-scopes")?.textContent).toContain("custom.scope");
  });

  accountTest("names each row's button after its item", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [{ ...NOTES, client_name: "Notes" }];
      }),
    );
    const element = mount("zitadel-my-apps");

    const button = await found<ZlButton>(element, '[data-ask="consent_notes"]');

    await expect
      .poll(() => {
        return button.shadowRoot?.querySelector("button")?.getAttribute("aria-label");
      })
      .toBe("Revoke: Notes");
  });

  accountTest("does not name the confirmation after its question", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [{ ...NOTES, client_name: "Notes" }];
      }),
    );
    const element = mount("zitadel-my-apps");

    await press(element, '[data-ask="consent_notes"]');

    await shows(
      element,
      ".account-confirm span",
      "Revoke access for Notes? It has to ask you again before it can reconnect.",
    );
    expect(element.shadowRoot?.querySelector(".account-confirm")?.hasAttribute("aria-label")).toBe(
      false,
    );
  });

  accountTest("names the app in the revoke question", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [{ ...NOTES, client_name: "Notes" }];
      }),
    );
    const element = mount("zitadel-my-apps");

    await press(element, '[data-ask="consent_notes"]');

    await shows(
      element,
      ".account-confirm span",
      "Revoke access for Notes? It has to ask you again before it can reconnect.",
    );
  });

  accountTest("says when no app is connected", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [];
      }),
    );

    const element = mount("zitadel-my-apps");

    await shows(element, "section .state", "No apps are connected.");
  });

  accountTest("writes the dates in the element's language", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [NOTES];
      }),
    );
    const element = mount("zitadel-my-apps");

    element.lang = "de";

    const row = await found(element, '[data-consent="consent_notes"]');
    await vi.waitFor(() => {
      expect(row.textContent).toContain(".02.2027");
    });
  });

  accountTest("revokes one app once confirmed", async ({ api, mount }) => {
    let list = [NOTES, MAIL];
    api.use(
      consents(() => {
        return list;
      }),
      http.delete("*/users/me/consents/consent_notes", () => {
        list = [MAIL];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-apps");

    await press(element, '[data-ask="consent_notes"]');
    await press(element, "[data-confirm]");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector('[data-consent="consent_notes"]')).toBeNull();
    });
    await found(element, '[data-consent="consent_mail"]');
  });

  accountTest("revokes every app once confirmed", async ({ api, mount }) => {
    let list = [NOTES, MAIL];
    api.use(
      consents(() => {
        return list;
      }),
      http.delete("*/users/me/consents", () => {
        list = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-apps");

    await press(element, '[data-ask="*"]');
    await press(element, "[data-confirm]");

    await shows(element, "section .state", "All apps revoked.");
  });

  accountTest("keeps the apps when a revoke is refused", async ({ api, mount }) => {
    api.use(
      consents(() => {
        return [NOTES];
      }),
      http.delete("*/users/me/consents/consent_notes", () => {
        return new HttpResponse(null, { status: 500 });
      }),
    );
    const element = mount("zitadel-my-apps");

    await press(element, '[data-ask="consent_notes"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "Could not save your changes. Please try again.",
    );
    await found(element, '[data-consent="consent_notes"]');
  });
});
