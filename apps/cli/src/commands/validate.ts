import { validateFlowDefinition, validateProject } from "@zitadel/config/validate";

import { CliError } from "../lib/errors.ts";
import { readFiles } from "../lib/files.ts";
import { pathOf, variablesIn } from "../lib/resources.ts";
import { problemLines } from "./diff.ts";

export type ValidateResult = Readonly<{
  /** How many resources the files hold. */
  resources: number;
  warnings: readonly string[];
  /** The variables the files reference, by name. */
  variables: readonly string[];
}>;

/**
 * Checks the files without a server: that each can be read and names itself,
 * that a flow's schema is among them, and the rules `@zitadel/config` ports
 * from the server. The server still checks the whole config on apply.
 */
export async function validate(configDir: string): Promise<ValidateResult> {
  const { resources, problems } = await readFiles(configDir);
  if (resources.length === 0 && problems.length === 0) {
    throw new CliError("no_files", `There are no config files under ${configDir}.`, {
      hint: "Run `zitadel pull` to write the project's live login config into files.",
    });
  }
  const errors = problemLines(problems);
  const warnings: string[] = [];

  const schemas = new Map<string, object>();
  const connections = new Map<string, object>();
  for (const resource of resources) {
    const file = pathOf(resource.kind, resource.handle);
    if (resource.kind === "schema") schemas.set(file, resource.document);
    if (resource.kind === "idp") connections.set(file, resource.document);
  }

  const flows = new Map<string, { body: object; schemaPath?: string }>();
  for (const resource of resources) {
    if (resource.kind !== "flow_definition") continue;
    const file = pathOf(resource.kind, resource.handle);
    const named = resource.document.user_schema;
    const schemaPath = typeof named === "string" ? pathOf("schema", named) : undefined;
    const schema = schemaPath === undefined ? undefined : schemas.get(schemaPath);
    if (typeof named === "string" && !schema) {
      errors.push(`${file} names the user schema "${named}", which no file under schemas/ holds`);
    }
    flows.set(
      file,
      schema && schemaPath ? { body: resource.document, schemaPath } : { body: resource.document },
    );
    for (const issue of validateFlowDefinition(resource.document, schema)) {
      const where = issue.step ? `${file} (step ${issue.step})` : file;
      (issue.severity === "error" ? errors : warnings).push(`${where} ${issue.message}`);
    }
  }

  for (const issue of validateProject({ schemas, flows, connections })) {
    errors.push(`${issue.file} ${issue.message}`);
  }

  if (errors.length > 0) {
    throw new CliError(
      "invalid_files",
      `${errors.length} problem${errors.length === 1 ? "" : "s"} in the config files.`,
      { details: errors },
    );
  }
  return { resources: resources.length, warnings, variables: variablesIn(resources) };
}
