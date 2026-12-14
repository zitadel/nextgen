import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import type { ZlField } from "../../atoms/zl-field.js";
import type { ZlButton } from "../../atoms/zl-button.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";
import type { ZitadelProfileUpdateDetail } from "./element.js";

interface Passkey {
  readonly id: string;
  readonly name: string;
  readonly created_at: string;
  readonly last_used_at?: string;
}

const PASSKEY: Passkey = { id: "upk_1", name: "Work laptop", created_at: "2026-10-12T14:05:00Z" };

/**
 * The list of passkeys.
 *
 * @param list - Reads the passkeys the mock holds at the time of the request.
 * @returns The mock handler.
 */
function passkeys(list: () => readonly Passkey[]) {
  return http.get("*/users/me/passkeys", () => {
    return HttpResponse.json({ passkeys: list() });
  });
}

/**
 * A removal the server refuses with an error code.
 *
 * @param code - The error code of the refusal.
 * @param status - Its HTTP status code.
 * @returns The mock handler.
 */
function refusedRemoval(code: string, status: number) {
  return http.delete("*/users/me/passkeys/upk_1", () => {
    return HttpResponse.json({ code, message: "no" }, { status });
  });
}

/**
 * Presses a button once it is on screen.
 *
 * @param element - The mounted element.
 * @param selector - The button to press.
 */
async function press(element: Element, selector: string): Promise<void> {
  (await found(element, selector)).click();
}

