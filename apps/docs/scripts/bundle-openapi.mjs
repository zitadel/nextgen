/**
 * Builds the docs OpenAPI modules from the committed server embed
 * (apps/api/api/openapi/bundled/openapi.json) plus the MIT OpenAPI error schemas.
 * One Redocly bundle (written by server generate) is the source for both the
 * served and the published document.
 */
import { mkdir, readdir, readFile, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { parseYaml } from "@redocly/openapi-core";

const docsRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const repoRoot = resolve(docsRoot, "../..");
const SPEC_ROOT = resolve(repoRoot, "apps/api/api/openapi");
const API_BUNDLE = resolve(SPEC_ROOT, "bundled/openapi.json");
const DOCS_OUT = resolve(docsRoot, ".generated");

async function main() {
  const document = JSON.parse(await readFile(API_BUNDLE, "utf8"));
  for (const parameter of Object.values(document.components?.parameters ?? {})) {
    if (parameter.in === "query" && parameter.name === "project_id" && !parameter.required) {
      delete parameter.example;
      delete parameter.examples;
    }
  }

  await mkdir(DOCS_OUT, { recursive: true });
  await writeFile(
    resolve(DOCS_OUT, "openapi.mjs"),
    `export default ${JSON.stringify(document, null, 2)};\n`,
  );
  await writeFile(
    resolve(DOCS_OUT, "openapi.d.mts"),
    [
      'import type { OpenAPIV3_1 } from "fumadocs-openapi";',
      "",
      "declare const document: OpenAPIV3_1.Document;",
      "export default document;",
      "",
    ].join("\n"),
  );

  await writeErrorCatalog(document);
  console.log(`wrote ${DOCS_OUT}/openapi.mjs and errors.mjs`);
}

async function writeErrorCatalog(document) {
  const schemasDir = join(SPEC_ROOT, "components/schemas/errors");
  const codeBySchema = new Map();
  for (const name of (await readdir(schemasDir)).filter((file) => file.endsWith(".yaml")).sort()) {
    const schema = parseYaml(await readFile(join(schemasDir, name), "utf8"));
    const code = schema.allOf?.find((part) => part.properties?.code)?.properties.code.const;
    const description = String(schema.description ?? "")
      .replace(/\s*Error code:[^\n]*\s*$/, "")
      .replace(/\s+/g, " ")
      .trim();
    if (typeof code !== "string" || description === "") {
      throw new Error(`${join(schemasDir, name)} names no error code or no description`);
    }
    codeBySchema.set(name, { code, description });
  }

  const errorSets = operationErrorSets(
    document,
    new Set([...codeBySchema.values()].map(({ code }) => code)),
  );

  await writeFile(
    resolve(DOCS_OUT, "errors.mjs"),
    `export default ${JSON.stringify({ codes: [...codeBySchema.values()], errorSets }, null, 2)};\n`,
  );
  await writeFile(
    resolve(DOCS_OUT, "errors.d.mts"),
    [
      'import type { ErrorCatalog } from "../lib/error-reference.ts";',
      "",
      "declare const catalog: ErrorCatalog;",
      "export default catalog;",
      "",
    ].join("\n"),
  );
}

/** The error codes each operation's error responses list, by operation ID. */
function operationErrorSets(document, knownCodes) {
  const errorSets = {};
  for (const path of Object.values(document.paths ?? {})) {
    for (const operation of Object.values(path)) {
      if (!operation?.operationId) {
        continue;
      }
      const codes = new Set();
      for (const [status, response] of Object.entries(operation.responses ?? {})) {
        if (Number(status) < 400) {
          continue;
        }
        const resolved = resolveRef(document, response);
        collectCodes(document, resolved.content?.["application/json"]?.schema, codes);
        // A hand-written response names here the codes its schema leaves open.
        for (const code of resolved["x-zitadel-error-codes"] ?? []) {
          codes.add(code);
        }
      }
      const listed = [...codes].filter((code) => knownCodes.has(code)).sort();
      if (listed.length > 0) {
        errorSets[operation.operationId] = listed;
      }
    }
  }
  if (Object.keys(errorSets).length === 0) {
    throw new Error(`${API_BUNDLE} lists no error code for any operation`);
  }
  return errorSets;
}

/** Adds every error code the schema fixes, following references and unions. */
function collectCodes(document, schema, codes) {
  if (!schema) {
    return;
  }
  const resolved = resolveRef(document, schema);
  const code = resolved.properties?.code?.const;
  if (code) {
    codes.add(code);
  }
  for (const member of [...(resolved.oneOf ?? []), ...(resolved.allOf ?? [])]) {
    collectCodes(document, member, codes);
  }
}

/** The component a `$ref` names, or the node itself when it is no reference. */
function resolveRef(document, node) {
  if (!node.$ref) {
    return node;
  }
  const target = node.$ref
    .slice("#/".length)
    .split("/")
    .reduce((parent, key) => parent?.[key], document);
  if (!target) {
    throw new Error(`${API_BUNDLE} has no ${node.$ref}`);
  }
  return resolveRef(document, target);
}

try {
  await main();
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
