import { describe, expect, it } from "vitest";

import { givenPersonToken, projectOfSecret } from "@/cli/core/credentials";
import { Environment } from "@/lib/environment";

describe("projectOfSecret", () => {
  it.each([
    ["zsk_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e", "proj_01M97AR369CZ7DE2926434HH4H"],
  ])("reads the project %s names", (secret, project) => {
    expect(projectOfSecret(secret)).toBe(project);
  });

  it.each([
    ["a secret that names no project", "zsk_eu1_eyJhbGc.a_b.c.d.e"],
    ["a secret that names a cell", "zsk_eu1_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e"],
    ["a secret with nothing after its project", "zsk_proj_1."],
    ["a secret of no known shape", "sk_proj_test_full"],
    ["a project id with a character no id has", "zsk_proj_a/b.x"],
  ])("reads none from %s", (_case, secret) => {
    expect(projectOfSecret(secret)).toBeUndefined();
  });
});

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
