import { PublishError } from "@/lib/publish/errors";
import type { StepContext } from "@/lib/publish/pipeline";

import { heldVariables } from "./held-variables";

/**
 * The checks a declared application gets against the project before the
 * release is built.
 *
 * @remarks
 * The server refuses the deployment while a variable a client names as its
 * secret has no value or holds a plain one (`dep.variables_missing`,
 * `dep.variables_not_secret`), but only once the release is built. Checked
 * here, the refusal names the file, the client and the variable before anything
 * is sent. Every rule about the files themselves is the configuration's, which
 * the validate step refuses on first.
 *
 * A preview is checked the same way, except that its token may not read the
 * project's variables; that check then belongs to the deploy that merges it.
 *
 * @param ctx - The step's context: the applications and the variables.
 * @returns Nothing when every client's secret variable is a secret the project holds.
 * @throws {@link PublishError} `E_CREDENTIAL_MISSING` When a client names a
 *   variable the project does not hold.
 * @throws {@link PublishError} `E_VALIDATION` When a client names a variable
 *   that is not a secret.
 * @throws `ForbiddenError` When a deploy's token may not read the
 *   variables.
 */
export async function validateApplications(ctx: StepContext): Promise<void> {
  const secrets = ctx.config.applications.all.flatMap((application) => {
    return application.secretVariables.map((secret) => {
      return { file: application.path, ...secret };
    });
  });
  if (secrets.length === 0) {
    return;
  }
  const held = await heldVariables(ctx);
  if (held === undefined) {
    return;
  }
  const preview = ctx.mode === "preview";
  for (const { file, client, variable } of secrets) {
    const isSecret = held.get(variable);
    if (isSecret === undefined) {
      throw new PublishError(
        `${file}: client "${client}" names the variable ${variable} as its secret, which the project does not have`,
        {
          code: "E_CREDENTIAL_MISSING",
          reason: "publish-client-secret-missing",
          details: { variable, client, file },
          advice: { preview },
        },
      );
    }
    if (!isSecret) {
      throw new PublishError(
        `${file}: client "${client}" names the variable ${variable} as its secret, which is not a secret`,
        {
          code: "E_VALIDATION",
          reason: "publish-client-secret-not-secret",
          details: { variable, client, file, secret: false },
          advice: { preview },
        },
      );
    }
  }
}
