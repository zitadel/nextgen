import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import type { CreateFlow201 } from "@zitadel/api/generated/model";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import {
  clearLoginInvitationToken,
  INVITATION_FIELD,
  readLoginInvitationToken,
} from "./invitation-token.js";
import type { ZitadelLogin } from "./zitadel-login.js";

const API_BASE = "https://flow.test.invalid";
const server = setupServer();

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

beforeEach(() => {
  _resetConfigForTesting();
  window.sessionStorage.clear();
  clearLoginInvitationToken();
  server.resetHandlers();
});

afterEach(() => {
  document.body.replaceChildren();
  vi.restoreAllMocks();
});

function inviteStep(name: "invite" | "invite-password" | "done", error?: string): CreateFlow201 {
  const step: CreateFlow201["step"] =
    name === "invite"
      ? {
          name: "invite",
          purpose: "invite",
          texts: { title_key: "invite.title" },
          fields: [
            {
              name: INVITATION_FIELD,
              type: "hidden",
              text_key: "invite.field.invitation",
              required: true,
            },
          ],
          actions: [
            { name: "submit", kind: "submit", text_key: "invite.action.continue", primary: true },
          ],
          gates: {},
          ...(error ? { error } : {}),
        }
      : name === "invite-password"
        ? {
            name: "invite-password",
            purpose: "invite",
            texts: { title_key: "invite-password.title" },
            fields: [
              {
                name: "x-auth-methods#password",
                type: "password",
                text_key: "invite-password.field.password",
                required: true,
              },
            ],
            actions: [
              {
                name: "submit",
                kind: "submit",
                text_key: "invite-password.action.submit",
                primary: true,
              },
            ],
            gates: {},
          }
        : {
            name: "done",
            purpose: "invite",
            complete: "show",
            texts: { title_key: "done.title" },
            fields: [],
            actions: [],
            gates: {},
          };
  return {
    id: "flow_invite",
    session_id: "sess_invite",
    session_token: "st_invite",
    step,
    branding: {},
    ...(name === "done" ? { handoff_token: "handoff_invite" } : {}),
  };
}

async function mountInviteLogin(): Promise<{
  element: ZitadelLogin;
  steps: CreateFlow201["step"][];
  submits: Array<{ fields: Record<string, unknown> }>;
}> {
  const steps: CreateFlow201["step"][] = [];
  const submits: Array<{ fields: Record<string, unknown> }> = [];
  const element = document.createElement("zitadel-login") as ZitadelLogin;
  element.purpose = "invite";
  element.project = configureZitadel({
    proxyPath: API_BASE,
    projectId: "demo-project",
  });
  element.addEventListener("zitadel-flow-step", (event) => {
    steps.push((event as CustomEvent<{ step: CreateFlow201["step"] }>).detail.step);
  });
  server.use(
    http.post("*/flows", () => HttpResponse.json(inviteStep("invite"), { status: 201 })),
    http.post("*/flows/*/submit", async ({ request }) => {
      const body = (await request.json()) as { fields?: Record<string, unknown> };
      submits.push({ fields: body.fields ?? {} });
      const token = body.fields?.[INVITATION_FIELD];
      if (token === "tok_good") {
        return HttpResponse.json(inviteStep("invite-password"));
      }
      return HttpResponse.json(inviteStep("invite", "error.invalid_invitation"), { status: 400 });
    }),
  );
  document.body.appendChild(element);
  return { element, steps, submits };
}

describe("<zitadel-login> invite purpose", () => {
  it("auto-fills the invitation field and submits the primary action", async () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_good");
    const { element, steps, submits } = await mountInviteLogin();

    await vi.waitFor(() =>
      expect(steps.map((step) => step.name)).toEqual(["invite", "invite-password"]),
    );
    expect(submits).toHaveLength(1);
    expect(submits[0]?.fields).toMatchObject({ [INVITATION_FIELD]: "tok_good" });
    expect(readLoginInvitationToken()).toBeUndefined();
    expect(element.shadowRoot?.querySelector(`zl-field[name="${INVITATION_FIELD}"]`)).toBeNull();
    expect(
      element.shadowRoot?.querySelector('zl-field[name="x-auth-methods#password"]'),
    ).not.toBeNull();
  });

  it("clears a permanently refused token and does not loop", async () => {
    window.sessionStorage.setItem("zitadel.login.invitation_token", "tok_bad");
    const { element, steps, submits } = await mountInviteLogin();

    await vi.waitFor(() => expect(steps.at(-1)?.error).toBe("error.invalid_invitation"));
    expect(submits).toHaveLength(1);
    expect(readLoginInvitationToken()).toBeUndefined();

    await element.updateComplete;
    // One redeem attempt only: the refused step stays on invite without a second submit.
    expect(submits).toHaveLength(1);
    expect(steps.filter((step) => step.name === "invite")).toHaveLength(2);
  });

  it("does not auto-submit when no token is stored", async () => {
    const { steps, submits } = await mountInviteLogin();

    await vi.waitFor(() => expect(steps).toHaveLength(1));
    expect(steps[0]?.name).toBe("invite");
    expect(submits).toHaveLength(0);
    expect(
      document
        .querySelector("zitadel-login")
        ?.shadowRoot?.querySelector(`zl-field[name="${INVITATION_FIELD}"]`),
    ).not.toBeNull();
  });
});
