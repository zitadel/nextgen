import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { page, userEvent } from "vitest/browser";

import "./zitadel-login.js";
import type { ZlConsent } from "../atoms/zl-consent.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * Where focus lands when the consent step appears, in a real browser: jsdom
 * does not move focus as one does, and the property guarded here is that a
 * key pressed for the step before lets no client in.
 */
const mock = serveMockFlowApi();
let login: ZitadelLogin;

beforeEach(() => {
  _resetConfigForTesting();
  history.replaceState(null, "", "?auth_request=authreq_1");
  mock.current.openAuthRequest({
    id: "authreq_1",
    client: { client_id: "client_1", name: "Acme Reports" },
    redirect_uri: "https://reports.acme.example/callback",
    scopes: ["user.read"],
  });
  login = document.createElement("zitadel-login");
  login.project = configureZitadel({ proxyPath: "/__nextgen", projectId: "proj_demo" });
  document.body.appendChild(login);
});

afterEach(() => {
  login.remove();
  history.replaceState(null, "", location.pathname);
});

const email = () => page.getByTestId("zitadel-input-email");
const password = () => page.getByTestId("zitadel-input-password");
const actions = () =>
  mock.current
    .getCaptured()
    .flatMap((request) => (request.kind === "submitFlowStep" ? [request.body.action] : []));

describe("<zitadel-login> consent step (chromium)", () => {
  it("puts focus on what is asked, so the Enter that sent the password allows nothing", async () => {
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

    // A visitor who leans on the key sends it once more.
    await userEvent.keyboard("{Enter}");
    await userEvent.keyboard(" ");

    expect(actions()).toEqual(["submit", "submit"]);
    await expect.element(page.getByTestId("zitadel-consent-client")).toBeVisible();
    await expect.element(page.getByTestId("zitadel-action-accept-button")).toBeEnabled();
  });

  // The choice is closed: one line of what is granted, and the button that
  // opens it. However many scopes are asked for, the answers follow it, and
  // the refusal is as reachable as the yes.
  it("leaves both answers right after what is granted, the refusal as reachable as the yes", async () => {
    await email().fill("alice@example.com");
    await userEvent.keyboard("{Enter}");
    await expect.element(password()).toBeVisible();
    await password().fill("hunter2-hunter2");
    await userEvent.keyboard("{Enter}");
    await expect.element(page.getByTestId("zitadel-consent-client")).toBeVisible();
    const summary = login.shadowRoot!.querySelector<ZlConsent>("zl-consent")!;
    await vi.waitFor(() => expect(login.shadowRoot?.activeElement).toBe(summary));

    await userEvent.tab();
    await vi.waitFor(() =>
      expect(summary.shadowRoot?.activeElement?.getAttribute("data-testid")).toBe(
        "zitadel-consent-change",
      ),
    );
    await userEvent.tab();
    await vi.waitFor(() =>
      expect(login.shadowRoot?.activeElement?.getAttribute("action")).toBe("accept"),
    );
    await userEvent.tab();
    await vi.waitFor(() =>
      expect(login.shadowRoot?.activeElement?.getAttribute("action")).toBe("deny"),
    );
  });
});
