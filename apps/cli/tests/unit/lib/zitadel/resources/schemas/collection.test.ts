import { describe, expect, it } from "vitest";

import {
  AmbiguousSchemaError,
  NoSignInLeftError,
  RefusedEditError,
  SchemaNotFoundError,
  ZitadelConfig,
} from "@/lib/zitadel";
import { aConfig, authMethods, aUserSchema } from "@tests/helpers/config";
import {
  aMethodEdit,
  aSchemaEdit,
  aSchemaListing,
  aUserSchemaWithout,
} from "@tests/helpers/schemas";
import { thrownBy } from "@tests/helpers/thrown-value";

/**
 * The file name of the schema in these tests, which names it.
 */
const SCHEMA_FILE = "customers.json";

/**
 * Where the schema in these tests sits.
 */
const SCHEMA_PATH = `.zitadel/schemas/${SCHEMA_FILE}`;

/**
 * A schema whose file name is another schema's objectType.
 */
const CUSTOMER_FILE = ".zitadel/schemas/customer.json";

/**
 * A schema whose objectType is another schema's file name.
 */
const CUSTOMERS_FILE = ".zitadel/schemas/customers.json";

/**
 * A schema no other schema's objectType shadows.
 */
const EMPLOYEES_FILE = ".zitadel/schemas/employees.json";

/**
 * Three schemas, where `customer` is one's file name and the other's
 * objectType.
 */
const SEVERAL_SCHEMAS = {
  schemas: {
    "customer.json": aUserSchema({ objectType: "staff" }),
    "customers.json": aUserSchema({ objectType: "customer" }),
    "employees.json": aUserSchema({ objectType: "employee" }),
  },
};

/**
 * What every warning about who can still sign in is.
 */
const WARNING = "warning";

describe("Schemas.enable", () => {
  it("switches only the named method", () => {
    const methods = { password: { enabled: true }, passkey: { enabled: false } };
    const config = aConfig({
      schemas: { [SCHEMA_FILE]: aUserSchema({ "x-auth-methods": methods }) },
    });
    const schema = config.schemas.resolve();

    const change = config.schemas.enable(schema, "passkey");

    expect(change.after.schemas.resolve().body["x-auth-methods"]).toEqual({
      password: { enabled: true },
      passkey: { enabled: true },
    });
  });

  it("keeps the other methods as they are", () => {
    const methods = { passkey: { enabled: false }, sso: { enabled: true, providers: ["google"] } };
    const config = aConfig({
      schemas: { [SCHEMA_FILE]: aUserSchema({ "x-auth-methods": methods }) },
    });
    const schema = config.schemas.resolve();

    const change = config.schemas.enable(schema, "passkey");

    expect(change.after.schemas.resolve().body["x-auth-methods"]).toEqual({
      passkey: { enabled: true },
      sso: { enabled: true, providers: ["google"] },
    });
  });

  it("adds a method the schema does not mention", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const schema = config.schemas.resolve();

    const change = config.schemas.enable(schema, "passkey");

    expect(change.after.schemas.resolve().body["x-auth-methods"]).toMatchObject({
      passkey: { enabled: true },
    });
  });

  it("writes the schema", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const schema = config.schemas.resolve();

    const change = config.schemas.enable(schema, "passkey");

    expect(change.changedPaths).toEqual([SCHEMA_PATH]);
  });

  it("writes nothing for a method already on", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const schema = config.schemas.resolve();

    const change = config.schemas.enable(schema, "password");

    expect(change.changed).toBe(false);
  });

  it("does not change the configuration it was given", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const schema = config.schemas.resolve();
    const before = structuredClone(schema.body);

    config.schemas.enable(schema, "passkey");

    expect(config.schemas.resolve().body).toEqual(before);
  });

  it.each([
    ["no", aUserSchemaWithout("x-identifier", { "x-auth-methods": authMethods("passkey") })],
    ["a blank", aUserSchema({ "x-auth-methods": authMethods("passkey"), "x-identifier": " " })],
  ])("refuses password on a schema with %s identifier", (_identifier, body) => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: body } });
    const schema = config.schemas.resolve();

    const error = thrownBy(() => {
      return config.schemas.enable(schema, "password");
    });

    expect(error).toBeInstanceOf(RefusedEditError);
    expect(error).toMatchObject({
      message: `${SCHEMA_PATH} has no x-identifier for password`,
      details: { file: SCHEMA_PATH, method: "password" },
    });
  });
});

