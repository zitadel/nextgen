import { html } from "lit";
import { describe, expect } from "vitest";

import type { ZlButton } from "../../atoms/zl-button.js";
import type { ZlField } from "../../atoms/zl-field.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";

import { type ConfirmedAction, renderConfirmed } from "./confirm.js";
import { ZitadelMyElement } from "./element.js";
import type { AccountSection } from "./section.js";

let section: AccountSection<readonly string[]>;

class ConfirmElement extends ZitadelMyElement {
  protected override get definition(): AccountSection {
    return section;
  }
}

customElements.define("test-confirm-element", ConfirmElement);

declare global {
  interface HTMLElementTagNameMap {
    "test-confirm-element": ConfirmElement;
  }
}

/**
 * A section that draws one confirmed action, and counts how often the action ran.
 *
 * @param action - The action the section draws, without its `run`.
 * @param runs - Counts the runs of the action.
 * @returns The section.
 */
function confirmSection(
  action: Omit<ConfirmedAction, "run">,
  runs: { count: number },
): AccountSection<readonly string[]> {
  return {
    id: "confirm",
    title: "Confirm",
    emptyMessage: "Nothing here.",
    load: async () => {
      return ["a"];
    },
    isEmpty: (data) => {
      return data.length === 0;
    },
    render: (_data, context) => {
      return html`${renderConfirmed(context, {
        ...action,
        run: () => {
          runs.count += 1;
        },
      })}`;
    },
  };
}

const REMOVE: Omit<ConfirmedAction, "run"> = {
  key: "remove",
  label: "Remove",
  question: "Remove the passkey? You cannot sign in with it again.",
};

const DELETE: Omit<ConfirmedAction, "run"> = {
  ...REMOVE,
  key: "delete",
  label: "Delete",
  typed: { phrase: "delete", label: "Type delete to confirm" },
};

describe("renderConfirmed", () => {
  accountTest("offers the action as a button labelled with its text", async ({ api, mount }) => {
    api.use();
    section = confirmSection(REMOVE, { count: 0 });
    const element = mount("test-confirm-element");

    const button = await found<ZlButton>(element, '[data-ask="remove"]');

    expect(button.label).toBe("Remove");
  });

  accountTest("asks the question, then runs the action once confirmed", async ({ api, mount }) => {
    api.use();
    const runs = { count: 0 };
    section = confirmSection(REMOVE, runs);
    const element = mount("test-confirm-element");

    (await found<ZlButton>(element, '[data-ask="remove"]')).click();
    await shows(element, '[part="confirm-question"]', REMOVE.question);
    (await found<ZlButton>(element, "[data-confirm]")).click();

    await expect.poll(() => runs.count).toBe(1);
  });

  accountTest(
    "leaves the question open after a cancel, and runs nothing",
    async ({ api, mount }) => {
      api.use();
      const runs = { count: 0 };
      section = confirmSection(REMOVE, runs);
      const element = mount("test-confirm-element");

      (await found<ZlButton>(element, '[data-ask="remove"]')).click();
      (await found<ZlButton>(element, "[data-cancel]")).click();

      await found(element, '[data-ask="remove"]');
      expect(element.shadowRoot?.querySelector("[data-confirm]")).toBeNull();
      expect(runs.count).toBe(0);
    },
  );

  accountTest("describes the question group by its question", async ({ api, mount }) => {
    api.use();
    section = confirmSection(REMOVE, { count: 0 });
    const element = mount("test-confirm-element");

    (await found<ZlButton>(element, '[data-ask="remove"]')).click();

    const group = await found(element, ".account-confirm");
    const describedBy = group.getAttribute("aria-describedby") ?? "";
    expect(element.shadowRoot?.querySelector(`[id="${describedBy}"]`)?.textContent?.trim()).toBe(
      REMOVE.question,
    );
  });

  accountTest("does not name the question group after its question", async ({ api, mount }) => {
    api.use();
    section = confirmSection(REMOVE, { count: 0 });
    const element = mount("test-confirm-element");

    (await found<ZlButton>(element, '[data-ask="remove"]')).click();

    await found(element, ".account-confirm");
    expect(element.shadowRoot?.querySelector(".account-confirm")?.hasAttribute("aria-label")).toBe(
      false,
    );
  });

  accountTest(
    "keeps the action disabled until the typed phrase matches",
    async ({ api, mount }) => {
      api.use();
      const runs = { count: 0 };
      section = confirmSection(DELETE, runs);
      const element = mount("test-confirm-element");
      (await found<ZlButton>(element, '[data-ask="delete"]')).click();
      const field = await found<ZlField>(element, "[data-phrase]");
      const confirm = await found<ZlButton>(element, "[data-confirm]");

      expect(confirm.disabled).toBe(true);
      field.dispatchEvent(new CustomEvent("zl-input", { detail: { value: "delet" } }));
      await expect.poll(() => confirm.disabled).toBe(true);
      field.dispatchEvent(new CustomEvent("zl-input", { detail: { value: " DELETE " } }));
      await expect.poll(() => confirm.disabled).toBe(false);
      confirm.click();

      await expect.poll(() => runs.count).toBe(1);
    },
  );
});
