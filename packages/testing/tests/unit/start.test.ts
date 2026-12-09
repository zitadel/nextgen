import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import { startLocalZitadel } from "../../src/index";
import { bootstrapHandlers } from "./helpers/bootstrap-api";
import { fakeServerBin } from "./helpers/fake-server";

// A fixed port keeps msw handlers exact; msw answers the fake server's /readyz.
const PORT = 18095;
const BASE = `http://localhost:${PORT}`;

const server = setupServer(...bootstrapHandlers(BASE));

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

// A child that exited is reaped on a later tick of the event loop; until then
// it is a zombie, which signal 0 still finds.
const tick = () => new Promise((resolve) => setTimeout(resolve, 100));

const alive = (pid: number) => {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
};

const failProjects = () =>
  server.use(
    http.post(`${BASE}/api/v1/projects`, () =>
      HttpResponse.json({ code: "req.invalid", message: "nope" }, { status: 400 }),
    ),
  );

describe("startLocalZitadel", () => {
  it("returns a connected, disposable instance on success", async () => {
    const fake = await fakeServerBin();
    const zitadel = await startLocalZitadel({ serverBinary: fake.binPath, port: PORT });

    expect(zitadel.handle).toMatchObject({
      baseUrl: BASE,
      projectId: "proj_1",
      projectSecret: "secret_1",
      schemaId: "sch_1",
    });
    expect(typeof zitadel[Symbol.asyncDispose]).toBe("function");

    await zitadel[Symbol.asyncDispose]();
    await tick();

    expect(alive(zitadel.runtime.pid)).toBe(false);
  });

  it("stops the booted instance when bootstrap fails", async () => {
    failProjects();
    const fake = await fakeServerBin();

    await expect(
      startLocalZitadel({ serverBinary: fake.binPath, port: PORT }),
    ).rejects.toMatchObject({
      status: 400,
    });

    const [env] = await fake.starts();
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(alive(Number(env!.PID))).toBe(false);
  });
});
