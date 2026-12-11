import { rm } from "node:fs/promises";
import path from "node:path";

import defaultLogin from "@zitadel/config/defaults/default-login.json" with { type: "json" };
import defaultUser from "@zitadel/config/defaults/default-human-user.json" with { type: "json" };

import {
  FakeProject,
  policy,
  readJson,
  schema,
  temporaryDirectory,
  writeJson,
} from "../../tests/support.ts";
import type { Document } from "../lib/resources.ts";
import { apply } from "./apply.ts";
import { diff } from "./diff.ts";
import { pull } from "./pull.ts";
import { validate } from "./validate.ts";

const yes = { message: "test", dryRun: false, confirm: async () => true };

function shop(): FakeProject {
  return new FakeProject([
    { kind: "schema", document: schema("human-user") },
    { kind: "policy", document: policy("password", { min_length: 12 }) },
    {
      kind: "idp",
      document: {
        slug: "google",
        protocol: "oidc",
        oidc: { client_secret: "${{ GOOGLE_SECRET }}" },
      },
    },
    { kind: "branding", document: { palette: { primary: "#4f46e5" } } },
  ]);
}

describe("pull", () => {
  it("writes the live login config into files and lists the variables it references", async () => {
    const directory = await temporaryDirectory();

    const result = await pull(shop(), directory);

    expect(result.written).toEqual([
      "branding.json",
      "idps/google.json",
      "policies/password.json",
      "schemas/human-user.json",
    ]);
    expect(result.variables).toEqual(["GOOGLE_SECRET"]);
    expect(await readJson(directory, "policies/password.json")).toEqual(
      policy("password", { min_length: 12 }),
    );
    expect(await readJson(directory, "schemas/human-user.json")).not.toHaveProperty("$id");
  });

  it("leaves the project in step with the files: a pull, then nothing to apply", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);

    expect((await diff(project, directory)).in_sync).toBe(true);
    const result = await apply(project, directory, yes);

    expect(result.applied).toBe(false);
    expect(project.applied).toEqual([]);
  });

  it("takes a change made on the project into the files, and drops what was removed there", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);
    project.changeDirectly("policy", policy("password", { min_length: 20 }));
    await project.applyLoginConfig({
      expected_version: project.version,
      message: "drop",
      remove: [{ kind: "idp", handle: "google" }],
    });

    const result = await pull(project, directory);

    expect(result.written).toEqual(["policies/password.json"]);
    expect(result.deleted).toEqual(["idps/google.json"]);
  });

  it("leaves the email file alone, which the server cannot read back", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "email.json", { provider: "smtp" });
    const project = new FakeProject([
      { kind: "schema", document: schema("human-user") },
      { kind: "email", document: { provider: "smtp" } },
    ]);

    const result = await pull(project, directory);

    expect(result.unreadable).toEqual(["email"]);
    expect(result.deleted).toEqual([]);
    expect(await readJson(directory, "email.json")).toEqual({ provider: "smtp" });
  });
});

describe("diff", () => {
  it("says what an apply would add, change and remove, and writes nothing", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);
    await writeJson(directory, "policies/password.json", policy("password", { min_length: 20 }));
    await writeJson(directory, "policies/sign_up.json", policy("sign_up", {}));
    await rm(path.join(directory, "idps/google.json"));

    const result = await diff(project, directory);

    expect(result.in_sync).toBe(false);
    expect(result.differences.filter(({ change }) => change !== "same")).toEqual([
      { kind: "idp", handle: "google", change: "remove" },
      { kind: "policy", handle: "password", change: "change", paths: ["config.min_length"] },
      { kind: "policy", handle: "sign_up", change: "add" },
    ]);
    expect(project.applied).toEqual([]);
  });

  it("refuses to compare when there are no files, so an empty directory never reads as 'remove everything'", async () => {
    const directory = await temporaryDirectory();

    await expect(diff(shop(), directory)).rejects.toMatchObject({ code: "no_files" });
  });

  it("refuses files it cannot use and lists each", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "flows/nameless.json", { steps: [] });

    await expect(diff(shop(), directory)).rejects.toMatchObject({
      code: "invalid_files",
      details: [expect.stringContaining("flows/nameless.json")],
    });
  });
});

