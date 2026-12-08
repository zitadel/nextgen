import { createWriteStream } from "node:fs";
import { symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { execa } from "execa";

import { describe, expect } from "vitest";

import { readRawBody } from "@/cli/core/crud/body";
import { it } from "@tests/fixtures";
import { rejectionOf } from "@tests/helpers/thrown-value";

/** What a refusal suggests: the run again. */
const RETRY = { id: "setup" } as const;

describe("readRawBody", () => {
  it("parses --data", async () => {
    await expect(readRawBody({ data: '{"name":"x"}' }, RETRY)).resolves.toEqual({
      name: "x",
    });
  });

  it("reads --file", async ({ dir }) => {
    const file = join(dir, "team.json");
    await writeFile(file, '{"name":"from-file"}');
    await expect(readRawBody({ file }, RETRY)).resolves.toEqual({ name: "from-file" });
  });

  it("reads --file through a link the person typed", async ({ dir }) => {
    await writeFile(join(dir, "team.json"), '{"name":"from-file"}');
    await symlink(join(dir, "team.json"), join(dir, "link.json"));

    await expect(readRawBody({ file: join(dir, "link.json") }, RETRY)).resolves.toEqual({
      name: "from-file",
    });
  });

  it.skipIf(process.platform === "win32")("reads --file from a pipe", async ({ dir }) => {
    const pipe = join(dir, "body.pipe");
    await execa("mkfifo", [pipe]);
    createWriteStream(pipe).end('{"name":"from-pipe"}');

    const body = await readRawBody({ file: pipe }, RETRY);

    expect(body).toEqual({ name: "from-pipe" });
  });

  it("says a --file that is not there does not exist", async ({ dir }) => {
    const error = await rejectionOf(() => {
      return readRawBody({ file: join(dir, "missing.json") }, RETRY);
    });

    expect(error).toMatchObject({ code: "ENOENT" });
  });

  it("rejects a non-object body", async () => {
    await expect(readRawBody({ data: "[1]" }, RETRY)).rejects.toThrow();
  });

  it("returns undefined when no source was given, leaving that call to the command", async () => {
    await expect(readRawBody({}, RETRY)).resolves.toBeUndefined();
  });

  it("refuses `--file -` when stdin is a terminal, rather than waiting on it", async ({
    terminal: _terminal,
  }) => {
    await expect(readRawBody({ file: "-" }, RETRY)).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: "--file - reads the body from a pipe, but nothing is piped in",
      hint: "Pipe a body in and pass --file -, or pass it with --file <path> or --data '<json>'.",
      nextCommands: [{ id: "setup" }],
    });
  });
});

describe("the body as it arrives", () => {
  it("returns an inline --data body as given, leaving its content to the command", async () => {
    // `--data` is checked for credentials by the write command, beside the
    // field flags and `--set`, against the schema that says what each value
    // is; reading it judges nothing.
    await expect(
      readRawBody({ data: '{"attributes":{"password":"hunter2"}}' }, RETRY),
    ).resolves.toEqual({ attributes: { password: "hunter2" } });
  });

  it("returns the same body from a file, which never reaches argv", async ({ dir }) => {
    const file = join(dir, "body.json");
    await writeFile(file, '{"attributes":{"password":"hunter2"}}');
    await expect(readRawBody({ file }, RETRY)).resolves.toEqual({
      attributes: { password: "hunter2" },
    });
  });
});
