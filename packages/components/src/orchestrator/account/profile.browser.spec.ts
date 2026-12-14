import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { HttpResponse, http } from "msw";
import { afterEach, beforeEach, describe, expect } from "vitest";
import { userEvent } from "vitest/browser";

import "../zitadel-my-details.js";

/**
 * Real-browser checks of a profile save with an input the browser cannot read, which only a real
 * date input can hold.
 */
const PROJECT_ID = "proj_demo";

const SCHEMA = {
  properties: {
    givenName: { type: "string" },
    birthday: { type: "string", format: "date" },
  },
};

beforeEach(() => {
  _resetConfigForTesting();
  applySession({
    project_id: PROJECT_ID,
    user_id: "user_test",
  });
  const element = document.createElement("zitadel-my-details");
  element.project = configureZitadel({
    proxyPath: "/__nextgen",
    projectId: PROJECT_ID,
  });
  document.body.appendChild(element);
});

afterEach(() => {
  document.querySelector("zitadel-my-details")?.remove();
});

/**
 * A node in the shadow root of the element under test.
 *
 * @param selector - The node to find.
 * @returns The node, or `null` while it is not drawn.
 */
function node(selector: string): HTMLElement | null {
  const element = document.querySelector("zitadel-my-details");
  return element?.shadowRoot?.querySelector<HTMLElement>(selector) ?? null;
}

describe("saving a partly typed date (chromium)", () => {
  it("sends nothing while the date is partly typed, and sends the completed one", async ({
    worker,
  }) => {
    const patches: unknown[] = [];
    worker.use(
      http.get("*/users/me/schema", () => {
        return HttpResponse.json({ id: "sch_1", schema: SCHEMA, metadata: {} });
      }),
      http.get("*/users/me", () => {
        return HttpResponse.json({
          id: "user_test",
          schema: "sch_1",
          attributes: { givenName: "Alice", birthday: "1990-12-15" },
          metadata: {},
        });
      }),
      http.patch("*/users/me", async ({ request }) => {
        patches.push(await request.json());
        return HttpResponse.json({
          id: "user_test",
          schema: "sch_1",
          attributes: {},
          metadata: {},
        });
      }),
    );
    await expect.poll(() => node('[data-path="birthday"]')).not.toBeNull();
    const field = node('[data-path="birthday"]') as HTMLElement & {
      updateComplete: Promise<boolean>;
      error: string;
    };
    const native = field.shadowRoot?.querySelector("input") as HTMLInputElement;
    await userEvent.click(native);
    await userEvent.keyboard("{Backspace}");
    await field.updateComplete;
    expect(native.validity.badInput).toBe(true);

    (node("form") as HTMLFormElement).requestSubmit();
    await expect.poll(() => field.error).toBe("This value is not valid.");

    await userEvent.keyboard("0101");
    await field.updateComplete;
    (node("form") as HTMLFormElement).requestSubmit();

    await expect.poll(() => patches.length).toBe(1);
    expect(patches).toEqual([{ attributes: { birthday: "1990-01-01" } }]);
  });
});

describe("moving focus on a refused save (chromium)", () => {
  it("moves focus to the first field the browser refuses", async ({ worker }) => {
    worker.use(
      http.get("*/users/me/schema", () => {
        return HttpResponse.json({
          id: "sch_1",
          schema: {
            required: ["email"],
            properties: {
              email: { type: "string", format: "email" },
              givenName: { type: "string" },
            },
          },
          metadata: {},
        });
      }),
      http.get("*/users/me", () => {
        return HttpResponse.json({
          id: "user_test",
          schema: "sch_1",
          attributes: { email: "alice@acme.com", givenName: "Alice" },
          metadata: {},
        });
      }),
    );
    await expect.poll(() => node('[data-path="email"]')).not.toBeNull();
    const field = node('[data-path="email"]') as HTMLElement & { value: string };
    field.value = "";

    (node("form") as HTMLFormElement).requestSubmit();

    await expect
      .poll(() => {
        return document.querySelector("zitadel-my-details")?.shadowRoot?.activeElement;
      })
      .toBe(field);
  });
});
