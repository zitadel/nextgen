import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import "./zl-code.js";
import type { ZlCode } from "./zl-code.js";

/**
 * jsdom behaviour of `<zl-code>`: markup, ARIA, digit filtering and the
 * resend countdown. Form association and focus run in Chromium
 * (`zl-code.browser.spec.ts`).
 */
describe("<zl-code>", () => {
  let host: HTMLDivElement;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
    vi.useRealTimers();
  });

  async function mount(markup: string): Promise<{ code: ZlCode; input: HTMLInputElement }> {
    host.innerHTML = markup;
    const code = host.querySelector("zl-code") as ZlCode;
    await code.updateComplete;
    const input = code.shadowRoot?.querySelector("input") as HTMLInputElement;
    return { code, input };
  }

  it("renders one native input a mail app and an agent can fill", async () => {
    const { input } = await mount(`<zl-code name="code" label="Code" digits="6"></zl-code>`);
    expect(input.getAttribute("autocomplete")).toBe("one-time-code");
    expect(input.getAttribute("inputmode")).toBe("numeric");
    expect(input.getAttribute("maxlength")).toBe("6");
    expect(input.getAttribute("pattern")).toBe("[0-9]{6}");
    expect(input.dataset.testid).toBe("zitadel-code-code");
  });

  it("labels the input and points aria-describedby at the error only when shown", async () => {
    const { code, input } = await mount(`<zl-code name="code" label="Code"></zl-code>`);
    const label = code.shadowRoot?.querySelector("label");
    expect(label?.getAttribute("for")).toBe(input.id);
    expect(input.getAttribute("aria-describedby")).toBeNull();
    code.error = "That code is not right.";
    await code.updateComplete;
    expect(input.getAttribute("aria-describedby")).toMatch(/-error$/);
    expect(input.getAttribute("aria-invalid")).toBe("true");
  });

  it("keeps digits only and stops at the length", async () => {
    const { code, input } = await mount(`<zl-code name="code" digits="6"></zl-code>`);
    input.value = "12 34-5678";
    input.dispatchEvent(new Event("input"));
    expect(input.value).toBe("123456");
    expect(code.formValue).toBe("123456");
  });

  it("asks for a submit on Enter without the code in the event", async () => {
    const { code, input } = await mount(`<zl-code name="code" action="send"></zl-code>`);
    const seen: unknown[] = [];
    code.addEventListener("zl-submit", (event) => seen.push((event as CustomEvent).detail));
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    expect(seen).toEqual([{ action: "send" }]);
  });

  it("hides the resend button without a resend label", async () => {
    const { code } = await mount(`<zl-code name="code"></zl-code>`);
    const resend = code.shadowRoot?.querySelector<HTMLButtonElement>('[part="resend"]');
    expect(resend?.hidden).toBe(true);
  });

  it("counts down before it offers a new code, then emits zl-code-resend inside the widget", async () => {
    vi.useFakeTimers();
    const { code } = await mount(
      `<zl-code name="code" action="send" resend-after="2" resend-label="Send a new code" resend-wait-label="New code in {seconds} s"></zl-code>`,
    );
    const resend = code.shadowRoot?.querySelector('[part="resend"]') as HTMLButtonElement;
    expect(resend.disabled).toBe(true);
    expect(resend.textContent?.trim()).toBe("New code in 2 s");

    const events: CustomEvent[] = [];
    code.addEventListener("zl-code-resend", (event) => events.push(event as CustomEvent));
    resend.click();
    expect(events).toHaveLength(0);

    await vi.advanceTimersByTimeAsync(2000);
    await code.updateComplete;
    expect(resend.disabled).toBe(false);
    expect(resend.textContent?.trim()).toBe("Send a new code");
    resend.click();
    expect(events).toHaveLength(1);
    expect(events[0]?.detail).toEqual({ name: "code", action: "send" });
    expect(events[0]?.composed).toBe(false);
  });
});
