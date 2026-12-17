import {
  CreateRoleAssignmentBody,
  PublishConnectionBody,
  CreateTeamBody,
  CreateUserBody,
  UpdateProjectBody,
} from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";
import { describe, expect, it } from "vitest";
import { z } from "zod";

import {
  bodyFieldFlags,
  bodyFromFlags,
  describeBody,
  fieldExample,
  flagsAloneMayBeIncomplete,
} from "@/cli/core/crud";
import { named } from "@/lib/names";

type Described = Parameters<typeof describeBody>;

/** Flags as a command reads them, which is what the body is built from. */
const asRead = (flags: Record<string, unknown>): Record<string, unknown> =>
  Object.fromEntries(Object.entries(flags).map(([name, value]) => [named(name), value]));

const byName = (...args: Described) =>
  Object.fromEntries(describeBody(...args).map((field) => [field.name, field]));

/** The flags of a body, typed loosely enough to read their options back. */
const flagsOf = (...args: Described) =>
  bodyFieldFlags(describeBody(...args)) as Record<
    string,
    {
      type?: string;
      allowNo?: boolean;
      helpGroup?: string;
      description?: string;
      options?: string[];
      multiple?: boolean;
    }
  >;

describe("describeBody", () => {
  it("marks required and optional fields from the schema", () => {
    const fields = byName(CreateRoleAssignmentBody);
    expect(fields.role?.required).toBe(true);
    expect(fields.expires_at?.required).toBe(false);
  });

  it("treats a fully optional body as optional", () => {
    expect(byName(UpdateProjectBody).name?.required).toBe(false);
    expect(byName(CreateTeamBody).name?.required).toBe(true);
  });

  it("carries enum options and kebab-cases the flag name", () => {
    const fields = byName(CreateRoleAssignmentBody);
    expect(fields.role?.kind).toBe("enum");
    expect(fields.role?.options).toEqual(["viewer", "editor", "admin"]);
    // A `_` in the wire name becomes a `-` in the flag.
    expect(fields.expires_at?.flag).toBe("expires-at");
  });

  it("summarises a long multi-line description to one sentence", () => {
    const summary = byName(CreateRoleAssignmentBody).expires_at?.summary ?? "";
    expect(summary).toBe("Optional expiry.");
    expect(summary).not.toContain("\n");
  });

  it("exposes an open record as a repeatable field", () => {
    const fields = byName(CreateUserBody);
    expect(fields.schema?.kind).toBe("string");
    expect(fields.attributes?.kind).toBe("record");
  });

  it("walks into a nested object, naming each leaf by its path", () => {
    const fields = byName(CreateRoleAssignmentBody);
    expect(fields["user.identifier"]).toMatchObject({
      path: ["user", "identifier"],
      flag: "user-identifier",
      kind: "string",
      required: false,
    });
    expect(fields["team.name"]?.flag).toBe("team-name");
    // The object itself is no field: its leaves are.
    expect(fields.user).toBeUndefined();
  });

  it("addresses the document under a root rather than the request around it", () => {
    const fields = byName(PublishConnectionBody, { root: "connection" });
    expect(fields.slug?.flag).toBe("slug");
    expect(fields["oidc.client_id"]?.flag).toBe("oidc-client-id");
    expect(fields["connection.slug"]).toBeUndefined();
  });

  it("gives every leaf of a connection a flag of its own", () => {
    const fields = describeBody(PublishConnectionBody, { root: "connection" });
    expect(fields.length).toBe(23);
    expect(fields.every((field) => field.flag !== undefined)).toBe(true);
  });

  it("makes a field required with its optional object, not with every body", () => {
    const fields = byName(PublishConnectionBody, { root: "connection" });
    expect(fields["oidc.issuer"]).toMatchObject({ required: false, requiredWith: ["oidc"] });
    // Optional within the block too, so nothing makes it required.
    expect(fields["oidc.jwks_uri"]?.requiredWith).toBeUndefined();
    expect(fields.slug?.requiredWith).toBeUndefined();
  });

  it("ties a field to the innermost optional object around it", () => {
    // `a.b.c` only has to be there once `b` is; giving `a` alone asks for `a.d`.
    const schema = z.object({
      a: z.object({ b: z.object({ c: z.string() }).optional(), d: z.string() }).optional(),
    });
    const fields = byName(schema);
    expect(fields["a.b.c"]?.requiredWith).toEqual(["a", "b"]);
    expect(fields["a.d"]?.requiredWith).toEqual(["a"]);
  });

  it("reads lists, booleans, integers and defaults from the schema", () => {
    const connection = byName(PublishConnectionBody, { root: "connection" });
    expect(connection["oidc.scopes"]).toMatchObject({ kind: "list", item: "string" });
    expect(connection["oidc.pkce_enabled"]).toMatchObject({
      kind: "boolean",
      default: { value: true },
    });
    expect(byName(UpdateProjectBody)["password_hash.params.cost"]?.kind).toBe("integer");
  });

  it("walks into an object that may also be null", () => {
    // A project's hashing method is an object or `null`, so it has leaves; the
    // string flag the walk used to give it could never make a valid body.
    const fields = byName(UpdateProjectBody);
    expect(fields.password_hash).toBeUndefined();
    expect(fields["password_hash.algorithm"]).toMatchObject({
      flag: "password-hash-algorithm",
      kind: "enum",
    });
  });

  it("leaves a field no single flag can hold to --set", () => {
    const schema = z.object({ items: z.array(z.object({ id: z.string() })) });
    expect(byName(schema).items).toMatchObject({ kind: "json", required: true });
    expect(byName(schema).items?.flag).toBeUndefined();
  });

  it("gives no flag to a field that would collide with one the command owns", () => {
    const fields = byName(z.object({ data: z.string(), name: z.string() }));
    expect(fields.data?.flag).toBeUndefined();
    expect(fields.name?.flag).toBe("name");
  });

  it("gives no flag to either of two fields that would share one", () => {
    const fields = byName(z.object({ a_b: z.string(), a: z.object({ b: z.string() }) }));
    expect(fields.a_b?.flag).toBeUndefined();
    expect(fields["a.b"]?.flag).toBeUndefined();
  });

  it("counts the --no- form of a boolean as taken", () => {
    const fields = byName(z.object({ cache: z.boolean(), no_cache: z.string() }));
    expect(fields.cache?.flag).toBeUndefined();
    expect(fields.no_cache?.flag).toBeUndefined();
  });

  it("keeps out of the flags the caller reserves", () => {
    expect(byName(z.object({ extra: z.string() }), { reserved: ["extra"] }).extra?.flag).toBe(
      undefined,
    );
  });

  it("no longer reserves `environment`, which no generated command owns", () => {
    // The reserved set exists to keep a body field from shadowing a flag the
    // command itself declares. No resource command declares `--environment`
    // any more, so a resource whose body carries that field gets its flag.
    const schema = z.object({ environment: z.string() });
    expect(byName(schema).environment?.flag).toBe("environment");
    expect(Object.keys(bodyFieldFlags(describeBody(schema)))).toContain("environment");
  });

  it("returns nothing for a schema it cannot introspect", () => {
    expect(describeBody(z.string())).toEqual([]);
    expect(describeBody({ safeParse: () => ({ success: true, data: {} }) })).toEqual([]);
  });
});

