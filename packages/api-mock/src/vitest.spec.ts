/**
 * The per-test clearing every suite depends on.
 *
 * The `mock` fixture is what gives each spec a mock with no overlay left over from the one before.
 * Nothing tested that, so a dropped line would leak branding, project settings, a session or a
 * terminal resume into every later spec, where a test would pass or fail for a reason that is
 * not in it.
 *
 * The two tests below are ordered: the first applies all four overlays and the second asserts the
 * slate is clean, which only holds if the fixture cleared them in between.
 */
import { createSignIn, verifySignIn } from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { ZitadelClient } from "@zitadel/api/runtime/client";
import { describe, expect } from "vitest";

import { applyBranding, applySession, applySignInSettings, applyTerminalResume } from "./index.js";
import { it } from "./vitest.js";

const PROJECT_ID = "proj_mock";

const client = new ZitadelClient({ baseUrl: "http://localhost/api/v1" });

describe("the fixture clears every overlay between tests", () => {
  it("applies all four overlays", async () => {
    applyBranding({ layout: "split", logo_url: "https://logo.example/img.svg" });
    applySignInSettings({ password: false });
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    applyTerminalResume();

    expect((await verifySignIn(client, PROJECT_ID, "att_any", {})).state).toBe("done");
  });

  it("starts the next test with none of them", async () => {
    const start = await createSignIn(client, PROJECT_ID, {});

    expect(start.branding).toBeUndefined();
    expect(start.actions.map(({ type }) => type)).toContain("password");
    await expect(verifySignIn(client, PROJECT_ID, "att_any", {})).rejects.toMatchObject({
      status: 404,
    });
    await expect(
      fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`),
    ).resolves.toMatchObject({
      status: 401,
    });
  });
});

/**
 * A test made with `it.extend` gets its own copy of every file fixture. The three tests below are
 * ordered: the plain test starts the file's server, the extended test would start a second one, and
 * the last test's refusal only reaches its request when both share the one server.
 */
describe("the fixture shares one server between it and an extended it", () => {
  const extended = it.extend<{ label: string }>({ label: "extended" });

  it("reads the session through the server of a plain test", async () => {
    await expect(
      fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`),
    ).resolves.toMatchObject({
      status: 401,
    });
  });

  extended("reads the session through the server of an extended test", async () => {
    await expect(
      fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`),
    ).resolves.toMatchObject({
      status: 401,
    });
  });

  it("answers a plain test's request with that test's handlers", async ({ mock }) => {
    mock.refuseNextSessionRead(502, { error: "boom" });

    await expect(
      fetch(`http://localhost/api/v1/projects/${PROJECT_ID}/sessions/me`),
    ).resolves.toMatchObject({
      status: 502,
    });
  });
});
