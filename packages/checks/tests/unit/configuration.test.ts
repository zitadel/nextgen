import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import {
  ConfigurationError,
  externalReferencedFiles,
  factsFor,
  fromBaseline,
  hasFlows,
  readConfigFacts,
  readJson,
} from "../../src/configuration";
import { readApp } from "../../src/app/settings";
import { readPromises } from "../../src/promises";

describe("readJson", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "checks-configuration-"));
    await mkdir(join(dir, ".zitadel", "flows"), { recursive: true });
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  it("answers what the file holds", async () => {
    await writeFile(join(dir, ".zitadel", "flows", "login.json"), '{"steps":[]}');

    await expect(readJson(dir, ".zitadel/flows/login.json")).resolves.toEqual({ steps: [] });
  });

  it("refuses a file that is not JSON, naming it from the folder that holds .zitadel", async () => {
    await writeFile(join(dir, ".zitadel", "flows", "login.json"), '{"steps":[}');

    const refusal = await readJson(dir, ".zitadel/flows/login.json").catch((error: unknown) => {
      return error;
    });

    expect(refusal).toBeInstanceOf(ConfigurationError);
    expect(refusal).toMatchObject({
      file: ".zitadel/flows/login.json",
      problem: expect.stringMatching(/^not valid JSON \(.+\)$/),
      side: "change",
    });
  });
});