describe("Schemas.disable", () => {
  it("switches only the named method", () => {
    const config = aConfig({
      schemas: {
        [SCHEMA_FILE]: aUserSchema({ "x-auth-methods": authMethods("password", "passkey") }),
      },
    });
    const schema = config.schemas.resolve();

    const change = config.schemas.disable(schema, "passkey");

    expect(change.after.schemas.resolve().body["x-auth-methods"]).toEqual({
      password: { enabled: true },
      passkey: { enabled: false },
    });
  });

  it("writes nothing for a method already off", () => {
    const methods = { password: { enabled: true }, passkey: { enabled: false } };
    const config = aConfig({
      schemas: { [SCHEMA_FILE]: aUserSchema({ "x-auth-methods": methods }) },
    });
    const schema = config.schemas.resolve();

    const change = config.schemas.disable(schema, "passkey");

    expect(change.changed).toBe(false);
  });

  it("refuses to turn off the last way to sign in", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const schema = config.schemas.resolve();

    const error = thrownBy(() => {
      return config.schemas.disable(schema, "password");
    });

    expect(error).toBeInstanceOf(NoSignInLeftError);
    expect(error).toMatchObject({
      disabling: "password",
      usable: ["password"],
      alternatives: ["passkey"],
    });
  });

  it("turns off the last way to sign in when forced", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const schema = config.schemas.resolve();

    const change = config.schemas.disable(schema, "password", { force: true });

    expect(change.after.schemas.resolve().body["x-auth-methods"]).toEqual({
      password: { enabled: false },
    });
  });

  it("warns that a schema left with no way in is managed only through the API", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const schema = config.schemas.resolve();

    const change = config.schemas.disable(schema, "password", { force: true });

    expect(change.notices).toEqual([
      {
        severity: WARNING,
        message:
          "customers is left with no way to sign in. Its users can only be managed through the API.",
      },
    ]);
  });
});

describe("Schemas.assertSignInLeft", () => {
  describe("when the edit turns off the last way to sign in", () => {
    it("refuses it, naming the schema and what it turns off", () => {
      const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
      const edit = aMethodEdit(config, "password", false);

      const error = thrownBy(() => {
        config.schemas.assertSignInLeft(edit, "password", false);
      });

      expect(error).toBeInstanceOf(NoSignInLeftError);
      expect(error).toMatchObject({
        path: SCHEMA_PATH,
        schema: "customers",
        disabling: "password",
      });
    });

    it("offers every method the schema did not enable, leaving out the one turned off", () => {
      const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
      const edit = aMethodEdit(config, "password", false);

      const error = thrownBy(() => {
        config.schemas.assertSignInLeft(edit, "password", false);
      });

      expect(error).toBeInstanceOf(NoSignInLeftError);
      expect(error).toMatchObject({ alternatives: ["passkey"] });
    });

    it("names the methods the schema enabled before the change", () => {
      const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
      const edit = aMethodEdit(config, "password", false);

      const error = thrownBy(() => {
        config.schemas.assertSignInLeft(edit, "password", false);
      });

      expect(error).toBeInstanceOf(NoSignInLeftError);
      expect(error).toMatchObject({ usable: ["password"] });
    });

    it("makes the edit anyway when forced", () => {
      const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
      const edit = aMethodEdit(config, "password", false);

      const error = thrownBy(() => {
        config.schemas.assertSignInLeft(edit, "password", true);
      });

      expect(error).toBeUndefined();
    });
  });

  it.each([
    [
      "no identifier",
      aUserSchemaWithout("x-identifier", { "x-auth-methods": authMethods("passkey") }),
    ],
    [
      "a blank identifier",
      aUserSchema({ "x-auth-methods": authMethods("passkey"), "x-identifier": " " }),
    ],
  ])("does not offer password to a schema with %s", (_identifier, body) => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: body } });
    const edit = aMethodEdit(config, "passkey", false);

    const error = thrownBy(() => {
      config.schemas.assertSignInLeft(edit, "passkey", false);
    });

    expect(error).toBeInstanceOf(NoSignInLeftError);
    expect(error).toMatchObject({ alternatives: [] });
  });

  it("names the provider being removed", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aSchemaListing(["google"]) } });
    const edit = aSchemaEdit(config, (schema) => {
      return schema.withoutProvider("google").document;
    });

    const error = thrownBy(() => {
      config.schemas.assertSignInLeft(edit, "google", false);
    });

    expect(error).toBeInstanceOf(NoSignInLeftError);
    expect(error).toMatchObject({ disabling: "google" });
  });

  it("allows an edit that leaves another way in", () => {
    const config = aConfig({
      schemas: {
        [SCHEMA_FILE]: aUserSchema({ "x-auth-methods": authMethods("password", "passkey") }),
      },
    });
    const edit = aMethodEdit(config, "password", false);

    const error = thrownBy(() => {
      config.schemas.assertSignInLeft(edit, "password", false);
    });

    expect(error).toBeUndefined();
  });

  it("allows an edit to a schema that had no way in already", () => {
    const methods = { password: { enabled: false }, otp: { enabled: true } };
    const config = aConfig({
      schemas: { [SCHEMA_FILE]: aUserSchema({ "x-auth-methods": methods }) },
    });
    const edit = aMethodEdit(config, "passkey", false);

    const error = thrownBy(() => {
      config.schemas.assertSignInLeft(edit, "passkey", false);
    });

    expect(error).toBeUndefined();
  });

  it.each([
    ["SSO without a provider", { sso: { enabled: true } }],
    ["a method sign-in cannot serve", { otp: { enabled: true } }],
  ])("does not count %s as a way in", (_case, others) => {
    const methods = { password: { enabled: true }, ...others };
    const config = aConfig({
      schemas: { [SCHEMA_FILE]: aUserSchema({ "x-auth-methods": methods }) },
    });
    const edit = aMethodEdit(config, "password", false);

    const error = thrownBy(() => {
      config.schemas.assertSignInLeft(edit, "password", false);
    });

    expect(error).toBeInstanceOf(NoSignInLeftError);
  });
});

