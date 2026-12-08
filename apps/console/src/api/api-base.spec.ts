import { describe, expect, it } from "vitest";

import { getZitadelConfig } from "@zitadel/api/config";
import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import { devApiRoute } from "../../vite.config";
import { apiBase, readApiBase } from "./zitadel";

/**
 * Pins the API base (Console ADR 0002 §4, revised): the console puts nothing
 * in front of the API's `/api/v1`, under the dev server, whose proxy forwards
 * that path unchanged, as in the embedded production build, where the Go
 * server serves it (ADR 077). The embedded e2e lane (`@zitadel/e2e#console-embedded`)
 * proves the full request path but is opt-in local; this spec is the
 * CI-visible guard on the client half, the counterpart of
 * `cmd/server/mux_test.go` pinning the server half.
 */
describe("apiBase", () => {
  it.each([
    ["a path", "/elsewhere", "/elsewhere"],
    ["an origin", "http://localhost", "http://localhost"],
    ["an empty value, as the dev proxy reads it", "", ""],
    ["an unset value", undefined, ""],
  ])(
    "reads %s from VITE_CONSOLE_API_BASE as the base in front of /api/v1",
    (_label, raw, expected) => {
      expect(readApiBase(raw)).toBe(expected);
    },
  );

  it("is the proxy path the console configures the API with", () => {
    expect(getZitadelConfig()?.proxyPath).toBe(apiBase);
  });
});

// The dev proxy reads VITE_CONSOLE_API_BASE as the client does, so the path
// the client calls is the one the proxy matches, and it reaches the server
// with the prefix kept, whatever the base: a base that ends in /api/v1 too.
describe("the dev proxy's API route", () => {
  it.each(["", "/api/v1", "/gateway", "/gateway/api/v1", "/gateway/"])(
    "with VITE_CONSOLE_API_BASE=%j forwards the client's call under /api/v1",
    (base) => {
      const called = `${apiBaseUrl(base)}/users/me?project_id=proj_1`;
      const { context, rewrite } = devApiRoute(base);

      expect(new RegExp(context).test(called), called).toBe(true);
      expect(rewrite(called)).toBe("/api/v1/users/me?project_id=proj_1");
    },
  );

  it("leaves a look-alike of the prefix alone", () => {
    expect(new RegExp(devApiRoute("").context).test("/api/v12/users")).toBe(false);
  });
});
