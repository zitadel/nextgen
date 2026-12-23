import type { ConfigOptions, Issue, JsonObject } from "@/lib/zitadel";
import { SSO_RULES } from "@/lib/zitadel/rules/sso";
import { aConfig, anOidcConnection, type ConfigDocuments } from "@tests/helpers/config";
import { aSchemaListing } from "@tests/helpers/schemas";

/**
 * The file name of the schema in these tests.
 */
export const SCHEMA_FILE = "staff.json";

/**
 * Where the schema in these tests sits.
 */
export const SCHEMA_PATH = `.zitadel/schemas/${SCHEMA_FILE}`;

/**
 * The file name of the connection in these tests.
 */
export const CONNECTION_FILE = "acme.json";

/**
 * Where the connection in these tests sits.
 */
export const CONNECTION_PATH = `.zitadel/connections/${CONNECTION_FILE}`;

/**
 * The connection the schema lists, mapping the email claim it asks for.
 */
export const ACME = anOidcConnection({
  claim_mapping: { email: "email" },
  oidc: { scopes: ["openid", "email"] },
});

/**
 * A second schema that lists `acme` but defines no `email`, as one of two
 * schemas the connection `acme.json` maps into.
 */
const NO_EMAIL_SCHEMA = aSchemaListing(["acme"], {
  objectType: "contractor",
  properties: { phone: { "x-unique": "project" } },
});

/**
 * Every project below lists `acme` in its schema and keeps the connection
 * `acme.json`: the documents of a project whose files agree, but for what a
 * row changes.
 *
 * @param connection - The connection file `acme.json` holds.
 * @param overrides - Documents to set in place of the agreeing ones.
 * @returns The documents.
 */
export function agreeing(connection: JsonObject, overrides: ConfigDocuments = {}): ConfigDocuments {
  return {
    schemas: { [SCHEMA_FILE]: aSchemaListing(["acme"]) },
    connections: { [CONNECTION_FILE]: connection },
    ...overrides,
  };
}

/**
 * Two schemas that both list `acme`: `staff.json`, which defines `email`, and
 * `field.json`, which does not.
 *
 * @returns The schema documents, by file name.
 */
export function twoSchemas(): Readonly<Record<string, JsonObject>> {
  return {
    [SCHEMA_FILE]: aSchemaListing(["acme"]),
    "field.json": NO_EMAIL_SCHEMA,
  };
}

/**
 * A schema that lists `acme` and requires `email` and `phone`.
 *
 * @returns The schema document.
 */
export function aRequiringSchema(): JsonObject {
  return aSchemaListing(["acme"], {
    required: ["email", "phone"],
    properties: { email: { "x-unique": "project" }, phone: { "x-unique": "project" } },
  });
}

/**
 * Find the issues of one rule.
 *
 * @param rule - The rule's id.
 * @param documents - The project's documents.
 * @param options - What is known beyond the files.
 * @returns The rule's issues.
 */
export function issuesOf(
  rule: string,
  documents: ConfigDocuments,
  options: ConfigOptions = {},
): readonly Issue[] {
  return SSO_RULES.flatMap((candidate) => {
    return candidate.check(aConfig(documents, options), {});
  }).filter((issue) => {
    return issue.rule === rule;
  });
}