describe("Schemas.describeSignIn", () => {
  it.each([
    ["enables a method", "passkey", true],
    ["leaves another way in", "passkey", false],
  ] as const)("says nothing of an edit that %s", (_edit, method, enabled) => {
    const methods = authMethods("password", ...(enabled ? [] : [method]));
    const config = aConfig({
      schemas: { [SCHEMA_FILE]: aUserSchema({ "x-auth-methods": methods }) },
    });
    const edit = aMethodEdit(config, method, enabled);

    const notices = config.schemas.describeSignIn(edit);

    expect(notices).toEqual([]);
  });

  it("says a schema left with no way in is managed only through the API", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const edit = aMethodEdit(config, "password", false);

    const notices = config.schemas.describeSignIn(edit);

    expect(notices).toEqual([
      {
        severity: WARNING,
        message:
          "customers is left with no way to sign in. Its users can only be managed through the API.",
      },
    ]);
  });
});

describe("Schemas.describeSignIn for a preview", () => {
  it("says a schema would be left with no way in", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const edit = aMethodEdit(config, "password", false);

    const notices = config.schemas.describeSignIn(edit, true);

    expect(notices).toEqual([
      {
        severity: WARNING,
        message:
          "customers would be left with no way to sign in. Its users can only be managed through the API.",
      },
    ]);
  });

  it("says it as it will be when the disable is a dry run", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const schema = config.schemas.resolve();

    const change = config.schemas.disable(schema, "password", { force: true, dryRun: true });

    expect(change.notices[0]?.message).toContain("customers would be left with no way to sign in");
  });
});

describe("Schemas.removesLastWayIn", () => {
  it("is true for an edit that takes the last way in", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const edit = aMethodEdit(config, "password", false);

    expect(config.schemas.removesLastWayIn(edit)).toBe(true);
  });

  it("is false for an edit that adds a way in", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });
    const edit = aMethodEdit(config, "passkey", true);

    expect(config.schemas.removesLastWayIn(edit)).toBe(false);
  });
});

