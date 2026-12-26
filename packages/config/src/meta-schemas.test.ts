import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import Ajv2020 from "ajv/dist/2020";
import { describe, expect, it } from "vitest";

import { BRANDING_DESIGNS, getDefaultBrandingConfig, SETUP_USE_CASES } from "./defaults.js";
import {
  BRANDING_FILE_SCHEMA_REF,
  META_SCHEMA_DIR,
  metaSchemaFiles,
  POLICY_FILE_SCHEMA_REF,
  POLICY_TEST_FILE_SCHEMA_REF,
  PROJECT_FILE_SCHEMA_REF,
  schemaFileIssues,
} from "./meta-schemas.js";

const packageRoot = join(dirname(fileURLToPath(import.meta.url)), "..");

/** Every `$ref` string value anywhere in a schema document. */
function collectRefs(node: unknown, refs: string[] = []): string[] {
  if (Array.isArray(node)) {
    for (const item of node) collectRefs(item, refs);
  } else if (typeof node === "object" && node !== null) {
    for (const [key, value] of Object.entries(node)) {
      if (key === "$ref" && typeof value === "string") refs.push(value);
      else collectRefs(value, refs);
    }
  }
  return refs;
}

describe("meta-schemas", () => {
  it("exposes the dialect files", () => {
    expect(metaSchemaFiles().map((f) => f.name)).toEqual([
      "user-schema.json",
      "user-property.json",
      "property-name.json",
      "auth-methods.json",
      "auth-method.json",
      "sso-auth-method.json",
      "connection.json",
      "branding.json",
      "application.json",
      "oauth-settings.json",
      "policy.json",
      "policy-test.json",
      "project.json",
    ]);
  });

  // Offline contract: every relative $ref inside a materialized file must
  // point at another materialized file, or editors/agents can't resolve the
  // dialect without network access.
  it("relative $refs resolve within the materialized set", () => {
    const names = new Set(metaSchemaFiles().map((f) => f.name));
    for (const file of metaSchemaFiles()) {
      for (const ref of collectRefs(file.body)) {
        if (ref.startsWith("#") || /^https?:\/\//.test(ref)) continue;
        expect(names, `${file.name} references ${ref}, which is not materialized`).toContain(
          ref.split("#")[0],
        );
      }
    }
  });

  it("the zitadel.json $schema ref resolves from the project root into the meta dir", () => {
    expect(join(PROJECT_FILE_SCHEMA_REF)).toBe(join(META_SCHEMA_DIR, "project.json"));
  });

  it("the zitadel.json schema enumerates every use case", () => {
    const project = metaSchemaFiles().find((f) => f.name === "project.json")?.body as {
      properties: Record<string, { enum?: unknown[] }>;
    };
    expect(project.properties.useCase?.enum).toEqual([...SETUP_USE_CASES]);
  });

  // The branding dialect shares one definition between the light and dark
  // sides and one between the twelve colours, so a broken `$ref` would not
  // fail loudly — it would quietly stop constraining anything.
  it("validates a branding descriptor through its shared definitions", () => {
    const ajv = new Ajv2020({ strict: false });
    const brandingSchema = metaSchemaFiles().find((f) => f.name === "branding.json");
    const check = ajv.compile(brandingSchema?.body as object);

    const descriptor = {
      layout: "centered",
      logo_url: "https://cdn.example.com/logo.svg",
      theme: {
        mode: "auto",
        light: {
          logo_url: "https://cdn.example.com/on-light.svg",
          palette: { primary: "#4F46E5", link: "rebeccapurple" },
        },
        dark: {
          logo_url: "https://cdn.example.com/on-dark.svg",
          palette: { primary: "color-mix(in oklab, #A5B4FC 40%, white)" },
        },
      },
      typography: { font_family: "Inter, ui-sans-serif, sans-serif", scale: 1 },
      shape: { radius: 10, density: "regular", logo_scale: 1.5 },
    };
    expect(check(descriptor), JSON.stringify(check.errors)).toBe(true);

    // Both sides have to be constrained, not just whichever one the schema
    // happened to spell out before the definitions were shared.
    for (const side of ["light", "dark"] as const) {
      const hostile = {
        theme: { [side]: { palette: { primary: "red; } :host { display: none" } } },
      };
      expect(check(hostile), `${side} accepted an injection`).toBe(false);
    }
  });

  // A policy file is the publish body plus `$schema`: the policy name picks the
  // branch, the branch's config is closed, and nothing else may sit beside
  // them, so a typo fails in the editor as it fails `plan`.
  it("validates a policy file and refuses what the API refuses", () => {
    expect(join(".zitadel/policies", POLICY_FILE_SCHEMA_REF)).toBe(
      join(META_SCHEMA_DIR, "policy.json"),
    );
    const ajv = new Ajv2020({ strict: false });
    const policySchema = metaSchemaFiles().find((f) => f.name === "policy.json");
    const check = ajv.compile(policySchema?.body as object);

    const file = {
      $schema: POLICY_FILE_SCHEMA_REF,
      policy: "password",
      config: { min_length: 15 },
    };
    expect(check(file), JSON.stringify(check.errors)).toBe(true);
    expect(check({ ...file, config: {} }), "{} switches every rule off").toBe(true);

    for (const [name, bad] of Object.entries({
      "unknown policy": { ...file, policy: "auth_check" },
      "unknown setting": { ...file, config: { min_lenght: 15 } },
      "out of bounds": { ...file, config: { min_length: 65 } },
      "unknown top-level key": { ...file, kind: "policy" },
      "missing config": { policy: "password" },
    })) {
      expect(check(bad), name).toBe(false);
    }
  });

  // A policy test file has its policy name and lists cases in the evaluate
  // body's terms; a typo in a case fails in the editor as it fails the CLI.
  it("validates a policy test file", () => {
    expect(join(".zitadel/policies", POLICY_TEST_FILE_SCHEMA_REF)).toBe(
      join(META_SCHEMA_DIR, "policy-test.json"),
    );
    const ajv = new Ajv2020({ strict: false });
    const testSchema = metaSchemaFiles().find((f) => f.name === "policy-test.json");
    const check = ajv.compile(testSchema?.body as object);

    const testCase = {
      name: "too short",
      input: { password: "short1" },
      expect: { allowed: false, violations: ["min_length"] },
    };
    const file = {
      $schema: POLICY_TEST_FILE_SCHEMA_REF,
      policy: "password",
      cases: [testCase, { ...testCase, facts: { self_service: false, history_matches: [true] } }],
    };
    expect(check(file), JSON.stringify(check.errors)).toBe(true);

    for (const [name, bad] of Object.entries({
      "unknown policy": { ...file, policy: "auth_check" },
      "no cases": { ...file, cases: [] },
      "unknown input": { ...file, cases: [{ ...testCase, input: { passwd: "x" } }] },
      "unknown fact": { ...file, cases: [{ ...testCase, facts: { admin: true } }] },
      "no expectation": { ...file, cases: [{ name: "x", input: { password: "x" } }] },
      "unknown top-level key": { ...file, config: {} },
      "allowed with violations": {
        ...file,
        cases: [{ ...testCase, expect: { allowed: true, violations: ["min_length"] } }],
      },
      "allowed with a code": {
        ...file,
        cases: [{ ...testCase, expect: { allowed: true, code: "user.password_empty" } }],
      },
      "a password above the bound": {
        ...file,
        cases: [{ ...testCase, input: { password: "a".repeat(4097) } }],
      },
    })) {
      expect(check(bad), name).toBe(false);
    }
  });

  it("constrains user schema property names at every level", () => {
    const ajv = new Ajv2020({ strict: false, validateFormats: false });
    for (const file of metaSchemaFiles()) {
      if (file.name !== "user-schema.json") ajv.addSchema(file.body as object, file.name);
    }
    const check = ajv.compile(
      metaSchemaFiles().find((f) => f.name === "user-schema.json")?.body as object,
    );
    const userSchema = (properties: unknown) => ({
      metaSchema: "https://example.test/user-schema.json",
      kind: "user-schema",
      objectType: "human-user",
      "x-auth-methods": { password: { enabled: true } },
      properties,
    });

    expect(check(userSchema({ email: { type: "string", "x-unique": "project" } }))).toBe(true);
    expect(check(userSchema({ "address.street": { type: "string" } }))).toBe(false);
    expect(
      check(
        userSchema({
          address: { type: "object", properties: { "zip.code": { type: "string" } } },
        }),
      ),
    ).toBe(false);
    // Recursion also carries the annotation rules down, so a nested typo is
    // caught rather than silently ignored at runtime.
    expect(
      check(
        userSchema({
          address: { type: "object", properties: { zip: { type: "string", "x-unique": "nope" } } },
        }),
      ),
    ).toBe(false);
  });

  it("validates every scaffolded branding design descriptor", () => {
    // validateFormats off: the branding dialect uses `format: uri`, which
    // plain Ajv (no ajv-formats) would reject at compile time.
    const ajv = new Ajv2020({ strict: false, validateFormats: false });
    const brandingSchema = metaSchemaFiles().find((f) => f.name === "branding.json");
    const check = ajv.compile(brandingSchema?.body as object);
    for (const design of BRANDING_DESIGNS) {
      const { branding } = getDefaultBrandingConfig(design);
      const file = { $schema: BRANDING_FILE_SCHEMA_REF, ...branding };
      expect(check(file), `${design}: ${JSON.stringify(check.errors)}`).toBe(true);
    }
    // The template is inline or a `$file` reference; the old key is unknown.
    expect(check({ liquid_template: "<p></p>" })).toBe(true);
    expect(check({ liquid_template: { $file: "./login.liquid" } })).toBe(true);
    expect(check({ liquid_template: { $file: "" } })).toBe(false);
    expect(check({ liquid_template: { $file: "./login.liquid", extra: 1 } })).toBe(false);
    expect(check({ liquid_template_file: "./login.liquid" })).toBe(false);
    // Unknown keys are dialect errors, like in the policy dialect.
    expect(check({ not_a_branding_key: true })).toBe(false);
    // Asset URLs are https by default at the dialect level too — editors flag
    // what the server's save gate would reject. Scheme matching is
    // case-insensitive, like the zod and Go validators.
    expect(check({ logo_url: "http://cdn.example.com/logo.svg" })).toBe(false);
    expect(check({ hero_url: "https://cdn.example.com/hero.png" })).toBe(true);
    expect(check({ hero_url: "HTTPS://cdn.example.com/hero.png" })).toBe(true);
    expect(check({ logo_url: "https://cdn.example.com:8443/logo.svg" })).toBe(true);
    expect(
      check({ theme: { light: { logo_url: "https://cdn.example.com:8443/on-light.svg" } } }),
    ).toBe(true);
    expect(
      check({
        typography: { font_family: "Inter", font_url: "https://fonts.example.com:8443/css" },
      }),
    ).toBe(true);
    // Loopback HTTP is the dev-posture carve-out, mirrored across the zod
    // and Go gates: editors must not flag what plan/apply accept.
    expect(check({ logo_url: "http://localhost:3000/logo.svg" })).toBe(true);
    expect(check({ logo_url: "HTTP://LOCALHOST:3000/logo.svg" })).toBe(true);
    expect(check({ hero_url: "http://127.0.0.1:8080/hero.png" })).toBe(true);
    expect(check({ hero_url: "http://127.255.255.255/hero.png" })).toBe(true);
    expect(check({ logo_url: "http://[::1]:3000/logo.svg" })).toBe(true);
    expect(check({ logo_url: "http://localhost.evil.example/logo.svg" })).toBe(false);
    expect(check({ logo_url: "http://localhost:3000@evil.example/logo.svg" })).toBe(false);
    expect(check({ hero_url: "http://192.168.1.10/hero.png" })).toBe(false);
    expect(check({ hero_url: "http://127.1/hero.png" })).toBe(false);
    expect(check({ hero_url: "http://2130706433/hero.png" })).toBe(false);
    expect(check({ hero_url: "http://0x7f000001/hero.png" })).toBe(false);
    expect(check({ hero_url: "http://127.00.0.1/hero.png" })).toBe(false);
    expect(check({ hero_url: "http://[0:0:0:0:0:0:0:1]/hero.png" })).toBe(false);
    expect(check({ hero_url: "http://[::ffff:127.0.0.1]/hero.png" })).toBe(false);
    expect(check({ hero_url: "http://localhost:65536/hero.png" })).toBe(false);
    // Userinfo in an asset URL is a credential every visitor's browser sends,
    // so the dialect rejects it like the zod and Go gates; an `@` in the path
    // is not userinfo.
    expect(check({ logo_url: "https://bob:secret@cdn.example.com/logo.svg" })).toBe(false);
    expect(
      check({ theme: { dark: { logo_url: "https://bob@cdn.example.com/on-dark.svg" } } }),
    ).toBe(false);
    expect(
      check({
        typography: { font_family: "Inter", font_url: "https://u:p@fonts.example.com/css" },
      }),
    ).toBe(false);
    expect(check({ logo_url: "https://cdn.example.com/logo@2x.png" })).toBe(true);
    // A stylesheet alone names no face to render in.
    expect(check({ typography: { font_url: "https://fonts.example.com/css" } })).toBe(false);
    expect(
      check({ typography: { font_family: "Inter", font_url: "https://fonts.example.com/css" } }),
    ).toBe(true);
  });

  it("the branding $schema ref resolves from .zitadel/branding/ into the meta dir", () => {
    expect(join(".zitadel/branding", BRANDING_FILE_SCHEMA_REF)).toBe(
      join(META_SCHEMA_DIR, "branding.json"),
    );
  });

  // The dialect must also accept the raw files this package ships from disk
  // (placeholders included): editors validate scaffolded schema files
  // against these specs, so a divergence between the dialect and the
  // real config shape lights up every valid file as an error. $ref-registered
  // compilation exercises the cross-file references (user-schema →
  // auth-methods → auth-method) that standalone compiles skip.
  describe("dialect accepts the shipped defaults", () => {
    const defaultsDir = join(packageRoot, "defaults");

    const ajv = new Ajv2020({ strict: false, allErrors: true });
    for (const file of metaSchemaFiles()) ajv.addSchema(file.body, file.name);
    const validateUserSchema = ajv.compile({ $ref: "user-schema.json" });

    it("the default user schema validates", () => {
      const file = "default-human-user.json";
      const body = JSON.parse(readFileSync(join(defaultsDir, file), "utf8")) as object;
      const valid = validateUserSchema(body);
      expect(validateUserSchema.errors ?? [], `${file} violates user-schema.json`).toEqual([]);
      expect(valid).toBe(true);
    });
  });
});

describe("schemaFileIssues", () => {
  const userSchema = (properties: object, root: object = {}) => ({
    kind: "user-schema",
    metaSchema: "https://example.test/user-schema.json",
    objectType: "human-user",
    "x-auth-methods": { password: { enabled: true } },
    properties,
    ...root,
  });

  it("is empty for a valid schema, whose attributes may be named like keywords", () => {
    expect(
      schemaFileIssues(
        userSchema(
          {
            email: { type: "string", "x-unique": "project", "x-claim": "email", "x-audit": true },
            minimumLength: { type: "integer", minimum: 0 },
          },
          { "x-identifier": "email", "x-display": ["email"] },
        ),
      ),
    ).toEqual([]);
  });

  it("names every key the meta-schema refuses, at the root and at any property depth", () => {
    const issues = schemaFileIssues(
      userSchema(
        {
          firstName: { type: "string", minimumLength: 3 },
          address: { type: "object", properties: { zip: { maxLenght: 5 } } },
          email: { type: "string", "x-identifier": "email" },
        },
        { "x-team-note": "kept" },
      ),
    );

    expect(issues).toEqual(
      expect.arrayContaining([
        { path: "", key: "x-team-note", message: "x-team-note is not an allowed key" },
        {
          path: "properties.firstName",
          key: "minimumLength",
          message: "minimumLength is not an allowed key. Did you mean minLength?",
        },
        {
          path: "properties.address.properties.zip",
          key: "maxLenght",
          message: "maxLenght is not an allowed key. Did you mean maxLength?",
        },
        {
          path: "properties.email",
          key: "x-identifier",
          message: "x-identifier is not an allowed key",
        },
      ]),
    );
    expect(issues).toHaveLength(4);
  });

  it("names an attribute name the server refuses", () => {
    expect(schemaFileIssues(userSchema({ "address.street": { type: "string" } }))).toEqual([
      {
        path: "properties",
        key: "address.street",
        message: "address.street is not an allowed key",
      },
    ]);
  });

  it("names refused keys beside a Zod issue, so one round shows them all", () => {
    const issues = schemaFileIssues({
      ...userSchema({ firstName: { minimumLength: 3 } }),
      "x-auth-methods": { password: { enabled: "yes" } },
    });

    expect(issues).toEqual([
      {
        path: "x-auth-methods.password.enabled",
        message: "Invalid input: expected boolean, received string",
      },
      expect.objectContaining({ path: "properties.firstName", key: "minimumLength" }),
    ]);
  });

  it("checks a schema-url reference only for its shape", () => {
    expect(schemaFileIssues({ kind: "schema-url", url: "https://example.test/user.json" })).toEqual(
      [],
    );
  });
});
