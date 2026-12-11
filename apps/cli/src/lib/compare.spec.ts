import { policy, schema } from "../../tests/support.ts";
import { compare, inSync } from "./compare.ts";
import type { Resource } from "./resources.ts";

const password = (min: number): Resource => ({
  kind: "policy",
  handle: "password",
  document: policy("password", { min_length: min }),
});

describe("compare", () => {
  it("finds nothing to change between equal documents, whatever their key order", () => {
    const file: Resource = {
      kind: "policy",
      handle: "password",
      document: { policy: "password", config: { a: 1, b: 2 } },
    };
    const live: Resource = {
      kind: "policy",
      handle: "password",
      document: { config: { b: 2, a: 1 }, policy: "password" },
    };

    const differences = compare([file], [live]);

    expect(differences).toEqual([{ kind: "policy", handle: "password", change: "same" }]);
    expect(inSync(differences)).toBe(true);
  });

  it("names the paths that differ", () => {
    expect(compare([password(20)], [password(12)])).toEqual([
      { kind: "policy", handle: "password", change: "change", paths: ["config.min_length"] },
    ]);
  });

  it("adds what only the files hold and removes what only the project holds", () => {
    const differences = compare(
      [{ kind: "schema", handle: "human-user", document: schema("human-user") }],
      [password(12)],
    );

    expect(differences).toEqual([
      { kind: "policy", handle: "password", change: "remove" },
      { kind: "schema", handle: "human-user", change: "add" },
    ]);
    expect(inSync(differences)).toBe(false);
  });

  it("does not take the `$id` the server gives a schema for a change", () => {
    const file: Resource = { kind: "schema", handle: "human-user", document: schema("human-user") };
    const live: Resource = { ...file, document: { $id: "sch_1", ...file.document } };

    expect(compare([file], [live])[0]?.change).toBe("same");
  });

  it("cannot compare a kind the server does not hand back, and never removes it", () => {
    const email: Resource = { kind: "email", handle: "default", document: { provider: "smtp" } };

    expect(compare([email], [], ["email"])).toEqual([
      { kind: "email", handle: "default", change: "unknown" },
    ]);
    expect(inSync(compare([email], [], ["email"]))).toBe(true);
    expect(compare([], [email], ["email"])).toEqual([]);
  });
});