describe("readConfigFacts", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "checks-facts-"));
    await mkdir(join(dir, ".zitadel", "schemas"), { recursive: true });
    await mkdir(join(dir, ".zitadel", "flows"), { recursive: true });
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  it("reads required properties only from the schema the login flow names", async () => {
    await writeFile(
      join(dir, ".zitadel", "schemas", "01-enterprise.json"),
      JSON.stringify({
        objectType: "enterprise-user",
        "x-identifier": "email",
        "x-auth-methods": { password: { enabled: true } },
        required: ["email", "company_name"],
        properties: {
          email: { type: "string", format: "email" },
          company_name: { type: "string" },
        },
      }),
    );
    await writeFile(
      join(dir, ".zitadel", "schemas", "02-consumer.json"),
      JSON.stringify({
        objectType: "consumer-user",
        "x-identifier": "email",
        "x-auth-methods": { password: { enabled: true }, passkey: { enabled: true } },
        required: ["email"],
        properties: {
          email: { type: "string", format: "email" },
        },
      }),
    );
    await writeFile(
      join(dir, ".zitadel", "flows", "default-login.json"),
      JSON.stringify({
        name: "default-login",
        user_schema: "consumer-user",
        purposes: { login: "identifier", register: "register" },
        steps: [],
      }),
    );

    const facts = await readConfigFacts(dir);

    expect(facts.userType).toBe("consumer-user");
    expect([...facts.required]).toEqual(["email"]);
    expect([...facts.properties.keys()]).toEqual(["email"]);
    expect(facts.places.schema).toBe(".zitadel/schemas/02-consumer.json");
  });

  it("names a property inside an object by its path, and what a user has to have among them", async () => {
    await writeFile(
      join(dir, ".zitadel", "schemas", "user.json"),
      JSON.stringify({
        objectType: "human-user",
        "x-identifier": "account.email",
        "x-auth-methods": { password: { enabled: true } },
        required: ["account", "address"],
        properties: {
          account: {
            type: "object",
            required: ["email", "contact"],
            properties: {
              email: { type: "string", format: "email" },
              nickname: { type: "string" },
              contact: {
                type: "object",
                required: ["phone"],
                properties: { phone: { type: "string" } },
              },
            },
          },
          // Any of its properties will do.
          address: { type: "object", properties: { city: { type: "string" } } },
          // Nobody has to have one, whatever it requires of who does.
          company: { type: "object", required: ["name"], properties: { name: {} } },
        },
      }),
    );

    const { identifier, properties, required } = await readConfigFacts(dir, { kind: "calls" });

    expect(identifier).toBe("account.email");
    expect(properties.get("account.email")).toEqual({ type: "string", format: "email" });
    expect([...properties.keys()].sort()).toEqual([
      "account.contact.phone",
      "account.email",
      "account.nickname",
      "address",
      "address.city",
      "company.name",
    ]);
    expect([...required].sort()).toEqual(["account.contact.phone", "account.email", "address"]);
  });

  it("has new people sign up with a password, or with a passkey where there are none", async () => {
    const schema = (password: boolean, passkey: boolean) =>
      writeFile(
        join(dir, ".zitadel", "schemas", "user.json"),
        JSON.stringify({
          objectType: "human-user",
          "x-auth-methods": { password: { enabled: password }, passkey: { enabled: passkey } },
        }),
      );
    const flow = (...fields: string[]) =>
      writeFile(
        join(dir, ".zitadel", "flows", "login.json"),
        JSON.stringify({
          purposes: { register: "register" },
          steps: [
            { name: "register", fields, actions: [{ name: "go", kind: "passkey_register" }] },
          ],
        }),
      );
    const signsUpWith = async (kind: "calls" | "flow") =>
      (await readConfigFacts(dir, { kind })).signsUpWith;

    await schema(true, true);
    expect(await signsUpWith("calls")).toBe("password");
    await schema(false, true);
    expect(await signsUpWith("calls")).toBe("passkey");
    await schema(false, false);
    expect(await signsUpWith("calls")).toBe("password");

    // A stored flow may give people less than the schema lets them have.
    await schema(true, true);
    await flow("email");
    expect(await signsUpWith("flow")).toBe("passkey");
    await flow("email", "x-auth-methods#password");
    expect(await signsUpWith("flow")).toBe("password");
  });

  it("knows every way new people might sign up, and an app's pages by the schema alone", async () => {
    const schema = (password: boolean) =>
      writeFile(
        join(dir, ".zitadel", "schemas", "user.json"),
        JSON.stringify({
          objectType: "human-user",
          "x-auth-methods": { password: { enabled: password }, passkey: { enabled: true } },
        }),
      );
    const app = { command: "x", sign_in: "/in", sign_up: "/up", account: "/me" };
    const ways = async (login: Parameters<typeof readConfigFacts>[1]) =>
      (await readConfigFacts(dir, login)).maySignUpWith;

    await schema(true);
    expect(await ways({ kind: "calls" })).toEqual(["password", "passkey"]);
    expect(await ways({ kind: "app", app })).toEqual(["password", "passkey"]);
    // No flow, and so no step that creates one.
    expect(await ways({ kind: "flow" })).toEqual(["password"]);
    await schema(false);
    expect(await ways({ kind: "app", app })).toEqual(["passkey"]);
  });

  it("has new people sign up under the first schema that lets them sign in", async () => {
    const put = (name: string, enabled: boolean) =>
      writeFile(
        join(dir, ".zitadel", "schemas", `${name}.json`),
        JSON.stringify({ objectType: name, "x-auth-methods": { password: { enabled } } }),
      );
    await put("a-retired", false);
    await put("b-people", true);
    await put("c-partners", true);

    const facts = await readConfigFacts(dir, { kind: "calls" });

    expect(facts.userType).toBe("b-people");
    // The people of a schema that lets nobody in are still there to promise something about.
    expect(facts.others.map(({ userType }) => userType)).toEqual(["a-retired", "c-partners"]);
    // The change that turns it off has to say so: its people stay who signs up.
    await put("b-people", false);
    expect((await readConfigFacts(dir, { kind: "calls" }, facts)).userType).toBe("b-people");
  });

  it("reads how long a new password may be", async () => {
    await mkdir(join(dir, ".zitadel", "policies"));
    await writeFile(
      join(dir, ".zitadel", "policies", "password.json"),
      JSON.stringify({ policy: "password", config: { min_length: 15, max_length: 20 } }),
    );

    expect((await readConfigFacts(dir)).passwordLength).toEqual({ min: 15, max: 20 });
  });

  it.each([
    ["checks.json", ".zitadel/checks.json"],
    ["policies/authentication.json", ".zitadel/policies/authentication.json"],
    ["schemas/user.json", ".zitadel/schemas/user.json"],
  ])("does not take a %s it cannot read for one that is not there", async (name, file) => {
    // A folder in place of the file, since no mode keeps root from reading one.
    await mkdir(join(dir, ".zitadel", name), { recursive: true });

    const readings = [readPromises(dir), readApp(dir), readConfigFacts(dir)];
    const refusals = (await Promise.allSettled(readings)).flatMap((reading) =>
      reading.status === "rejected" ? [reading.reason] : [],
    );

    expect(refusals).toHaveLength(name === "checks.json" ? 2 : 1);
    for (const refusal of refusals) {
      expect(refusal).toBeInstanceOf(ConfigurationError);
      expect(refusal).toMatchObject({ file, problem: expect.stringContaining("cannot be read") });
    }
  });

  it("does not take a folder it cannot read for one that is not there", async () => {
    await rm(join(dir, ".zitadel", "flows"), { recursive: true });
    await expect(hasFlows(dir)).resolves.toBe(false);

    await writeFile(join(dir, ".zitadel", "flows"), "");
    await expect(hasFlows(dir)).rejects.toMatchObject({ file: ".zitadel/flows" });
  });

  it("goes by the schema alone for an app that draws its own login", async () => {
    const app = { command: "npm start", sign_in: "/sign-in", account: "/account" };
    const schema = (password: boolean) =>
      writeFile(
        join(dir, ".zitadel", "schemas", "user.json"),
        JSON.stringify({
          objectType: "human-user",
          "x-identifier": "email",
          "x-auth-methods": { password: { enabled: password }, passkey: { enabled: true } },
          properties: { email: { type: "string", format: "email" } },
        }),
      );

    await schema(true);
    // Without a flow nobody could create a passkey in the login Zitadel serves.
    expect((await readConfigFacts(dir)).methods).toMatchObject({ password: true, passkey: false });
    const facts = await readConfigFacts(dir, { kind: "app", app });
    expect(facts.methods).toEqual({ password: true, passkey: true, passkeyAlone: false });
    expect(facts.places.app).toBe(app);

    await schema(false);
    expect((await readConfigFacts(dir, { kind: "app", app })).methods).toEqual({
      password: false,
      passkey: true,
      passkeyAlone: true,
    });
  });
});

