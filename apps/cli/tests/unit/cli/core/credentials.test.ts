import { describe, expect } from "vitest";

import { givenPersonToken, personTokenAt } from "@/cli/core/credentials";
import { Environment } from "@/lib/environment";
import { ZitadelError } from "@/lib/errors";
import type { StoredSignIn } from "@/lib/sign-in";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";
import { it } from "@tests/fixtures";
import { aSignIn } from "@tests/helpers/sign-in";
import { rejectionOf } from "@tests/helpers/thrown-value";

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

describe("personTokenAt", () => {
  const SERVER = "https://evil.example";
  const GIVEN = "zpat_given";
  const FOLDER_FILE = ".env.development.local";
  const SIGNAL = new AbortController().signal;
  const LOCAL = "http://localhost:9941";
  const LOCAL_IPV4 = "http://127.0.0.1:9941";

  it.for([
    ["the default server", undefined],
    ["a server --server names", "--server"],
  ] as const)("gives ZITADEL_TOKEN for %s", async ([, source], { dir }) => {
    const found = await personTokenAt(SERVER, source, {
      env: { XDG_CONFIG_HOME: dir, ZITADEL_TOKEN: GIVEN },
      signal: SIGNAL,
    });

    expect(found).toEqual({ token: GIVEN, via: "ZITADEL_TOKEN" });
  });

  it("gives the sign-in zitadel login kept when ZITADEL_TOKEN is unset", async ({ dir }) => {
    await aSignInKeptAt(dir, SERVER);

    const found = await personTokenAt(SERVER, "--server", {
      env: { XDG_CONFIG_HOME: dir },
      signal: SIGNAL,
    });

    expect(found).toEqual({ token: "person_1", via: "sign-in" });
  });

  it("gives the sign-in kept where the request goes, a local server named by another spelling", async ({
    dir,
  }) => {
    await aSignInKeptAt(dir, LOCAL_IPV4);

    const found = await personTokenAt(LOCAL, "--server", {
      env: { XDG_CONFIG_HOME: dir },
      signal: SIGNAL,
      address: LOCAL_IPV4,
    });

    expect(found).toEqual({ token: "person_1", via: "sign-in" });
  });

  it("gives no sign-in kept for another spelling when the request goes where it was named", async ({
    dir,
  }) => {
    await aSignInKeptAt(dir, LOCAL_IPV4);

    const found = await personTokenAt(LOCAL, "--server", {
      env: { XDG_CONFIG_HOME: dir },
      signal: SIGNAL,
      address: LOCAL,
    });

    expect(found).toBeUndefined();
  });

  it("gives the sign-in kept under the spelling the server was named by, when none is kept where the request goes", async ({
    dir,
  }) => {
    await aSignInKeptAt(dir, LOCAL);

    const found = await personTokenAt(LOCAL, "--server", {
      env: { XDG_CONFIG_HOME: dir },
      signal: SIGNAL,
      address: LOCAL_IPV4,
    });

    expect(found).toEqual({ token: "person_1", via: "sign-in" });
  });

  it("prefers the sign-in kept where the request goes to the one kept under the named spelling", async ({
    dir,
  }) => {
    await aSignInKeptAt(dir, LOCAL, { access_token: "person_named" });
    await aSignInKeptAt(dir, LOCAL_IPV4, { access_token: "person_address" });

    const found = await personTokenAt(LOCAL, "--server", {
      env: { XDG_CONFIG_HOME: dir },
      signal: SIGNAL,
      address: LOCAL_IPV4,
    });

    expect(found).toEqual({ token: "person_address", via: "sign-in" });
  });

  it("gives the stored token of an expired sign-in on a dry run, without refreshing it", async ({
    dir,
  }) => {
    await aSignInKeptAt(dir, SERVER, {
      access_token: "person_stale",
      access_token_expires_at: "2020-01-01T00:00:00.000Z",
    });

    const found = await personTokenAt(SERVER, "--server", {
      env: { XDG_CONFIG_HOME: dir },
      signal: SIGNAL,
      dryRun: true,
    });

    expect(found).toEqual({ token: "person_stale", via: "sign-in" });
  });

  it("gives nothing when ZITADEL_TOKEN is unset and nobody signed in", async ({ dir }) => {
    const found = await personTokenAt(SERVER, FOLDER_FILE, {
      env: { XDG_CONFIG_HOME: dir },
      signal: SIGNAL,
    });

    expect(found).toBeUndefined();
  });

  it("refuses a token held back from a server only a folder file names, rather than give nothing", async ({
    dir,
  }) => {
    const refusal = await rejectionOf(() => {
      return personTokenAt(SERVER, FOLDER_FILE, {
        env: { XDG_CONFIG_HOME: dir, ZITADEL_TOKEN: GIVEN },
        signal: SIGNAL,
      });
    });

    expect(refusal).toBeInstanceOf(ZitadelError);
    expect(refusal).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: `ZITADEL_TOKEN is not sent to ${SERVER}, which only ${FOLDER_FILE} names`,
    });
  });
});

/**
 * Keeps a sign-in for `server` under `configHome`, as `zitadel login` would.
 *
 * @param configHome - The directory a run is given as `XDG_CONFIG_HOME`.
 * @param server - The server signed in to.
 * @param overrides - The fields of the sign-in the test is about.
 * @returns Once it is written.
 */
async function aSignInKeptAt(
  configHome: string,
  server: string,
  overrides: Partial<StoredSignIn> = {},
): Promise<void> {
  const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome }) ?? configHome;
  await new SignInStore(signInsPath(configDir)).write(server, aSignIn(overrides));
}
