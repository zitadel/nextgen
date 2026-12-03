import { _resetConfigForTesting } from "@zitadel/api/config";
import type { ZitadelGetSessionOptions as CoreGetSessionOptions } from "@zitadel/sdk-core/session";

import { afterEach, beforeEach, describe, expect, expectTypeOf, it, vi } from "vitest";

import type { ZitadelGetSessionOptions } from "../session";

import { getSession, listMyConnectedApps, revokeMyConnectedApp } from "../session";

beforeEach(() => {
  _resetConfigForTesting();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

describe("getSession()", () => {
  it("refuses to run server-side and points at auth()", async () => {
    await expect(getSession()).rejects.toThrow(/auth\(\)/);
    await expect(getSession()).rejects.toMatchObject({ code: "E_ZITADEL_SESSION_NO_BROWSER" });
  });
});

describe("ZitadelGetSessionOptions", () => {
  it("is the type of @zitadel/sdk-core", () => {
    expectTypeOf<ZitadelGetSessionOptions>().toEqualTypeOf<CoreGetSessionOptions>();
  });
});

describe("listMyConnectedApps() and revokeMyConnectedApp()", () => {
  it("refuse to run server-side", async () => {
    await expect(listMyConnectedApps()).rejects.toMatchObject({
      code: "E_ZITADEL_SESSION_NO_BROWSER",
    });
    await expect(revokeMyConnectedApp("client_cli")).rejects.toMatchObject({
      code: "E_ZITADEL_SESSION_NO_BROWSER",
    });
  });

  it("fall back to NEXT_PUBLIC_ZITADEL_PROJECT_ID, as getSession() does", async () => {
    vi.stubGlobal("window", {});
    vi.stubEnv("NEXT_PUBLIC_ZITADEL_PROJECT_ID", "proj-public");
    const urls: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        urls.push(url);
        if (url.includes("/sessions/me/csrf")) {
          return Response.json({ csrf_token: "csrf" });
        }
        if (url.includes("/users/me/consents?")) {
          return Response.json({
            consents: [
              {
                id: "consent_1",
                client_id: "client_cli",
                scopes: ["user.read"],
                declined_scopes: [],
                created_at: "2026-11-01T10:00:00Z",
                updated_at: "2026-11-01T10:00:00Z",
                expires_at: "2027-01-30T10:00:00Z",
              },
            ],
          });
        }
        return new Response(null, { status: 204 });
      }),
    );
    const proxyPath = "http://localhost/__nextgen";

    await listMyConnectedApps({ proxyPath });
    await revokeMyConnectedApp("client_cli", { proxyPath });

    const consents = `${proxyPath}/api/v1/users/me/consents`;
    expect(urls).toEqual([
      `${consents}?project_id=proj-public&limit=100`,
      `${consents}?project_id=proj-public&limit=100`,
      `${proxyPath}/api/v1/sessions/me/csrf?project_id=proj-public`,
      `${consents}/consent_1?project_id=proj-public`,
    ]);
  });
});
