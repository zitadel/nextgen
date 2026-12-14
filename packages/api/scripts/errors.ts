import { writeFile } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { statusErrors } from "../src/runtime/api-error.ts";
import { loadSpec } from "./spec.ts";

const packageRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const output = resolve(packageRoot, "src/generated/errors.ts");

const METHODS = ["get", "put", "post", "delete", "patch"] as const;

/** The slice of a dereferenced schema this reads: a `code` property and the composition keywords. */
type Schema = {
  properties?: Record<string, { const?: unknown; enum?: unknown[] }>;
  oneOf?: Schema[];
  anyOf?: Schema[];
  allOf?: Schema[];
};
type Response = {
  content?: Record<string, { schema?: Schema }>;
  "x-zitadel-error-codes"?: unknown;
};
type Operation = { responses?: Record<string, Response> };
type PathItem = Partial<Record<(typeof METHODS)[number], Operation>>;

/** An error code the spec answers with, and the HTTP status it is answered under. */
type ErrorSite = Readonly<{ code: string; status: number }>;

/** Names the generated file already uses, which a class may not take. */
const RESERVED = new Set(["ApiError", "Error"]);

/**
 * Writes `src/generated/errors.ts`: one error class per error code the spec
 * answers with under an HTTP status of `400` or more, each extending the
 * status's class, and the lookup `customFetch` throws them by. orval runs it
 * after it has written the client (`hooks.afterAllFilesWrite` in
 * `orval.config.ts`), reading the spec in the same task as the other writers.
 *
 * @returns A promise that resolves once the file is written.
 * @throws When a code is answered under two statuses, a status has no status
 * class, or two codes make one class name.
 */
export async function writeErrors(): Promise<void> {
  await writeFile(output, errorsSource(errorSites(await loadSpec())));
}

/**
 * The error codes an operation answers with, each once, under the status it
 * answers with them: for each response whose status is `400` or more, the
 * entries of its `x-zitadel-error-codes` array and the `code` values its
 * content schemas fix. `default` and the `2xx` responses name none.
 *
 * @param spec - The dereferenced OpenAPI document.
 * @returns Each code with its status, sorted by code.
 * @throws When a code is answered under two statuses, since one code has one class.
 */
export function errorSites(spec: unknown): ErrorSite[] {
  const statusOf = new Map<string, number>();
  for (const item of Object.values((spec as { paths?: Record<string, PathItem> }).paths ?? {})) {
    for (const method of METHODS) {
      for (const [key, response] of Object.entries(item[method]?.responses ?? {})) {
        const status = Number(key);
        if (!/^\d{3}$/.test(key) || status < 400) {
          continue;
        }
        for (const code of responseCodes(response)) {
          const seen = statusOf.get(code);
          if (seen !== undefined && seen !== status) {
            throw new Error(`the code ${code} is answered with both ${seen} and ${status}`);
          }
          statusOf.set(code, status);
        }
      }
    }
  }
  return [...statusOf]
    .map(([code, status]) => ({ code, status }))
    .sort((a, b) => a.code.localeCompare(b.code));
}

/**
 * The codes one response names: its `x-zitadel-error-codes` entries and the
 * codes of its content schemas.
 *
 * @param response - The response object of an operation.
 * @returns The codes, with a code named twice possibly listed twice.
 * @throws When `x-zitadel-error-codes` is not an array of strings.
 */
function responseCodes(response: Response): string[] {
  const listed = response["x-zitadel-error-codes"];
  if (listed !== undefined && (!Array.isArray(listed) || !listed.every(isString))) {
    throw new Error(
      `x-zitadel-error-codes must be an array of strings, not ${JSON.stringify(listed)}`,
    );
  }
  const fromSchemas = Object.values(response.content ?? {}).flatMap((media) =>
    schemaCodes(media.schema),
  );
  return [...(listed ?? []), ...fromSchemas];
}

