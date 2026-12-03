import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  RUNTIME_URL,
  _resetRuntimeForTesting,
  getConsoleProjectId,
  getPlatformProjectId,
  isOAuthServerEnabled,
  getPublishableKey,
  getRuntime,
  initRuntime,
  retryRuntime,
} from "./runtime";

/**
 * Console runtime discovery (Console ADR 0004 §3): the document is fetched
 * once, an unreachable or erroring endpoint is reported as a failure rather
 * than guessed to be `standalone`, `VITE_CONSOLE_RUNTIME_FALLBACK` is the
 * backend-less opt-in back to that fallback, and the discovered project id is
 * the only source of the project the console signs into.
 */
const fetchMock = vi.fn();

beforeEach(() => {
  _resetRuntimeForTesting();
  fetchMock.mockReset();
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function jsonResponse(body: unknown, init?: { ok?: boolean; status?: number }): Response {
  return {
    ok: init?.ok ?? true,
    status: init?.status ?? (init?.ok === false ? 500 : 200),
    json: async () => body,
  } as Response;
}

describe("initRuntime", () => {
  it("parses the served document and caches it", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({
        mode: "standalone",
        console_project_id: "proj_first",
        publishable_key: "pk_test",
      }),
    );

    const result = await initRuntime();

    expect(fetchMock).toHaveBeenCalledWith(RUNTIME_URL, { credentials: "same-origin" });
    expect(result).toEqual({
      ok: true,
      runtime: {
        mode: "standalone",
        console_project_id: "proj_first",
        publishable_key: "pk_test",
      },
    });
    expect(getPublishableKey()).toBe("pk_test");

    // Idempotent: a second call returns the cache without refetching.
    await initRuntime();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("treats a 2xx document without a project as awaiting setup, not an error", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ mode: "standalone" }));

    const result = await initRuntime();

    expect(result).toEqual({ ok: true, runtime: { mode: "standalone" } });
    // The login screen renders its `zitadel setup` hint off this empty id.
    expect(getConsoleProjectId()).toBe("");
  });

  it("reports an unreachable endpoint as a failure", async () => {
    fetchMock.mockRejectedValue(new TypeError("network down"));

    expect(await initRuntime()).toEqual({
      ok: false,
      failure: { detail: "the request failed (network down)" },
    });
  });

  it("reports a non-2xx response as a failure carrying the status", async () => {
    fetchMock.mockResolvedValue(jsonResponse({}, { ok: false, status: 500 }));

    expect(await initRuntime()).toEqual({
      ok: false,
      failure: { status: 500, detail: "the server answered 500" },
    });
  });

  it("reports an unparseable body as a failure", async () => {
    // What a dev server answers for an unknown path: 200 with `index.html`.
    fetchMock.mockResolvedValue({
      ...jsonResponse(null),
      json: async () => {
        throw new SyntaxError("Unexpected token <");
      },
    });

    expect(await initRuntime()).toEqual({
      ok: false,
      failure: { status: 200, detail: "the response was not valid JSON" },
    });
  });

  it("reports a document with an unknown mode as a failure", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ mode: "enterprise", console_project_id: "x" }));

    expect(await initRuntime()).toEqual({
      ok: false,
      failure: { status: 200, detail: "the response was not a runtime document" },
    });
  });

  // A wrongly-typed id must not coerce to "absent" and render as "no project
  // yet": the server omits the ids it has none of (`omitempty`), so a present
  // one that is not a usable string came from something that is not our
  // server. Same misdiagnosis §3 removes, one field lower down.
  it.each([
    ["console_project_id", { mode: "standalone", console_project_id: 42 }],
    ["publishable_key", { mode: "standalone", console_project_id: "proj_a", publishable_key: 42 }],
    ["a null id", { mode: "standalone", console_project_id: null }],
    ["an empty id", { mode: "standalone", console_project_id: "" }],
  ])("reports a malformed %s as a failure rather than an absent project", async (_case, doc) => {
    fetchMock.mockResolvedValue(jsonResponse(doc));

    expect(await initRuntime()).toEqual({
      ok: false,
      failure: { status: 200, detail: "the response was not a runtime document" },
    });
  });

  it("shares one in-flight fetch across concurrent callers", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ mode: "standalone", console_project_id: "proj_a" }));

    const [first, second] = await Promise.all([initRuntime(), initRuntime()]);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(first).toEqual(second);
  });
});

describe("VITE_CONSOLE_RUNTIME_FALLBACK", () => {
  it("degrades a failed discovery to the standalone document when opted in", async () => {
    vi.stubEnv("VITE_CONSOLE_RUNTIME_FALLBACK", "1");
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    fetchMock.mockResolvedValue(jsonResponse({}, { ok: false, status: 404 }));

    expect(await initRuntime()).toEqual({ ok: true, runtime: { mode: "standalone" } });
    // The opt-in is never silent — a build carrying the flag says so.
    expect(warn).toHaveBeenCalledOnce();
  });

  it("stays off for values that read as disabled", async () => {
    vi.stubEnv("VITE_CONSOLE_RUNTIME_FALLBACK", "false");
    fetchMock.mockRejectedValue(new TypeError("network down"));

    expect(await initRuntime()).toMatchObject({ ok: false });
  });
});

