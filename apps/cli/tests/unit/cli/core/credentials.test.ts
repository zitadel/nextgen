import { describe, expect, it } from "vitest";

import { givenPersonToken, personTokenAt } from "@/cli/core/credentials";
import { Environment } from "@/lib/environment";
import { ZitadelError } from "@/lib/errors";
import { mkdtemp } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { aSignIn } from "@tests/helpers/sign-in";
import { telemetryConfigDir } from "@/lib/telemetry/identity";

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
  /** A config directory nobody signed in from. */
  const NO_CONFIG = { XDG_CONFIG_HOME: join(tmpdir(), "person-token-none", String(process.pid)) };

  /**
   * The person's token for a run with `env`.
   *
   * @param env - The process environment.
   * @param source - Where the server came from.
   * @returns What {@link personTokenAt} answers.
   */
  function tokenFor(env: NodeJS.ProcessEnv, source: string | undefined) {
    return personTokenAt(SERVER, source, { env, signal: new AbortController().signal });
  }

  it.each([
    ["the default server", undefined],
    ["a server --server names", "--server"],
  ])("gives ZITADEL_TOKEN for %s", async (_case, source) => {
    await expect(tokenFor({ ...NO_CONFIG, ZITADEL_TOKEN: "zpat_given" }, source)).resolves.toEqual({
      token: "zpat_given",
      via: "ZITADEL_TOKEN",
    });
  });

  it("gives the sign-in zitadel login kept when ZITADEL_TOKEN is unset", async () => {
    const configHome = await mkdtemp(join(tmpdir(), "person-token-"));
    const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome }) ?? configHome;
    await new SignInStore(signInsPath(configDir)).write(SERVER, aSignIn());

    await expect(tokenFor({ XDG_CONFIG_HOME: configHome }, "--server")).resolves.toEqual({
      token: "person_1",
      via: "sign-in",
    });
  });

  it("gives the sign-in kept where the request goes, a local server named by another spelling", async () => {
    const configHome = await mkdtemp(join(tmpdir(), "person-token-"));
    const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome }) ?? configHome;
    await new SignInStore(signInsPath(configDir)).write("http://127.0.0.1:9941", aSignIn());

    const found = await personTokenAt("http://localhost:9941", "--server", {
      env: { XDG_CONFIG_HOME: configHome },
      signal: new AbortController().signal,
      address: "http://127.0.0.1:9941",
    });

    expect(found).toEqual({ token: "person_1", via: "sign-in" });
  });

  it("gives no sign-in kept for another spelling when the request goes where it was named", async () => {
    const configHome = await mkdtemp(join(tmpdir(), "person-token-"));
    const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome }) ?? configHome;
    await new SignInStore(signInsPath(configDir)).write("http://127.0.0.1:9941", aSignIn());

    const found = await personTokenAt("http://localhost:9941", "--server", {
      env: { XDG_CONFIG_HOME: configHome },
      signal: new AbortController().signal,
      address: "http://localhost:9941",
    });

    expect(found).toBeUndefined();
  });

  it("gives the sign-in kept under the spelling the server was named by, when none is kept where the request goes", async () => {
    const configHome = await mkdtemp(join(tmpdir(), "person-token-"));
    const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome }) ?? configHome;
    await new SignInStore(signInsPath(configDir)).write("http://localhost:9941", aSignIn());

    const found = await personTokenAt("http://localhost:9941", "--server", {
      env: { XDG_CONFIG_HOME: configHome },
      signal: new AbortController().signal,
      address: "http://127.0.0.1:9941",
    });

    expect(found).toEqual({ token: "person_1", via: "sign-in" });
  });

  it("prefers the sign-in kept where the request goes to the one kept under the named spelling", async () => {
    const configHome = await mkdtemp(join(tmpdir(), "person-token-"));
    const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome }) ?? configHome;
    const store = new SignInStore(signInsPath(configDir));
    await store.write("http://localhost:9941", aSignIn({ access_token: "person_named" }));
    await store.write("http://127.0.0.1:9941", aSignIn({ access_token: "person_address" }));

    const found = await personTokenAt("http://localhost:9941", "--server", {
      env: { XDG_CONFIG_HOME: configHome },
      signal: new AbortController().signal,
      address: "http://127.0.0.1:9941",
    });

    expect(found).toEqual({ token: "person_address", via: "sign-in" });
  });

  it("gives nothing when ZITADEL_TOKEN is unset and nobody signed in", async () => {
    await expect(tokenFor(NO_CONFIG, ".env.development.local")).resolves.toBeUndefined();
  });

  it("refuses a token held back from a server only a folder file names, rather than give nothing", async () => {
    const refusal = await tokenFor(
      { ...NO_CONFIG, ZITADEL_TOKEN: "zpat_given" },
      ".env.development.local",
    ).catch((error: unknown) => {
      return error;
    });

    expect(refusal).toBeInstanceOf(ZitadelError);
    expect(refusal).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: `ZITADEL_TOKEN is not sent to ${SERVER}, which only .env.development.local names`,
    });
  });
});
