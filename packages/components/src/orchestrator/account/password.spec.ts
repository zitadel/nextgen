import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import type { ZlField } from "../../atoms/zl-field.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";

/** A user who has a password, and password sign-in on. */
function hasPassword() {
  return http.get("*/users/me/password", () => {
    return HttpResponse.json({
      set_at: "2026-11-01T08:00:00Z",
      enabled: true,
    });
  });
}

/** Accepts the change. */
function accepts() {
  return http.put("*/users/me/password", () => {
    return new HttpResponse(null, { status: 204 });
  });
}

/**
 * Fills the inputs and submits the form, which asks for the confirmation and sends nothing yet.
 *
 * @param element - The mounted element.
 * @param next - The new password.
 * @param repeat - The new password, typed again.
 * @param current - The current password, when the form asks for it.
 * @returns The inputs that were filled in.
 */
async function submit(element: Element, next: string, repeat: string, current?: string) {
  const nextField = await found<ZlField>(element, '[name="new_password"]');
  const repeatField = await found<ZlField>(element, '[name="repeat_password"]');
  nextField.value = next;
  repeatField.value = repeat;
  if (current !== undefined) {
    (await found<ZlField>(element, '[name="current_password"]')).value = current;
  }
  (await found<HTMLFormElement>(element, "form")).requestSubmit();
  return { nextField, repeatField };
}

/**
 * Confirms the change the form asked for, which is what sends it.
 *
 * @param element - The mounted element.
 */
async function confirm(element: Element) {
  (await found<HTMLElement>(element, "[data-confirm]")).click();
}

