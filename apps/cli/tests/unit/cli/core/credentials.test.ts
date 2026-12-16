import { describe, expect, it } from "vitest";

import { givenPersonToken } from "@/cli/core/credentials";
import { Environment } from "@/lib/environment";

describe("givenPersonToken", () => {
  const env = { ZITADEL_TOKEN: " zpat_given " };

  it.each([
    ["the default server", undefined],
    ["a server --server names", "--server"],
    ["a server the process environment names", "process environment"],
    ["the server of the project zitadel project use chose", Environment.CHOSEN_PROJECT],
  ])("sends ZITADEL_TOKEN to %s", (_case, source) => {
    expect(givenPersonToken(env, source)).toEqual({ token: "zpat_given", withheld: false });
  });

  it.each([[".env.development.local"], ["--env-file staging.env"]])(
    "holds ZITADEL_TOKEN back from a server only %s names",
    (source) => {
      expect(givenPersonToken(env, source)).toEqual({ token: undefined, withheld: true });
    },
  );

  it("gives nothing when ZITADEL_TOKEN is unset or blank", () => {
    expect(givenPersonToken({}, "--server")).toEqual({ token: undefined, withheld: false });
    expect(givenPersonToken({ ZITADEL_TOKEN: "  " }, ".env")).toEqual({
      token: undefined,
      withheld: false,
    });
  });
});