describe("apply", () => {
  it("sends one change: what differs whole under set, what no file holds under remove", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);
    const before = project.version;
    await writeJson(directory, "policies/password.json", policy("password", { min_length: 20 }));
    await writeJson(directory, "oauth.json", { enabled: true });
    await rm(path.join(directory, "idps/google.json"));

    const result = await apply(project, directory, { ...yes, message: "longer passwords" });

    expect(result.applied).toBe(true);
    expect(project.applied).toEqual([
      {
        expected_version: before,
        message: "longer passwords",
        set: { policies: [policy("password", { min_length: 20 })], oauth: { enabled: true } },
        remove: [{ kind: "idp", handle: "google" }],
      },
    ]);
    expect(result.version).toBe(project.version);
    expect((await diff(project, directory)).in_sync).toBe(true);
  });

  it("puts back what was changed on the project behind the files' back", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);
    project.changeDirectly("policy", policy("password", { min_length: 4 }));

    await apply(project, directory, yes);

    expect(project.documentOf("policy", "password")).toEqual(
      policy("password", { min_length: 12 }),
    );
  });

  it("writes nothing on a dry run, and nothing when the answer is no", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);
    await writeJson(directory, "policies/password.json", policy("password", { min_length: 20 }));

    const dry = await apply(project, directory, { ...yes, dryRun: true });
    const declined = await apply(project, directory, { ...yes, confirm: async () => false });

    expect(dry.applied).toBe(false);
    expect(declined.applied).toBe(false);
    expect(project.applied).toEqual([]);
  });

  it("shows the change to whoever confirms it", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);
    await writeJson(directory, "policies/password.json", policy("password", { min_length: 20 }));
    const confirm = vi.fn(async () => true);

    await apply(project, directory, { ...yes, confirm });

    expect(confirm).toHaveBeenCalledWith(
      expect.arrayContaining([
        { kind: "policy", handle: "password", change: "change", paths: ["config.min_length"] },
      ]),
    );
  });

  it("is refused, not forced, when the project changed while it compared", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);
    await writeJson(directory, "policies/password.json", policy("password", { min_length: 20 }));

    const racing = apply(project, directory, {
      ...yes,
      confirm: async () => {
        project.changeDirectly("branding", { palette: { primary: "#000000" } });
        return true;
      },
    });

    await expect(racing).rejects.toMatchObject({ status: 409 });
    expect(project.documentOf("policy", "password")).toEqual(
      policy("password", { min_length: 12 }),
    );
  });

  it("sets email settings again each time, since it cannot tell whether they differ", async () => {
    const directory = await temporaryDirectory();
    const project = new FakeProject([{ kind: "schema", document: schema("human-user") }]);
    await pull(project, directory);
    await writeJson(directory, "email.json", { provider: "smtp" });
    await writeJson(directory, "policies/password.json", policy("password", { min_length: 20 }));

    await apply(project, directory, yes);

    expect(project.applied[0]?.set).toMatchObject({ email: { provider: "smtp" } });
    expect(project.applied[0]?.remove).toBeUndefined();
  });
});

describe("apply and what the server keeps", () => {
  it("sends an edit to email settings even though it cannot compare them", async () => {
    const directory = await temporaryDirectory();
    const project = new FakeProject([
      { kind: "schema", document: schema("human-user") },
      { kind: "email", document: { provider: "smtp", from: "a@shop.example" } },
    ]);
    await pull(project, directory);
    await writeJson(directory, "email.json", { provider: "smtp", from: "b@shop.example" });

    const result = await apply(project, directory, yes);

    expect(result.outcome).toBe("applied");
    expect(project.documentOf("email")).toEqual({ provider: "smtp", from: "b@shop.example" });
  });

  it("makes no new version when it sends email settings the project already holds", async () => {
    const directory = await temporaryDirectory();
    const project = new FakeProject([
      { kind: "schema", document: schema("human-user") },
      { kind: "email", document: { provider: "smtp" } },
    ]);
    await pull(project, directory);
    await writeJson(directory, "email.json", { provider: "smtp" });
    const before = project.version;

    const result = await apply(project, directory, yes);

    expect(result).toMatchObject({ outcome: "unchanged", applied: false, version: before });
  });

  it("never removes email settings because their file is missing", async () => {
    const directory = await temporaryDirectory();
    const project = new FakeProject([
      { kind: "schema", document: schema("human-user") },
      { kind: "email", document: { provider: "smtp" } },
    ]);
    await pull(project, directory);

    const result = await apply(project, directory, yes);

    expect(result.outcome).toBe("nothing");
    expect(project.documentOf("email")).toEqual({ provider: "smtp" });
  });

  it("says so when a file leaves out a default the server fills in, and a pull settles it", async () => {
    const directory = await temporaryDirectory();
    const project = new FakeProject([{ kind: "schema", document: schema("human-user") }]);
    await pull(project, directory);
    await writeJson(directory, "applications/shop.json", {
      slug: "shop",
      clients: [{ slug: "web" }],
    });
    expect((await apply(project, directory, yes)).outcome).toBe("applied");

    const again = await apply(project, directory, yes);

    expect(again.outcome).toBe("unchanged");
    expect(again.differences).toContainEqual({
      kind: "application",
      handle: "shop",
      change: "change",
      paths: ["clients[0].first_party"],
    });
    await pull(project, directory);
    expect((await apply(project, directory, yes)).outcome).toBe("nothing");
  });

  it("does not take a policy file's `$schema` for a change", async () => {
    const directory = await temporaryDirectory();
    const project = shop();
    await pull(project, directory);
    await writeJson(directory, "policies/password.json", {
      $schema: "https://zitadel.com/schemas/policy.json",
      ...policy("password", { min_length: 12 }),
    });

    expect((await diff(project, directory)).in_sync).toBe(true);
  });
});

describe("validate", () => {
  const { $id: _id, ...userSchema } = defaultUser as Document;

  it("accepts the default login flow with the default user schema", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "schemas/human-user.json", userSchema);
    await writeJson(directory, "flows/default-login.json", defaultLogin);

    const result = await validate(directory);

    expect(result.resources).toBe(2);
  });

  it("refuses a directory without config files", async () => {
    await expect(validate(await temporaryDirectory())).rejects.toMatchObject({ code: "no_files" });
  });

  it("refuses a flow whose user schema no file holds", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "flows/default-login.json", defaultLogin);

    await expect(validate(directory)).rejects.toMatchObject({
      code: "invalid_files",
      details: expect.arrayContaining([
        expect.stringContaining('names the user schema "human-user"'),
      ]),
    });
  });

  it("refuses a flow that breaks a rule the server checks, naming the step", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "schemas/human-user.json", userSchema);
    const flow = structuredClone(defaultLogin) as { steps: { name: string }[] };
    flow.steps.push({ ...flow.steps[0]!, name: flow.steps[0]!.name });
    await writeJson(directory, "flows/default-login.json", flow);

    await expect(validate(directory)).rejects.toMatchObject({
      code: "invalid_files",
      details: expect.arrayContaining([expect.stringContaining("duplicate step name")]),
    });
  });
});
