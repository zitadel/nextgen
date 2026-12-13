import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import { accountTest, found, shows } from "../__tests__/account-fixture.js";

const LINK = { id: "idl_1", connection_id: "google", created_at: "2026-10-12T14:05:00Z" };

/** The list of linked accounts. */
function links(list: () => readonly (typeof LINK)[]) {
  return http.get("*/users/me/identity_links", () => {
    return HttpResponse.json({ identity_links: list() });
  });
}

/** Presses a button once it is on screen. */
async function press(element: Element, selector: string): Promise<void> {
  (await found(element, selector)).click();
}

describe("the accounts section", () => {
  accountTest("says when no account is linked", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [];
      }),
    );

    const element = mount("zitadel-my-accounts");

    await shows(element, "section .state", "No accounts are linked.");
  });

  accountTest("asks before unlinking, and can be cancelled", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [LINK];
      }),
    );
    const element = mount("zitadel-my-accounts");

    await press(element, '[data-ask="idl_1"]');
    await press(element, "[data-cancel]");

    await found(element, '[data-ask="idl_1"]');
    expect(element.shadowRoot?.querySelector("[data-confirm]")).toBeNull();
  });

  accountTest("unlinks once confirmed", async ({ api, mount }) => {
    let list = [LINK];
    api.use(
      links(() => {
        return list;
      }),
      http.delete("*/users/me/identity_links/idl_1", () => {
        list = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-accounts");

    await press(element, '[data-ask="idl_1"]');
    await press(element, "[data-confirm]");

    await shows(element, "section .state", "No accounts are linked.");
  });

  accountTest("says why the only way to sign in stays", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [LINK];
      }),
      http.delete("*/users/me/identity_links/idl_1", () => {
        return HttpResponse.json(
          { code: "user.last_sign_in_method", message: "no" },
          { status: 409 },
        );
      }),
    );
    const element = mount("zitadel-my-accounts");

    await press(element, '[data-ask="idl_1"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "This account is your only way to sign in, so it cannot be unlinked.",
    );
    await found(element, '[data-link="idl_1"]');
  });

  accountTest("drops a link that was already removed", async ({ api, mount }) => {
    let list = [LINK];
    api.use(
      links(() => {
        return list;
      }),
      http.delete("*/users/me/identity_links/idl_1", () => {
        list = [];
        return HttpResponse.json(
          { code: "user.identity_link_not_found", message: "gone" },
          { status: 404 },
        );
      }),
    );
    const element = mount("zitadel-my-accounts");

    await press(element, '[data-ask="idl_1"]');
    await press(element, "[data-confirm]");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector("[data-link]")).toBeNull();
    });
  });
});