/**
 * The codes a schema fixes its `code` property to: a constant, or each value
 * of an enum, and the same for each branch of a `oneOf`, `anyOf` or `allOf`.
 * Only those keywords are followed, so a `code` deeper in a body names none.
 *
 * @param schema - A content schema, or undefined when the media has none.
 * @param seen - The schemas already read, which a cyclic document repeats.
 * @returns The codes, in the order the schema declares them.
 */
function schemaCodes(schema: Schema | undefined, seen = new Set<Schema>()): string[] {
  if (schema === undefined || seen.has(schema)) {
    return [];
  }
  seen.add(schema);
  const code = schema.properties?.code;
  const own = code?.const !== undefined ? [code.const] : (code?.enum ?? []);
  const branches = [...(schema.oneOf ?? []), ...(schema.anyOf ?? []), ...(schema.allOf ?? [])];
  return [...own.filter(isString), ...branches.flatMap((branch) => schemaCodes(branch, seen))];
}

/**
 * The class a code becomes: its words, capitalised, then `Error`, so
 * `proj.not_found` is `ProjNotFoundError`.
 *
 * @param code - An error code of the spec.
 * @returns The class name, which may not be a valid identifier; {@link errorsSource} checks it.
 */
export function errorClassName(code: string): string {
  return `${code
    .split(/[._-]/)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join("")}Error`;
}

/**
 * The source of `src/generated/errors.ts` for the sites a spec names: a class
 * per code extending its status's class, the lookup of each class by its code,
 * and the `ErrorCode` type and `errorClassFor` function that read it.
 *
 * @param sites - Each error code with the status it is answered under.
 * @returns The TypeScript source of the generated file.
 * @throws When a status has no status class, a class name is not a valid
 * identifier or is reserved, or two codes make one class name.
 */
export function errorsSource(sites: readonly ErrorSite[]): string {
  const names = new Map<string, string>();
  const statusClasses = new Set<string>();
  const classes = sites.map(({ code, status }) => {
    const parent = statusErrors[status]?.name;
    if (parent === undefined) {
      throw new Error(`the code ${code} is answered with ${status}, which has no status class`);
    }
    const name = errorClassName(code);
    if (!/^[A-Z][A-Za-z0-9]*$/.test(name) || RESERVED.has(name)) {
      throw new Error(`the code ${code} makes the class name ${name}, which cannot be used`);
    }
    const clash = names.get(name);
    if (clash !== undefined) {
      throw new Error(`the codes ${clash} and ${code} both make the class ${name}`);
    }
    names.set(name, code);
    statusClasses.add(parent);
    return `/**\n * The server answered \`${code}\` with ${status}.\n */\nexport class ${name} extends ${parent} {\n  override readonly name: string = ${JSON.stringify(name)};\n  readonly code = ${JSON.stringify(code)};\n}`;
  });
  const imports =
    statusClasses.size > 0
      ? `import { ${[...statusClasses].sort().join(", ")} } from "../runtime/api-error";\n\n`
      : "";
  const table = sites.map(({ code }) => `  ${JSON.stringify(code)}: ${errorClassName(code)},`);
  return `// Code generated by packages/api/scripts/errors.ts from api/openapi. DO NOT EDIT: regenerate with turbo run generate --filter=@zitadel/api.

${imports}${classes.join("\n\n")}

/** Each class by the code it is thrown for. */
export const errorClasses = {
${table.join("\n")}
} as const;

/** A code the spec names. */
export type ErrorCode = keyof typeof errorClasses;

/**
 * The class for a code the server answered with.
 *
 * @param code - The \`code\` of the server's error envelope, or undefined when there is none.
 * @returns The class, or undefined for a code the spec does not name, as from
 * a newer server.
 */
export function errorClassFor(code: string | undefined): (typeof errorClasses)[ErrorCode] | undefined {
  return code !== undefined && Object.hasOwn(errorClasses, code)
    ? errorClasses[code as ErrorCode]
    : undefined;
}
`;
}

/**
 * Whether a value is a string, for narrowing a spec's untyped values.
 *
 * @param value - The value to test.
 * @returns True when it is a string.
 */
function isString(value: unknown): value is string {
  return typeof value === "string";
}
