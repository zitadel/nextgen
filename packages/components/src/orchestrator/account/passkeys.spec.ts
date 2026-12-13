import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import { accountTest, found, shows } from "../__tests__/account-fixture.js";

const PASSKEY = { id: "upk_1", name: "Work laptop", created_at: "2026-10-12T14:05:00Z" };

/**
 * The list of passkeys.
 *
 * @param list - Reads the passkeys the mock holds at the time of the request.
 * @returns The mock handler.
 */
function passkeys(list: () => readonly (typeof PASSKEY)[]) {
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

    await press(element, "[data-add]");

    await shows(element, 'section [role="alert"]', "This browser does not support passkeys.");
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
});
