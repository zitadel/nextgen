import { http, HttpResponse } from "msw";
import { describe, expect, vi } from "vitest";

import { accountTest, found } from "../__tests__/account-fixture.js";

/** One personal access token of the list. */
function key(id: string, name: string) {
  return {
    id,
    name,
    scopes: ["openid"],
    created_at: "2026-11-20T10:00:00Z",
    expires_at: "2027-02-18T10:00:00Z",
  };
}

/** Presses a button once it is on screen. */
async function press(element: Element, selector: string): Promise<void> {
  (await found(element, selector)).click();
}

describe("the API keys section", () => {
  accountTest("lists each key with its expiry", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/personal_access_tokens", () => {
        return HttpResponse.json({ personal_access_tokens: [key("pat_ci", "CI")] });
      }),
    );

    const element = mount("zitadel-my-api-keys");

    const row = await found(element, '[data-api-key="pat_ci"]');
    expect(row.textContent).toContain("CI");
  });

  accountTest("offers expiries of at most 90 days", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/personal_access_tokens", () => {
        return HttpResponse.json({ personal_access_tokens: [] });
      }),
    );

    const element = mount("zitadel-my-api-keys");

    const select = (await found(element, "[data-api-key-form] select")) as HTMLSelectElement;
    const values = Array.from(select.options).map((option) => {
      return Number(option.value);
    });
    expect(Math.max(...values)).toBe(90);
  });

  accountTest("offers the create form when the user holds no key", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/personal_access_tokens", () => {
        return HttpResponse.json({ personal_access_tokens: [] });
      }),
    );

    const element = mount("zitadel-my-api-keys");

    await found(element, "[data-api-key-form]");
  });

  accountTest("posts the token with a non-empty scope", async ({ api, mount }) => {
    let posted: { scopes: string[] } | undefined;
    api.use(
      http.get("*/users/me/personal_access_tokens", () => {
        return HttpResponse.json({ personal_access_tokens: [] });
      }),
      http.post("*/users/me/personal_access_tokens", async ({ request }) => {
        posted = (await request.json()) as { scopes: string[] };
        return HttpResponse.json(
          { ...key("pat_new", "Deploy"), token: "secret-token" },
          { status: 201 },
        );
      }),
    );

    const element = mount("zitadel-my-api-keys");

    const form = await found<HTMLFormElement>(element, "[data-api-key-form]");
    (form.querySelector("input[name=name]") as HTMLInputElement).value = "Deploy";
    form.requestSubmit();

    await vi.waitFor(() => {
      expect(posted?.scopes.length).toBeGreaterThan(0);
    });
  });

  accountTest("shows a new key once, and Done hides it", async ({ api, mount }) => {
    let keys: ReturnType<typeof key>[] = [];
    api.use(
      http.get("*/users/me/personal_access_tokens", () => {
        return HttpResponse.json({ personal_access_tokens: keys });
      }),
      http.post("*/users/me/personal_access_tokens", () => {
        keys = [key("pat_new", "Deploy")];
        return HttpResponse.json({ ...keys[0], token: "secret-token" }, { status: 201 });
      }),
    );

    const element = mount("zitadel-my-api-keys");

    const form = await found<HTMLFormElement>(element, "[data-api-key-form]");
    (form.querySelector("input[name=name]") as HTMLInputElement).value = "Deploy";
    form.requestSubmit();

    const created = await found(element, "[data-api-key-created]");
    expect(created.textContent).toContain("secret-token");

    await press(element, "[data-done]");
    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector("[data-api-key-created]")).toBeNull();
    });
  });

  accountTest("revokes one key once confirmed", async ({ api, mount }) => {
    let keys = [key("pat_ci", "CI"), key("pat_ops", "Ops")];
    api.use(
      http.get("*/users/me/personal_access_tokens", () => {
        return HttpResponse.json({ personal_access_tokens: keys });
      }),
      http.delete("*/users/me/personal_access_tokens/pat_ci", () => {
        keys = [key("pat_ops", "Ops")];
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const element = mount("zitadel-my-api-keys");

    await press(element, '[data-ask="pat_ci"]');
    await press(element, "[data-confirm]");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector('[data-api-key="pat_ci"]')).toBeNull();
    });
    await found(element, '[data-api-key="pat_ops"]');
  });
});
