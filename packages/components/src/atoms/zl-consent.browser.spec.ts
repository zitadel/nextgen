import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { userEvent } from "vitest/browser";

import "./zl-consent.js";
import type { ConsentChoice, ZlConsent } from "./zl-consent.js";

/**
 * Real-browser checks for the consent choice as a form-associated atom: the
 * grant it submits (`setFormValue`), the keyboard on its native checkboxes and
 * sections, `form.reset()` and `<fieldset disabled>`, which jsdom implements
 * only in part. Markup and ARIA are in `zl-consent.spec.ts`.
 */
describe("<zl-consent> choice (chromium)", () => {
  let host: HTMLDivElement;

  const CHOICES: ConsentChoice[] = [
    {
      name: "user.read",
      label: "View users",
      group: "user",
      group_label: "Users",
      access: "read",
      selected: true,
    },
    {
      name: "user.write",
      label: "Change users",
      group: "user",
      group_label: "Users",
      access: "change",
      selected: false,
    },
    {
      name: "offline_access",
      label: "Stay connected",
      group: "",
      group_label: "",
      access: "offline",
      selected: true,
    },
  ];

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
  });

  async function mount(wrapper = (consent: string) => `<form>${consent}</form>`) {
    host.innerHTML = wrapper(
      `<zl-consent client="Acme" redirect-host="acme.example" name="scopes" choices='${JSON.stringify(CHOICES)}'></zl-consent>`,
    );
    const consent = host.querySelector("zl-consent") as ZlConsent;
    await consent.updateComplete;
    return { form: host.querySelector("form") as HTMLFormElement, consent };
  }

  function control(consent: ZlConsent, testid: string): HTMLElement {
    return consent.shadowRoot!.querySelector<HTMLElement>(`[data-testid="${testid}"]`)!;
  }

  /** Opens a section from the keyboard, as a visitor does. */
  async function open(consent: ZlConsent, access = "change"): Promise<void> {
    control(consent, `zitadel-consent-toggle-${access}`).focus();
    await userEvent.keyboard("{Enter}");
    await consent.updateComplete;
  }

  it("opens from the keyboard, and only then offers its checkboxes", async () => {
    const { consent } = await mount();
    const box = control(consent, "zitadel-consent-scope-user.write");
    box.focus();
    expect(consent.shadowRoot!.activeElement).not.toBe(box);

    await open(consent);

    expect(control(consent, "zitadel-consent-toggle-change").getAttribute("aria-expanded")).toBe(
      "true",
    );
    box.focus();
    expect(consent.shadowRoot!.activeElement).toBe(box);
  });

  it("submits the preselected grant, as OAuth writes a scope", async () => {
    const { form } = await mount();
    expect(new FormData(form).get("scopes")).toBe("user.read offline_access");
  });

  it("takes a tick from the keyboard and submits it", async () => {
    const { form, consent } = await mount();
    const changes: string[] = [];
    consent.addEventListener("zl-change", (event) =>
      changes.push((event as CustomEvent<{ value: string }>).detail.value),
    );

    await open(consent);
    control(consent, "zitadel-consent-scope-user.write").focus();
    await userEvent.keyboard(" ");
    await consent.updateComplete;

    expect(new FormData(form).get("scopes")).toBe("user.read user.write offline_access");
    expect(changes).toEqual(["user.read user.write offline_access"]);
  });

  it("grants and withdraws a section from the keyboard, and opens the one it grants", async () => {
    const { form, consent } = await mount();

    control(consent, "zitadel-consent-access-change").focus();
    await userEvent.keyboard(" ");
    await consent.updateComplete;
    expect(new FormData(form).get("scopes")).toBe("user.read user.write offline_access");
    expect(control(consent, "zitadel-consent-toggle-change").getAttribute("aria-expanded")).toBe(
      "true",
    );

    control(consent, "zitadel-consent-access-read").focus();
    await userEvent.keyboard(" ");
    await consent.updateComplete;
    expect(new FormData(form).get("scopes")).toBe("user.write offline_access");
  });

  it("goes back to the preselected grant when the form is reset", async () => {
    const { form, consent } = await mount();
    consent.formValue = "user.write";
    await consent.updateComplete;

    form.reset();
    await consent.updateComplete;

    expect(consent.formValue).toBe("user.read offline_access");
    expect(new FormData(form).get("scopes")).toBe("user.read offline_access");
  });

  it("offers nothing to change inside a disabled fieldset", async () => {
    const { consent } = await mount(
      (inner) => `<form><fieldset disabled>${inner}</fieldset></form>`,
    );
    await consent.updateComplete;

    const boxes = consent.shadowRoot!.querySelectorAll<HTMLInputElement>("input[type=checkbox]");
    // A checkbox per scope and one per section.
    expect(boxes.length).toBe(CHOICES.length + 2);
    for (const box of boxes) expect(box.disabled).toBe(true);
    expect((control(consent, "zitadel-consent-toggle-read") as HTMLButtonElement).disabled).toBe(
      true,
    );
  });
});
