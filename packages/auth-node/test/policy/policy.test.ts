import { ZitadelRole } from "../../src/identifier/identifier.ts";
import { create, parsePolicy, roles, scopes, type ZitadelPolicy } from "../../src/policy/policy.ts";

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

const vectors = {
  description:
    "What the policy helpers put in _meta. Each helper case must equal create with the same fields.",
  cases: [
    {
      name: "roles",
      helper: {
        roles: ["admin"],
      },
      meta: {
        "com.zitadel/access": {
          roles: ["admin"],
        },
      },
    },
    {
      name: "scopes",
      helper: {
        scopes: ["todos:read", "todos:write"],
      },
      meta: {
        "com.zitadel/access": {
          scopes: ["todos:read", "todos:write"],
        },
      },
    },
    {
      name: "create public",
      create: {
        public: true,
      },
      meta: {
        "com.zitadel/access": {
          public: true,
        },
      },
    },
    {
      name: "create with callers and visibility",
      create: {
        scopes: ["a"],
        callers: ["user"],
        visibleToEveryone: true,
      },
      meta: {
        "com.zitadel/access": {
          scopes: ["a"],
          callers: ["user"],
          visibleToEveryone: true,
        },
      },
    },
    {
      name: "create with nothing",
      create: {},
      meta: {},
    },
  ],
} as { readonly cases: readonly VectorCase[] };

const helpers: Readonly<Record<string, (...args: string[]) => unknown>> = {
  roles,
  scopes,
};

const fieldsOf: Readonly<Record<string, (args: string[]) => Partial<ZitadelPolicy>>> = {
  roles: (args) => ({ roles: args }),
  scopes: (args) => ({ scopes: args }),
};

describe("PolicyVectors", () => {
  it.each(vectors.cases)("$name", (vector) => {
    if (vector.helper === undefined) {
      expect(create((vector.create ?? {}) as Partial<ZitadelPolicy>)).toEqual(vector.meta);
      return;
    }
    const [name, args] = Object.entries(vector.helper)[0] ?? [];
    const values = (args ?? []) as string[];
    expect(helpers[name ?? ""]?.(...values)).toEqual(vector.meta);
    expect(create(fieldsOf[name ?? ""]?.(values) ?? {})).toEqual(vector.meta);
  });
});