describe("retryRuntime", () => {
  it("re-fetches after a failure and keeps the document once one arrives", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("network down"));
    expect(await initRuntime()).toMatchObject({ ok: false });

    fetchMock.mockResolvedValue(
      jsonResponse({ mode: "standalone", console_project_id: "proj_up" }),
    );

    expect(await retryRuntime()).toEqual({
      ok: true,
      runtime: { mode: "standalone", console_project_id: "proj_up" },
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);

    // A resolved document is a per-boot fact: retrying again must not refetch
    // and swap the sign-in project under a mounted router.
    expect(await retryRuntime()).toMatchObject({ ok: true });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});

describe("getConsoleProjectId", () => {
  it("uses the discovered console project id", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ mode: "standalone", console_project_id: "proj_discovered" }),
    );
    await initRuntime();

    expect(getConsoleProjectId()).toBe("proj_discovered");
  });

  it("resolves to an empty id before discovery", () => {
    expect(getRuntime()).toEqual({ mode: "standalone" });
    expect(getConsoleProjectId()).toBe("");
  });
});

// The server marks the reserved platform project (D42): the console reads it
// from the document only, and only as the project it signs in to.
describe("getPlatformProjectId", () => {
  it("names the reserved platform project the document marks", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({
        mode: "standalone",
        console_project_id: "proj_platform",
        publishable_key: "pk_test",
        platform_project_id: "proj_platform",
      }),
    );
    await initRuntime();

    expect(getPlatformProjectId()).toBe("proj_platform");
  });

  it("names none for an ordinary sign-in project, a self-hoster's only one", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ mode: "standalone", console_project_id: "proj_mine", publishable_key: "pk" }),
    );
    await initRuntime();

    expect(getPlatformProjectId()).toBeUndefined();
    expect(getRuntime()).not.toHaveProperty("platform_project_id");
  });

  it("reports a document marking another project than it signs in to as a failure", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({
        mode: "standalone",
        console_project_id: "proj_mine",
        platform_project_id: "proj_platform",
      }),
    );

    const result = await initRuntime();

    expect(result.ok).toBe(false);
    expect(getPlatformProjectId()).toBeUndefined();
  });
});

// The server's oauth.enabled (ADR 0004 §3, amendment 2026-11-30): kept as the
// server sends it, off when an older server leaves it out.
describe("isOAuthServerEnabled", () => {
  it("keeps the switch the document carries", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ mode: "standalone", console_project_id: "proj_1", oauth_enabled: true }),
    );
    await initRuntime();

    expect(isOAuthServerEnabled()).toBe(true);
    expect(getRuntime()).toMatchObject({ oauth_enabled: true });
  });

  it("reads a document without the switch as off", async () => {
    fetchMock.mockResolvedValue(jsonResponse({ mode: "standalone", console_project_id: "proj_1" }));
    await initRuntime();

    expect(isOAuthServerEnabled()).toBe(false);
  });

  it("reports a switch that is not a boolean as a failure", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ mode: "standalone", console_project_id: "proj_1", oauth_enabled: "yes" }),
    );

    expect((await initRuntime()).ok).toBe(false);
  });
});

/** Console ADR 0008: the console sends analytics only when the document carries the field. */
describe("analytics", () => {
  it("reads the deployment's kind and version when the server sends them", async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse({
        mode: "standalone",
        analytics: {
          server_kind: "self_hosted",
          server_version: "1.2.3",
          environment: "production",
        },
      }),
    );
    await initRuntime();

    expect(getRuntime().analytics).toEqual({
      server_kind: "self_hosted",
      server_version: "1.2.3",
      environment: "production",
    });
  });

  it.each([undefined, "preview", "", 1])(
    "reads the environment %j as development",
    async (environment) => {
      fetchMock.mockResolvedValueOnce(
        jsonResponse({ mode: "standalone", analytics: { server_kind: "cloud", environment } }),
      );
      await initRuntime();

      expect(getRuntime().analytics).toEqual({ server_kind: "cloud", environment: "development" });
    },
  );

  it("is absent when the server sends none", async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse({ mode: "standalone" }));
    await initRuntime();

    expect(getRuntime().analytics).toBeUndefined();
  });

  it.each([true, "on", {}, { server_kind: 1 }, { server_kind: "" }])(
    "reads %j as off, and still boots",
    async (analytics) => {
      fetchMock.mockResolvedValueOnce(
        jsonResponse({ mode: "standalone", console_project_id: "proj_1", analytics }),
      );

      const result = await initRuntime();

      expect(result.ok).toBe(true);
      expect(getRuntime().analytics).toBeUndefined();
      expect(getConsoleProjectId()).toBe("proj_1");
    },
  );
});
