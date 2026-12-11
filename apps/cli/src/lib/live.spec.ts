import { FakeProject, policy, schema } from "../../tests/support.ts";
import { readLive, toDocument } from "./live.ts";

describe("toDocument", () => {
  it("takes a schema out of its revision and drops the `$id` an apply refuses", () => {
    expect(
      toDocument("schema", { id: "sch_1", schema: { $id: "sch_1", objectType: "human-user" } }),
    ).toEqual({
      objectType: "human-user",
    });
  });

  it("keeps a policy's name and config and nothing of its revision", () => {
    expect(
      toDocument("policy", {
        id: "pol_1",
        revision_id: "polrev_1",
        project_id: "proj_1",
        policy: "password",
        config: { min_length: 12 },
        created_at: "now",
      }),
    ).toEqual({ policy: "password", config: { min_length: 12 } });
  });

  it.each([
    ["flow_definition", { flow_definition: { name: "default-login" } }, { name: "default-login" }],
    ["branding", { branding: { palette: {} } }, { palette: {} }],
    ["oauth", { oauth: { enabled: true } }, { enabled: true }],
    [
      "authorization",
      { id: "azm_1", model: "model\n  schema 1.1\n" },
      { model: "model\n  schema 1.1\n" },
    ],
    ["idp", { slug: "google", definition: { slug: "google" } }, { slug: "google" }],
    ["application", { slug: "shop", definition: { slug: "shop" } }, { slug: "shop" }],
  ] as const)("unwraps a %s", (kind, answer, document) => {
    expect(toDocument(kind, answer)).toEqual(document);
  });

  it("answers nothing for an answer without a document", () => {
    expect(toDocument("branding", { id: "brd_1" })).toBeUndefined();
    expect(toDocument("policy", { policy: "password" })).toBeUndefined();
  });
});

describe("readLive", () => {
  it("reads every resource in the shape an apply takes", async () => {
    const project = new FakeProject([
      { kind: "schema", document: schema("human-user") },
      { kind: "policy", document: policy("password", { min_length: 12 }) },
      { kind: "oauth", document: { enabled: true } },
    ]);

    const live = await readLive(project);

    expect(live.version).toBe(project.version);
    expect(live.unreadable).toEqual([]);
    expect(live.resources).toEqual([
      { kind: "schema", handle: "human-user", document: schema("human-user") },
      { kind: "policy", handle: "password", document: policy("password", { min_length: 12 }) },
      { kind: "oauth", handle: "default", document: { enabled: true } },
    ]);
  });

  it("names a kind the server cannot hand back and leaves it out", async () => {
    const project = new FakeProject([
      { kind: "schema", document: schema("human-user") },
      { kind: "email", document: { provider: "smtp" } },
    ]);

    const live = await readLive(project);

    expect(live.unreadable).toEqual(["email"]);
    expect(live.resources.map(({ kind }) => kind)).toEqual(["schema"]);
  });

  it("refuses a kind it does not know", async () => {
    const project = new FakeProject();
    project.getLoginConfig = async () => ({
      version: "rel_1",
      resources: [{ kind: "hologram", handle: "default", revision_id: "holo_1" }],
    });

    await expect(readLive(project)).rejects.toMatchObject({ code: "unknown_kind" });
  });
});
