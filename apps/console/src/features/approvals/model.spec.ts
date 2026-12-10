import { describe, expect, it } from "vitest";

import { describeCaller, metadataUrlFor } from "./model";

const caller = {
  user_id: "user_ann",
  client_id: "https://claude.ai/oauth/mcp-oauth-client-metadata",
  act: { sub: "https://claude.ai/oauth/mcp-oauth-client-metadata" },
};

describe("describeCaller", () => {
  it("names the agent and the user", () => {
    expect(
      describeCaller({
        caller,
        asked_by: {
          client_name: "Claude",
          user: {
            user_id: "user_ann",
            identifier: "ann@shop.example",
            identifier_property: "email",
            display: "Ann Lee",
          },
        },
      }),
    ).toEqual(["Claude", "for Ann Lee (ann@shop.example)"]);
  });

  it("takes the identifier alone when the user has no display name", () => {
    expect(
      describeCaller({
        caller,
        asked_by: {
          client_name: "Claude",
          user: { user_id: "user_ann", identifier: "ann@shop.example" },
        },
      }),
    ).toEqual(["Claude", "for ann@shop.example"]);
  });

  it("falls back to the IDs when no name could be read", () => {
    expect(describeCaller({ caller, asked_by: {} })).toEqual([
      "https://claude.ai/oauth/mcp-oauth-client-metadata",
      "for user_ann",
    ]);
  });

  it("names no user for an agent acting as itself", () => {
    expect(
      describeCaller({
        caller: { client_id: "cli_bot" },
        asked_by: { client_name: "Nightly bot" },
      }),
    ).toEqual(["Nightly bot"]);
  });
});

describe("metadataUrlFor", () => {
  it("puts the well-known path between the issuer's origin and path (RFC 8414)", () => {
    expect(metadataUrlFor("https://shop.example/__nextgen/oauth/proj_shop/")).toBe(
      "https://shop.example/.well-known/oauth-authorization-server/__nextgen/oauth/proj_shop",
    );
  });
});
