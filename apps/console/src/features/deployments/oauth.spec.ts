import { beforeEach, describe, expect, it } from "vitest";

import {
  issuerUrl,
  lostIssuers,
  metadataUrl,
  originIssuer,
  pointersOAuthState,
} from "@/features/deployments/oauth";
import type { ResolvedPointer } from "@/features/deployments/release";
import { _setRuntimeForTesting } from "@/runtime/runtime";

const APP = "https://app.acme.com";
const STAGING = "https://staging.acme.com";

function oauthPointer(document: unknown): ResolvedPointer {
  return { kind: "oauth", handle: "default", revisionId: "oauth_1", name: "Default", document };
}

describe("issuer URLs", () => {
  it("puts the issuer under the SDK proxy and its metadata before the issuer's path", () => {
    expect(issuerUrl(APP, "proj_1")).toBe("https://app.acme.com/__nextgen/oauth/proj_1");
    expect(metadataUrl(APP, "proj_1")).toBe(
      "https://app.acme.com/.well-known/oauth-authorization-server/__nextgen/oauth/proj_1",
    );
  });
});

describe("pointersOAuthState", () => {
  it("reads off for a release that pins no OAuth settings", () => {
    expect(pointersOAuthState("proj_1", [])).toBe("off");
  });

  it("reads the pinned switch, and unknown when its revision could not be read", () => {
    expect(pointersOAuthState("proj_1", [oauthPointer({ enabled: true })])).toBe("on");
    expect(pointersOAuthState("proj_1", [oauthPointer({ enabled: false })])).toBe("off");
    expect(pointersOAuthState("proj_1", [oauthPointer(undefined)])).toBe("unknown");
  });
});

/** The server runs its OAuth authorization server unless a test says otherwise. */
function serverOAuth(enabled: boolean) {
  _setRuntimeForTesting({ mode: "standalone", oauth_enabled: enabled });
}

describe("lostIssuers", () => {
  const live = { oauth: "on" as const, origins: [APP, STAGING] };
  beforeEach(() => serverOAuth(true));

  it("names every served origin when the next release has OAuth off", () => {
    expect(lostIssuers(live, { oauth: "off", origins: [APP, STAGING] })).toEqual([
      { origin: APP, reason: "off" },
      { origin: STAGING, reason: "off" },
    ]);
  });

  it("names an origin the next deployment leaves out while OAuth stays on", () => {
    expect(lostIssuers(live, { oauth: "on", origins: [APP] })).toEqual([
      { origin: STAGING, reason: "dropped" },
    ]);
  });

  it("says dropped for an origin left out of a release with OAuth off, which refuses more", () => {
    expect(lostIssuers(live, { oauth: "off", origins: [APP] })).toEqual([
      { origin: APP, reason: "off" },
      { origin: STAGING, reason: "dropped" },
    ]);
  });

  it("loses nothing while OAuth is not known to be on now, or the next state is unknown", () => {
    expect(lostIssuers(undefined, { oauth: "off", origins: [APP] })).toEqual([]);
    expect(lostIssuers({ ...live, oauth: "off" }, { oauth: "off", origins: [] })).toEqual([]);
    expect(lostIssuers({ ...live, oauth: "unknown" }, { oauth: "off", origins: [] })).toEqual([]);
    expect(lostIssuers(live, { oauth: "unknown", origins: [] })).toEqual([]);
  });

  it("loses nothing while the server runs without OAuth, since no issuer answers now", () => {
    serverOAuth(false);
    expect(lostIssuers(live, { oauth: "off", origins: [] })).toEqual([]);
  });
});

describe("originIssuer", () => {
  beforeEach(() => serverOAuth(true));

  it("gives each origin the live deployment serves with OAuth on its own issuer", () => {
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

  it("says no live deployment for an origin nothing serves, and nothing without a known issuer", () => {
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

  it("says nothing, whatever the release says, while it runs without OAuth", () => {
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
