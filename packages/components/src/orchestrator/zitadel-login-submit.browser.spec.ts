import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, onTestFinished, vi } from "vitest";
import { page, userEvent } from "vitest/browser";

import "./zitadel-login.js";
import type { ZitadelLogin } from "./zitadel-login.js";

let login: ZitadelLogin;

beforeEach(() => {
  _resetConfigForTesting();
  login = document.createElement("zitadel-login");
  login.project = configureZitadel({ proxyPath: "/__nextgen", projectId: "proj_demo" });
  document.body.appendChild(login);
});

afterEach(() => {
  login.remove();
});

const email = () => page.getByTestId("zitadel-input-email");
const password = () => page.getByTestId("zitadel-input-password");
const submit = () => page.getByTestId("zitadel-action-submit-button");

async function expectPasswordFocus() {
  // Let the browser assertion wait for the API-driven step to render before
  // inspecting native focus; vi.waitFor's default 1s is not a network deadline.
  await expect.element(password()).toBeVisible();
  // document.activeElement is the login host; focus crosses two shadow roots.
  await vi.waitFor(() => {
    expect(login.shadowRoot?.activeElement?.shadowRoot?.activeElement).toBe(password().element());
  });
}

describe("<zitadel-login> submit failures and latency (chromium)", () => {
  it("wrong password: announces the error, refocuses the field and retries with Enter", async ({
    mock,
  }) => {
    const completed = vi.fn();
    login.addEventListener("zitadel-login-complete", completed);
    // Real typing reaches the atoms' native inputs, which jsdom specs bypass
    // by dispatching zl-input on the orchestrator directly.
    const atomEvent = vi.fn();
    document.addEventListener("zl-input", atomEvent);
    document.addEventListener("zl-change", atomEvent);
    onTestFinished(() => {
      document.removeEventListener("zl-input", atomEvent);
      document.removeEventListener("zl-change", atomEvent);
    });

    await email().fill("alice@example.com");
    await userEvent.keyboard("{Enter}");
    await expectPasswordFocus();
    mock.refuseNextSignInCall(403, { code: "sign_in.refused", message: "refused" });
    await password().fill("incorrect-password");
    await userEvent.keyboard("{Enter}");

    await expect.element(page.getByRole("alert")).toBeVisible();
    // The alert's message is slotted from its host, outside the role node's textContent.
    await expect
      .element(page.getByText("These details don't match an account. Please try again."))
      .toBeVisible();
    await expectPasswordFocus();
    await expect.element(submit()).toBeEnabled();
    expect(completed).not.toHaveBeenCalled();

    await password().fill("corrected-password");
    await expect.element(page.getByRole("alert")).not.toBeInTheDocument();
    await userEvent.keyboard("{Enter}");
    await expect.element(page.getByText("You're signed in")).toBeVisible();
    expect(completed).toHaveBeenCalledOnce();

    expect(atomEvent).not.toHaveBeenCalled();
  });

  it("slow submit: sends one request for repeated submits and shows the busy state", async ({
    mock,
  }) => {
    let release!: () => void;
    const released = new Promise<void>((resolve) => {
      release = resolve;
    });
    onTestFinished(release);
    await email().fill("alice@example.com");
    await userEvent.keyboard("{Enter}");
    await expectPasswordFocus();
    mock.delayNextSignInCallUntil(released);
    await password().fill("hunter2-hunter2");
    const form = login.shadowRoot!.querySelector("form")!;
    // The second submit lands in the same tick, before the busy state renders.
    form.requestSubmit();
    form.requestSubmit();
    await expect.element(submit()).toBeDisabled();
    expect(form.getAttribute("aria-busy")).toBe("true");
    form.requestSubmit();
    await login.updateComplete;
    release();
    await expect.element(page.getByText("You're signed in")).toBeVisible();
    expect(mock.getCaptured().map(({ kind }) => kind)).toEqual(["createSignIn", "verifySignIn"]);
    expect(login.getAttribute("aria-busy")).toBe("false");
  });
});
