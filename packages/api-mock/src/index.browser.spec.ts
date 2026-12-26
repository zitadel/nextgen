/**
 * Browser-mode smoke walk. Confirms `setupMock(worker)` (the
 * `msw/browser` entry point used by the dev playground) intercepts the
 * orval client's requests under real Chromium.
 *
 * The full contract suite lives in `sign-in.spec.ts` and runs in node
 * mode against `msw/node`. This file only covers the browser substrate.
 */
import { ZitadelClient } from "@zitadel/api/runtime/client";
import { createSignIn, verifySignIn } from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { beforeEach, describe, expect } from "vitest";

import { clearBranding, resetMock, setupMock } from "./index.js";
import { test } from "./msw-test.js";

const PROJECT_ID = "proj_demo";

const client = new ZitadelClient({ baseUrl: window.location.origin });

beforeEach(() => {
  resetMock();
  clearBranding();
});

describe("setupMock (browser)", () => {
  test("signs somebody in under msw/browser", async ({ worker }) => {
    setupMock(worker);

    const start = await createSignIn(client, PROJECT_ID, { can: ["password"] });
    expect(start.actions[0]?.identifier?.name).toBe("email");

    const done = await verifySignIn(client, PROJECT_ID, String(start.attempt_id), {
      identifier: "alice@acme.com",
      password: "hunter2",
    });
    expect(done.state).toBe("done");
  });
});
