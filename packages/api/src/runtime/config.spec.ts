import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";

import { afterEach, describe, expect, test, vi } from "vitest";

import { configureZitadel, getApi, getZitadelConfig } from "./config";

const servers: Server[] = [];

/** A local server that answers `{}` and records each request's `Authorization`. */
async function bearers(): Promise<{ base: string; authorizations: (string | undefined)[] }> {
  const authorizations: (string | undefined)[] = [];
  const server = createServer((req, res) => {
    authorizations.push(req.headers.authorization);
    res.setHeader("content-type", "application/json");
    res.end("{}");
  });
  servers.push(server);
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  return { base: `http://127.0.0.1:${(server.address() as AddressInfo).port}`, authorizations };
}

afterEach(async () => {
  await Promise.all(servers.splice(0).map((s) => new Promise((done) => s.close(done))));
  vi.restoreAllMocks();
});

// configureZitadel() is write-once for the whole file, so this file configures one project, once,
// and every test in it checks against that same handle.
const project = configureZitadel({ proxyPath: "/__nextgen", projectId: "proj_1" });

describe("configureZitadel", () => {
  test("stores the project, and its client points at the proxy path", () => {
    expect(project.proxyPath).toBe("/__nextgen");
    expect(project.projectId).toBe("proj_1");
    expect(getApi(project).client.baseUrl).toBe("/__nextgen");
  });

  test("freezes the returned project object", () => {
    expect(() => {
      (project as unknown as Record<string, unknown>).proxyPath = "/hacked";
    }).toThrow();
  });

  test("returns the same handle when it is called again with the same values", () => {
    expect(configureZitadel({ proxyPath: "/__nextgen", projectId: "proj_1" })).toBe(project);
  });

  test.each([
    ["carries the release a build pins", "rel_01", "rel_01"],
    ["pins nothing for an empty release", "", undefined],
  ])("%s", (_case, release, pinned) => {
    // The handle is written once per realm: configure this one in an empty slot, then put the file's back.
    const slot = Symbol.for("@zitadel/api/config:currentProject");
    const globals = globalThis as Record<symbol, unknown>;
    const saved = globals[slot];
    delete globals[slot];
    try {
      expect(configureZitadel({ projectId: "proj_1", release }).release).toBe(pinned);
    } finally {
      globals[slot] = saved;
    }
  });

  test("returns the first handle and warns when it is called again with other values", () => {
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(vi.fn());

    const second = configureZitadel({ proxyPath: "/other", projectId: "proj_2" });

    expect(second).toBe(project);
    expect(warnSpy).toHaveBeenCalledOnce();
    expect(warnSpy.mock.calls[0]![0]).toContain("already called with different values");
  });

  test("getZitadelConfig returns the same handle", () => {
    expect(getZitadelConfig()).toBe(project);
  });

  test("shares state across distinct module instances via globalThis", async () => {
    vi.resetModules();
    const instanceA = await import("./config");
    vi.resetModules();
    const instanceB = await import("./config");

    const fromA = instanceA.configureZitadel({ proxyPath: "/__nextgen", projectId: "proj_1" });

    expect(instanceB.getZitadelConfig()).toBe(fromA);
  });

  test("write-once guard fires across distinct module instances", async () => {
    vi.resetModules();
    const instanceA = await import("./config");
    vi.resetModules();
    const instanceB = await import("./config");
    const first = instanceA.configureZitadel({ proxyPath: "/__nextgen", projectId: "proj_1" });
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(vi.fn());

    const second = instanceB.configureZitadel({ proxyPath: "/__nextgen", projectId: "proj_2" });

    expect(warnSpy).toHaveBeenCalledOnce();
    expect(second).toBe(first);
  });
});

describe("getApi", () => {
  test("returns a typed API client with all generated functions", () => {
    const api = getApi(project);

    expect(api).toBeDefined();
    expect(typeof api.createFlow).toBe("function");
    expect(typeof api.revokeMySession).toBe("function");
    expect(typeof api.getMySession).toBe("function");
  });

  test("returns the same instance for the same project handle", () => {
    expect(getApi(project)).toBe(getApi(project));
  });

  test("a publishable key on the handle rides as the bearer (ADR 036)", async () => {
    const { base, authorizations } = await bearers();
    const withKey = {
      proxyPath: `${base}/__nextgen`,
      projectId: "proj_2",
      publishableKey: "pk_test_123",
    };

    await getApi(withKey).getLive();

    expect(authorizations).toEqual(["Bearer pk_test_123"]);
  });

  test("a handle without a publishable key produces token-less requests", async () => {
    const { base, authorizations } = await bearers();
    const withoutKey = { proxyPath: `${base}/__nextgen`, projectId: "proj_2" };

    await getApi(withoutKey).getLive();

    expect(authorizations).toEqual([undefined]);
  });
});
