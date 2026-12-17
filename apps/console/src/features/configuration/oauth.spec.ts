import { beforeEach, describe, expect, it } from "vitest";

import { issuerUrl, metadataUrl, originIssuer } from "@/features/configuration/oauth";
import { _setRuntimeForTesting } from "@/runtime/runtime";

const APP = "https://app.acme.com";
const STAGING = "https://staging.acme.com";

describe("issuer URLs", () => {
  it("puts the issuer under the SDK proxy and its metadata before the issuer's path", () => {
    expect(issuerUrl(APP, "proj_1")).toBe("https://app.acme.com/__nextgen/oauth/proj_1");
    expect(metadataUrl(APP, "proj_1")).toBe(
      "https://app.acme.com/.well-known/oauth-authorization-server/__nextgen/oauth/proj_1",
    );
  });
});

/** The server runs its OAuth authorization server unless a test says otherwise. */
function serverOAuth(enabled: boolean) {
  _setRuntimeForTesting({ mode: "standalone", oauth_enabled: enabled });
}

describe("originIssuer", () => {
  beforeEach(() => serverOAuth(true));

  it("gives each origin the live configuration is served on with OAuth on its own issuer", () => {
    const issuers = {
      projectId: "proj_1",
      live: { oauth: "on" as const, origins: [APP, STAGING] },
    };
    expect(originIssuer(issuers, STAGING)).toEqual({
      state: "on",
      issuer: issuerUrl(STAGING, "proj_1"),
      metadata: metadataUrl(STAGING, "proj_1"),
    });
  });

  it("says not served for an origin the configuration is not on, and nothing without a known issuer", () => {
    expect(
      originIssuer({ projectId: "proj_1", live: { oauth: "off", origins: [APP] } }, APP),
    ).toBeUndefined();
    expect(
      originIssuer({ projectId: "proj_1", live: { oauth: "unknown", origins: [APP] } }, APP),
    ).toBeUndefined();
    expect(
      originIssuer({ projectId: "proj_1", live: { oauth: "on", origins: [APP] } }, STAGING),
    ).toEqual({ state: "not_deployed" });
    expect(originIssuer({ projectId: "proj_1" }, APP)).toEqual({ state: "not_deployed" });
  });

  it("says nothing, whatever the configuration says, while it runs without OAuth", () => {
    serverOAuth(false);
    expect(
      originIssuer({ projectId: "proj_1", live: { oauth: "on", origins: [APP] } }, APP),
    ).toBeUndefined();
    expect(originIssuer({ projectId: "proj_1" }, APP)).toBeUndefined();
  });

  it("reads a runtime document without the field as the server off", () => {
    _setRuntimeForTesting({ mode: "standalone" });
    expect(
      originIssuer({ projectId: "proj_1", live: { oauth: "on", origins: [APP] } }, APP),
    ).toBeUndefined();
  });
});
