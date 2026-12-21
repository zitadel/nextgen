import { describe, expect, it } from "vitest";

import { explicitPersonToken, givenPersonToken } from "@/cli/core/credentials";
import { Environment } from "@/lib/environment";
import { ZitadelError } from "@/lib/errors";
import { thrownBy } from "@tests/helpers/thrown-value";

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

describe("explicitPersonToken", () => {
  const SERVER = "https://evil.example";
  const env = { ZITADEL_TOKEN: "zpat_given" };

  it.each([
    ["the default server", undefined],
    ["a server --server names", "--server"],
  ])("gives ZITADEL_TOKEN for %s", (_case, source) => {
    expect(explicitPersonToken(env, SERVER, source)).toBe("zpat_given");
  });

  it("gives nothing when ZITADEL_TOKEN is unset", () => {
    expect(explicitPersonToken({}, SERVER, ".env.development.local")).toBeUndefined();
  });

  it("refuses a token held back from a server only a folder file names, rather than give nothing", () => {
    const refusal = thrownBy(() => {
      return explicitPersonToken(env, SERVER, ".env.development.local");
    });

    expect(refusal).toBeInstanceOf(ZitadelError);
    expect(refusal).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: `ZITADEL_TOKEN is not sent to ${SERVER}, which only .env.development.local names`,
    });
  });
});
