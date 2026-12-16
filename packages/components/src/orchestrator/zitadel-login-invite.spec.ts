import {
  INVITATION_FIELD,
  setupMockHandlers,
  type MockHandle,
} from "@zitadel/api-mock";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import type { CreateFlow201 } from "@zitadel/api/generated/model";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import {
  clearLoginInvitationToken,
  readLoginInvitationToken,
} from "./invitation-token.js";
import type { ZitadelLogin } from "./zitadel-login.js";

const API_BASE = "https://flow.test.invalid";

let mock: MockHandle = setupMockHandlers();
const server = setupServer(...mock.handlers);

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

beforeEach(() => {
  _resetConfigForTesting();
  window.sessionStorage.clear();
  clearLoginInvitationToken();
  mock = setupMockHandlers();
  server.resetHandlers(...mock.handlers);
});

afterEach(() => {
  document.body.replaceChildren();
  vi.restoreAllMocks();
});

function submittedFields(): Array<Record<string, unknown>> {
  return mock
    .getCaptured()
    .filter((entry) => entry.kind === "submitFlowStep")
    .map((entry) => (entry.body.fields ?? {}) as Record<string, unknown>);
}

async function mountInviteLogin(): Promise<{
  element: ZitadelLogin;
  steps: CreateFlow201["step"][];
}> {
  const steps: CreateFlow201["step"][] = [];
  const element = document.createElement("zitadel-login") as ZitadelLogin;
  element.purpose = "invite";
  element.project = configureZitadel({
    proxyPath: API_BASE,
    projectId: "demo-project",
  });
  element.addEventListener("zitadel-flow-step", (event) => {
    steps.push((event as CustomEvent<{ step: CreateFlow201["step"] }>).detail.step);
  });
  document.body.appendChild(element);
  return { element, steps };
}

describe("<zitadel-login> invite purpose", () => {
  it("auto-fills the invitation field and submits the primary action", async () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_good");
    const { element, steps } = await mountInviteLogin();

    await vi.waitFor(() =>
      expect(steps.map((step) => step.name)).toEqual(["invite", "invite-password"]),
    );
    const submits = submittedFields();
    expect(submits).toHaveLength(1);
    expect(submits[0]).toMatchObject({ [INVITATION_FIELD]: "tok_good" });
    expect(readLoginInvitationToken()).toBeUndefined();
    expect(element.shadowRoot?.querySelector(`zl-field[name="${INVITATION_FIELD}"]`)).toBeNull();
    expect(
      element.shadowRoot?.querySelector('zl-field[name="x-auth-methods#password"]'),
    ).not.toBeNull();
  });

  it("clears a permanently refused token and does not loop", async () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_bad");
    mock.rejectNextSubmit("error.invalid_invitation");
    const { steps } = await mountInviteLogin();

    await vi.waitFor(() => expect(steps.at(-1)?.error).toBe("error.invalid_invitation"));
    expect(submittedFields()).toHaveLength(1);
    expect(readLoginInvitationToken()).toBeUndefined();

    // One redeem attempt only: the refused step stays on invite without a second submit.
    expect(submittedFields()).toHaveLength(1);
    expect(steps.filter((step) => step.name === "invite").length).toBeGreaterThanOrEqual(1);
  });

  it("does not auto-submit when no token is stored", async () => {
    const { steps } = await mountInviteLogin();

    await vi.waitFor(() => expect(steps).toHaveLength(1));
    expect(steps[0]?.name).toBe("invite");
    expect(submittedFields()).toHaveLength(0);
    expect(
      document
        .querySelector("zitadel-login")
        ?.shadowRoot?.querySelector(`zl-field[name="${INVITATION_FIELD}"]`),
    ).not.toBeNull();
  });
});
