import { http, HttpResponse } from "msw";
import { describe, expect } from "vitest";

import type { ZlField } from "../../atoms/zl-field.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";

/** A user who has a password. */
function hasPassword() {
  return http.get("*/users/me/password", () => {
    return HttpResponse.json({ set_at: "2026-11-01T08:00:00Z" });
  });
}

/** Fills both inputs and submits. */
async function submit(element: Element, current: string, next: string) {
  const currentField = await found<ZlField>(element, '[name="current_password"]');
  const nextField = await found<ZlField>(element, '[name="new_password"]');
  currentField.value = current;
  nextField.value = next;
  (await found<HTMLFormElement>(element, "form")).requestSubmit();
  return { currentField, nextField };
}

describe("the password section", () => {
  accountTest("asks for both passwords, for password managers", async ({ api, mount }) => {
    api.use(hasPassword());

    const element = mount("zitadel-my-password");

    expect((await found<ZlField>(element, '[name="current_password"]')).autocomplete).toBe(
      "current-password",
    );
    expect((await found<ZlField>(element, '[name="new_password"]')).autocomplete).toBe(
      "new-password",
    );
  });

  accountTest("says when there is no password to change", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/password", () => {
        return HttpResponse.json({});
      }),
    );

    const element = mount("zitadel-my-password");

    await shows(
      element,
      "section .state",
      "You do not have a password. A first password cannot be set here.",
    );
    expect(element.shadowRoot?.querySelector("form")).toBeNull();
  });

  accountTest("changes the password and empties the inputs", async ({ api, mount }) => {
    api.use(
      hasPassword(),
      http.put("*/users/me/password", () => {
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const element = mount("zitadel-my-password");

    const { currentField, nextField } = await submit(element, "old secret", "new secret");

    await shows(element, 'section [role="status"]', "Your password was changed.");
    await expect.poll(() => currentField.value).toBe("");
    expect(nextField.value).toBe("");
  });

  accountTest("marks an empty input", async ({ api, mount }) => {
    api.use(hasPassword());
    const element = mount("zitadel-my-password");

    const { currentField, nextField } = await submit(element, "", "new secret");

    expect(currentField.error).toBe("Enter your current password.");
    expect(nextField.error).toBe("");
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

      await submit(element, "old secret", "new secret");

      await shows(element, 'section [role="alert"]', expected);
    },
  );
});