describe("Schemas.resolve", () => {
  describe("with one schema", () => {
    it("picks it when no name is given", () => {
      const config = aConfig({ schemas: { [SCHEMA_FILE]: aUserSchema() } });

      const schema = config.schemas.resolve();

      expect(schema.path).toBe(SCHEMA_PATH);
    });
  });

  describe("with several schemas", () => {
    it.each([
      ["its file name", "employees", EMPLOYEES_FILE],
      ["its objectType", "employee", EMPLOYEES_FILE],
      ["<file>.json, which never matches an objectType", "customer.json", CUSTOMER_FILE],
      ["a path to its file", ".zitadel/schemas/employees.json", EMPLOYEES_FILE],
    ])("picks the schema by %s", (_how, requested, path) => {
      const config = aConfig(SEVERAL_SCHEMAS);

      const schema = config.schemas.resolve(requested);

      expect(schema.path).toBe(path);
    });

    it("refuses a name more than one schema answers to, naming every one", () => {
      const config = aConfig(SEVERAL_SCHEMAS);

      const error = thrownBy(() => {
        return config.schemas.resolve("customer");
      });

      expect(error).toBeInstanceOf(AmbiguousSchemaError);
      expect(error).toMatchObject({
        requested: "customer",
        details: { requested: "customer", candidates: ["customer", "customers"] },
      });
    });

    it("refuses to guess when no name is given, naming every schema", () => {
      const config = aConfig(SEVERAL_SCHEMAS);

      const error = thrownBy(() => {
        return config.schemas.resolve();
      });

      expect(error).toBeInstanceOf(AmbiguousSchemaError);
      expect(error).toMatchObject({
        requested: undefined,
        candidates: config.schemas.all,
        details: { requested: null },
      });
    });

    it("refuses a name no schema has, without its .json", () => {
      const config = aConfig(SEVERAL_SCHEMAS);

      const error = thrownBy(() => {
        return config.schemas.resolve("staff.json");
      });

      expect(error).toBeInstanceOf(SchemaNotFoundError);
      expect(error).toMatchObject({
        message: "No user schema is named staff",
        requested: "staff",
        details: { requested: "staff", known: ["customer", "customers", "employees"] },
      });
    });
  });

  describe("with no schema", () => {
    it("refuses whatever is asked for", () => {
      const config = ZitadelConfig.empty();

      const error = thrownBy(() => {
        return config.schemas.resolve("customers");
      });

      expect(error).toBeInstanceOf(SchemaNotFoundError);
      expect(error).toMatchObject({
        message: "There is no user schema under .zitadel/schemas",
        known: [],
      });
    });
  });
});

describe("Schemas.nameUniquely", () => {
  it.each([
    ["its file name", EMPLOYEES_FILE, "employees"],
    [
      "<file>.json, when its file name is another schema's objectType",
      CUSTOMER_FILE,
      "customer.json",
    ],
  ])("names a schema by %s", (_how, path, name) => {
    const config = aConfig(SEVERAL_SCHEMAS);
    const schemas = config.schemas.all.filter((schema) => {
      return schema.path === path;
    });

    const names = schemas.map((schema) => {
      return config.schemas.nameUniquely(schema);
    });

    expect(names).toEqual([name]);
  });

  it("keeps the bare name of a schema whose objectType is its own file name", () => {
    const config = aConfig({
      schemas: { "customer.json": aUserSchema({ objectType: "customer" }) },
    });

    const names = config.schemas.all.map((schema) => {
      return config.schemas.nameUniquely(schema);
    });

    expect(names).toEqual(["customer"]);
  });
});

describe("Schemas.locate", () => {
  describe("when a file holds the handle", () => {
    it("is that file", () => {
      const config = aConfig(SEVERAL_SCHEMAS);

      const path = config.schemas.locate("customer");

      expect(path).toBe(CUSTOMERS_FILE);
    });
  });

  describe("when no file holds the handle", () => {
    it("is <handle>.json", () => {
      const config = ZitadelConfig.empty();

      const path = config.schemas.locate("human-user");

      expect(path).toBe(".zitadel/schemas/human-user.json");
    });
  });
});

describe("Schemas.placeRevision", () => {
  describe("when a file holds the handle", () => {
    it("replaces that file rather than writing a second one", () => {
      const config = aConfig(SEVERAL_SCHEMAS);

      const change = config.schemas.placeRevision(
        "customer",
        aUserSchema({ objectType: "customer", type: "object" }),
      );

      expect(change.changedPaths).toEqual([CUSTOMERS_FILE]);
    });
  });
});
