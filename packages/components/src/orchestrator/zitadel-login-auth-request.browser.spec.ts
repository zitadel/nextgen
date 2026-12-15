import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import type { MockHandle } from "@zitadel/api-mock/vitest-browser";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";
import { page, userEvent } from "vitest/browser";

import "./zitadel-login.js";
import type { ZlConsent } from "../atoms/zl-consent.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * Where focus lands when the consent step appears, in a real browser: jsdom
 * does not move focus as one does, and the property guarded here is that a
 * key pressed for the step before lets no client in.
 */
let login: ZitadelLogin;

beforeEach(() => {
  _resetConfigForTesting();
  history.replaceState(null, "", "?auth_request=authreq_1");
});

afterEach(() => {
  login.remove();
  history.replaceState(null, "", location.pathname);
});

function mount(mock: MockHandle): void {
  mock.openAuthRequest({
    id: "authreq_1",
    client: { client_id: "client_1", name: "Acme Reports" },
    redirect_uri: "https://reports.acme.example/callback",
    scopes: ["user.read"],
  });
  login = document.createElement("zitadel-login");
  login.project = configureZitadel({ proxyPath: "/__nextgen", projectId: "proj_demo" });
  document.body.appendChild(login);
}

/** The actions of the flow submits the mock has seen, in order. */
const submitted = (mock: MockHandle) =>
  mock
    .getCaptured()
    .flatMap((request) => (request.kind === "submitFlowStep" ? [request.body.action] : []));

const email = () => page.getByTestId("zitadel-input-email");
const password = () => page.getByTestId("zitadel-input-password");

describe("<zitadel-login> consent step (chromium)", () => {
  it("puts focus on what is asked, so the Enter that sent the password allows nothing", async ({
    mock,
  }) => {
    mount(mock);
    await email().fill("alice@example.com");
    await userEvent.keyboard("{Enter}");
    await expect.element(password()).toBeVisible();
    await password().fill("hunter2-hunter2");
    await userEvent.keyboard("{Enter}");

    await expect.element(page.getByTestId("zitadel-consent-client")).toBeVisible();
    const summary = login.shadowRoot!.querySelector<ZlConsent>("zl-consent")!;
    // Focus crosses two shadow roots: the login's, then the summary's.
    await vi.waitFor(() => {
      expect(login.shadowRoot?.activeElement).toBe(summary);
      expect(summary.shadowRoot?.activeElement).toBe(summary.shadowRoot?.querySelector("dl"));
    });

    // A visitor who leans on the key sends it once more: the flow sees the
    // email's and the password's submits, and no accept.
    await userEvent.keyboard("{Enter}");
    await userEvent.keyboard(" ");

    expect(submitted(mock)).toEqual(["submit", "submit"]);
    await expect.element(page.getByTestId("zitadel-consent-client")).toBeVisible();
    await expect.element(page.getByTestId("zitadel-action-accept-button")).toBeEnabled();
  });

  // The sections are closed: a line each, however many scopes are asked
  // for. The answers follow them, and the refusal is as reachable as the yes.
  it("leaves both answers right after the sections, the refusal as reachable as the yes", async ({
    mock,
  }) => {
    mount(mock);
    await email().fill("alice@example.com");
    await userEvent.keyboard("{Enter}");
    await expect.element(password()).toBeVisible();
    await password().fill("hunter2-hunter2");
    await userEvent.keyboard("{Enter}");
    await expect.element(page.getByTestId("zitadel-consent-client")).toBeVisible();
    const summary = login.shadowRoot!.querySelector<ZlConsent>("zl-consent")!;
    await vi.waitFor(() => expect(login.shadowRoot?.activeElement).toBe(summary));

    // The sections come first, each a checkbox and the button that opens
    // it, so a visitor passes what is asked on the way to allow.
    await userEvent.tab();
    await vi.waitFor(() =>
      expect(summary.shadowRoot?.activeElement?.getAttribute("data-testid")).toMatch(
        /^zitadel-consent-access-/,
      ),
    );
    // A closed section's scopes are hidden, so they are no stops.
    const controls = summary.shadowRoot!.querySelectorAll(
      ".zr-consent__section-head input, .zr-consent__section-head button, .zr-consent__offline input",
    ).length;
    for (let stop = 0; stop < controls; stop += 1) await userEvent.tab();
    await vi.waitFor(() =>
      expect(login.shadowRoot?.activeElement?.getAttribute("action")).toBe("accept"),
    );
    await userEvent.tab();
    await vi.waitFor(() =>
      expect(login.shadowRoot?.activeElement?.getAttribute("action")).toBe("deny"),
    );
  });
});
