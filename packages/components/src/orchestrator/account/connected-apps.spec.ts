import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import { accountTest, found, shows } from "../__tests__/account-fixture.js";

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
    expect(row.textContent).toContain("Granted: openid, profile");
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

    await shows(element, "section .state", "No apps are connected.");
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
