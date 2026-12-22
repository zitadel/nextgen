import { describe, expect, it } from "vitest";

import { callbackUriFor } from "@/lib/idp";

describe("callbackUriFor", () => {
  it("names the Project when its id names a cell, so the edge routes the redirect to that cell", () => {
    expect(callbackUriFor("https://app.example.com/", "google", "proj_us1_01JABC")).toBe(
      "https://app.example.com/__nextgen/idp/proj_us1_01JABC/google/callback",
    );
  });

  it("keeps the path registered before cells for a Project whose id names none", () => {
    expect(
      callbackUriFor("http://localhost:3000", "acme-sso", "proj_01JABCDEFGHJKMNPQRSTVWXYZ0"),
    ).toBe("http://localhost:3000/__nextgen/idp/acme-sso/callback");
    expect(callbackUriFor("http://localhost:3000", "acme-sso")).toBe(
      "http://localhost:3000/__nextgen/idp/acme-sso/callback",
    );
  });

  it("encodes the slug as one segment", () => {
    expect(callbackUriFor("http://localhost:3000", "a/b", "proj_local_01J")).toBe(
      "http://localhost:3000/__nextgen/idp/proj_local_01J/a%2Fb/callback",
    );
  });
});
