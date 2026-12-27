import { readFileSync } from "node:fs";
import { ZitadelRole } from "../../src/identifier/identifier.ts";
import {
  arg,
  coaz,
  create,
  parsePolicy,
  roles,
  scopes,
  type ZitadelPolicy,
} from "../../src/policy/policy.ts";

describe("RuleWritesTheVisibility", () => {
  it("writes the wire form", async () => {
    expect(create({ roles: [ZitadelRole.from("admin")], team: { argument: "team_id" } })).toEqual({
      "com.zitadel/access": { roles: ["admin"], team: { argument: "team_id" } },
    });
  });
});

describe("ParseRule", () => {
  it.each([
    { public: true, scopes: ["a"] },
    { visibleToEveryone: "yes" },
    { public: true, visibleToEveryone: true },
    { public: "false" },
    { other: 1 },
    { scopes: [""] },
    { callers: [] },
    { callers: ["robot"] },
    { login: { maxAgeSeconds: 0 } },
    { team: { name: "x" } },
    "text",
  ])("refuses the malformed rule %j", async (value) => {
    expect(() => parsePolicy(value)).toThrow("config_invalid (access)");
  });
});

describe("RuleWritesTheProof", () => {
  it("writes and reads it", () => {
    const written = create({ proof: "dpop" });
    expect(written).toEqual({ "com.zitadel/access": { proof: "dpop" } });
    expect(parsePolicy(written["com.zitadel/access"])).toEqual({ proof: "dpop" });
  });

  it.each([["mtls"], [""], ["DPoP"], [true], [null]])("refuses the proof %j", (proof) => {
    expect(() => parsePolicy({ proof })).toThrow("config_invalid (access)");
  });

  it("refuses a public rule with a proof", () => {
    expect(() => parsePolicy({ public: true, proof: "dpop" })).toThrow("config_invalid (access)");
  });
});

type VectorCase = {
  readonly name: string;
  readonly helper?: Readonly<Record<string, readonly unknown[]>> | undefined;
  readonly create?: Readonly<Record<string, unknown>> | undefined;
  readonly meta: unknown;
};

const vectors = JSON.parse(
  readFileSync(new URL("../../../auth-testdata/vectors/policy.json", import.meta.url), "utf8"),
) as { readonly cases: readonly VectorCase[] };

// The vectors write an argument as {"arg": name}, which is what arg(name) returns.
const plain = (value: unknown): unknown => {
  if (Array.isArray(value)) {
    return value.map(plain);
  }
  if (typeof value !== "object" || value === null) {
    return value;
  }
  if ("arg" in value) {
    return arg(String((value as { readonly arg: unknown }).arg));
  }
  return Object.fromEntries(Object.entries(value).map(([key, one]) => [key, plain(one)]));
};

const helpers: Readonly<Record<string, (...args: unknown[]) => unknown>> = {
  roles: (...args) => roles(...(args as string[])),
  scopes: (...args) => scopes(...(args as string[])),
  coaz: (action, type, id) => coaz(action as string, type as string, id as string),
};

// The vectors name an action by its name only; create takes it as an object.
const toPolicy = (fields: unknown): Partial<ZitadelPolicy> => {
  const value = (fields ?? {}) as Record<string, unknown>;
  if (!Array.isArray(value.coaz)) {
    return value as Partial<ZitadelPolicy>;
  }
  const coaz = value.coaz.map((one: { readonly action: unknown }) => ({
    ...one,
    action: typeof one.action === "string" ? { name: one.action } : one.action,
  }));
  return { ...value, coaz } as unknown as Partial<ZitadelPolicy>;
};

// The same fields, written as create takes them.
const fieldsOf: Readonly<Record<string, (args: unknown[]) => Partial<ZitadelPolicy>>> = {
  roles: (args) => ({ roles: args as string[] }),
  scopes: (args) => ({ scopes: args as string[] }),
  coaz: ([action, type, id]) => ({
    coaz: [
      { action: { name: action as string }, resource: { type: type as string, id: id as string } },
    ],
  }),
};

describe("PolicyVectors", () => {
  it.each(vectors.cases)("$name", (vector) => {
    if (vector.helper === undefined) {
      expect(create(toPolicy(plain(vector.create)))).toEqual(vector.meta);
      return;
    }
    const [name, args] = Object.entries(vector.helper)[0] ?? [];
    const values = plain(args) as unknown[];
    expect(helpers[name ?? ""]?.(...values)).toEqual(vector.meta);
    expect(create(fieldsOf[name ?? ""]?.(values) ?? {})).toEqual(vector.meta);
  });
});
