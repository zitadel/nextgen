import { afterEach, beforeEach, describe, expect, it } from "vitest";

import "./zl-code.js";
import type { ZlCode } from "./zl-code.js";

/**
 * Real-browser checks for `<zl-code>`'s form participation: `setFormValue`,
 * `setValidity` and focus delegation, which jsdom implements only in part.
 */
describe("<zl-code> form participation (chromium)", () => {
  let host: HTMLDivElement;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
  });

  async function mount(markup: string): Promise<{ form: HTMLFormElement; code: ZlCode }> {
    host.innerHTML = markup;
    const code = host.querySelector("zl-code") as ZlCode;
    await code.updateComplete;
    return { form: host.querySelector("form") as HTMLFormElement, code };
  }

  function type(code: ZlCode, value: string): void {
    const input = code.shadowRoot?.querySelector("input") as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event("input", { bubbles: true }));
  }

  it("contributes the typed digits to FormData", async () => {
    const { form, code } = await mount(`<form><zl-code name="code"></zl-code></form>`);
    type(code, "12a3456");
    expect(new FormData(form).get("code")).toBe("123456");
  });

  it("is invalid while required and empty or short, valid when complete", async () => {
    const { form, code } = await mount(`<form><zl-code name="code" required></zl-code></form>`);
    expect(form.checkValidity()).toBe(false);
    type(code, "123");
    expect(form.checkValidity()).toBe(false);
    type(code, "123456");
    expect(form.checkValidity()).toBe(true);
  });

  it("delegates focus to the native input", async () => {
    const { code } = await mount(`<form><zl-code name="code"></zl-code></form>`);
    code.focus();
    expect(code.shadowRoot?.activeElement?.localName).toBe("input");
  });

  it("returns to the markup value on form reset", async () => {
    const { form, code } = await mount(`<form><zl-code name="code"></zl-code></form>`);
    type(code, "654321");
    form.reset();
    await code.updateComplete;
    expect(code.formValue).toBe("");
  });
});