describe("readConfigFacts of several user schemas", () => {
  const calls = { kind: "calls" } as const;
  const methods = { password: { enabled: true } };
  let dir: string;

  /** A configuration with these schemas, in this order. */
  const schemas = async (...contents: object[]) => {
    await rm(join(dir, ".zitadel"), { recursive: true, force: true });
    await mkdir(join(dir, ".zitadel", "schemas"), { recursive: true });
    await Promise.all(
      contents.map((content, at) =>
        writeFile(join(dir, ".zitadel", "schemas", `${at}.json`), JSON.stringify(content)),
      ),
    );
  };
  const customer = { objectType: "customer", "x-identifier": "email", "x-auth-methods": methods };
  const partner = { objectType: "partner", "x-identifier": "name", "x-auth-methods": methods };

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "checks-schemas-"));
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  it("knows the people of each schema that lets them sign in", async () => {
    await schemas(customer, partner, { objectType: "machine" });

    const facts = await readConfigFacts(dir, calls);

    expect(facts.userType).toBe("customer");
    expect(facts.others.map(({ userType, identifier }) => [userType, identifier])).toEqual([
      ["partner", "name"],
    ]);
    expect([...facts.schemas]).toEqual(["customer", "partner", "machine"]);
    // One stored flow signs in the people of one schema.
    expect((await readConfigFacts(dir)).others).toEqual([]);
  });

  it("signs new people up under the schema from before the change, while it is there", async () => {
    await schemas(partner);
    const before = await readConfigFacts(dir, calls);

    await schemas(customer, partner);
    expect((await readConfigFacts(dir, calls)).userType).toBe("customer");
    expect((await readConfigFacts(dir, calls, before)).userType).toBe("partner");

    await schemas(customer);
    expect((await readConfigFacts(dir, calls, before)).userType).toBe("customer");
  });

  it("says what a change means for the people of one schema, also one it removes", async () => {
    await schemas(customer, partner);
    const before = await readConfigFacts(dir, calls);
    const [theirs = before] = before.others;

    await schemas(customer, { ...partner, "x-identifier": "email" });
    const kept = await readConfigFacts(dir, calls, before);
    expect(factsFor(kept, theirs)).toBe(kept.others[0]);
    expect(factsFor(kept, before)).toBe(kept);

    await schemas(customer);
    const gone = await readConfigFacts(dir, calls, before);
    expect(factsFor(gone, theirs)).toMatchObject({ userType: "partner", identifier: "name" });
  });
});

describe("externalReferencedFiles", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "checks-refs-"));
    await mkdir(join(dir, ".zitadel", "branding"), { recursive: true });
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  it("lists $file paths inside the project that sit outside .zitadel", async () => {
    await writeFile(
      join(dir, ".zitadel", "branding", "branding.json"),
      JSON.stringify({
        liquid_template: { $file: "../../templates/login.liquid" },
        local: { $file: "./inside.liquid" },
        escaped: { $file: "../../../outside.liquid" },
      }),
    );

    await expect(externalReferencedFiles(dir)).resolves.toEqual(["templates/login.liquid"]);
  });
});

describe("fromBaseline", () => {
  it("says a file that cannot be read belongs to the configuration before the change", async () => {
    const unreadable = Promise.reject(new ConfigurationError(".zitadel/checks.json", "is empty"));

    const refusal = await fromBaseline(unreadable).catch((error: unknown) => {
      return error;
    });

    expect(refusal).toBeInstanceOf(ConfigurationError);
    expect(refusal).toMatchObject({
      file: ".zitadel/checks.json",
      problem: "is empty",
      side: "baseline",
      message: ".zitadel/checks.json: is empty",
    });
  });

  it("passes on any other failure as it came", async () => {
    const failure = new Error("the disk is gone");

    await expect(fromBaseline(Promise.reject(failure))).rejects.toBe(failure);
  });

  it("answers what was read", async () => {
    await expect(fromBaseline(Promise.resolve(["a promise"]))).resolves.toEqual(["a promise"]);
  });
});
