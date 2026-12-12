/**
 * A test made with `it.extend` gets its own copy of every file fixture. The three tests below are
 * ordered: the plain test starts the file's worker, the extended test would start a second one,
 * and the last test's refusal only reaches its request when both share the one worker.
 */
import { describe, expect } from "vitest";

import { it } from "./vitest-browser.js";

const PROJECT_ID = "proj_mock";

describe("the fixture shares one worker between it and an extended it", () => {
  const extended = it.extend<{ label: string }>({ label: "extended" });

  it("reads the session through the worker of a plain test", async () => {
    await expect(fetch(`/api/v1/projects/${PROJECT_ID}/sessions/me`)).resolves.toMatchObject({
      status: 401,
    });
  });

  extended("reads the session through the worker of an extended test", async () => {
    await expect(fetch(`/api/v1/projects/${PROJECT_ID}/sessions/me`)).resolves.toMatchObject({
      status: 401,
    });
  });

  it("answers a plain test's request with that test's handlers", async ({ mock }) => {
    mock.refuseNextSessionRead(502, { error: "boom" });

    await expect(fetch(`/api/v1/projects/${PROJECT_ID}/sessions/me`)).resolves.toMatchObject({
      status: 502,
    });
  });
});
