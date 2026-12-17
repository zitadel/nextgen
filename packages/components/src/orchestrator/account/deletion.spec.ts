import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import type { ZlButton } from "../../atoms/zl-button.js";
import type { ZlField } from "../../atoms/zl-field.js";
import { otherTab, type OtherTabFixtures } from "../../../tests/other-tab.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";
import type { ZitadelMyElement } from "./element.js";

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
 * A deletion the server accepts.
 *
 * @returns The mock handler.
 */
function accepted() {
  return http.delete("*/users/me", () => {
    return new HttpResponse(null, { status: 204 });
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

/**
 * Types into the confirmation field the way the visitor does, through its native input.
 *
 * @param element - The mounted element.
 * @param text - The text the visitor types.
 */
async function typePhrase(element: Element, text: string): Promise<void> {
  const field = await found<ZlField>(element, "[data-phrase]");
  const input = field.shadowRoot?.querySelector("input");
  if (!input) {
    throw new Error("The confirmation field has no input.");
  }
  input.value = text;
  input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
}

/**
 * Waits until the confirming button accepts a press.
 *
 * @param element - The mounted element.
 */
async function enabled(element: Element): Promise<void> {
  const button = await found<ZlButton>(element, "[data-confirm]");
  await vi.waitFor(() => {
    expect(button.disabled).toBe(false);
  });
}

/**
 * Asks to delete the account, types the phrase and presses the confirming button.
 *
 * @param element - The mounted element.
 */
async function confirmDeletion(element: Element): Promise<void> {
  await press(element, '[data-ask="deletion"]');
  await typePhrase(element, "Delete account");
  await enabled(element);
  await press(element, "[data-confirm]");
}

const deletionTest = accountTest.extend<OtherTabFixtures>({ otherTab });

describe("the deletion section", () => {
  accountTest("asks before deleting, and can be cancelled", async ({ api, mount }) => {
    api.use(accepted());
    const element = mount("zitadel-my-deletion");

    await press(element, '[data-ask="deletion"]');
    await press(element, "[data-cancel]");

    await found(element, '[data-ask="deletion"]');
    expect(element.shadowRoot?.querySelector("[data-confirm]")).toBeNull();
  });

  accountTest(
    "keeps the delete button disabled until the phrase is typed",
    async ({ api, mount }) => {
      api.use(accepted());
      const element = mount("zitadel-my-deletion");

      await press(element, '[data-ask="deletion"]');
      const button = await found<ZlButton>(element, "[data-confirm]");
      expect(button.disabled).toBe(true);
      await typePhrase(element, "Delete account");

      await enabled(element);
    },
  );

  accountTest("keeps the delete button disabled for a different phrase", async ({ api, mount }) => {
    api.use(accepted());
    const element = mount("zitadel-my-deletion");

    await press(element, '[data-ask="deletion"]');
    await typePhrase(element, "Delete account");
    await enabled(element);
    await typePhrase(element, "Delete");

    await vi.waitFor(async () => {
      expect((await found<ZlButton>(element, "[data-confirm]")).disabled).toBe(true);
    });
  });

  accountTest("accepts the phrase trimmed and in any letter case", async ({ api, mount }) => {
    api.use(accepted());
    const element = mount("zitadel-my-deletion");

    await press(element, '[data-ask="deletion"]');
    await typePhrase(element, "  dELETE aCCOUNT ");

    await enabled(element);
  });

  accountTest("does not delete while the phrase is missing", async ({ api, mount }) => {
    api.use(accepted());
    const element = mount("zitadel-my-deletion");

    await press(element, '[data-ask="deletion"]');
    await press(element, "[data-confirm]");
    await (element as ZitadelMyElement).updateComplete;

    expect(element.shadowRoot?.querySelector("[data-phrase]")).not.toBeNull();
  });

  accountTest("signs out once the account is deleted", async ({ api, mount }) => {
    api.use(accepted());
    const element = mount("zitadel-my-deletion");
    const signedOut: unknown[] = [];
    element.addEventListener("zitadel-signout", (event) => {
      signedOut.push((event as CustomEvent).detail);
    });

    await confirmDeletion(element);

    await shows(element, '[part="state"]', "Your account was deleted.");
    await vi.waitFor(() => {
      expect(signedOut).toMatchObject([{ display: "", identifier: "alice@acme.com" }]);
    });
  });

  deletionTest(
    "tells the other tabs once the account is deleted",
    async ({ api, mount, otherTab }) => {
      api.use(accepted());
      const element = mount("zitadel-my-deletion");

      await confirmDeletion(element);

      await expect.poll(() => otherTab.heard).toEqual([{ change: "signed-out" }]);
    },
  );

  accountTest("deletes on Return in the typed field", async ({ api, mount }) => {
    api.use(accepted());
    const element = mount("zitadel-my-deletion");
    await press(element, '[data-ask="deletion"]');
    await typePhrase(element, "Delete account");
    await enabled(element);
    const field = await found<ZlField>(element, "[data-phrase]");

    field.shadowRoot
      ?.querySelector("input")
      ?.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Enter", bubbles: true, composed: true }),
      );

    await shows(element, '[part="state"]', "Your account was deleted.");
  });

  accountTest("says the root account is managed by configuration", async ({ api, mount }) => {
    api.use(refused("user.root_protected", 403));
    const element = mount("zitadel-my-deletion");

    await confirmDeletion(element);

    await shows(
      element,
      'section [role="alert"]',
      "This is the administrator account from the server configuration. You cannot change it here.",
    );
  });

  accountTest("says why the only owner of a project stays", async ({ api, mount }) => {
    api.use(refused("proj.last_owner", 409));
    const element = mount("zitadel-my-deletion");

    await confirmDeletion(element);

    await shows(
      element,
      'section [role="alert"]',
      "You are the only owner of a project. Make someone else an owner, then delete your account.",
    );
  });

  accountTest("asks to sign in again when the sign-in is old", async ({ api, mount }) => {
    api.use(refused("user.sign_in_required", 403));
    const element = mount("zitadel-my-deletion");

    await confirmDeletion(element);

    await shows(
      element,
      'section [role="alert"]',
      "For your security, sign out and sign in again, then delete your account within 15 minutes.",
    );
    expect(element.shadowRoot?.querySelector('[data-ask="deletion"]')).toBeNull();
    expect(element.shadowRoot?.querySelector("[data-confirm]")).toBeNull();
  });

  accountTest("links to the sign-in page when the sign-in is old", async ({ api, mount }) => {
    api.use(refused("user.sign_in_required", 403));
    const element = mount("zitadel-my-deletion");
    element.setAttribute("sign-in-url", "https://auth.example.com/ui/login");

    await confirmDeletion(element);

    const link = await found<HTMLAnchorElement>(element, "section a.sign-in");
    expect(new URL(link.href).searchParams.get("next")).toBe(
      `${window.location.pathname}${window.location.search}${window.location.hash}`,
    );
  });

  accountTest("offers no link without a sign-in address", async ({ api, mount }) => {
    api.use(refused("user.sign_in_required", 403));
    const element = mount("zitadel-my-deletion");

    await confirmDeletion(element);

    await shows(
      element,
      'section [role="alert"]',
      "For your security, sign out and sign in again, then delete your account within 15 minutes.",
    );
    expect(element.shadowRoot?.querySelector("a.sign-in")).toBeNull();
  });
});