describe("bodyFieldFlags", () => {
  it("groups required and optional fields and keeps enum options", () => {
    const flags = flagsOf(CreateRoleAssignmentBody);
    expect(flags.role?.helpGroup).toBe("REQUIRED FIELD");
    expect(flags.role?.options).toEqual(["viewer", "editor", "admin"]);
    expect(flags.role?.description).toMatch(/^\(required\) /);
    expect(flags["expires-at"]?.helpGroup).toBe("OPTIONAL FIELD");
    expect(flags["expires-at"]?.description).not.toMatch(/^\(required\)/);
  });

  it("makes a record field repeatable", () => {
    const flags = flagsOf(CreateUserBody);
    expect(flags.attributes?.multiple).toBe(true);
    expect(flags.attributes?.description).toContain("key=value");
  });

  it("groups nested flags by their object and says what makes them required", () => {
    const flags = flagsOf(PublishConnectionBody, { root: "connection" });
    expect(flags["oidc-issuer"]?.helpGroup).toBe("OIDC FIELD");
    expect(flags["oidc-issuer"]?.description).toMatch(/^\(required with oidc\.\*\) /);
    expect(flags["provisioning-creation"]?.helpGroup).toBe("PROVISIONING FIELD");
  });

  it("lets a boolean be turned off, and a list take one value per use", () => {
    const flags = flagsOf(PublishConnectionBody, { root: "connection" });
    expect(flags["oidc-pkce-enabled"]).toMatchObject({ type: "boolean", allowNo: true });
    expect(flags["oidc-scopes"]).toMatchObject({ multiple: true });
  });

  it("leaves a field without a flag out", () => {
    const flags = flagsOf(z.object({ data: z.string(), name: z.string() }));
    expect(Object.keys(flags)).toEqual(["name"]);
  });

  it("reads a number flag in decimal notation, as --set does", async () => {
    const flag = bodyFieldFlags(describeBody(z.object({ ratio: z.number() }))).ratio as unknown as {
      parse: (input: string) => Promise<number>;
    };
    await expect(flag.parse("1.5")).resolves.toBe(1.5);
    await expect(flag.parse("-2")).resolves.toBe(-2);
    for (const input of ["0x10", "1e3", " 12 ", ""]) {
      await expect(flag.parse(input)).rejects.toThrowError(
        `Expected a number but received: ${input}`,
      );
    }
  });
});