describe("the passkeys section", () => {
  accountTest("offers to add one when there is none", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [];
      }),
    );

    const element = mount("zitadel-my-passkeys");

    await shows(element, "section .account-note", "You have no passkeys.");
    await found(element, "[data-add]");
  });

  accountTest("says when the browser has no passkeys", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [];
      }),
    );
    const element = mount("zitadel-my-passkeys");

    (await found<HTMLFormElement>(element, "[data-add-form]")).requestSubmit();

    await shows(element, 'section [role="alert"]', "This browser does not support passkeys.");
  });

  accountTest("names each row's button after its item", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
    );
    const element = mount("zitadel-my-passkeys");

    const button = await found<ZlButton>(element, '[data-ask="upk_1"]');

    await expect
      .poll(() => {
        return button.shadowRoot?.querySelector("button")?.getAttribute("aria-label");
      })
      .toBe("Remove: Work laptop");
  });

  accountTest("names the buttons of a passkey that has no name", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [{ ...PASSKEY, name: "" }];
      }),
    );

    const element = mount("zitadel-my-passkeys");

    const rename = await found<ZlButton>(element, "[data-rename]");
    expect(rename.accessibleName).toBe("Rename: Passkey");
  });

  accountTest("asks before removing, and can be cancelled", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-cancel]");

    await found(element, '[data-ask="upk_1"]');
    expect(element.shadowRoot?.querySelector("[data-confirm]")).toBeNull();
  });

  accountTest("hides Rename while the row asks to remove it", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await found(element, "[data-confirm]");

    expect(element.shadowRoot?.querySelector('[data-rename="upk_1"]')).toBeNull();
  });

  accountTest("removes once confirmed", async ({ api, mount }) => {
    let list = [PASSKEY];
    api.use(
      passkeys(() => {
        return list;
      }),
      http.delete("*/users/me/passkeys/upk_1", () => {
        list = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    await shows(element, "section .account-note", "You have no passkeys.");
  });

  accountTest("says why the only way to sign in stays", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
      refusedRemoval("user.last_sign_in_method", 409),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "This passkey is your only way to sign in, so it cannot be removed.",
    );
    await found(element, '[data-passkey="upk_1"]');
  });

  accountTest("says the root account is managed by configuration", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
      refusedRemoval("user.root_protected", 403),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "This is the administrator account from the server configuration. You cannot change it here.",
    );
  });

  accountTest("asks to sign in again when the sign-in is old", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
      refusedRemoval("user.sign_in_required", 403),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "For your security, sign out and sign in again, then remove the passkey within 15 minutes.",
    );
  });

  accountTest("drops a passkey that was already removed", async ({ api, mount }) => {
    let list = [PASSKEY];
    api.use(
      passkeys(() => {
        return list;
      }),
      http.delete("*/users/me/passkeys/upk_1", () => {
        list = [];
        return HttpResponse.json(
          { code: "user.passkey_not_found", message: "gone" },
          { status: 404 },
        );
      }),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector("[data-passkey]")).toBeNull();
    });
  });

  accountTest("shows when each passkey was last used", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [
          { ...PASSKEY, last_used_at: "2026-11-02T09:30:00Z" },
          { ...PASSKEY, id: "upk_2", name: "Phone" },
        ];
      }),
    );
    const element = mount("zitadel-my-passkeys");

    expect((await found(element, '[data-passkey="upk_1"]')).textContent).toContain("Last used");
    expect((await found(element, '[data-passkey="upk_2"]')).textContent).toContain("Never used");
  });

  accountTest("writes the dates in the element's language", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
    );
    const element = mount("zitadel-my-passkeys");

    element.lang = "de";

    const row = await found(element, '[data-passkey="upk_1"]');
    await vi.waitFor(() => {
      expect(row.textContent).toContain(".10.2026");
    });
  });

  accountTest("renames a passkey in its row", async ({ api, mount }) => {
    let list: readonly Passkey[] = [PASSKEY];
    api.use(
      passkeys(() => {
        return list;
      }),
      http.patch("*/users/me/passkeys/upk_1", async ({ request }) => {
        const body = (await request.json()) as { name: string };
        list = [{ ...PASSKEY, name: body.name }];
        return HttpResponse.json(list[0]);
      }),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-rename="upk_1"]');
    const save = await found(element, '[data-passkey="upk_1"] zl-button[type="submit"]');
    expect(save.getAttribute("label")).toBe("Save");
    (await found<ZlField>(element, '[data-passkey="upk_1"] [data-name]')).value = "Phone";
    const reported: ZitadelProfileUpdateDetail[] = [];
    element.addEventListener("zitadel-profile-update", (event) => {
      reported.push((event as CustomEvent<ZitadelProfileUpdateDetail>).detail);
    });
    (await found<HTMLFormElement>(element, '[data-passkey="upk_1"] form')).requestSubmit();

    await shows(element, '[data-passkey="upk_1"] .account-item-body > span', "Phone");
    await shows(element, 'section [role="status"]', "Your passkey was renamed.");
    expect(reported).toEqual([{ section: "passkeys", action: "rename" }]);
  });

  accountTest("announces a passkey that was removed", async ({ api, mount }) => {
    let list = [PASSKEY];
    api.use(
      passkeys(() => {
        return list;
      }),
      http.delete("*/users/me/passkeys/upk_1", () => {
        list = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    await shows(element, 'section [role="status"]', "Your passkey was removed.");
  });

  accountTest("asks for a name before a passkey is renamed to nothing", async ({ api, mount }) => {
    let sent = false;
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
      http.patch("*/users/me/passkeys/upk_1", () => {
        sent = true;
        return HttpResponse.json(PASSKEY);
      }),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-rename="upk_1"]');
    (await found<ZlField>(element, '[data-passkey="upk_1"] [data-name]')).value = "   ";
    (await found<HTMLFormElement>(element, '[data-passkey="upk_1"] form')).requestSubmit();

    const field = await found<ZlField>(element, '[data-passkey="upk_1"] [data-name]');
    await vi.waitFor(() => {
      expect(field.error).toBe("Enter a name for your passkey.");
    });
    expect(sent).toBe(false);
  });

  accountTest("words a refused name itself", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
      http.patch("*/users/me/passkeys/upk_1", () => {
        return HttpResponse.json(
          { code: "req.invalid", message: "name is too long" },
          { status: 400 },
        );
      }),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-rename="upk_1"]');
    (await found<ZlField>(element, '[data-passkey="upk_1"] [data-name]')).value = "Too long";
    (await found<HTMLFormElement>(element, '[data-passkey="upk_1"] form')).requestSubmit();

    await shows(element, 'section [role="alert"]', "That name cannot be used. Try a shorter one.");
    expect((await found<ZlField>(element, '[data-passkey="upk_1"] [data-name]')).value).toBe(
      "Too long",
    );
  });

  accountTest("links to the sign-in page with the page to return to", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
      refusedRemoval("user.sign_in_required", 403),
    );
    const element = mount("zitadel-my-passkeys");
    element.setAttribute("sign-in-url", "https://auth.example.com/ui/login");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    const link = await found<HTMLAnchorElement>(element, "section a.sign-in");
    expect(new URL(link.href).searchParams.get("next")).toBe(
      `${window.location.pathname}${window.location.search}${window.location.hash}`,
    );
  });

  accountTest("keeps the parameters the sign-in page already has", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
      refusedRemoval("user.sign_in_required", 403),
    );
    const element = mount("zitadel-my-passkeys");
    element.setAttribute("sign-in-url", "https://auth.example.com/ui/login?client=app");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    const link = await found<HTMLAnchorElement>(element, "section a.sign-in");
    expect(new URL(link.href).searchParams.get("client")).toBe("app");
  });

  accountTest("offers no link without a sign-in address", async ({ api, mount }) => {
    api.use(
      passkeys(() => {
        return [PASSKEY];
      }),
      refusedRemoval("user.sign_in_required", 403),
    );
    const element = mount("zitadel-my-passkeys");

    await press(element, '[data-ask="upk_1"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "For your security, sign out and sign in again, then remove the passkey within 15 minutes.",
    );
    expect(element.shadowRoot?.querySelector("a.sign-in")).toBeNull();
  });

  accountTest(
    "offers no link to a sign-in address that is not a web address",
    async ({ api, mount }) => {
      api.use(
        passkeys(() => {
          return [PASSKEY];
        }),
        refusedRemoval("user.sign_in_required", 403),
      );
      const element = mount("zitadel-my-passkeys");
      element.setAttribute("sign-in-url", "javascript:alert(1)");

      await press(element, '[data-ask="upk_1"]');
      await press(element, "[data-confirm]");

      await shows(
        element,
        'section [role="alert"]',
        "For your security, sign out and sign in again, then remove the passkey within 15 minutes.",
      );
      expect(element.shadowRoot?.querySelector("a.sign-in")).toBeNull();
    },
  );
});
