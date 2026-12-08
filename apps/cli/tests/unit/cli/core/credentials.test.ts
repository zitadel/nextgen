import { describe, expect, it } from "vitest";

import { projectOfSecret } from "@/cli/core/credentials";

describe("projectOfSecret", () => {
  it.each([
    ["zsk_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e", "proj_01M97AR369CZ7DE2926434HH4H"],
    [
      "zsk_eu1_proj_01M97AR369CZ7DE2926434HH4H.eyJhbGc.a_b.c.d.e",
      "proj_01M97AR369CZ7DE2926434HH4H",
    ],
  ])("reads the project %s names", (secret, project) => {
    expect(projectOfSecret(secret)).toBe(project);
  });

  it.each([
    ["a secret that names no project", "zsk_eu1_eyJhbGc.a_b.c.d.e"],
    ["a secret with nothing after its project", "zsk_proj_1."],
    ["a secret of no known shape", "sk_proj_test_full"],
    ["a project id with a character no id has", "zsk_proj_a/b.x"],
  ])("reads none from %s", (_case, secret) => {
    expect(projectOfSecret(secret)).toBeUndefined();
  });
});
