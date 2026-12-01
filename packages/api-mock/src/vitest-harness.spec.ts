/**
 * The per-test clearing every SDK's suite depends on.
 *
 * `serveMockFlowApi()` is called once from a `setupFiles` entry, and its `beforeEach` is what
 * gives each spec a mock with no overlay left over from the one before. Nothing tested that, so a
 * dropped line would have leaked branding, providers, a passkey offer, a session or a terminal
 * resume into every later spec in every SDK, where a test would then pass or fail for a reason
 * that is not in it.
 *
 * The two tests below are ordered: the first applies all five overlays and the second asserts the
 * slate is clean, which only holds if the harness cleared them in between.
 */
import {
  createFlow,
  getFlowStep,
  submitFlowStep,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { ZitadelClient } from "@zitadel/api/runtime/client";
import { describe, expect, it } from "vitest";

import {
  applyBranding,
  applyPasskey,
  applySession,
  applySsoProviders,
  applyTerminalResume,
} from "./index.js";
import { serveMockFlowApi } from "./vitest.js";

const PROJECT_ID = "proj_mock";

serveMockFlowApi({ accounts: ["known@example.com"] });

const client = new ZitadelClient({ baseUrl: "http://localhost/api/v1" });

describe("the harness clears every overlay between tests", () => {
  it("applies all five overlays", async () => {
    applyBranding({ layout: "split", logo_url: "https://logo.example/img.svg" });
    applySsoProviders([{ id: "google", name: "Google", template: "google" }]);
    applyPasskey(true);
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    applyTerminalResume();

    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });

    expect((await getFlowStep(client, start.id)).step.name).toBe("done");
  });

  it("starts the next test with none of them", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const step = await getFlowStep(client, start.id);

    expect(step.step.name).not.toBe("done");
    expect(step.branding).toBeUndefined();
    expect(step.step.sso_providers).toBeUndefined();
    expect(start.step.actions?.some((action) => action.name === "passkey")).toBe(false);
    await expect(fetch("http://localhost/api/v1/sessions/me")).resolves.toMatchObject({
      status: 401,
    });
  });
});

describe("the harness passes its options to every test's mock", () => {
  it.each([
    ["moves an email without an account to sign-up", "new@example.com", "register"],
    ["keeps an email with an account on sign-in", "known@example.com", "password"],
  ])("%s", async (_name, email, next) => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });

    const step = await submitFlowStep(client, start.id, { action: "submit", fields: { email } });

    expect(step.step.name).toBe(next);
  });
});
