import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { HttpResponse, http } from "msw";
import type { SetupWorker } from "msw/browser";
import { afterEach, beforeEach, describe, expect } from "vitest";
import { cdp, userEvent } from "vitest/browser";

import type { ZlField } from "../../atoms/zl-field.js";

import "../zitadel-my-passkeys.js";

/**
 * Real-browser checks of the passkeys section: adding a passkey with a virtual authenticator, and
 * the focus of the rename form, which needs the atoms to delegate it into their shadow roots.
 */
const PROJECT_ID = "proj_demo";

/**
 * Serves one passkey, and accepts a registration.
 *
 * @param worker - The mock the section talks to.
 */
function servePasskeys(worker: SetupWorker): void {
  worker.use(
    http.get("*/users/me/passkeys", () => {
      return HttpResponse.json({
        passkeys: [
          {
            id: "upk_1",
            name: "Work laptop",
            created_at: "2026-10-12T14:05:00Z",
          },
        ],
      });
    }),
    http.post("*/users/me/passkeys/registrations", () => {
      return HttpResponse.json({
        registration_id: "reg_1",
        options: {
          challenge: "Y2hhbGxlbmdl",
          rp: {
            id: window.location.hostname,
            name: "Test",
          },
          user: {
            id: "dXNlcg",
            name: "alice@acme.com",
            displayName: "Alice",
          },
          pubKeyCredParams: [
            {
              type: "public-key",
              alg: -7,
            },
          ],
        },
      });
    }),
    http.post("*/users/me/passkeys/registrations/reg_1", () => {
      return new HttpResponse(null, { status: 204 });
    }),
  );
}

beforeEach(() => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  const element = document.createElement("zitadel-my-passkeys");
  element.project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  document.body.appendChild(element);
});

afterEach(() => {
  document.querySelector("zitadel-my-passkeys")?.remove();
});

/**
 * A node in the shadow root of the element under test.
 *
 * @param selector - The node to find.
 * @returns The node, or `null` while it is not drawn.
 */
function node(selector: string): HTMLElement | null {
  const element = document.querySelector("zitadel-my-passkeys");
  return element?.shadowRoot?.querySelector<HTMLElement>(selector) ?? null;
}

/**
 * What holds the focus inside the element under test.
 *
 * @returns The focused node, or `null` when none is.
 */
function focused(): Element | null {
  return document.querySelector("zitadel-my-passkeys")?.shadowRoot?.activeElement ?? null;
}

describe("the passkeys section (chromium)", () => {
  it("says that passkeys are turned off when the schema turns them off", async ({ worker }) => {
    servePasskeys(worker);
    worker.use(
      http.post("*/users/me/passkeys/registrations", () => {
        return HttpResponse.json({ code: "user.passkey_disabled", message: "no" }, { status: 403 });
      }),
    );
    await expect.poll(() => node("[data-add-form] [data-name]")).not.toBeNull();

    node("[data-add]")?.click();

    await expect
      .poll(() => node('section [role="alert"]')?.textContent?.trim())
      .toBe("Passkeys are turned off.");
  });

  it("empties the name once the passkey is added", async ({ worker }) => {
    servePasskeys(worker);
    const session = cdp();
    await session.send("WebAuthn.enable");
    const { authenticatorId } = await session.send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
      },
    });
    await expect.poll(() => node("[data-add-form] [data-name]")).not.toBeNull();
    const field = node("[data-add-form] [data-name]") as ZlField;
    field.focus();
    await userEvent.keyboard("Phone");

    node("[data-add]")?.click();

    await expect
      .poll(() => node('section [role="status"]')?.textContent?.trim())
      .toBe("Your passkey was added.");
    await expect.poll(() => field.value).toBe("");
    await session.send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
  });

  it("says the general error, not a cancellation, when the browser refuses the request", async ({
    worker,
  }) => {
    servePasskeys(worker);
    worker.use(
      http.post("*/users/me/passkeys/registrations", () => {
        return HttpResponse.json({
          registration_id: "reg_1",
          options: {
            challenge: "Y2hhbGxlbmdl",
            rp: { id: "passkeys.invalid", name: "Test" },
            user: { id: "dXNlcg", name: "alice@acme.com", displayName: "Alice" },
            pubKeyCredParams: [{ type: "public-key", alg: -7 }],
          },
        });
      }),
    );
    await expect.poll(() => node("[data-add-form] [data-name]")).not.toBeNull();

    await userEvent.click(node("[data-add]") as HTMLElement);

    await expect
      .poll(() => node('section [role="alert"]')?.textContent?.trim())
      .toBe("Could not save your changes. Please try again.");
    await expect.poll(() => focused()?.hasAttribute("data-add")).toBe(true);
  });

  it("keeps the focus on the Add button after a passkey is added", async ({ worker }) => {
    servePasskeys(worker);
    const session = cdp();
    await session.send("WebAuthn.enable");
    const { authenticatorId } = await session.send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
      },
    });
    await expect.poll(() => node("[data-add-form] [data-name]")).not.toBeNull();

    await userEvent.click(node("[data-add]") as HTMLElement);

    await expect
      .poll(() => node('section [role="status"]')?.textContent?.trim())
      .toBe("Your passkey was added.");
    await expect.poll(() => focused()?.hasAttribute("data-add")).toBe(true);
    await session.send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
  });

  it("moves into the rename form and back to Rename on cancel", async ({ worker }) => {
    servePasskeys(worker);
    await expect.poll(() => node('[data-rename="upk_1"]')).not.toBeNull();

    node('[data-rename="upk_1"]')?.click();
    await expect.poll(() => focused()?.getAttribute("name")).toBe("name");

    node("[data-rename-cancel]")?.click();
    await expect.poll(() => focused()?.getAttribute("data-rename")).toBe("upk_1");
  });

  it("lets the name field fill its row and keeps the row's actions together", async ({
    worker,
  }) => {
    servePasskeys(worker);
    await expect.poll(() => node("[data-add-form] [data-name]")).not.toBeNull();
    const field = node("[data-add-form] [data-name]") as HTMLElement;
    const rename = () => node('[data-rename="upk_1"]');
    const remove = () => node('[data-ask="upk_1"]');

    await expect.poll(() => getComputedStyle(field).flexGrow).toBe("1");
    await expect
      .poll(() => rename()?.getBoundingClientRect().top === remove()?.getBoundingClientRect().top)
      .toBe(true);
  });
});
