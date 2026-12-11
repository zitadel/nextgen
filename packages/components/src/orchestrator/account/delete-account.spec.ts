import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import { accountTest, found, shows } from "../__tests__/account-fixture.js";

/**
 * A deletion the server refuses with an error code.
 *
 * @param code - The error code of the refusal.
 * @param status - Its HTTP status code.
 * @returns The mock handler.
 */
function refused(code: string, status: number) {
  return http.delete("*/users/me", () => {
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

describe("the delete account section", () => {
  accountTest("asks before deleting, and can be cancelled", async ({ mount }) => {
    const element = mount("delete-account");

    await press(element, '[data-ask="delete-account"]');
    await press(element, "[data-cancel]");

    await found(element, '[data-ask="delete-account"]');
    expect(element.shadowRoot?.querySelector("[data-confirm]")).toBeNull();
  });

  accountTest("signs out once the account is deleted", async ({ api, mount }) => {
    api.use(
      http.delete("*/users/me", () => {
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("delete-account");
    const signedOut: unknown[] = [];
    element.addEventListener("zitadel-signout", (event) => {
      signedOut.push((event as CustomEvent).detail);
    });

    await press(element, '[data-ask="delete-account"]');
    await press(element, "[data-confirm]");

    await shows(element, '[part="state"]', "You are not signed in.");
    await vi.waitFor(() => {
      expect(signedOut).toEqual([{ display: "", identifier: "alice@acme.com" }]);
    });
  });

  accountTest("says why the only owner of a project stays", async ({ api, mount }) => {
    api.use(refused("proj.last_owner", 409));
    const element = mount("delete-account");

    await press(element, '[data-ask="delete-account"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "You are the only owner of a project. Make someone else an owner, then delete your account.",
    );
  });

  accountTest("asks to sign in again when the sign-in is old", async ({ api, mount }) => {
    api.use(refused("user.sign_in_required", 403));
    const element = mount("delete-account");

    await press(element, '[data-ask="delete-account"]');
    await press(element, "[data-confirm]");

    await shows(
      element,
      'section [role="alert"]',
      "For your security, sign out and sign in again, then delete your account within 15 minutes.",
    );
  });
});