describe("bodyFromFlags", () => {
  const roleAssignmentFields = describeBody(CreateRoleAssignmentBody);
  const userFields = describeBody(CreateUserBody);

  const read = async (fields: ReturnType<typeof describeBody>, flags: Record<string, unknown>) => {
    const defined = bodyFieldFlags(fields) as Record<
      string,
      { parse: (input: string, context: unknown, flag: unknown) => Promise<unknown> }
    >;
    const parsed: Record<string, unknown> = { ...flags };
    for (const field of fields) {
      const entries = field.flag === undefined ? undefined : flags[field.flag];
      if (field.kind === "record" && field.flag !== undefined && Array.isArray(entries)) {
        const flag = defined[field.flag];
        parsed[field.flag] = await Promise.all(
          entries.map((entry) => flag?.parse(String(entry), {}, flag)),
        );
      }
    }
    return bodyFromFlags(fields, asRead(parsed));
  };

  it("collects scalar and enum flags under their wire names", () => {
    expect(
      bodyFromFlags(
        roleAssignmentFields,
        asRead({
          role: "viewer",
          "expires-at": "2030-01-01T00:00:00Z",
        }),
      ),
    ).toEqual({ role: "viewer", expires_at: "2030-01-01T00:00:00Z" });
  });

  it("nests a nested field's value at its path", () => {
    expect(
      bodyFromFlags(
        describeBody(PublishConnectionBody, { root: "connection" }),
        asRead({
          slug: "acme",
          "oidc-issuer": "https://sso.acme.example",
          "oidc-scopes": ["openid", "email"],
          "oidc-pkce-enabled": false,
        }),
      ),
    ).toEqual({
      slug: "acme",
      oidc: {
        issuer: "https://sso.acme.example",
        scopes: ["openid", "email"],
        pkce_enabled: false,
      },
    });
  });

  it("builds an object from repeated key=value entries", async () => {
    expect(
      await read(userFields, {
        schema: "sch_1",
        attributes: ["email=ada@example.com", "givenName=Ada"],
      }),
    ).toEqual({ schema: "sch_1", attributes: { email: "ada@example.com", givenName: "Ada" } });
  });

  it("parses a `key:=value` entry as JSON so numbers and booleans keep their type", async () => {
    expect(
      await read(userFields, {
        attributes: [
          "email=ada@example.com",
          "age:=30",
          "optIn:=true",
          "nickname:=null",
          'tags:=["a","b"]',
          'profile:={"tier":2}',
        ],
      }),
    ).toEqual({
      attributes: {
        email: "ada@example.com",
        age: 30,
        optIn: true,
        nickname: null,
        tags: ["a", "b"],
        profile: { tier: 2 },
      },
    });
  });

  it("keeps a numeric-looking string a string with `=` where the values are untyped", async () => {
    expect(await read(userFields, { attributes: ["postcode=02139", "phone=+1555"] })).toEqual({
      attributes: { postcode: "02139", phone: "+1555" },
    });
  });

  it("reads `=` as the type a record declares for its values", async () => {
    const fields = describeBody(z.object({ limits: z.record(z.string(), z.number()) }));
    expect(await read(fields, { limits: ["requests=10"] })).toEqual({
      limits: { requests: 10 },
    });
    await expect(read(fields, { limits: ["requests=ten"] })).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: '--limits requests expects a number, got "ten"',
    });
  });

  it("keeps a string where a record's values may be a string or something else", async () => {
    // `verified_claims` takes a claim name or `true`; `email=true` names a
    // claim called "true", and `email:=true` is the boolean.
    const fields = describeBody(PublishConnectionBody, { root: "connection" });
    expect(await read(fields, { "verified-claims": ["email=true", "phone:=true"] })).toEqual({
      verified_claims: { email: "true", phone: true },
    });
  });

  it("explains a malformed JSON value and offers the string form", async () => {
    await expect(read(userFields, { attributes: ["age:=thirty"] })).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: '--attributes age:= expects JSON, got "thirty"',
      hint: expect.stringContaining("age=thirty"),
    });
  });

  it("keeps `=` inside a value", async () => {
    expect(await read(userFields, { attributes: ["note=a=b"] })).toEqual({
      attributes: { note: "a=b" },
    });
  });

  it.each(["__proto__=x", '__proto__:={"polluted":true}'])(
    "refuses the record key in %s, which the schema check would drop",
    async (entry) => {
      await expect(read(userFields, { attributes: [entry] })).rejects.toMatchObject({
        code: "E_VALIDATION",
        message: "--attributes __proto__ names __proto__, which no body can carry",
      });
      expect(({} as Record<string, unknown>).polluted).toBeUndefined();
    },
  );

  it("rejects a malformed pair with an actionable error", async () => {
    await expect(read(userFields, { attributes: ["nonsense"] })).rejects.toMatchObject({
      code: "E_VALIDATION",
      hint: expect.stringContaining("--attributes key=value"),
    });
  });

  it("returns undefined when no field flag was given", () => {
    expect(bodyFromFlags(roleAssignmentFields, { json: true })).toBeUndefined();
  });
});

