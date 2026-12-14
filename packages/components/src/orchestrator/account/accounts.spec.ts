import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import type { ZlButton } from "../../atoms/zl-button.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";

const LINK = {
  id: "idl_1",
  connection_id: "google",
  connection_name: "Google",
  created_at: "2026-10-12T14:05:00Z",
};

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

  accountTest("writes the dates in the element's language", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [LINK];
      }),
    );
    const element = mount("zitadel-my-accounts");

    element.lang = "de";

    const row = await found(element, '[data-link="idl_1"]');
    await vi.waitFor(() => {
      expect(row.textContent).toContain(".10.2026");
    });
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

  accountTest("titles the account with its provider name", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [LINK];
      }),
    );
    const element = mount("zitadel-my-accounts");

    await shows(element, '[data-link="idl_1"] .account-item-body > span:first-child', "Google");
  });

  accountTest("titles the account with its ID when the name is empty", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [
          {
            ...LINK,
            connection_name: "",
          },
        ];
      }),
    );
    const element = mount("zitadel-my-accounts");

    await shows(element, '[data-link="idl_1"] .account-item-body > span:first-child', "google");
  });

  accountTest(
    "says when the account was linked, and never shows an email",
    async ({ api, mount }) => {
      api.use(
        links(() => {
          return [LINK];
        }),
      );
      const element = mount("zitadel-my-accounts");

      const detail = await found(element, '[data-link="idl_1"] .account-item-detail');
      expect(detail.textContent).not.toContain("@");
    },
  );

  accountTest("names each row's button after its item", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [LINK];
      }),
    );
    const element = mount("zitadel-my-accounts");

    const button = await found<ZlButton>(element, '[data-ask="idl_1"]');

    await expect
      .poll(() => {
        return button.shadowRoot?.querySelector("button")?.getAttribute("aria-label");
      })
      .toBe("Unlink: Google");
  });

  accountTest("names the provider in the unlink question", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [LINK];
      }),
    );
    const element = mount("zitadel-my-accounts");

    await press(element, '[data-ask="idl_1"]');

    await shows(
      element,
      '[data-link="idl_1"] .account-confirm > span',
      "Unlink Google? You can no longer sign in with this account, and your personal access tokens stop working.",
    );
  });

  accountTest("says the root account is managed by configuration", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [LINK];
      }),
      http.delete("*/users/me/identity_links/idl_1", () => {
        return HttpResponse.json({ code: "user.root_protected", message: "no" }, { status: 403 });
      }),
    );
    const element = mount("zitadel-my-accounts");

    await press(element, '[data-ask="idl_1"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "This is the administrator account from the server configuration. You cannot change it here.",
    );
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

  accountTest("asks to sign in again when the sign-in is old", async ({ api, mount }) => {
    api.use(
      links(() => {
        return [LINK];
      }),
      http.delete("*/users/me/identity_links/idl_1", () => {
        return HttpResponse.json({ code: "user.sign_in_required", message: "no" }, { status: 403 });
      }),
    );
    const element = mount("zitadel-my-accounts");
    element.setAttribute("sign-in-url", "https://auth.example.com/ui/login");

    await press(element, '[data-ask="idl_1"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "For your security, sign out and sign in again, then unlink the account within 15 minutes.",
    );
    await found(element, "section a.sign-in");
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
