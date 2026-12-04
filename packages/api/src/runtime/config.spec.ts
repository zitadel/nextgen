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
    ["carries the release a build requests", "rel_01", "rel_01"],
    ["requests nothing for an empty release", "", undefined],
  ])("%s", (_case, release, requested) => {
    // The handle is written once per realm: configure this one in an empty slot, then put the file's back.
    const slot = Symbol.for("@zitadel/api/config:currentProject");
    const globals = globalThis as Record<symbol, unknown>;
    const saved = globals[slot];
    delete globals[slot];
    try {
      expect(configureZitadel({ projectId: "proj_1", release }).release).toBe(requested);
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

/** A local server that answers `{}` and records each request's path and `X-Zitadel-Release`. */
async function requests(): Promise<{ base: string; sent: { path: string; release?: string }[] }> {
  const sent: { path: string; release?: string }[] = [];
  const server = createServer((req, res) => {
    const requested = req.headers["x-zitadel-release"];
    sent.push({
      path: (req.url ?? "").split("?")[0] ?? "",
      ...(requested ? { release: String(requested) } : {}),
    });
    res.setHeader("content-type", "application/json");
    res.end("{}");
  });
  servers.push(server);
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  return { base: `http://127.0.0.1:${(server.address() as AddressInfo).port}`, sent };
}

describe("getApi of a handle that requests a release", () => {
  /** A handle on a local server, requesting `release`. */
  const requesting = (base: string, release: string) => ({
    proxyPath: `${base}/__nextgen`,
    projectId: "proj_requested",
    release,
  });

  test("requests the release on the flow start, and no other call", async () => {
    const { base, sent } = await requests();
    const api = getApi(requesting(base, "rel_build"));

    await api.createFlow({ project_id: "proj_requested", purpose: "login" });
    await api.getFlowStep("flow_1");
    await api.getLive();

    expect(sent).toEqual([
      { path: "/__nextgen/api/v1/flows", release: "rel_build" },
      { path: "/__nextgen/api/v1/flows/flow_1" },
      { path: "/__nextgen/api/v1/livez" },
    ]);
  });

  test("keeps a release the caller requests", async () => {
    const { base, sent } = await requests();

    await getApi(requesting(base, "rel_build")).createFlow(
      { project_id: "proj_requested", purpose: "login" },
      { headers: { "X-Zitadel-Release": "rel_caller" } },
    );

    expect(sent[0]?.release).toBe("rel_caller");
  });

  test("trims surrounding whitespace off the release it requests", async () => {
    const { base, sent } = await requests();

    await getApi(requesting(base, " rel_1\n")).createFlow({
      project_id: "proj_requested",
      purpose: "login",
    });

    expect(sent[0]).toHaveProperty("release", "rel_1");
  });

  test("requests nothing for a blank release", async () => {
    const { base, sent } = await requests();

    await getApi(requesting(base, "   ")).createFlow({
      project_id: "proj_requested",
      purpose: "login",
    });

    expect(sent[0]).not.toHaveProperty("release");
  });

  test.each([
    ["a line break", "rel_1\nInjected: yes"],
    ["a control byte", "rel_\x01"],
    ["DEL", "rel_\x7f"],
    ["a character outside ASCII", "rel_é"],
  ])(
    "starts the flow without a requested release, with a warning, for a release with %s",
    async (_case, release) => {
      const { base, sent } = await requests();
      const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);

      await getApi(requesting(base, release)).createFlow({
        project_id: "proj_requested",
        purpose: "login",
      });

      expect(sent[0]).not.toHaveProperty("release");
      expect(warn).toHaveBeenCalledOnce();
    },
  );
});