describe("flagsAloneMayBeIncomplete", () => {
  it("reports a body with a nested object, whose rules the required fields cannot carry", () => {
    // A role assignment names exactly one of `user` and `team`, so
    // `--role viewer` alone is no complete role assignment.
    expect(flagsAloneMayBeIncomplete(describeBody(CreateRoleAssignmentBody))).toBe(true);
  });

  it("reports a body with a field no flag can carry", () => {
    const schema = z.object({ items: z.array(z.object({ id: z.string() })) });
    expect(flagsAloneMayBeIncomplete(describeBody(schema))).toBe(true);
  });

  it("reports nothing for a flat body every field of which is a flag", () => {
    expect(flagsAloneMayBeIncomplete(describeBody(CreateTeamBody))).toBe(false);
    expect(flagsAloneMayBeIncomplete(describeBody(CreateUserBody))).toBe(false);
  });
});

describe("fieldExample", () => {
  it("uses the required fields and their first allowed value", () => {
    expect(fieldExample(describeBody(CreateRoleAssignmentBody))).toBe("--role viewer");
  });

  it("is absent when nothing is required", () => {
    expect(fieldExample(describeBody(UpdateProjectBody))).toBeUndefined();
  });

  it("is absent when a required field has no flag", () => {
    const schema = z.object({ items: z.array(z.object({ id: z.string() })) });
    expect(fieldExample(describeBody(schema))).toBeUndefined();
  });
});
