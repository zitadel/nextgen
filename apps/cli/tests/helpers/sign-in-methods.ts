import { mkdir, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";

import type { JsonObject, JsonValue } from "@/lib/zitadel";
import { type ConfigDocuments, configFiles } from "@tests/helpers/config";

/**
 * The schema the `sign-in` and `connection` commands change when the Project has only one.
 */
export const DEFAULT_SCHEMA = "default-human-user";

/**
 * Where the default schema lives in a Project.
 */
export const SCHEMA_FILE = `.zitadel/schemas/${DEFAULT_SCHEMA}.json`;

/**
 * The `$id` a schema is named by.
 *
 * @param name - The schema's file name, without `.json`.
 * @returns The `$id`.
 */
export function schemaIdOf(name: string): string {
  return `https://schemas.test.invalid/${name}.json`;
}

/**
 * A user schema that signs in by email, with these `x-auth-methods`, whose
 * `objectType` is its file name.
 *
 * @param methods - The `x-auth-methods` block, taken as written.
 * @param name - The schema's file name, without `.json`.
 * @returns The schema document.
 */
export function aSchema(methods: JsonValue, name: string = DEFAULT_SCHEMA): JsonObject {
  return {
    $id: schemaIdOf(name),
    objectType: name,
    kind: "user-schema",
    metaSchema: "https://example.com/meta/user-schema.json",
    type: "object",
    "x-identifier": "email",
    required: ["email"],
    properties: { email: { type: "string", format: "email" } },
    "x-auth-methods": methods,
  };
}

/**
 * The documents of a Project with the default schema.
 *
 * @param methods - The schema's `x-auth-methods` block.
 * @returns The documents.
 */
export function aProject(methods: JsonValue): ConfigDocuments {
  return { schemas: { [`${DEFAULT_SCHEMA}.json`]: aSchema(methods) } };
}

/**
 * Writes a Project into `cwd`: its `zitadel.json`, the schemas directory, each
 * document at `.zitadel/<directory>/<name>`, and other files as written.
 *
 * @param cwd - The directory to write the Project into; made if it is missing.
 * @param documents - The documents of each kind, by file name.
 * @param files - Other files, by project-relative path, such as one that is not valid JSON.
 * @returns Once every file is written.
 */
export async function writeProject(
  cwd: string,
  documents: ConfigDocuments,
  files: Readonly<Record<string, string>> = {},
): Promise<void> {
  const documentFiles = Object.values(configFiles(documents))
    .flat()
    .map((file) => {
      return [file.path, `${JSON.stringify(file.body)}\n`] as const;
    });
  const entries: ReadonlyArray<readonly [string, string]> = [
    ["zitadel.json", `${JSON.stringify({ version: "0.0.1" })}\n`],
    ...documentFiles,
    ...Object.entries(files),
  ];
  await mkdir(join(cwd, ".zitadel/schemas"), { recursive: true });
  for (const [path, body] of entries) {
    await mkdir(dirname(join(cwd, path)), { recursive: true });
    await writeFile(join(cwd, path), body);
  }
}

/**
 * The arguments of a scripted CLI run against the Project in `cwd`
 * that prints its `--json` envelope.
 *
 * @param cwd - The Project.
 * @param words - The subcommand and its flags, such as `sign-in passkey disable --dry-run`.
 * @returns The arguments.
 */
export function commandJson(cwd: string, ...words: string[]): string[] {
  return [...words, "--cwd", cwd, "--json", "--non-interactive"];
}

/**
 * The arguments of a scripted CLI run against the Project in `cwd`
 * that prints its text output.
 *
 * @param cwd - The Project.
 * @param words - The subcommand and its flags, such as `sign-in passkey disable --dry-run`.
 * @returns The arguments.
 */
export function commandText(cwd: string, ...words: string[]): string[] {
  return [...words, "--cwd", cwd, "--non-interactive"];
}