describe("the password section", () => {
  accountTest(
    "asks for the current password and the new one twice, for password managers",
    async ({ api, mount }) => {
      api.use(hasPassword());

      const element = mount("zitadel-my-password");

      expect((await found<ZlField>(element, '[name="current_password"]')).autocomplete).toBe(
        "current-password",
      );
      expect((await found<ZlField>(element, '[name="new_password"]')).autocomplete).toBe(
        "new-password",
      );
      expect((await found<ZlField>(element, '[name="repeat_password"]')).autocomplete).toBe(
        "new-password",
      );
    },
  );

  accountTest("sets a first password without asking for a current one", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/password", () => {
        return HttpResponse.json({
          enabled: true,
        });
      }),
      accepts(),
    );
    const element = mount("zitadel-my-password");

    await found<ZlField>(element, '[name="new_password"]');

    expect(element.shadowRoot?.querySelector('[name="current_password"]')).toBeNull();
    await submit(element, "new secret", "new secret");
    await confirm(element);

    await shows(element, 'section [role="status"]', "Your password was set.");
  });

  accountTest(
    "asks for a fresh sign-in when a first password is refused as stale",
    async ({ api, mount }) => {
      api.use(
        http.get("*/users/me/password", () => {
          return HttpResponse.json({ enabled: true });
        }),
        http.put("*/users/me/password", () => {
          return HttpResponse.json(
            { code: "user.sign_in_required", message: "no", details: { details: {} } },
            { status: 403 },
          );
        }),
      );
      const element = mount("zitadel-my-password");
      element.setAttribute("sign-in-url", "https://login.test.invalid/ui/login");

      await found<ZlField>(element, '[name="new_password"]');
      await submit(element, "new secret", "new secret");
      await confirm(element);

      await shows(
        element,
        'section [role="alert"]',
        "For your security, sign in again, then set your password.",
      );
      await shows(element, "section a.sign-in", "Sign in again");
    },
  );

  accountTest("says that password sign-in is off, and draws no form", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/password", () => {
        return HttpResponse.json({
          set_at: "2026-11-01T08:00:00Z",
          enabled: false,
        });
      }),
    );

    const element = mount("zitadel-my-password");

    await shows(element, "section .state", "Password sign-in is turned off for your account.");
    expect(element.shadowRoot?.querySelector("form")).toBeNull();
  });

  accountTest("hands the password manager the visitor's identifier", async ({ api, mount }) => {
    api.use(hasPassword());
    const element = mount("zitadel-my-password");

    const username = await found<HTMLInputElement>(element, 'input[autocomplete="username"]');

    await vi.waitFor(() => {
      expect(username.value).toBe("alice@acme.com");
    });
    expect(username.classList.contains("visually-hidden")).toBe(true);
  });

  accountTest("marks a repeat that does not match, and sends nothing", async ({ api, mount }) => {
    api.use(hasPassword());
    const element = mount("zitadel-my-password");

    const { repeatField } = await submit(element, "new secret", "other secret", "old secret");

    expect(repeatField.error).toBe("The two new passwords do not match.");
    expect(element.shadowRoot?.querySelector("[data-confirm]")).toBeNull();
  });

  accountTest("marks an empty repeat", async ({ api, mount }) => {
    api.use(hasPassword());
    const element = mount("zitadel-my-password");

    const { repeatField } = await submit(element, "new secret", "", "old secret");

    expect(repeatField.error).toBe("Type the new password again.");
  });

  accountTest(
    "asks for confirmation before the change, saying what it ends",
    async ({ api, mount }) => {
      api.use(hasPassword());
      const element = mount("zitadel-my-password");

      await submit(element, "new secret", "new secret", "old secret");

      await shows(
        element,
        "section .account-confirm > span",
        "Other devices will be signed out and all connected apps will be disconnected.",
      );
    },
  );

  accountTest("offers Cancel in the visitor's language", async ({ api, mount }) => {
    api.use(hasPassword());
    const element = mount("zitadel-my-password");
    element.lang = "de";

    await submit(element, "new secret", "new secret", "old secret");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector("[data-cancel]")?.getAttribute("label")).toBe(
        "Abbrechen",
      );
    });
  });

  accountTest(
    "labels the show and hide toggles in the visitor's language",
    async ({ api, mount }) => {
      api.use(hasPassword());
      const element = mount("zitadel-my-password");
      element.lang = "de";

      await vi.waitFor(async () => {
        for (const name of ["current_password", "new_password", "repeat_password"]) {
          expect((await found<ZlField>(element, `[name="${name}"]`)).passwordToggleLabel).toBe(
            "Passwort anzeigen",
          );
        }
      });
    },
  );

  accountTest("returns to the form when Cancel is pressed", async ({ api, mount }) => {
    api.use(hasPassword());
    const element = mount("zitadel-my-password");

    await submit(element, "new secret", "new secret", "old secret");
    (await found<HTMLElement>(element, "[data-cancel]")).click();

    await found<HTMLElement>(element, 'zl-button[type="submit"]');
    expect(element.shadowRoot?.querySelector("[data-confirm]")).toBeNull();
  });

  accountTest("changes the password and empties the inputs", async ({ api, mount }) => {
    api.use(hasPassword(), accepts());
    const element = mount("zitadel-my-password");

    const { nextField, repeatField } = await submit(
      element,
      "new secret",
      "new secret",
      "old secret",
    );
    await confirm(element);

    await shows(element, 'section [role="status"]', "Your password was changed.");
    await expect.poll(() => nextField.value).toBe("");
    expect(repeatField.value).toBe("");
  });

  accountTest("marks an empty input", async ({ api, mount }) => {
    api.use(hasPassword());
    const element = mount("zitadel-my-password");

    await submit(element, "new secret", "new secret", "");

    expect((await found<ZlField>(element, '[name="current_password"]')).error).toBe(
      "Enter your current password.",
    );
    expect((await found<ZlField>(element, '[name="new_password"]')).error).toBe("");
  });

  accountTest.for([
    [400, "user.password_invalid", {}, "The current password is wrong."],
    [
      400,
      "user.password_policy_violation",
      { violations: { min_length: 15, history_depth: 4 } },
      "The new password does not meet the password policy. Use at least 15 characters. Choose a password you have not used recently.",
    ],
    [400, "user.password_too_long", {}, "The new password is too long."],
    [429, "user.password_hashing_busy", {}, "The server is busy. Please try again in a moment."],
    [403, "user.password_disabled", {}, "Password sign-in is turned off for your account."],
    [
      403,
      "user.root_protected",
      {},
      "This is the administrator account from the server configuration. You cannot change it here.",
    ],
    [409, "user.conflict", {}, "Your password changed while it was being saved. Please try again."],
  ] as const)(
    "explains a %s %s refusal",
    async ([status, code, details, expected], { api, mount }) => {
      api.use(
        hasPassword(),
        http.put("*/users/me/password", () => {
          return HttpResponse.json({ code, message: "no", details: { details } }, { status });
        }),
      );
      const element = mount("zitadel-my-password");

      await submit(element, "new secret", "new secret", "old secret");
      await confirm(element);

      await shows(element, 'section [role="alert"]', expected);
    },
  );

  accountTest("reads the password state again after a conflict", async ({ api, mount }) => {
    api.use(
      hasPassword(),
      http.put("*/users/me/password", () => {
        api.use(
          http.get("*/users/me/password", () => {
            return HttpResponse.json({
              enabled: true,
            });
          }),
        );
        return HttpResponse.json(
          {
            code: "user.conflict",
            message: "no",
          },
          { status: 409 },
        );
      }),
    );
    const element = mount("zitadel-my-password");

    await submit(element, "new secret", "new secret", "old secret");
    await confirm(element);

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector('[name="current_password"]')).toBeNull();
    });
  });
});
