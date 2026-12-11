import { mkdir, readFile, symlink, writeFile } from "node:fs/promises";
import path from "node:path";

import { policy, readJson, schema, temporaryDirectory, writeJson } from "../../tests/support.ts";
import { readFiles, writeFiles } from "./files.ts";
import type { Resource } from "./resources.ts";

async function ensure(directory: string, child: string): Promise<string> {
  const target = path.join(directory, child);
  await mkdir(target, { recursive: true });
  return target;
}

const resources: Resource[] = [
  { kind: "schema", handle: "human-user", document: schema("human-user") },
  { kind: "policy", handle: "password", document: policy("password", { min_length: 12 }) },
  { kind: "branding", handle: "default", document: { palette: { primary: "#4f46e5" } } },
];

describe("writeFiles and readFiles", () => {
  it("writes each resource to its file and reads the same resources back", async () => {
    const directory = await temporaryDirectory();

    const written = await writeFiles(directory, resources);

    expect(written.written).toEqual([
      "branding.json",
      "policies/password.json",
      "schemas/human-user.json",
    ]);
    const read = await readFiles(directory);
    expect(read.problems).toEqual([]);
    expect(read.resources).toEqual(expect.arrayContaining(resources));
    expect(read.resources).toHaveLength(resources.length);
  });

  it("writes a new file with the keys a reader looks for first, then by name, whatever order the server sent", async () => {
    const directory = await temporaryDirectory();

    await writeFiles(directory, [
      {
        kind: "policy",
        handle: "password",
        document: { config: { b: 1, a: 2 }, policy: "password" },
      },
    ]);

    expect(await readFile(path.join(directory, "policies/password.json"), "utf8")).toBe(
      '{\n  "policy": "password",\n  "config": {\n    "a": 2,\n    "b": 1\n  }\n}\n',
    );
  });

  it("leaves a file alone that says the same in another key order", async () => {
    const directory = await temporaryDirectory();
    const authored = '{ "config": { "b": 1, "a": 2 }, "policy": "password" }\n';
    await writeFile(path.join(await ensure(directory, "policies"), "password.json"), authored);

    const result = await writeFiles(directory, [
      {
        kind: "policy",
        handle: "password",
        document: { policy: "password", config: { a: 2, b: 1 } },
      },
    ]);

    expect(result.unchanged).toEqual(["policies/password.json"]);
    expect(await readFile(path.join(directory, "policies/password.json"), "utf8")).toBe(authored);
  });

  it("keeps the author's key order when it rewrites a file, and puts new keys after", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "policies/password.json", {
      config: { b: 1, a: 2 },
      policy: "password",
    });

    await writeFiles(directory, [
      {
        kind: "policy",
        handle: "password",
        document: { policy: "password", config: { c: 3, a: 9, b: 1 } },
      },
    ]);

    expect(await readFile(path.join(directory, "policies/password.json"), "utf8")).toBe(
      '{\n  "config": {\n    "b": 1,\n    "a": 9,\n    "c": 3\n  },\n  "policy": "password"\n}\n',
    );
  });

  it("leaves a file alone that already holds the document", async () => {
    const directory = await temporaryDirectory();
    await writeFiles(directory, resources);

    const again = await writeFiles(directory, resources);

    expect(again.written).toEqual([]);
    expect(again.unchanged).toHaveLength(resources.length);
  });

  it("deletes the file of a resource that is no longer there", async () => {
    const directory = await temporaryDirectory();
    await writeFiles(directory, resources);

    const result = await writeFiles(directory, resources.slice(0, 1));

    expect(result.deleted).toEqual(["branding.json", "policies/password.json"]);
    expect((await readFiles(directory)).resources).toEqual(resources.slice(0, 1));
  });

  it("leaves the files of a kept kind alone", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "email.json", { provider: "smtp" });

    const result = await writeFiles(directory, resources, ["email"]);

    expect(result.deleted).toEqual([]);
    expect(await readJson(directory, "email.json")).toEqual({ provider: "smtp" });
  });

  it("refuses a handle that would leave the config directory", async () => {
    const directory = await temporaryDirectory();

    await expect(
      writeFiles(directory, [
        { kind: "idp", handle: "../../evil", document: { slug: "../../evil" } },
      ]),
    ).rejects.toThrow(/cannot be a file name/);
  });
});

describe("files the reader must not skip", () => {
  it("reports a file whose extension is not lower case, so it never reads as removed", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "flows/login.JSON", { name: "login" });

    const { resources: read, problems } = await readFiles(directory);

    expect(read).toEqual([]);
    expect(problems).toEqual([
      { file: "flows/login.JSON", message: "must end in `.json`, in lower case" },
    ]);
  });

  it("reads a file that is a link", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "shared/human-user.json", schema("human-user"));
    await symlink(
      path.join(directory, "shared/human-user.json"),
      path.join(await ensure(directory, "schemas"), "human-user.json"),
    );

    expect((await readFiles(directory)).resources).toEqual([
      { kind: "schema", handle: "human-user", document: schema("human-user") },
    ]);
  });
});

describe("readFiles", () => {
  it("answers nothing for a directory that does not exist", async () => {
    const directory = await temporaryDirectory();

    expect(await readFiles(path.join(directory, "missing"))).toEqual({
      resources: [],
      problems: [],
    });
  });

  it("reports a file that is not JSON, one that names nothing, and one named after another handle", async () => {
    const directory = await temporaryDirectory();
    await writeJson(directory, "schemas/ok.json", schema("ok"));
    await writeFile(path.join(directory, "schemas/broken.json"), "{ not json");
    await writeJson(directory, "flows/nameless.json", { steps: [] });
    await writeJson(directory, "policies/password.json", policy("sign_up", {}));
    await writeJson(directory, "branding.json", ["not", "an", "object"]);

    const { resources: read, problems } = await readFiles(directory);

    expect(read.map(({ handle }) => handle)).toEqual(["ok"]);
    expect(problems.map(({ file }) => file).sort()).toEqual([
      "branding.json",
      "flows/nameless.json",
      "policies/password.json",
      "schemas/broken.json",
    ]);
    expect(problems.find(({ file }) => file === "policies/password.json")?.message).toContain(
      "name the file sign_up.json",
    );
  });
});
